package approval

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"github.com/nyarunda/erp-platform/internal/access"
	"github.com/nyarunda/erp-platform/internal/approval/approvaldb"
	"github.com/nyarunda/erp-platform/internal/notify"
)

// request is a request with everything that decides who may answer it.
type request struct {
	id        int32
	row       approvaldb.ListRequestsRow
	places    [][]int32
	steps     []approvaldb.ListRequestStepsRow
	approvers []approvaldb.ListRequestApproversRow
	answers   []approvaldb.ListAnswersRow
	passes    []approvaldb.ListPassesRow
}

func loadRequests(w access.Work, which approvaldb.ListRequestsParams) ([]request, error) {
	q, ctx := queries(w), w.Context()
	rows, err := q.ListRequests(ctx, which)
	if err != nil {
		return nil, err
	}
	list, ids, at := []request{}, []int32{}, map[int32]int{}
	for _, row := range rows {
		one := request{id: row.RequestID, row: row}
		if err := json.Unmarshal(row.Places, &one.places); err != nil {
			return nil, fmt.Errorf("read approval request %d: %w", row.RequestID, err)
		}
		at[row.RequestID] = len(list)
		ids = append(ids, row.RequestID)
		list = append(list, one)
	}
	steps, err := q.ListRequestSteps(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, x := range steps {
		r := &list[at[x.RequestID]]
		r.steps = append(r.steps, x)
	}
	approvers, err := q.ListRequestApprovers(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, x := range approvers {
		r := &list[at[x.RequestID]]
		r.approvers = append(r.approvers, x)
	}
	answers, err := q.ListAnswers(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, x := range answers {
		r := &list[at[x.RequestID]]
		r.answers = append(r.answers, x)
	}
	passes, err := q.ListPasses(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, x := range passes {
		r := &list[at[x.RequestID]]
		r.passes = append(r.passes, x)
	}
	return list, nil
}

var errNoRequest = access.Refuse(access.NotFound, "This approval does not exist.")

func readRequest(w access.Work, id int32) (request, error) {
	list, err := loadRequests(w, approvaldb.ListRequestsParams{RequestIds: []int32{id}})
	if err != nil {
		return request{}, err
	}
	if len(list) == 0 {
		return request{}, errNoRequest
	}
	return list[0], nil
}

// step returns the step that waits, or the last one.
func (r request) step() approvaldb.ListRequestStepsRow { return r.steps[r.row.StepNo-1] }

// Request is a request as the pages show it.
type Request struct {
	ID        int32           `json:"id"`
	Kind      string          `json:"kind"`
	KindName  string          `json:"kindName"`
	CompanyID int32           `json:"companyId"`
	Company   string          `json:"company"`
	Document  string          `json:"document"` // the module's own number
	Title     string          `json:"title"`
	Amount    decimal.Decimal `json:"amount"`
	Currency  string          `json:"currency"`
	Note      string          `json:"note"`
	Flow      string          `json:"flow"`
	Sender    string          `json:"sender"`
	SentAt    time.Time       `json:"sentAt"`
	Status    string          `json:"status"`
	Step      int32           `json:"step"`
	StepSince time.Time       `json:"stepSince"`
	EndedAt   *time.Time      `json:"endedAt"`
	Result    string          `json:"result"`
	Steps     []RequestStep   `json:"steps"`

	MayAnswer   bool   `json:"mayAnswer"`
	AnswersFor  string `json:"answersFor"` // the absent user, if the answer is for someone else
	MayWithdraw bool   `json:"mayWithdraw"`
	MayAdd      bool   `json:"mayAdd"`
	Stuck       bool   `json:"stuck"` // nobody can answer it now

	Picture *Picture `json:"picture"` // empty in a list
}

// RequestStep is one step of a request.
type RequestStep struct {
	Name       string            `json:"name"`
	Needed     int32             `json:"needed"`
	RemindDays *int32            `json:"remindDays"`
	Approvers  []RequestApprover `json:"approvers"`
	Answers    []Answer          `json:"answers"`
	Passes     []Pass            `json:"passes"`
}

// Pass says that an approver passed the step to a colleague.
type Pass struct {
	From   string    `json:"from"`
	To     string    `json:"to"`
	Reason string    `json:"reason"`
	At     time.Time `json:"at"`
}

// RequestApprover is someone who is asked in a step.
type RequestApprover struct {
	Name      string `json:"name"`
	Role      bool   `json:"role"`
	AfterDays int32  `json:"afterDays"`
}

// Answer is what someone decided.
type Answer struct {
	User     string    `json:"user"`
	For      string    `json:"for"` // the absent user, if any
	Approved bool      `json:"approved"`
	Comment  string    `json:"comment"`
	At       time.Time `json:"at"`
}

func (r request) show(s *access.Session, p *people) Request {
	may := p.mayAnswer(r)
	whom, mayAnswer := may[s.User()]
	isWaiting := r.row.Status == waiting
	out := Request{ID: r.id, Kind: r.row.Kind, KindName: kindName(r.row.Kind), CompanyID: r.row.CompanyID, Company: r.row.Company,
		Document: r.row.DocumentID, Title: r.row.Title, Amount: r.row.Amount, Currency: r.row.Currency, Note: r.row.Note, Flow: r.row.FlowName,
		Sender: r.row.Sender, SentAt: r.row.SentAt.Time, Status: r.row.Status, Step: r.row.StepNo, StepSince: r.row.StepSince.Time,
		Result: r.row.Result, Steps: []RequestStep{}, MayAnswer: mayAnswer,
		MayWithdraw: isWaiting && (r.row.SenderID == s.User() || managesOthers(s)),
		MayAdd:      isWaiting && managesOthers(s), Stuck: isWaiting && len(may) == 0}
	if mayAnswer && whom != s.User() {
		out.AnswersFor = p.users[whom].name
	}
	if r.row.EndedAt.Valid {
		out.EndedAt = &r.row.EndedAt.Time
	}
	for _, t := range r.steps {
		step := RequestStep{t.Name, t.Needed, t.RemindDays, []RequestApprover{}, []Answer{}, []Pass{}}
		for _, a := range r.approvers {
			if a.StepNo != t.StepNo {
				continue
			}
			one := RequestApprover{AfterDays: a.AfterDays}
			if a.UserID != nil {
				one.Name = p.users[*a.UserID].name
			} else {
				one.Name, one.Role = *a.RoleName, true
			}
			step.Approvers = append(step.Approvers, one)
		}
		for _, a := range r.answers {
			if a.StepNo != t.StepNo {
				continue
			}
			one := Answer{User: p.users[a.UserID].name, Approved: a.IsApproval, Comment: a.Comment, At: a.AnsweredAt.Time}
			if a.ForUserID != nil {
				one.For = p.users[*a.ForUserID].name
			}
			step.Answers = append(step.Answers, one)
		}
		for _, x := range r.passes {
			if x.StepNo == t.StepNo {
				step.Passes = append(step.Passes, Pass{p.users[x.UserID].name, p.users[x.ToUserID].name, x.Reason, x.PassedAt.Time})
			}
		}
		out.Steps = append(out.Steps, step)
	}
	return out
}

const requestsPerPage, mostWaiting = 50, 200

// Requests returns one of four lists: waiting for the user, sent by the user, answered by the user,
// or all. The last three are newest first and start before a given request.
func Requests(s *access.Session, which string, before *int32) ([]Request, error) {
	me, rows := s.User(), int32(requestsPerPage)
	ask := approvaldb.ListRequestsParams{Before: before, MaxRows: &rows}
	switch which {
	case "waiting":
		ask = approvaldb.ListRequestsParams{OnlyWaiting: true}
	case "sent":
		ask.SentBy = &me
	case "answered":
		ask.AnsweredBy = &me
	case "all":
		if !s.CanPartly(access.SeeApprovals, 0) {
			return nil, access.Refuse(access.Forbidden, "You do not have permission to do this.")
		}
		companies, err := s.Companies()
		if err != nil {
			return nil, err
		}
		ask.CompanyIds = []int32{}
		for _, c := range companies {
			if s.CanPartly(access.SeeApprovals, c.ID) {
				ask.CompanyIds = append(ask.CompanyIds, c.ID)
			}
		}
	default:
		return nil, access.Refuse(access.NotFound, "This list does not exist.")
	}
	p, err := loadPeople(s)
	if err != nil {
		return nil, err
	}
	found, err := loadRequests(s, ask)
	if err != nil {
		return nil, err
	}
	list := []Request{}
	for _, r := range found {
		if one := r.show(s, p); which != "waiting" || one.MayAnswer {
			list = append(list, one)
		}
		if which == "waiting" && len(list) == mostWaiting {
			break
		}
	}
	return list, nil
}

// maySee reports whether the user has anything to do with the request.
func (r request) maySee(s *access.Session, p *people) bool {
	var approvers []approver // of every step, so that nobody loses sight of a request that moves on
	for _, a := range r.approvers {
		approvers = append(approvers, approver{a.UserID, a.RoleID})
	}
	_, mayAnswer := p.mayAnswer(r)[s.User()]
	return mayAnswer || slices.Contains(p.inOwnRight(approvers, r.row.CompanyID, r.places, nil), s.User()) || r.row.SenderID == s.User() || slices.Contains(r.row.PreparedBy, s.User()) ||
		slices.ContainsFunc(r.answers, func(a approvaldb.ListAnswersRow) bool { return a.UserID == s.User() }) ||
		slices.ContainsFunc(r.passes, func(x approvaldb.ListPassesRow) bool { return x.UserID == s.User() || x.ToUserID == s.User() }) ||
		s.CanPartly(access.SeeApprovals, r.row.CompanyID)
}

// Read returns one request with the picture of the document.
func Read(s *access.Session, id int32) (Request, error) {
	p, err := loadPeople(s)
	if err != nil {
		return Request{}, err
	}
	r, err := readRequest(s, id)
	if err != nil {
		return Request{}, err
	}
	if !r.maySee(s, p) {
		return Request{}, errNoRequest
	}
	text, err := queries(s).GetPicture(s.Context(), id)
	if err != nil {
		return Request{}, err
	}
	out := r.show(s, p)
	return out, json.Unmarshal(text, &out.Picture)
}

// lockVisible locks a request that the user may see, so that answers come one after the other.
func lockVisible(s *access.Session, id int32) (request, *people, error) {
	if _, err := queries(s).LockRequest(s.Context(), id); errors.Is(err, pgx.ErrNoRows) {
		return request{}, nil, errNoRequest
	} else if err != nil {
		return request{}, nil, err
	}
	p, err := loadPeople(s)
	if err != nil {
		return request{}, nil, err
	}
	r, err := readRequest(s, id)
	if err != nil {
		return request{}, nil, err
	}
	if !r.maySee(s, p) {
		return request{}, nil, errNoRequest
	}
	if r.row.Status != waiting {
		return request{}, nil, access.Refuse(access.Invalid, "This is not waiting any more. Reload the page to see what happened.")
	}
	return r, p, nil
}

// Reply is an answer to one step of a request.
type Reply struct {
	Step    int32  `json:"step"` // the step that the user has seen
	Comment string `json:"comment"`
}

// Approve gives the user's approval to the step that waits.
func Approve(s *access.Session, id int32, in Reply) error { return answer(s, id, in, true) }

// Reject ends the request. It needs a reason.
func Reject(s *access.Session, id int32, in Reply) error { return answer(s, id, in, false) }

func answer(s *access.Session, id int32, in Reply, isApproval bool) error {
	comment, err := cleanText(in.Comment, 500)
	if err != nil {
		return err
	}
	if comment == "" && !isApproval {
		return access.Refuse(access.Invalid, "Give a reason, so that the sender knows what to change.")
	}
	r, p, err := lockVisible(s, id)
	if err != nil {
		return err
	}
	if in.Step != r.row.StepNo {
		return access.Refuse(access.Invalid, "This has moved on to another step. Reload the page to see it.")
	}
	whom, ok := p.mayAnswer(r)[s.User()]
	if !ok {
		return access.Refuse(access.Forbidden, "You cannot answer this step. You have answered already, or it is not yours to answer.")
	}
	given := approvaldb.AddAnswerParams{RequestID: id, StepNo: in.Step, UserID: s.User(), IsApproval: isApproval, Comment: comment}
	words := p.users[s.User()].name
	if whom != s.User() {
		given.ForUserID = &whom
		words += ", for " + p.users[whom].name
	}
	q := queries(s)
	if err := q.AddAnswer(s.Context(), given); err != nil {
		return err
	}
	action := "approval.approved"
	if !isApproval {
		action = "approval.rejected"
	}
	detail := fmt.Sprintf("%s: %s %s, step %s", r.row.Company, kindName(r.row.Kind), r.row.Title, r.step().Name)
	if given.ForUserID != nil {
		detail += ", for " + p.users[whom].name
	}
	if comment != "" {
		detail += ". " + comment
	}
	if err := s.Record(action, "%s", detail); err != nil {
		return err
	}

	if !isApproval {
		return end(s, r, rejected, fmt.Sprintf("Rejected by %s: %s", words, comment))
	}
	approvals := int32(1)
	for _, a := range r.answers {
		if a.StepNo == in.Step {
			approvals++
		}
	}
	if approvals < r.step().Needed {
		return nil
	}
	if int(in.Step) == len(r.steps) {
		return end(s, r, approved, fmt.Sprintf("Approved. The last answer was from %s.", words))
	}
	if err := q.NextStep(s.Context(), id); err != nil {
		return err
	}
	if err := notify.Clear(s, r.subject()); err != nil {
		return err
	}
	if r, err = readRequest(s, id); err != nil {
		return err
	}
	return tellApprovers(s, p, r, newInStep)
}

// end closes the request and tells the people who sent it.
func end(s *access.Session, r request, status, message string) error {
	if err := queries(s).EndRequest(s.Context(), approvaldb.EndRequestParams{RequestID: r.id, Status: status}); err != nil {
		return err
	}
	if err := notify.Clear(s, r.subject()); err != nil {
		return err
	}
	tell := append([]int32{r.row.SenderID}, r.row.PreparedBy...)
	slices.Sort(tell)
	tell = slices.DeleteFunc(slices.Compact(tell), func(u int32) bool { return u == s.User() })
	return notify.Send(s, tell, r.message(message))
}

// Withdraw takes back a request that still waits.
func Withdraw(s *access.Session, id int32) error {
	r, _, err := lockVisible(s, id)
	if err != nil {
		return err
	}
	if r.row.SenderID != s.User() && !managesOthers(s) {
		return access.Refuse(access.Forbidden, "Only the sender can withdraw this.")
	}
	if err := s.Record("approval.withdrawn", "%s: %s %s", r.row.Company, kindName(r.row.Kind), r.row.Title); err != nil {
		return err
	}
	return end(s, r, withdrawn, "Withdrawn. It can be changed and sent again.")
}

// Addition is one more person who may answer the step that waits.
type Addition struct {
	UserID int32  `json:"userId"`
	Reason string `json:"reason"`
}

// AddApprover asks one more user in the step that waits. It is for a request that is stuck.
func AddApprover(s *access.Session, id int32, in Addition) error {
	return bringIn(s, id, in, "approval.approver_added", func(r request, _ *people, reason string) (string, error) {
		return added, queries(s).AddRequestApprover(s.Context(), approvaldb.AddRequestApproverParams{RequestID: id, StepNo: r.row.StepNo, UserID: &in.UserID})
	})
}

// PassOn lets a colleague answer the step that waits for the user. The two count as one person, as
// with a substitute, so a step that needs two people still needs another one.
func PassOn(s *access.Session, id int32, in Addition) error {
	return bringIn(s, id, in, "approval.passed", func(r request, p *people, reason string) (string, error) {
		whom, ok := p.mayAnswer(r)[s.User()]
		if !ok {
			return "", access.Refuse(access.Forbidden, "You can only pass on what waits for you.")
		}
		return fmt.Sprintf("Passed to you by %s: %s", p.users[s.User()].name, reason), queries(s).AddPass(s.Context(),
			approvaldb.AddPassParams{RequestID: id, StepNo: r.row.StepNo, UserID: whom, ToUserID: in.UserID, Reason: reason})
	})
}

// bringIn gives one more user the right to answer. The work returns what to tell them.
func bringIn(s *access.Session, id int32, in Addition, action string, work func(request, *people, string) (string, error)) error {
	reason, err := cleanText(in.Reason, 500)
	if err != nil {
		return err
	}
	if reason == "" {
		return access.Refuse(access.Invalid, "Give a reason.")
	}
	r, p, err := lockVisible(s, id)
	if err != nil {
		return err
	}
	if !p.users[in.UserID].active || slices.Contains(blocked(r.row.AllowOwn, r.row.SenderID, r.row.PreparedBy), in.UserID) {
		return access.Refuse(access.Invalid, "Choose a user who can sign in and did not work on this document.")
	}
	if _, already := p.mayAnswer(r)[in.UserID]; already {
		return access.Refuse(access.Invalid, "This user can answer already.")
	}
	why, err := work(r, p, reason)
	if err != nil {
		return err
	}
	if r, err = readRequest(s, id); err != nil {
		return err
	}
	if _, can := p.mayAnswer(r)[in.UserID]; !can {
		return access.Refuse(access.Invalid, "This user has already answered, so they cannot answer this step too.")
	}
	if err := s.Record(action, "%s: %s %s, %s. Reason: %s", r.row.Company, kindName(r.row.Kind), r.row.Title, p.users[in.UserID].name, reason); err != nil {
		return err
	}
	return tellApprovers(s, p, r, why, in.UserID)
}

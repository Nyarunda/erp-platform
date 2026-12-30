// Package approval decides who must approve a document, collects the answers and tells the people
// who are waited for. Any module can use it: it registers its type of document, then calls Submit,
// Require, Finish and Free inside its own transactions.
package approval

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/shopspring/decimal"

	"github.com/nyarunda/erp-platform/internal/access"
	"github.com/nyarunda/erp-platform/internal/approval/approvaldb"
	"github.com/nyarunda/erp-platform/internal/notify"
)

// Kind is a type of document that can need approval.
type Kind struct {
	Code string `json:"code"` // such as journal
	Name string `json:"name"` // such as Journal
}

var kinds []Kind

// Register adds a type of document. Modules call it when the program starts.
func Register(k Kind) { kinds = append(kinds, k) }

// kindName returns the words for a type, or an empty text when there is no such type.
func kindName(code string) string {
	i := slices.IndexFunc(kinds, func(k Kind) bool { return k.Code == code })
	if i < 0 {
		return ""
	}
	return kinds[i].Name
}

// Document is what a module sends for approval.
type Document struct {
	Kind      string
	CompanyID int32
	ID        string // the module's own number, which is never used again
	Title     string
	Amount    decimal.Decimal // in the company's currency
	// Places holds the dimension values of each line. They decide which flow fits and whose role covers it.
	Places  [][]int32
	Picture Picture
	// Content is everything that an approval is given for. The approval counts for exactly this.
	Content []byte
	// PreparedBy are the users who worked on it. They cannot approve it, and neither can the sender.
	PreparedBy []int32
}

// Picture is what the approvers see of the document. It is kept as it was sent.
type Picture struct {
	Facts   []Fact     `json:"facts"`
	Columns []Column   `json:"columns"`
	Rows    [][]string `json:"rows"`
}

// Fact is one line above the table, such as Date: 2026-07-01.
type Fact struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// Column is a column of the table.
type Column struct {
	Name   string `json:"name"`
	Number bool   `json:"number"`
}

func (d Document) hash() []byte {
	places, _ := json.Marshal(d.places()) // numbers cannot fail
	h := sha256.New()
	fmt.Fprintf(h, "%s\n%s\n", d.Amount, places)
	h.Write(d.Content)
	return h.Sum(nil)
}

// places returns each combination of values once, sorted.
func (d Document) places() [][]int32 {
	list := [][]int32{}
	for _, values := range d.Places {
		one := append([]int32{}, values...)
		slices.Sort(one)
		list = append(list, slices.Compact(one))
	}
	slices.SortFunc(list, slices.Compare)
	return slices.CompactFunc(list, slices.Equal)
}

func queries(w access.Work) *approvaldb.Queries { return approvaldb.New(w.Tx()) }

// Submit sends a document for approval, in the name of the user. It returns the number of the
// request, or 0 when the document needs no approval.
func Submit(s *access.Session, d Document, note string) (int32, error) {
	note, err := cleanText(note, 500)
	if err != nil {
		return 0, err
	}
	name, q := kindName(d.Kind), queries(s)
	if name == "" {
		return 0, fmt.Errorf("the type of document %q is not registered", d.Kind)
	}
	live, err := lockLive(s, d)
	if err != nil {
		return 0, err
	}
	if live != nil {
		switch {
		case live.Status == waiting:
			return 0, access.Refuse(access.Invalid, "This document is already waiting for approval.")
		case slices.Equal(live.ContentHash, d.hash()):
			return 0, access.Refuse(access.Invalid, "This document is already approved.")
		}
	}
	everyone, err := loadPeople(s)
	if err != nil {
		return 0, err
	}
	flow, steps, err := plan(s, everyone, d)
	if err != nil || len(steps) == 0 {
		return 0, err
	}
	company, err := q.GetCompany(s.Context(), d.CompanyID)
	if err != nil {
		return 0, err
	}
	places, err := json.Marshal(d.places())
	if err != nil {
		return 0, err
	}
	picture, err := json.Marshal(d.Picture)
	if err != nil {
		return 0, err
	}
	if live != nil {
		if err := q.EndRequest(s.Context(), approvaldb.EndRequestParams{RequestID: live.RequestID, Status: outdated}); err != nil {
			return 0, err
		}
	}
	id, err := q.AddRequest(s.Context(), approvaldb.AddRequestParams{Kind: d.Kind, CompanyID: d.CompanyID, DocumentID: d.ID,
		Title: d.Title, Amount: d.Amount, Currency: company.Currency, Places: places, Picture: picture, ContentHash: d.hash(),
		Note: note, FlowName: flow.Name, AllowOwn: flow.AllowOwn, SenderID: s.User(), PreparedBy: append([]int32{}, d.PreparedBy...)})
	if err != nil {
		return 0, explain(err, map[string]string{"approval_requests_live": "This document is already waiting for approval."})
	}
	for i, step := range steps {
		number := int32(i + 1)
		err := q.AddRequestStep(s.Context(), approvaldb.AddRequestStepParams{RequestID: id, StepNo: number, Name: step.Name,
			Needed: step.Needed, RemindDays: step.RemindDays})
		if err != nil {
			return 0, err
		}
		for _, a := range step.Approvers {
			one := approvaldb.AddRequestApproverParams{RequestID: id, StepNo: number, UserID: a.UserID, RoleID: a.RoleID, AfterDays: a.AfterDays}
			if a.RoleID != nil {
				role := everyone.roles[*a.RoleID]
				one.RoleName = &role
			}
			if err := q.AddRequestApprover(s.Context(), one); err != nil {
				return 0, err
			}
		}
	}
	if err := s.Record("approval.sent", "%s: %s %s, by the flow %s", company.Code, name, d.Title, flow.Name); err != nil {
		return 0, err
	}
	r, err := readRequest(s, id)
	if err != nil {
		return 0, err
	}
	return id, tellApprovers(s, everyone, r, newInStep)
}

// Require refuses when the document needs an approval that it does not have. Call it in the
// transaction that completes the document, before the work, and Finish after it.
func Require(s *access.Session, d Document) error {
	live, err := lockLive(s, d)
	if err != nil {
		return err
	}
	if live != nil && live.Status == waiting {
		return access.Refuse(access.Invalid, "This document is waiting for approval.")
	}
	if live != nil && slices.Equal(live.ContentHash, d.hash()) {
		return nil
	}
	if on, err := IsOn(s, d.Kind, d.CompanyID); err != nil || !on {
		return err
	}
	everyone, err := loadPeople(s)
	if err != nil {
		return err
	}
	flow, err := findFlow(s, everyone, d)
	if err != nil || flow == nil || len(flow.Steps) == 0 {
		return err
	}
	if live != nil {
		return access.Refuse(access.Invalid, "This document was changed after it was approved. Send it for approval again.")
	}
	return access.Refuse(access.Invalid, "This document needs approval first. Send it for approval.")
}

// Finish says that the document is complete, with its new number. Its approval is then used up.
func Finish(s *access.Session, d Document, result string) error {
	live, err := lockLive(s, d)
	if err != nil || live == nil {
		return err
	}
	return queries(s).EndRequest(s.Context(), approvaldb.EndRequestParams{RequestID: live.RequestID, Status: finished, Result: result})
}

// Free makes sure that a document may be changed or removed. It refuses while the document waits
// for approval. An approval that was given does not count any more when the content changes.
func Free(s *access.Session, kind string, companyID int32, id string, changes bool) error {
	live, err := lockLive(s, Document{Kind: kind, CompanyID: companyID, ID: id})
	if err != nil || live == nil {
		return err
	}
	if live.Status == waiting {
		return access.Refuse(access.Invalid, "This document is waiting for approval, so it cannot change. Withdraw it first.")
	}
	if !changes {
		return nil
	}
	return queries(s).EndRequest(s.Context(), approvaldb.EndRequestParams{RequestID: live.RequestID, Status: outdated})
}

// IsOn reports whether some documents of this type need approval in the company.
func IsOn(s *access.Session, kind string, companyID int32) (bool, error) {
	flows, err := loadFlows(s, &kind)
	return slices.ContainsFunc(flows, func(f Flow) bool { return f.counts(companyID) && len(f.Steps) > 0 }), err
}

func (f Flow) counts(companyID int32) bool {
	return f.Active && (f.CompanyID == nil || *f.CompanyID == companyID)
}

// State is where the approval of a document stands.
type State struct {
	RequestID int32  `json:"requestId"`
	Status    string `json:"status"`
}

// States returns the newest request of each document that has one.
func States(s *access.Session, kind string, companyID int32, ids []string) (map[string]State, error) {
	rows, err := queries(s).ListLatest(s.Context(), approvaldb.ListLatestParams{Kind: kind, CompanyID: companyID, DocumentIds: ids})
	if err != nil {
		return nil, err
	}
	states := map[string]State{}
	for _, r := range rows {
		states[r.DocumentID] = State{r.RequestID, r.Status}
	}
	return states, nil
}

// The states of a request.
const (
	waiting   = "waiting"
	approved  = "approved"
	rejected  = "rejected"
	withdrawn = "withdrawn"
	outdated  = "outdated" // changed and sent again
	finished  = "finished" // the document is complete
)

func lockLive(s *access.Session, d Document) (*approvaldb.LockLiveRow, error) {
	row, err := queries(s).LockLive(s.Context(), approvaldb.LockLiveParams{Kind: d.Kind, CompanyID: d.CompanyID, DocumentID: d.ID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &row, err
}

// findFlow returns the first active flow that fits, with only the steps that fit, or nil.
func findFlow(s *access.Session, everyone *people, d Document) (*Flow, error) {
	flows, err := loadFlows(s, &d.Kind)
	if err != nil {
		return nil, err
	}
	places := d.places()
	for _, f := range flows {
		if !f.counts(d.CompanyID) || !f.fits(everyone, s.User(), d.CompanyID, d.Amount, places) {
			continue
		}
		f.Steps = slices.DeleteFunc(f.Steps, func(step Step) bool {
			return !step.fits(everyone, s.User(), d.CompanyID, d.Amount, places)
		})
		return &f, nil
	}
	return nil, nil
}

// plan returns the steps that the document has to go through. It refuses a step that cannot succeed.
func plan(s *access.Session, everyone *people, d Document) (Flow, []Step, error) {
	flow, err := findFlow(s, everyone, d)
	if err != nil || flow == nil {
		return Flow{}, nil, err
	}
	sender := everyone.users[s.User()]
	var steps []Step
	for i, step := range flow.Steps {
		step.Approvers = slices.Clone(step.Approvers)
		var approvers []approver
		var kept []Approver
		for _, a := range step.Approvers {
			if a.UserID == nil && a.RoleID == nil {
				a.UserID = sender.manager
				if a.UserID == nil {
					continue
				}
			}
			if !slices.ContainsFunc(kept, func(k Approver) bool { return same(k.UserID, a.UserID) && same(k.RoleID, a.RoleID) }) {
				kept = append(kept, a)
			}
			approvers = append(approvers, approver{userID: a.UserID, roleID: a.RoleID})
		}
		step.Approvers = kept
		able := everyone.inOwnRight(approvers, d.CompanyID, d.places(), blocked(flow.AllowOwn, s.User(), d.PreparedBy))
		if len(able) < int(step.Needed) {
			return Flow{}, nil, access.Refuse(access.Invalid,
				"Step %d, %s, needs %d to approve, and only %d of its approvers can. Ask someone who manages approvals to change the flow %s.",
				i+1, step.Name, step.Needed, len(able), flow.Name)
		}
		steps = append(steps, step)
	}
	return *flow, steps, nil
}

func same(a, b *int32) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }

// blocked returns who cannot approve because it is their own document.
func blocked(allowOwn bool, sender int32, preparedBy []int32) []int32 {
	if allowOwn {
		return nil
	}
	return append([]int32{sender}, preparedBy...)
}

// Why the approvers are told.
const (
	newInStep = "Waits for your approval"
	joining   = "Nobody has answered yet, so you are asked too"
	reminding = "Still waits for your approval"
	added     = "You were added as an approver"
)

// tellApprovers notifies everyone who can answer now, and only these users when some are given.
func tellApprovers(w access.Work, everyone *people, r request, why string, only ...int32) error {
	may := everyone.mayAnswer(r)
	groups := map[int32][]int32{} // by the user they answer for
	for _, user := range everyone.order {
		if whom, ok := may[user]; ok && (len(only) == 0 || slices.Contains(only, user)) {
			if whom == user {
				whom = 0
			}
			groups[whom] = append(groups[whom], user)
		}
	}
	for whom, users := range groups {
		detail := why + "."
		if whom != 0 {
			detail = fmt.Sprintf("%s, as the substitute for %s.", why, everyone.users[whom].name)
		}
		if err := notify.Send(w, users, r.message(detail)); err != nil {
			return err
		}
	}
	return queries(w).SetNotified(w.Context(), r.id)
}

func (r request) subject() string { return fmt.Sprintf("approval:%d", r.id) }

func (r request) message(detail string) notify.Message {
	return notify.Message{Subject: r.subject(), Title: kindName(r.row.Kind) + ": " + r.row.Title, Detail: detail,
		Link: fmt.Sprintf("/approvals/%d", r.id)}
}

func cleanText(text string, most int) (string, error) {
	text = strings.TrimSpace(text)
	if utf8.RuneCountInString(text) > most || strings.ContainsFunc(text, unicode.IsControl) {
		return "", access.Refuse(access.Invalid, "Keep this text to %d characters, on one line.", most)
	}
	return text, nil
}

// explain turns a database rule that was broken into a message for the user.
func explain(err error, messages map[string]string) error {
	broken, ok := errors.AsType[*pgconn.PgError](err)
	if !ok || messages[broken.ConstraintName] == "" {
		return err
	}
	return access.Refuse(access.Invalid, "%s", messages[broken.ConstraintName])
}

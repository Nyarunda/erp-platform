package server

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"github.com/nyarunda/erp-platform/internal/access"
	"github.com/nyarunda/erp-platform/internal/approval"
	"github.com/nyarunda/erp-platform/internal/finance"
	"github.com/nyarunda/erp-platform/internal/notify"
	"github.com/nyarunda/erp-platform/internal/testdb"
)

func init() { approval.Register(approval.Kind{Code: "test", Name: "Test paper"}) }

// office is an organisation with one company and some people who play a part in approvals.
type office struct {
	t                                     *testing.T
	admin, sam, anna, ben, carl           *browser
	company, coast, mombasa, malindi, nbo int32
	db                                    *pgx.Conn // as the superuser
}

func newOffice(t *testing.T) *office {
	t.Helper()
	t.Parallel()
	admin, link := start(t)
	admin.setUp(link)
	o := &office{t: t, admin: admin, company: admin.company("ONE")}
	admin.save("POST", "/api/dimensions", finance.Dimension{Code: "BRANCH", Name: "Branch", CompanyIDs: []int32{o.company}})
	o.coast = admin.value("BRANCH", finance.Value{Code: "COAST", Name: "Coast", Group: true}).ID
	o.mombasa = admin.value("BRANCH", finance.Value{Code: "MSA", Name: "Mombasa", ParentID: &o.coast}).ID
	o.malindi = admin.value("BRANCH", finance.Value{Code: "MLD", Name: "Malindi", ParentID: &o.coast}).ID
	o.nbo = admin.value("BRANCH", finance.Value{Code: "NBO", Name: "Nairobi"}).ID
	for name, who := range map[string]**browser{"sam": &o.sam, "anna": &o.anna, "ben": &o.ben, "carl": &o.carl} {
		*who = admin.colleague(name, nil, nil)
	}
	db, err := pgx.Connect(context.Background(), testdb.ClientOf(t, admin.urls, "alpha").Admin)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close(context.Background()) })
	o.db = db
	return o
}

func (o *office) exec(sql string, values ...any) {
	o.t.Helper()
	if _, err := o.db.Exec(context.Background(), sql, values...); err != nil {
		o.t.Fatal(err)
	}
}

func (b *browser) id() int32 {
	b.t.Helper()
	var me access.Me
	b.send("GET", "/api/me", nil, &me)
	return me.UserID
}

// roleOf returns the role that colleague made for the person.
func (o *office) roleOf(name string) *int32 {
	o.t.Helper()
	for _, r := range list[access.Role](o.admin, "/api/roles") {
		if r.Name == "Role of "+name {
			return &r.ID
		}
	}
	o.t.Fatalf("there is no role of %s", name)
	return nil
}

func user(b *browser) approval.Approver {
	id := b.id()
	return approval.Approver{UserID: &id}
}

func step(name string, needed int32, approvers ...approval.Approver) approval.Step {
	return approval.Step{Name: name, Needed: needed, Approvers: approvers}
}

// flow adds an active flow and returns its number.
func (o *office) flow(f approval.Flow) int32 {
	o.t.Helper()
	f.Kind, f.Active = "test", true
	o.admin.save("POST", "/api/approval-flows", f)
	setup := o.setup()
	return setup.Flows[slices.IndexFunc(setup.Flows, func(x approval.Flow) bool { return x.Name == f.Name })].ID
}

func (o *office) setup() (out approval.Setup) {
	o.t.Helper()
	if status := o.admin.send("GET", "/api/approval-setup", nil, &out); status != 200 {
		o.t.Fatalf("read the setup: %d", status)
	}
	return out
}

// in runs a module's work in the name of the user.
func (b *browser) in(work func(*access.Session) error) error {
	return b.users.InSession(context.Background(), b.cookie.Value, access.Need{}, work)
}

func (o *office) paper(id, amount string, lines ...[]int32) approval.Document {
	return approval.Document{Kind: "test", CompanyID: o.company, ID: id, Title: "Paper " + id, Amount: decimal.RequireFromString(amount),
		Places: lines, Content: []byte("content of " + id), Picture: approval.Picture{Facts: []approval.Fact{{Label: "Date", Value: "today"}},
			Columns: []approval.Column{{Name: "Line"}, {Name: "Amount", Number: true}}, Rows: [][]string{{"1", amount}}}}
}

// submit sends a document and returns the number of the request, or 0 when it needs no approval.
func (b *browser) submit(d approval.Document) (id int32) {
	b.t.Helper()
	if err := b.in(func(s *access.Session) (err error) { id, err = approval.Submit(s, d, "Please look"); return err }); err != nil {
		b.t.Fatal(err)
	}
	return id
}

func wantRefused(t *testing.T, err error, text string) {
	t.Helper()
	refusal, ok := errors.AsType[*access.Refusal](err)
	if !ok || !strings.Contains(refusal.Message, text) {
		t.Errorf("got %v, want a refusal with %q", err, text)
	}
}

func (b *browser) waiting() (ids []int32) {
	b.t.Helper()
	for _, r := range list[approval.Request](b, "/api/approvals?list=waiting") {
		ids = append(ids, r.ID)
	}
	return ids
}

func (b *browser) read(id int32) (out approval.Request) {
	b.t.Helper()
	if status := b.send("GET", fmt.Sprint("/api/approvals/", id), nil, &out); status != 200 {
		b.t.Fatalf("read approval %d: %d", id, status)
	}
	return out
}

func (b *browser) approve(id, step int32) {
	b.t.Helper()
	b.save("POST", fmt.Sprintf("/api/approvals/%d/approve", id), approval.Reply{Step: step})
}

func (b *browser) unread() (titles []string) {
	b.t.Helper()
	for _, n := range list[notify.Notification](b, "/api/notifications") {
		if !n.Read {
			titles = append(titles, n.Title+": "+n.Detail)
		}
	}
	var count notify.Unread
	b.send("GET", "/api/notifications/unread", nil, &count)
	if int(count.Unread) != len(titles) {
		b.t.Errorf("the bell shows %d, the list has %d", count.Unread, len(titles))
	}
	return titles
}

func TestApprovalFromStartToFinish(t *testing.T) {
	o := newOffice(t)
	d := o.paper("7", "100.50")
	require := func(d approval.Document) error {
		return o.sam.in(func(s *access.Session) error { return approval.Require(s, d) })
	}
	if err := require(d); err != nil || o.sam.submit(d) != 0 {
		t.Errorf("without a flow, approval must be off: %v", err)
	}

	id := o.flow(approval.Flow{Name: "All", Steps: []approval.Step{step("Check", 1, user(o.anna), user(o.ben)), step("Director", 1, user(o.carl))}})
	wantRefused(t, require(d), "needs approval first")
	r := o.sam.submit(d)
	wantRefused(t, require(d), "waiting for approval")
	wantRefused(t, o.sam.in(func(s *access.Session) error { _, err := approval.Submit(s, d, ""); return err }), "already waiting")
	wantRefused(t, o.sam.in(func(s *access.Session) error { return approval.Free(s, "test", o.company, "7", true) }), "cannot change")

	seen := o.anna.read(r)
	if !seen.MayAnswer || seen.Note != "Please look" || seen.Amount.String() != "100.5" || seen.Currency != "KES" || seen.Sender != "sam" ||
		seen.Picture == nil || seen.Picture.Rows[0][1] != "100.50" || len(seen.Steps) != 2 {
		t.Errorf("anna sees %+v", seen)
	}
	if len(o.anna.unread()) != 1 || len(o.ben.unread()) != 1 || len(o.carl.unread()) != 0 {
		t.Error("the first step must be told, and nobody else")
	}

	// The request keeps its steps when the flow goes away.
	o.admin.save("DELETE", fmt.Sprint("/api/approval-flows/", id), nil)
	o.anna.approve(r, 1)
	if len(o.ben.unread()) != 0 || len(o.carl.unread()) != 1 || len(o.ben.waiting()) != 0 {
		t.Error("after the first step, only carl is waited for")
	}
	o.ben.refused("POST", fmt.Sprintf("/api/approvals/%d/approve", r), approval.Reply{Step: 1}, 422, "moved on")
	o.carl.approve(r, 2)
	if told := o.sam.unread(); len(told) != 1 || !strings.Contains(told[0], "Approved") {
		t.Errorf("sam is told %v", told)
	}
	o.flow(approval.Flow{Name: "Again", Steps: []approval.Step{step("Check", 1, user(o.anna))}})

	// The approval counts for this content and amount only, and once.
	if err := require(d); err != nil {
		t.Errorf("the approved document: %v", err)
	}
	for _, change := range []func(*approval.Document){
		func(d *approval.Document) { d.Content = []byte("other") },
		func(d *approval.Document) { d.Amount = decimal.NewFromInt(100) },
		func(d *approval.Document) { d.Places = [][]int32{{o.nbo}} },
	} {
		changed := d
		change(&changed)
		wantRefused(t, require(changed), "changed after it was approved")
	}
	err := o.sam.in(func(s *access.Session) error {
		return errors.Join(approval.Require(s, d), approval.Finish(s, d, "P-1"))
	})
	if err != nil {
		t.Fatal(err)
	}
	if done := o.sam.read(r); done.Status != "finished" || done.Result != "P-1" {
		t.Errorf("got %+v", done)
	}
	wantRefused(t, require(d), "needs approval first")
	o.admin.recorded("approval_flow.added", "approval_flow.removed", "approval.sent", "approval.approved")
}

func TestChangedDocumentIsSentAgain(t *testing.T) {
	o := newOffice(t)
	o.flow(approval.Flow{Name: "All", Steps: []approval.Step{step("Check", 1, user(o.anna))}})
	d := o.paper("1", "10")
	first := o.sam.submit(d)
	o.anna.approve(first, 1)
	wantRefused(t, o.sam.in(func(s *access.Session) error { _, err := approval.Submit(s, d, ""); return err }), "already approved")
	d.Content = []byte("better")
	second := o.sam.submit(d)
	if o.sam.read(first).Status != "outdated" {
		t.Error("the first approval still counts")
	}
	reject := fmt.Sprintf("/api/approvals/%d/reject", second)
	o.anna.refused("POST", reject, approval.Reply{Step: 1}, 422, "Give a reason")
	o.anna.save("POST", reject, approval.Reply{Step: 1, Comment: "Wrong account"})
	if told := o.sam.unread(); len(told) != 2 || !strings.Contains(told[0], "Rejected by anna: Wrong account") {
		t.Errorf("sam is told %v", told)
	}
	o.anna.refused("POST", reject, approval.Reply{Step: 1, Comment: "x"}, 422, "not waiting any more")

	third := o.sam.submit(d) // after a rejection
	o.anna.refused("POST", fmt.Sprintf("/api/approvals/%d/withdraw", third), nil, 403, "Only the sender")
	o.sam.save("POST", fmt.Sprintf("/api/approvals/%d/withdraw", third), nil)
	if len(o.anna.waiting()) != 0 || len(o.anna.unread()) != 0 {
		t.Error("anna is still asked")
	}
	var states map[string]approval.State
	err := o.sam.in(func(s *access.Session) (err error) {
		states, err = approval.States(s, "test", o.company, []string{"1", "2"})
		return err
	})
	if err != nil || len(states) != 1 || states["1"] != (approval.State{RequestID: third, Status: "withdrawn"}) {
		t.Errorf("got %v, %v", states, err)
	}
	if sent := list[approval.Request](o.sam, "/api/approvals?list=sent"); len(sent) != 3 || sent[0].ID != third {
		t.Errorf("sam sent %v", sent)
	}
	if answered := list[approval.Request](o.anna, fmt.Sprint("/api/approvals?list=answered&before=", second)); len(answered) != 1 || answered[0].ID != first {
		t.Errorf("anna answered %v", answered)
	}
}

func amount(text string) decimal.NullDecimal {
	return decimal.NullDecimal{Decimal: decimal.RequireFromString(text), Valid: true}
}

func TestTheFirstFlowThatFitsCounts(t *testing.T) {
	o := newOffice(t)
	two := o.admin.company("TWO")
	check := []approval.Step{step("Check", 1, user(o.anna))}
	o.flow(approval.Flow{Name: "Coast", Conditions: approval.Conditions{ValueID: &o.coast}, Steps: check})
	free := o.flow(approval.Flow{Name: "Ben is trusted", Conditions: approval.Conditions{SenderRoleID: o.roleOf("ben")}})
	o.flow(approval.Flow{Name: "Middle", Conditions: approval.Conditions{AmountFrom: amount("100"), AmountBelow: amount("1000")}, Steps: check})
	large := step("Director", 1, user(o.carl))
	large.AmountFrom = amount("5000")
	o.flow(approval.Flow{Name: "Large", CompanyID: &o.company, Conditions: approval.Conditions{AmountFrom: amount("1000")}, Steps: append(slices.Clone(check), large)})

	for i, c := range []struct {
		sender *browser
		change func(*approval.Document)
		amount string
		lines  [][]int32
		want   string
		steps  int
	}{
		{sender: o.sam, amount: "99.9999", want: ""},
		{sender: o.sam, amount: "100", want: "Middle", steps: 1},
		{sender: o.sam, amount: "999.9999", want: "Middle", steps: 1},
		{sender: o.sam, amount: "1000", want: "Large", steps: 1},
		{sender: o.sam, amount: "5000", want: "Large", steps: 2},
		{sender: o.sam, amount: "5000", want: "", change: func(d *approval.Document) { d.CompanyID = two }},
		{sender: o.sam, amount: "1", lines: [][]int32{{o.nbo}, {o.mombasa}}, want: "Coast", steps: 1},
		{sender: o.sam, amount: "1", lines: [][]int32{{o.nbo}}, want: ""},
		{sender: o.ben, amount: "5000", want: ""},
		{sender: o.ben, amount: "5000", lines: [][]int32{{o.malindi}}, want: "Coast", steps: 1},
	} {
		d := o.paper(fmt.Sprint(i), c.amount, c.lines...)
		if c.change != nil {
			c.change(&d)
		}
		id := c.sender.submit(d)
		if (id == 0) != (c.want == "") {
			t.Errorf("case %d: got request %d, want flow %q", i, id, c.want)
		} else if id != 0 {
			if got := c.sender.read(id); got.Flow != c.want || len(got.Steps) != c.steps {
				t.Errorf("case %d: got %s with %d steps, want %s with %d", i, got.Flow, len(got.Steps), c.want, c.steps)
			}
		}
	}

	// Another order gives another result, and a flow that is switched off does not count.
	setup := o.setup()
	ids := []int32{free}
	for _, f := range setup.Flows {
		if f.ID != free {
			ids = append(ids, f.ID)
		}
	}
	o.admin.refused("PUT", "/api/approval-order", approval.Order{Kind: "test", IDs: ids[1:]}, 422, "have changed")
	o.admin.save("PUT", "/api/approval-order", approval.Order{Kind: "test", IDs: ids})
	if id := o.ben.submit(o.paper("20", "1", []int32{o.malindi})); id != 0 {
		t.Error("the exception must come first now")
	}
	trusted := o.setup().Flows[0]
	trusted.Active = false
	o.admin.save("PUT", fmt.Sprint("/api/approval-flows/", free), trusted)
	if id := o.ben.submit(o.paper("21", "1", []int32{o.malindi})); id == 0 {
		t.Error("the exception is switched off")
	}
}

func TestNobodyApprovesTheirOwn(t *testing.T) {
	o := newOffice(t)
	flow := approval.Flow{Name: "All", Steps: []approval.Step{step("Check", 1, user(o.sam), user(o.anna), user(o.ben))}}
	id := o.flow(flow)
	d := o.paper("1", "10")
	annaID := o.anna.id()
	d.PreparedBy = []int32{annaID}
	r := o.sam.submit(d)
	for _, b := range []*browser{o.sam, o.anna} {
		b.refused("POST", fmt.Sprintf("/api/approvals/%d/approve", r), approval.Reply{Step: 1}, 403, "cannot answer")
	}
	// A substitute does not help either.
	o.anna.save("POST", "/api/substitutes", away(o.carl))
	o.sam.save("POST", "/api/substitutes", away(o.carl))
	if got := o.carl.waiting(); len(got) != 0 {
		t.Errorf("carl can answer %v", got)
	}
	o.ben.approve(r, 1)
	if len(o.anna.unread()) != 1 || len(o.sam.unread()) != 1 {
		t.Error("the sender and the one who prepared it must hear the result")
	}

	// A step that only the sender could approve is refused when sending.
	flow.Kind, flow.Active = "test", true
	flow.Steps = []approval.Step{step("Check", 1, user(o.sam))}
	o.admin.save("PUT", fmt.Sprint("/api/approval-flows/", id), flow)
	d = o.paper("2", "10")
	wantRefused(t, o.sam.in(func(s *access.Session) error { _, err := approval.Submit(s, d, ""); return err }), "Step 1, Check, needs 1 to approve, and only 0")
	flow.AllowOwn = true
	o.admin.save("PUT", fmt.Sprint("/api/approval-flows/", id), flow)
	o.sam.approve(o.sam.submit(d), 1)
}

func TestRolesAndManagers(t *testing.T) {
	o := newOffice(t)
	// Two people with one role: one for the coast, one for everything.
	role := o.roleOf("anna")
	o.exec("UPDATE role_assignments SET value_id = $1 WHERE user_id = $2", o.coast, o.anna.id())
	o.exec("INSERT INTO role_assignments (tenant_id, user_id, role_id) SELECT tenant_id, $1, $2 FROM tenants", o.ben.id(), *role)
	o.flow(approval.Flow{Name: "Role", Conditions: approval.Conditions{AmountBelow: amount("100")}, Steps: []approval.Step{step("Branch", 1, approval.Approver{RoleID: role})}})
	o.flow(approval.Flow{Name: "Manager", Steps: []approval.Step{step("Manager", 1, approval.Approver{})}})

	coast := o.sam.submit(o.paper("1", "10", []int32{o.mombasa}, []int32{o.malindi}))
	mixed := o.sam.submit(o.paper("2", "10", []int32{o.mombasa}, []int32{o.nbo}))
	nowhere := o.sam.submit(o.paper("3", "10"))
	if got := o.anna.waiting(); !slices.Equal(got, []int32{coast}) {
		t.Errorf("anna, for the coast, can answer %v", got)
	}
	if got := o.ben.waiting(); !slices.Equal(got, []int32{coast, mixed, nowhere}) {
		t.Errorf("ben can answer %v", got)
	}
	if status := o.anna.send("GET", fmt.Sprint("/api/approvals/", mixed), nil, nil); status != 404 {
		t.Errorf("anna opens a request of another branch: %d", status)
	}
	// Who loses the role cannot answer any more, also when switched off.
	o.exec("DELETE FROM role_assignments WHERE user_id = $1 AND role_id = $2", o.ben.id(), *role)
	if got := o.ben.waiting(); len(got) != 0 {
		t.Errorf("ben lost the role and can answer %v", got)
	}

	wantRefused(t, o.sam.in(func(s *access.Session) error { _, err := approval.Submit(s, o.paper("4", "500"), ""); return err }), "Manager, needs 1")
	carl, sam := o.carl.id(), o.sam.id()
	o.admin.save("PUT", "/api/approval-managers", approval.Manager{UserID: sam, ManagerID: &carl})
	r := o.sam.submit(o.paper("4", "500"))
	o.admin.save("PUT", "/api/approval-managers", approval.Manager{UserID: sam})
	if got := o.carl.waiting(); !slices.Equal(got, []int32{r}) {
		t.Errorf("the manager can answer %v", got)
	}
	o.admin.refused("PUT", "/api/approval-managers", approval.Manager{UserID: sam, ManagerID: &sam}, 422, "another user")
	o.admin.refused("DELETE", fmt.Sprint("/api/roles/", *o.roleOf("anna")), nil, 422, "")
	o.exec("DELETE FROM role_assignments WHERE role_id = $1", *role)
	o.admin.refused("DELETE", fmt.Sprint("/api/roles/", *role), nil, 422, "An approval flow uses this role")
}

// away makes the other person the substitute from now until tomorrow.
func away(substitute *browser) approval.Absence {
	return approval.Absence{SubstituteID: substitute.id(), StartsAt: time.Now().Add(-time.Minute), EndsAt: time.Now().Add(24 * time.Hour)}
}

func TestSubstitutes(t *testing.T) {
	o := newOffice(t)
	o.flow(approval.Flow{Name: "One", Conditions: approval.Conditions{AmountBelow: amount("100")}, Steps: []approval.Step{step("Check", 1, user(o.anna))}})
	o.flow(approval.Flow{Name: "Two", Steps: []approval.Step{step("Both", 2, user(o.anna), user(o.ben)), step("End", 1, user(o.carl), user(o.anna))}})
	old := o.sam.submit(o.paper("1", "10"))
	if len(o.carl.waiting()) != 0 {
		t.Fatal("carl is not a substitute yet")
	}

	later := away(o.carl)
	later.StartsAt = time.Now().Add(time.Hour)
	o.anna.save("POST", "/api/substitutes", later)
	if len(o.carl.waiting()) != 0 {
		t.Error("the absence has not started")
	}
	absences := list[approval.Absence](o.anna, "/api/substitutes")
	if len(absences) != 1 || absences[0].Substitute != "carl" || len(list[approval.Absence](o.carl, "/api/substitutes")) != 1 || len(list[approval.Absence](o.ben, "/api/substitutes")) != 0 {
		t.Errorf("got %+v", absences)
	}
	address := fmt.Sprint("/api/substitutes/", absences[0].ID)
	o.carl.refused("DELETE", address, nil, 404, "does not exist")
	o.anna.save("DELETE", address, nil)

	// Older requests wait for the substitute too, and the record says for whom the answer was.
	o.anna.save("POST", "/api/substitutes", away(o.carl))
	if got := o.carl.read(old); !got.MayAnswer || got.AnswersFor != "anna" {
		t.Errorf("got %+v", got)
	}
	if !slices.Equal(o.anna.waiting(), []int32{old}) {
		t.Error("anna can still answer herself")
	}
	o.carl.approve(old, 1)
	if a := o.sam.read(old).Steps[0].Answers; len(a) != 1 || a[0].User != "carl" || a[0].For != "anna" {
		t.Errorf("got %+v", a)
	}

	// A step for two needs two people, and anna with her substitute is one of them.
	both := o.sam.submit(o.paper("2", "500"))
	if told := o.carl.unread(); !slices.ContainsFunc(told, func(x string) bool { return strings.Contains(x, "as the substitute for anna") }) {
		t.Errorf("carl is told %v", told)
	}
	o.carl.approve(both, 1)
	o.anna.refused("POST", fmt.Sprintf("/api/approvals/%d/approve", both), approval.Reply{Step: 1}, 403, "cannot answer")
	o.ben.approve(both, 1)
	// carl answered for anna, so carl does not answer the next step, also not in his own right.
	if got := o.carl.waiting(); len(got) != 0 {
		t.Errorf("carl can answer two steps: %v", got)
	}
	o.anna.approve(both, 2)
	if o.sam.read(both).Status != "approved" {
		t.Error("not approved")
	}
}

func TestPassingOnOneRequest(t *testing.T) {
	o := newOffice(t)
	o.flow(approval.Flow{Name: "All", Steps: []approval.Step{step("Both", 2, user(o.anna), user(o.ben))}})
	r, other := o.sam.submit(o.paper("1", "10")), o.sam.submit(o.paper("2", "10"))
	address := fmt.Sprintf("/api/approvals/%d/pass", r)
	o.carl.refused("POST", address, approval.Addition{UserID: o.carl.id(), Reason: "x"}, 404, "does not exist")
	o.sam.refused("POST", address, approval.Addition{UserID: o.carl.id(), Reason: "x"}, 403, "waits for you")
	o.anna.refused("POST", address, approval.Addition{UserID: o.carl.id()}, 422, "Give a reason")
	o.anna.refused("POST", address, approval.Addition{UserID: o.sam.id(), Reason: "x"}, 422, "did not work on this document")
	o.anna.refused("POST", address, approval.Addition{UserID: o.ben.id(), Reason: "x"}, 422, "can answer already")
	o.anna.save("POST", address, approval.Addition{UserID: o.carl.id(), Reason: "You know this supplier"})
	if told := o.carl.unread(); len(told) != 1 || !strings.Contains(told[0], "Passed to you by anna: You know this supplier") {
		t.Errorf("carl is told %v", told)
	}
	if got := o.carl.waiting(); !slices.Equal(got, []int32{r}) {
		t.Errorf("only one request was passed on, got %v and not %d", got, other)
	}
	// anna and carl count as one of the two people.
	o.carl.approve(r, 1)
	o.anna.refused("POST", fmt.Sprintf("/api/approvals/%d/approve", r), approval.Reply{Step: 1}, 403, "cannot answer")
	got := o.sam.read(r)
	if got.Status != "waiting" || got.Steps[0].Answers[0].For != "anna" || len(got.Steps[0].Passes) != 1 || got.Steps[0].Passes[0].To != "carl" {
		t.Errorf("got %+v", got)
	}
	o.ben.approve(r, 1)
	if o.sam.read(r).Status != "approved" {
		t.Error("not approved")
	}
	o.admin.recorded("approval.passed")
}

func TestSubstituteOfASubstitute(t *testing.T) {
	o := newOffice(t)
	o.flow(approval.Flow{Name: "All", Steps: []approval.Step{step("Check", 1, user(o.anna))}})
	o.anna.save("POST", "/api/substitutes", away(o.ben))
	o.ben.save("POST", "/api/substitutes", away(o.carl))
	o.carl.save("POST", "/api/substitutes", away(o.anna)) // a circle must not hang
	r := o.sam.submit(o.paper("1", "10"))
	if got := o.carl.read(r); got.AnswersFor != "anna" {
		t.Errorf("got %+v", got)
	}
	// Someone else sets it for an ill colleague. The right ends with the absence.
	o.exec("DELETE FROM substitutes")
	ill := away(o.ben)
	ill.UserID = o.anna.id()
	o.carl.refused("POST", "/api/substitutes", ill, 403, "only choose a substitute for yourself")
	o.admin.save("POST", "/api/substitutes", ill)
	if len(o.ben.waiting()) != 1 {
		t.Error("ben is the substitute")
	}
	o.exec("UPDATE substitutes SET ends_at = now()")
	if len(o.ben.waiting()) != 0 {
		t.Error("the absence has ended")
	}
	for text, change := range map[string]func(*approval.Absence){
		"Choose a colleague": func(a *approval.Absence) { a.SubstituteID = o.sam.id() },
		"last day":           func(a *approval.Absence) { a.EndsAt = time.Now().Add(-time.Second) },
		"at most one year":   func(a *approval.Absence) { a.EndsAt = time.Now().AddDate(2, 0, 0) },
	} {
		wrong := away(o.ben)
		change(&wrong)
		o.sam.refused("POST", "/api/substitutes", wrong, 422, text)
	}
	o.admin.recorded("substitute.added")
}

func TestAnswersAtOnce(t *testing.T) {
	o := newOffice(t)
	o.flow(approval.Flow{Name: "One", Conditions: approval.Conditions{AmountBelow: amount("100")}, Steps: []approval.Step{step("Check", 1, user(o.anna), user(o.ben)), step("End", 1, user(o.carl))}})
	o.flow(approval.Flow{Name: "Two", Steps: []approval.Step{step("Both", 2, user(o.anna), user(o.ben))}})
	atOnce := func(r int32) (done int) {
		var wait sync.WaitGroup
		statuses := make([]int, 6)
		for i := range statuses {
			who := *[]*browser{o.anna, o.ben}[i%2]
			wait.Go(func() {
				statuses[i] = who.send("POST", fmt.Sprintf("/api/approvals/%d/approve", r), approval.Reply{Step: 1}, nil)
			})
		}
		wait.Wait()
		for _, status := range statuses {
			switch status {
			case 204:
				done++
			case 422, 403:
			default:
				t.Errorf("got %d", status)
			}
		}
		return done
	}
	for i := range 5 {
		one := o.sam.submit(o.paper(fmt.Sprint("one", i), "1"))
		if done := atOnce(one); done != 1 || o.sam.read(one).Step != 2 || o.sam.read(one).Status != "waiting" {
			t.Errorf("a step for one: %d answers counted, now %+v", done, o.sam.read(one))
		}
		two := o.sam.submit(o.paper(fmt.Sprint("two", i), "500"))
		if done := atOnce(two); done != 2 || o.sam.read(two).Status != "approved" {
			t.Errorf("a step for two: %d answers counted", done)
		}
	}

	// The same document sent twice at once.
	var wait sync.WaitGroup
	failed := make([]error, 4)
	for i := range failed {
		wait.Go(func() {
			failed[i] = o.sam.in(func(s *access.Session) error { _, err := approval.Submit(s, o.paper("same", "1"), ""); return err })
		})
	}
	wait.Wait()
	sent := 0
	for _, err := range failed {
		if err == nil {
			sent++
		} else {
			wantRefused(t, err, "already waiting")
		}
	}
	if sent != 1 {
		t.Errorf("sent %d times", sent)
	}
}

func TestReminders(t *testing.T) {
	o := newOffice(t)
	days := int32(2)
	slow := step("Check", 1, user(o.anna), approval.Approver{UserID: user(o.ben).UserID, AfterDays: 3})
	slow.RemindDays = &days
	o.flow(approval.Flow{Name: "All", Steps: []approval.Step{slow}})
	r := o.sam.submit(o.paper("1", "10"))
	remind := func() {
		t.Helper()
		var wait sync.WaitGroup
		for range 3 { // several servers
			wait.Go(func() {
				if err := o.admin.users.EachTenant(context.Background(), func(w *access.Background) error { return approval.Remind(w) }); err != nil {
					t.Error(err)
				}
			})
		}
		wait.Wait()
	}
	pass := func(days int) {
		t.Helper()
		o.exec("UPDATE approval_requests SET step_since = step_since - make_interval(days => $1), reminded_at = reminded_at - make_interval(days => $1)", days)
	}
	want := func(when string, anna, ben int) {
		t.Helper()
		if a, b := len(o.anna.unread()), len(o.ben.unread()); a != anna || b != ben {
			t.Errorf("%s: anna has %d and ben %d notifications, want %d and %d", when, a, b, anna, ben)
		}
	}
	remind()
	want("at once", 1, 0)
	pass(2)
	remind()
	remind()
	want("after 2 days", 2, 0)
	if len(o.ben.waiting()) != 0 {
		t.Error("ben joins after 3 days")
	}
	pass(1)
	remind()
	remind()
	want("after 3 days", 2, 1)
	if !slices.Equal(o.ben.waiting(), []int32{r}) {
		t.Error("ben has joined")
	}
	pass(1)
	remind()
	want("after 4 days", 3, 2)
	o.ben.approve(r, 1)
	pass(9)
	remind()
	want("after the answer", 0, 0)

	// Reading them clears the bell for this user only.
	r = o.sam.submit(o.paper("2", "10"))
	n := list[notify.Notification](o.anna, "/api/notifications")[0]
	o.ben.save("POST", "/api/notifications/read", notify.Seen{ID: n.ID})
	want("someone else marks it", 1, 0)
	o.anna.save("POST", "/api/notifications/read", notify.Seen{ID: n.ID, AndOlder: true})
	want("after reading", 0, 0)
	o.exec("UPDATE notifications SET read_at = now() - interval '200 days' WHERE read_at IS NOT NULL")
	remind()
	if left := list[notify.Notification](o.anna, "/api/notifications"); len(left) != 0 {
		t.Errorf("old ones are still there: %v", left)
	}
}

func TestStuckRequests(t *testing.T) {
	o := newOffice(t)
	o.flow(approval.Flow{Name: "All", Steps: []approval.Step{step("Check", 1, user(o.anna)), step("End", 1, user(o.ben))}})
	r := o.sam.submit(o.paper("1", "10"))
	o.anna.approve(r, 1)
	o.exec("UPDATE users SET is_active = false WHERE user_id = $1", o.ben.id())
	all := list[approval.Request](o.admin, "/api/approvals?list=all")
	if len(all) != 1 || !all[0].Stuck || !all[0].MayAdd {
		t.Errorf("got %+v", all)
	}
	address := fmt.Sprintf("/api/approvals/%d/approvers", r)
	o.carl.refused("POST", address, approval.Addition{UserID: o.carl.id(), Reason: "x"}, 403, "permission")
	o.admin.refused("POST", address, approval.Addition{UserID: o.carl.id()}, 422, "Give a reason")
	o.admin.refused("POST", address, approval.Addition{UserID: o.sam.id(), Reason: "x"}, 422, "did not work on this document")
	o.admin.save("POST", address, approval.Addition{UserID: o.carl.id(), Reason: "Ben has left"})
	if len(o.carl.unread()) != 1 {
		t.Error("carl is not told")
	}
	o.carl.approve(r, 2)
	o.admin.recorded("approval.approver_added")
}

func TestWhoSeesApprovals(t *testing.T) {
	o := newOffice(t)
	two := o.admin.company("TWO")
	o.flow(approval.Flow{Name: "All", Steps: []approval.Step{step("Check", 1, user(o.anna)), step("End", 1, user(o.ben))}})
	r := o.sam.submit(o.paper("1", "10"))
	other := o.paper("1", "10")
	other.CompanyID = two
	second := o.sam.submit(other)
	auditor := o.admin.colleague("audrey", &two, nil, access.SeeApprovals)
	if all := list[approval.Request](auditor, "/api/approvals?list=all"); len(all) != 1 || all[0].ID != second || all[0].MayAnswer || all[0].MayWithdraw {
		t.Errorf("the auditor of company TWO sees %+v", all)
	}
	o.carl.refused("GET", "/api/approvals?list=all", nil, 403, "permission")
	o.carl.refused("GET", "/api/approvals?list=other", nil, 404, "")
	for _, b := range []*browser{auditor, o.carl} {
		b.refused("GET", fmt.Sprint("/api/approvals/", r), nil, 404, "does not exist")
		for _, what := range []string{"approve", "reject"} {
			b.refused("POST", fmt.Sprintf("/api/approvals/%d/%s", r, what), approval.Reply{Step: 1, Comment: "x"}, 404, "does not exist")
		}
		b.refused("POST", fmt.Sprintf("/api/approvals/%d/withdraw", r), nil, 404, "does not exist")
	}
	auditor.refused("POST", fmt.Sprintf("/api/approvals/%d/approve", second), approval.Reply{Step: 1}, 403, "cannot answer")
	o.ben.refused("POST", fmt.Sprintf("/api/approvals/%d/approve", r), approval.Reply{Step: 1}, 403, "cannot answer")
	if names := list[approval.Named](o.carl, "/api/colleagues"); len(names) != 6 {
		t.Errorf("got colleagues %v", names)
	}
}

func TestWrongFlowsAreRefused(t *testing.T) {
	o := newOffice(t)
	missing, tooLong := int32(999), int32(91)
	anna := user(o.anna)
	good := func() approval.Flow {
		return approval.Flow{Kind: "test", Name: "Good", Active: true, Steps: []approval.Step{step("Check", 1, anna)}}
	}
	for text, change := range map[string]func(*approval.Flow){
		"Choose a type":                func(f *approval.Flow) { f.Kind = "unknown" },
		"Enter a name":                 func(f *approval.Flow) { f.Name = " " },
		"This company does not exist":  func(f *approval.Flow) { f.CompanyID = &missing },
		"dimension value does not":     func(f *approval.Flow) { f.ValueID = &missing },
		"This role does not exist":     func(f *approval.Flow) { f.SenderRoleID = &missing },
		"do not form a range":          func(f *approval.Flow) { f.AmountFrom, f.AmountBelow = amount("5"), amount("5") },
		"plain numbers":                func(f *approval.Flow) { f.AmountFrom = amount("1.00001") },
		"up to 10 steps":               func(f *approval.Flow) { f.Steps = slices.Repeat(f.Steps, 11) },
		"Step 1: enter a name":         func(f *approval.Flow) { f.Steps[0].Name = "" },
		"Step 1: the amounts":          func(f *approval.Flow) { f.Steps[0].AmountBelow = amount("0") },
		"Step 1: a reminder":           func(f *approval.Flow) { f.Steps[0].RemindDays = &tooLong },
		"Step 1: choose 1 to 20":       func(f *approval.Flow) { f.Steps[0].Approvers = nil },
		"Step 1: choose users who can": func(f *approval.Flow) { f.Steps[0].Approvers[0].UserID = &missing },
		"Step 1: this role":            func(f *approval.Flow) { f.Steps[0].Approvers[0] = approval.Approver{RoleID: &missing} },
		"Step 1: at least one":         func(f *approval.Flow) { f.Steps[0].Approvers[0].AfterDays = 1 },
		"Step 1: an approver joins":    func(f *approval.Flow) { f.Steps[0].Approvers[0].AfterDays = tooLong },
		"Step 1: the number":           func(f *approval.Flow) { f.Steps[0].Needed = 2 },
		"same approver twice":          func(f *approval.Flow) { f.Steps[0].Approvers = []approval.Approver{anna, anna} },
	} {
		wrong := good()
		change(&wrong)
		o.admin.refused("POST", "/api/approval-flows", wrong, 422, text)
	}
	id := o.flow(good())
	o.admin.refused("POST", "/api/approval-flows", good(), 422, "Another flow")
	o.admin.refused("PUT", "/api/approval-flows/999", approval.Flow{Kind: "test", Name: "Other"}, 404, "does not exist")
	o.admin.refused("DELETE", "/api/approval-flows/999", nil, 404, "does not exist")
	if f := o.setup().Flows; len(f) != 1 || f[0].ID != id || len(f[0].Steps) != 1 {
		t.Errorf("got %+v", f)
	}
}

func TestSentAndAnsweredNeverChange(t *testing.T) {
	o := newOffice(t)
	o.flow(approval.Flow{Name: "All", Steps: []approval.Step{step("Check", 1, user(o.anna)), step("End", 1, user(o.ben))}})
	o.anna.approve(o.sam.submit(o.paper("1", "10")), 1)
	for _, sql := range []string{
		"UPDATE approval_requests SET title = 'x'", "UPDATE approval_requests SET amount = 1", "UPDATE approval_requests SET content_hash = ''",
		"UPDATE approval_requests SET sender_id = 1", "DELETE FROM approval_requests",
		"UPDATE approval_request_steps SET needed = 1", "DELETE FROM approval_request_steps",
		"UPDATE approval_request_approvers SET user_id = 1", "DELETE FROM approval_request_approvers",
		"UPDATE approval_answers SET comment = 'x'", "DELETE FROM approval_answers",
		"UPDATE notifications SET title = 'x'",
	} {
		err := o.sam.in(func(s *access.Session) error { _, err := s.Tx().Exec(s.Context(), sql); return err })
		if err == nil || !strings.Contains(err.Error(), "permission denied") {
			t.Errorf("%s: got %v, want it refused", sql, err)
		}
	}
}

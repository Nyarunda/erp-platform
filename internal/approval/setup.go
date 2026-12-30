package approval

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"github.com/nyarunda/erp-platform/internal/access"
	"github.com/nyarunda/erp-platform/internal/approval/approvaldb"
)

// Conditions limit a flow or a step to some documents. An empty one always fits.
type Conditions struct {
	AmountFrom   decimal.NullDecimal `json:"amountFrom"`
	AmountBelow  decimal.NullDecimal `json:"amountBelow"`
	ValueID      *int32              `json:"valueId"` // any line has this dimension value or one below it
	SenderRoleID *int32              `json:"senderRoleId"`
}

// Flow says how documents of one type are approved.
type Flow struct {
	ID        int32  `json:"id"`
	Kind      string `json:"kind"` // cannot change
	Name      string `json:"name"`
	Active    bool   `json:"active"`
	AllowOwn  bool   `json:"allowOwn"`
	CompanyID *int32 `json:"companyId"`
	Conditions
	Steps []Step `json:"steps"`
}

// Step is answered by its approvers before the next one starts.
type Step struct {
	Name       string `json:"name"`
	Needed     int32  `json:"needed"`
	RemindDays *int32 `json:"remindDays"`
	Conditions
	Approvers []Approver `json:"approvers"`
}

// Approver is a user, a role, or the manager of the sender when both are empty.
type Approver struct {
	UserID    *int32 `json:"userId"`
	RoleID    *int32 `json:"roleId"`
	AfterDays int32  `json:"afterDays"` // joins when the step has waited this long
}

func (c Conditions) fits(p *people, sender, companyID int32, amount decimal.Decimal, places [][]int32) bool {
	if c.AmountFrom.Valid && amount.LessThan(c.AmountFrom.Decimal) {
		return false
	}
	if c.AmountBelow.Valid && !amount.LessThan(c.AmountBelow.Decimal) {
		return false
	}
	if c.ValueID != nil && !slices.ContainsFunc(places, func(line []int32) bool { return p.inside(line, *c.ValueID) }) {
		return false
	}
	return c.SenderRoleID == nil || slices.ContainsFunc(p.holders[*c.SenderRoleID], func(h holding) bool {
		return h.userID == sender && (h.companyID == nil || *h.companyID == companyID)
	})
}

func loadFlows(w access.Work, kind *string) ([]Flow, error) {
	q, ctx := queries(w), w.Context()
	flows, err := q.ListFlows(ctx, kind)
	if err != nil {
		return nil, err
	}
	steps, err := q.ListSteps(ctx)
	if err != nil {
		return nil, err
	}
	approvers, err := q.ListStepApprovers(ctx)
	if err != nil {
		return nil, err
	}
	list := []Flow{}
	for _, f := range flows {
		flow := Flow{f.FlowID, f.Kind, f.Name, f.IsActive, f.AllowOwn, f.CompanyID, Conditions{f.AmountFrom, f.AmountBelow, f.ValueID, f.SenderRoleID}, []Step{}}
		for _, t := range steps {
			if t.FlowID != f.FlowID {
				continue
			}
			step := Step{t.Name, t.Needed, t.RemindDays, Conditions{t.AmountFrom, t.AmountBelow, t.ValueID, t.SenderRoleID}, []Approver{}}
			for _, a := range approvers {
				if a.FlowID == t.FlowID && a.StepNo == t.StepNo {
					step.Approvers = append(step.Approvers, Approver{a.UserID, a.RoleID, a.AfterDays})
				}
			}
			flow.Steps = append(flow.Steps, step)
		}
		list = append(list, flow)
	}
	return list, nil
}

// Setup is everything on the page Approval setup.
type Setup struct {
	Kinds []Kind   `json:"kinds"`
	Flows []Flow   `json:"flows"` // of one type: in the order in which they are tried
	Users []Member `json:"users"`
	Roles []Named  `json:"roles"`
}

// Named is a choice in a list.
type Named struct {
	ID   int32  `json:"id"`
	Name string `json:"name"`
}

// Member is a user with their manager.
type Member struct {
	Named
	Active    bool   `json:"active"`
	ManagerID *int32 `json:"managerId"`
}

// ReadSetup returns the whole setup.
func ReadSetup(s *access.Session) (Setup, error) {
	flows, err := loadFlows(s, nil)
	if err != nil {
		return Setup{}, err
	}
	p, err := loadPeople(s)
	if err != nil {
		return Setup{}, err
	}
	setup := Setup{Kinds: append([]Kind{}, kinds...), Flows: flows, Users: []Member{}, Roles: []Named{}}
	for _, id := range p.order {
		u := p.users[id]
		setup.Users = append(setup.Users, Member{Named{id, u.name}, u.active, u.manager})
	}
	roles, err := queries(s).ListRoleNames(s.Context())
	if err != nil {
		return Setup{}, err
	}
	for _, r := range roles {
		setup.Roles = append(setup.Roles, Named{r.RoleID, r.Name})
	}
	return setup, nil
}

// AddFlow adds a flow after the others of its type.
func AddFlow(s *access.Session, f Flow) error { return saveFlow(s, 0, f) }

// ChangeFlow changes a flow. Requests that are on their way keep their steps.
func ChangeFlow(s *access.Session, id int32, f Flow) error { return saveFlow(s, id, f) }

const maxSteps, maxApprovers = 10, 20

func saveFlow(s *access.Session, id int32, f Flow) error {
	if kindName(f.Kind) == "" {
		return access.Refuse(access.Invalid, "Choose a type of document.")
	}
	p, err := loadPeople(s)
	if err != nil {
		return err
	}
	if err := checkFlow(p, &f); err != nil {
		return err
	}
	q, action := queries(s), "approval_flow.added"
	if id == 0 {
		id, err = q.AddFlow(s.Context(), approvaldb.AddFlowParams{Kind: f.Kind, Name: f.Name, IsActive: f.Active, AllowOwn: f.AllowOwn,
			CompanyID: f.CompanyID, AmountFrom: f.AmountFrom, AmountBelow: f.AmountBelow, ValueID: f.ValueID, SenderRoleID: f.SenderRoleID})
	} else {
		action = "approval_flow.changed"
		var changed int64
		changed, err = q.UpdateFlow(s.Context(), approvaldb.UpdateFlowParams{FlowID: id, Kind: f.Kind, Name: f.Name, IsActive: f.Active, AllowOwn: f.AllowOwn,
			CompanyID: f.CompanyID, AmountFrom: f.AmountFrom, AmountBelow: f.AmountBelow, ValueID: f.ValueID, SenderRoleID: f.SenderRoleID})
		if err == nil && changed == 0 {
			return access.Refuse(access.NotFound, "This flow does not exist.")
		}
	}
	if err != nil {
		return explain(err, flowRules)
	}
	if err := q.DeleteSteps(s.Context(), id); err != nil {
		return err
	}
	for i, step := range f.Steps {
		number := int32(i + 1)
		err := q.AddStep(s.Context(), approvaldb.AddStepParams{FlowID: id, StepNo: number, Name: step.Name, Needed: step.Needed, RemindDays: step.RemindDays,
			AmountFrom: step.AmountFrom, AmountBelow: step.AmountBelow, ValueID: step.ValueID, SenderRoleID: step.SenderRoleID})
		if err != nil {
			return explain(err, flowRules)
		}
		for _, a := range step.Approvers {
			err := q.AddStepApprover(s.Context(), approvaldb.AddStepApproverParams{FlowID: id, StepNo: number, UserID: a.UserID, RoleID: a.RoleID, AfterDays: a.AfterDays})
			if err != nil {
				return explain(err, flowRules)
			}
		}
	}
	return s.Record(action, "%s: %s", kindName(f.Kind), describe(p, f))
}

var flowRules = map[string]string{
	"approval_flows_name":          "Another flow for this type of document has this name.",
	"approval_flows_company":       "This company does not exist.",
	"approval_flows_value":         "This dimension value does not exist.",
	"approval_steps_value":         "This dimension value does not exist.",
	"approval_step_approvers_once": "A step names the same approver twice.",
}

func checkFlow(p *people, f *Flow) (err error) {
	if f.Name, err = access.CleanName(f.Name); err != nil {
		return err
	}
	if err := checkConditions(p, f.Conditions); err != nil {
		return err
	}
	if len(f.Steps) > maxSteps {
		return access.Refuse(access.Invalid, "A flow can have up to %d steps.", maxSteps)
	}
	for i := range f.Steps {
		step := &f.Steps[i]
		refuse := func(format string, values ...any) error {
			return access.Refuse(access.Invalid, "Step %d: %s", i+1, fmt.Sprintf(format, values...))
		}
		if step.Name, err = access.CleanName(step.Name); err != nil {
			return refuse("enter a name of up to 200 characters.")
		}
		if err := checkConditions(p, step.Conditions); err != nil {
			return refuse("%s", lowerFirst(err.Error()))
		}
		if step.RemindDays != nil && (*step.RemindDays < 1 || *step.RemindDays > 90) {
			return refuse("a reminder comes after 1 to 90 days.")
		}
		if len(step.Approvers) == 0 || len(step.Approvers) > maxApprovers {
			return refuse("choose 1 to %d approvers.", maxApprovers)
		}
		most, atOnce := 0, false // how many could approve; a role can have any number of users
		for _, a := range step.Approvers {
			switch {
			case a.UserID != nil && a.RoleID != nil:
				return refuse("an approver is a user or a role, not both.")
			case a.UserID != nil && !p.users[*a.UserID].active:
				return refuse("choose users who can sign in.")
			case a.RoleID != nil && p.roles[*a.RoleID] == "":
				return refuse("this role does not exist.")
			case a.AfterDays < 0 || a.AfterDays > 90:
				return refuse("an approver joins after 0 to 90 days.")
			case a.RoleID != nil:
				most = maxApprovers
			default:
				most++
			}
			atOnce = atOnce || a.AfterDays == 0
		}
		if !atOnce {
			return refuse("at least one approver must be asked at once.")
		}
		if step.Needed < 1 || int(step.Needed) > min(most, maxApprovers) {
			return refuse("the number who must approve does not fit the number of approvers.")
		}
	}
	return nil
}

func checkConditions(p *people, c Conditions) error {
	for _, a := range []decimal.NullDecimal{c.AmountFrom, c.AmountBelow} {
		if a.Valid && (a.Decimal.IsNegative() || a.Decimal.Exponent() < -4 || a.Decimal.GreaterThanOrEqual(decimal.New(1, 15))) {
			return access.Refuse(access.Invalid, "Enter amounts as plain numbers, such as 50000.")
		}
	}
	if c.AmountBelow.Valid && !c.AmountBelow.Decimal.GreaterThan(c.AmountFrom.Decimal) {
		return access.Refuse(access.Invalid, "The amounts do not form a range.")
	}
	if c.SenderRoleID != nil && p.roles[*c.SenderRoleID] == "" {
		return access.Refuse(access.Invalid, "This role does not exist.")
	}
	return nil
}

func lowerFirst(text string) string { return strings.ToLower(text[:1]) + text[1:] }

// describe writes a flow for the activity records, so that every weaker rule can be found.
func describe(p *people, f Flow) string {
	text := f.Name
	if !f.Active {
		text += ", switched off"
	}
	if f.AllowOwn {
		text += ", own documents allowed"
	}
	if f.CompanyID != nil {
		text += fmt.Sprintf(", company %d", *f.CompanyID)
	}
	text += describeConditions(p, f.Conditions)
	if len(f.Steps) == 0 {
		return text + ". No approval needed"
	}
	for i, step := range f.Steps {
		var names []string
		for _, a := range step.Approvers {
			name := "manager"
			if a.UserID != nil {
				name = p.users[*a.UserID].name
			} else if a.RoleID != nil {
				name = "role " + p.roles[*a.RoleID]
			}
			if a.AfterDays > 0 {
				name += fmt.Sprintf(" after %d days", a.AfterDays)
			}
			names = append(names, name)
		}
		text += fmt.Sprintf(". Step %d %s: %d of %s%s", i+1, step.Name, step.Needed, strings.Join(names, ", "), describeConditions(p, step.Conditions))
	}
	return text
}

func describeConditions(p *people, c Conditions) string {
	text := ""
	if c.AmountFrom.Valid {
		text += ", from " + c.AmountFrom.Decimal.String()
	}
	if c.AmountBelow.Valid {
		text += ", below " + c.AmountBelow.Decimal.String()
	}
	if c.ValueID != nil {
		text += fmt.Sprintf(", dimension value %d", *c.ValueID)
	}
	if c.SenderRoleID != nil {
		text += ", sent by role " + p.roles[*c.SenderRoleID]
	}
	return text
}

// RemoveFlow removes a flow. Requests that are on their way go on.
func RemoveFlow(s *access.Session, id int32) error {
	row, err := queries(s).DeleteFlow(s.Context(), id)
	if errors.Is(err, pgx.ErrNoRows) {
		return access.Refuse(access.NotFound, "This flow does not exist.")
	}
	if err != nil {
		return err
	}
	return s.Record("approval_flow.removed", "%s: %s", kindName(row.Kind), row.Name)
}

// Order is the new order of all flows of one type.
type Order struct {
	Kind string  `json:"kind"`
	IDs  []int32 `json:"ids"`
}

// OrderFlows saves the order in which flows are tried.
func OrderFlows(s *access.Session, in Order) error {
	flows, err := loadFlows(s, &in.Kind)
	if err != nil {
		return err
	}
	names := map[int32]string{}
	for _, f := range flows {
		names[f.ID] = f.Name
	}
	var list []string
	for _, id := range in.IDs {
		if name := names[id]; name != "" {
			list = append(list, name)
			delete(names, id)
		}
	}
	if len(list) == 0 || len(list) != len(in.IDs) || len(names) != 0 {
		return access.Refuse(access.Invalid, "The flows have changed. Reload the page and try again.")
	}
	if _, err := queries(s).PlaceFlows(s.Context(), approvaldb.PlaceFlowsParams{Kind: in.Kind, FlowIds: in.IDs}); err != nil {
		return err
	}
	return s.Record("approval_flow.ordered", "%s: %s", kindName(in.Kind), strings.Join(list, ", "))
}

// Manager says who the manager of a user is. An empty manager removes it.
type Manager struct {
	UserID    int32  `json:"userId"`
	ManagerID *int32 `json:"managerId"`
}

// SetManager saves the manager of a user.
func SetManager(s *access.Session, in Manager) error {
	p, err := loadPeople(s)
	if err != nil {
		return err
	}
	user, ok := p.users[in.UserID]
	if !ok {
		return access.Refuse(access.NotFound, "This user does not exist.")
	}
	if in.ManagerID == nil {
		if err := queries(s).DeleteManager(s.Context(), in.UserID); err != nil {
			return err
		}
		return s.Record("manager.changed", "%s: no manager", user.name)
	}
	manager := p.users[*in.ManagerID]
	if !manager.active || *in.ManagerID == in.UserID {
		return access.Refuse(access.Invalid, "Choose another user who can sign in.")
	}
	if err := queries(s).SetManager(s.Context(), approvaldb.SetManagerParams{UserID: in.UserID, ManagerID: *in.ManagerID}); err != nil {
		return err
	}
	return s.Record("manager.changed", "%s: %s", user.name, manager.name)
}

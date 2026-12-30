package access

import (
	"errors"
	"net/mail"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/text/currency"

	"github.com/nyarunda/erp-platform/internal/access/accessdb"
)

// Company belongs to a tenant and keeps its own books.
type Company struct {
	ID       int32  `json:"id"`
	Code     string `json:"code"`
	Name     string `json:"name"`
	Currency string `json:"currency"`
}

// Companies lists the companies that the user may see.
func (s *Session) Companies() ([]Company, error) {
	rows, err := s.q.ListCompanies(s.ctx)
	if err != nil {
		return nil, err
	}
	companies := []Company{}
	for _, c := range rows {
		if s.CanSee(c.CompanyID) {
			companies = append(companies, Company{c.CompanyID, c.Code, c.Name, c.Currency})
		}
	}
	return companies, nil
}

var companyCode = regexp.MustCompile(`^[A-Z0-9][A-Z0-9-]{0,19}$`)

// AddCompany adds a company.
func (s *Session) AddCompany(c Company) error { return s.saveCompany(0, c) }

// ChangeCompany changes a company.
func (s *Session) ChangeCompany(id int32, c Company) error { return s.saveCompany(id, c) }

func (s *Session) saveCompany(id int32, c Company) error {
	c.Code = strings.ToUpper(strings.TrimSpace(c.Code))
	c.Currency = strings.ToUpper(strings.TrimSpace(c.Currency))
	name, err := cleanName(c.Name)
	if err != nil {
		return err
	}
	if !companyCode.MatchString(c.Code) {
		return refuse(Invalid, "Use a company code of up to 20 letters, digits and hyphens.")
	}
	if _, err := currency.ParseISO(c.Currency); err != nil {
		return refuse(Invalid, "Use a three-letter currency code, such as KES.")
	}
	action := "company.changed"
	if id == 0 {
		action = "company.added"
		_, err = s.q.AddCompany(s.ctx, accessdb.AddCompanyParams{Code: c.Code, Name: name, Currency: c.Currency})
	} else {
		var changed int64
		changed, err = s.q.UpdateCompany(s.ctx, accessdb.UpdateCompanyParams{Code: c.Code, Name: name, Currency: c.Currency, CompanyID: id})
		if err == nil && changed == 0 {
			return refuse(NotFound, "This company does not exist.")
		}
	}
	if err != nil {
		err = explain(err, "gl_batches_currency", "This company has posted entries, so its currency cannot change.")
		return explain(err, "companies_tenant_id_code_key", "Another company has this code.")
	}
	return s.record(action, "%s %s, %s", c.Code, name, c.Currency)
}

// Role is a named list of permissions.
type Role struct {
	ID            int32    `json:"id"`
	Name          string   `json:"name"`
	Administrator bool     `json:"administrator"`
	Permissions   []string `json:"permissions"`
}

// Roles lists the tenant's roles.
func (s *Session) Roles() ([]Role, error) {
	if !s.Can(ManageRoles, everywhere) && !s.Can(ManageUsers, everywhere) {
		return nil, refuse(Forbidden, "You do not have permission to do this.")
	}
	rows, err := s.q.ListRoles(s.ctx)
	if err != nil {
		return nil, err
	}
	roles := []Role{}
	for _, r := range rows {
		roles = append(roles, Role{r.RoleID, r.Name, r.IsAdministrator, r.Permissions})
	}
	return roles, nil
}

// AddRole adds a role.
func (s *Session) AddRole(r Role) error { return s.saveRole(0, r) }

// ChangeRole changes a role for everyone who has it.
func (s *Session) ChangeRole(id int32, r Role) error { return s.saveRole(id, r) }

func (s *Session) saveRole(id int32, r Role) error {
	name, err := cleanName(r.Name)
	if err != nil {
		return err
	}
	slices.Sort(r.Permissions)
	r.Permissions = slices.Compact(r.Permissions)
	wholeTenant, anyValue := false, false
	for _, p := range r.Permissions {
		known, ok := permissions[Permission(p)]
		if !ok {
			return refuse(Invalid, "This permission does not exist.")
		}
		wholeTenant = wholeTenant || !known.perCompany
		anyValue = anyValue || !known.perValue
	}
	if !s.holds(r.Permissions, everywhere) {
		return refuse(Forbidden, "You cannot give a permission that you do not have.")
	}
	action := "role.added"
	if id == 0 {
		id, err = s.q.AddRole(s.ctx, accessdb.AddRoleParams{Name: name})
	} else {
		action = "role.changed"
		if _, err := s.roleToChange(id); err != nil {
			return err
		}
		limits, err := s.q.RoleLimits(s.ctx, id)
		if err != nil {
			return err
		}
		if wholeTenant && limits.ByCompany {
			return refuse(Invalid, "Some users have this role for one company only, and these permissions apply to the whole organisation. Change those users first.")
		}
		if anyValue && limits.ByValue {
			return refuse(Invalid, "Some users have this role for one branch or other value only, and these permissions cannot be limited in this way. Change those users first.")
		}
		if err := s.q.DeleteRolePermissions(s.ctx, id); err != nil {
			return err
		}
		err = s.q.RenameRole(s.ctx, accessdb.RenameRoleParams{Name: name, RoleID: id})
	}
	if err != nil {
		return explain(err, "roles_name", "Another role has this name.")
	}
	if err := s.q.AddRolePermissions(s.ctx, accessdb.AddRolePermissionsParams{RoleID: id, Permissions: r.Permissions}); err != nil {
		return err
	}
	list := strings.Join(r.Permissions, ", ")
	if list == "" {
		list = "no permissions"
	}
	return s.record(action, "%s: %s", name, list)
}

// DeleteRole removes a role that nobody has.
func (s *Session) DeleteRole(id int32) error {
	role, err := s.roleToChange(id)
	if err != nil {
		return err
	}
	if err := s.q.DeleteRole(s.ctx, id); err != nil {
		for _, rule := range []string{"approval_flows_role", "approval_steps_role", "approval_step_approvers_role"} {
			err = explain(err, rule, "An approval flow uses this role. Change the flow first.")
		}
		return explain(err, "role_assignments_tenant_id_role_id_fkey", "Some users still have this role. Give them another role first.")
	}
	return s.record("role.removed", "%s", role.Name)
}

func (s *Session) roleToChange(id int32) (accessdb.ListRolesRow, error) {
	roles, err := s.rolesByID()
	if err != nil {
		return accessdb.ListRolesRow{}, err
	}
	role, ok := roles[id]
	switch {
	case !ok:
		return role, refuse(NotFound, "This role does not exist.")
	case role.IsAdministrator:
		return role, refuse(Forbidden, "The %s role cannot be changed.", role.Name)
	case !s.holds(role.Permissions, everywhere):
		return role, refuse(Forbidden, "You cannot change a role that allows more than your own.")
	}
	return role, nil
}

// Assignment gives a user a role for one company, or for all when CompanyID is empty. ValueID
// limits it to one dimension value, such as a branch, and everything below.
type Assignment struct {
	RoleID    int32  `json:"roleId"`
	CompanyID *int32 `json:"companyId"`
	ValueID   *int32 `json:"valueId"`
}

// User is a person who can sign in to the tenant.
type User struct {
	ID     int32        `json:"id"`
	Email  string       `json:"email"`
	Name   string       `json:"name"`
	Active bool         `json:"active"`
	SetUp  bool         `json:"setUp"`
	Roles  []Assignment `json:"roles"`
}

// Users lists the tenant's users.
func (s *Session) Users() ([]User, error) {
	rows, err := s.q.ListUsers(s.ctx)
	if err != nil {
		return nil, err
	}
	assignments, err := s.q.ListAssignments(s.ctx, nil)
	if err != nil {
		return nil, err
	}
	byUser := map[int32][]Assignment{}
	for _, a := range assignments {
		byUser[a.UserID] = append(byUser[a.UserID], Assignment{a.RoleID, a.CompanyID, a.ValueID})
	}
	users := []User{}
	for _, u := range rows {
		roles := byUser[u.UserID]
		if roles == nil {
			roles = []Assignment{}
		}
		users = append(users, User{u.UserID, u.Email, u.Name, u.IsActive, u.IsSetUp, roles})
	}
	return users, nil
}

// AddUser returns the token of the new user's set-up link.
func (s *Session) AddUser(u User) (string, error) {
	name, err := cleanName(u.Name)
	if err != nil {
		return "", err
	}
	email, err := cleanEmail(u.Email)
	if err != nil {
		return "", err
	}
	id, err := s.q.AddUser(s.ctx, accessdb.AddUserParams{Email: email, Name: name})
	if err != nil {
		return "", explain(err, "users_tenant_id_email_key", "Another user has this email.")
	}
	given, err := s.assign(id, u.Roles)
	if err != nil {
		return "", err
	}
	if err := s.record("user.added", "%s: %s", email, given); err != nil {
		return "", err
	}
	return s.issueLink(id)
}

// ChangeUser saves the name, the roles, and whether the user is switched on.
func (s *Session) ChangeUser(id int32, u User) error {
	name, err := cleanName(u.Name)
	if err != nil {
		return err
	}
	old, err := s.userToChange(id)
	if err != nil {
		return err
	}
	err = s.q.UpdateUser(s.ctx, accessdb.UpdateUserParams{Name: name, IsActive: u.Active, UserID: id})
	if err != nil {
		return err
	}
	if err := s.q.DeleteAssignments(s.ctx, id); err != nil {
		return err
	}
	given, err := s.assign(id, u.Roles)
	if err != nil {
		return err
	}
	state := "on"
	if !u.Active {
		state = "off"
		if err := s.q.DeleteUserSessions(s.ctx, id); err != nil {
			return err
		}
	}
	return s.record("user.changed", "%s (%s), switched %s: %s", old.Email, name, state, given)
}

// ResetSignIn returns the token of a new set-up link.
func (s *Session) ResetSignIn(userID int32) (string, error) {
	user, err := s.userToChange(userID)
	if err != nil {
		return "", err
	}
	if !user.IsActive {
		return "", refuse(Invalid, "This user is switched off. Switch the user on first.")
	}
	if err := s.record("user.reset", "%s", user.Email); err != nil {
		return "", err
	}
	return s.issueLink(userID)
}

// userToChange refuses the user's own account and accounts with more access than theirs.
// Together these keep at least one administrator: the one who is acting.
func (s *Session) userToChange(id int32) (accessdb.User, error) {
	if id == s.user.UserID {
		return accessdb.User{}, refuse(Forbidden, "You cannot change your own access. Ask another administrator.")
	}
	user, err := s.q.GetUser(s.ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return user, refuse(NotFound, "This user does not exist.")
	}
	if err != nil {
		return user, err
	}
	grants, err := s.grantsOf(id)
	if err != nil {
		return user, err
	}
	for _, g := range grants {
		if !s.covers(accessdb.ListRolesRow{IsAdministrator: g.administrator, Permissions: g.permissions}, g.Place) {
			return user, refuse(Forbidden, "This user has more access than you, so you cannot change them.")
		}
	}
	return user, nil
}

// assign gives the roles and returns them as text for the activity records.
func (s *Session) assign(userID int32, assignments []Assignment) (string, error) {
	if len(assignments) == 0 {
		return "no roles", nil
	}
	roles, err := s.rolesByID()
	if err != nil {
		return "", err
	}
	rows, err := s.q.ListCompanies(s.ctx)
	if err != nil {
		return "", err
	}
	companies := map[int32]string{}
	for _, c := range rows {
		companies[c.CompanyID] = c.Code
	}
	values, err := s.q.ListValueNames(s.ctx)
	if err != nil {
		return "", err
	}
	limits := map[int32]string{}
	for _, v := range values {
		limits[v.ValueID] = v.DimensionName + " " + v.Name
	}
	var given []string
	for _, a := range assignments {
		role, ok := roles[a.RoleID]
		if !ok {
			return "", refuse(Invalid, "This role does not exist.")
		}
		at, place := everywhere, "all companies"
		if a.CompanyID != nil {
			at.CompanyID = *a.CompanyID
			if place, ok = companies[at.CompanyID]; !ok {
				return "", refuse(Invalid, "This company does not exist.")
			}
			if role.IsAdministrator || slices.ContainsFunc(role.Permissions, func(p string) bool { return !permissions[Permission(p)].perCompany }) {
				return "", refuse(Invalid, "The role %s applies to the whole organisation. Choose All companies for it.", role.Name)
			}
		}
		if a.ValueID != nil {
			at.ValueID = *a.ValueID
			limit, ok := limits[at.ValueID]
			if !ok {
				return "", refuse(Invalid, "This dimension value does not exist.")
			}
			if role.IsAdministrator || slices.ContainsFunc(role.Permissions, func(p string) bool { return !permissions[Permission(p)].perValue }) {
				return "", refuse(Invalid, "The role %s cannot be limited to a branch or other value. Choose No limit for it.", role.Name)
			}
			place += " and " + limit
		}
		if !s.covers(role, at) {
			return "", refuse(Forbidden, "You cannot give the role %s, because it allows more than your own.", role.Name)
		}
		err := s.q.AddAssignment(s.ctx, accessdb.AddAssignmentParams{UserID: userID, RoleID: a.RoleID, CompanyID: a.CompanyID, ValueID: a.ValueID})
		if err != nil {
			return "", explain(err, "role_assignments_once", "The same role is given twice.")
		}
		given = append(given, role.Name+" for "+place)
	}
	return strings.Join(given, ", "), nil
}

// Activity is one record of what happened.
type Activity struct {
	ID     int64     `json:"id"`
	At     time.Time `json:"at"`
	User   *string   `json:"user"` // empty for a command on the server
	Action string    `json:"action"`
	Detail string    `json:"detail"`
}

const activityRows = 100

// Activity lists the newest records, or the ones before a given record.
func (s *Session) Activity(before *int64) ([]Activity, error) {
	rows, err := s.q.ListActivity(s.ctx, accessdb.ListActivityParams{Before: before, MaxRows: activityRows})
	if err != nil {
		return nil, err
	}
	list := []Activity{}
	for _, a := range rows {
		list = append(list, Activity{a.ActivityID, a.HappenedAt.Time, a.UserName, a.Action, a.Detail})
	}
	return list, nil
}

func cleanName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 200 || strings.ContainsFunc(name, unicode.IsControl) {
		return "", refuse(Invalid, "Enter a name of up to 200 characters.")
	}
	return name, nil
}

func cleanEmail(email string) (string, error) {
	email = normalise(email)
	parsed, err := mail.ParseAddress(email)
	if err != nil || parsed.Address != email || len(email) > 254 {
		return "", refuse(Invalid, "Enter a full email address, such as name@example.com.")
	}
	return email, nil
}

// explain turns a database rule that was broken into a message for the user.
func explain(err error, constraint, message string) error {
	if broken, ok := errors.AsType[*pgconn.PgError](err); ok && broken.ConstraintName == constraint {
		return refuse(Invalid, "%s", message)
	}
	return err
}

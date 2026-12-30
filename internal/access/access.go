// Package access holds the rules for who may sign in and what they may do.
package access

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"errors"
	"fmt"
	"log/slog"
	"runtime"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/nyarunda/erp-platform/internal/access/accessdb"
	"github.com/nyarunda/erp-platform/internal/database"
)

// Permission is one thing that a role can allow.
type Permission string

const (
	ManageCompanies Permission = "companies.manage"
	ManageUsers     Permission = "users.manage"
	ManageRoles     Permission = "roles.manage"
	SeeActivity     Permission = "activity.view"

	SeeAccounts      Permission = "accounts.view"
	ManageAccounts   Permission = "accounts.manage"
	ManageDimensions Permission = "dimensions.manage"

	SeePeriods    Permission = "periods.view"
	ManagePeriods Permission = "periods.manage"
	ReopenPeriods Permission = "periods.reopen"

	SeeApprovals    Permission = "approvals.view"
	ManageApprovals Permission = "approvals.manage"

	SeeJournals        Permission = "journals.view"
	PostJournals       Permission = "journals.post"
	PostAdjustments    Permission = "journals.adjust"
	ManagePostingRules Permission = "posting.manage"
	ManageSubAccounts  Permission = "subaccounts.manage"

	SeeLedger Permission = "ledger.view"

	SeeReports    Permission = "reports.view"
	ManageReports Permission = "reports.manage"
)

// permissions lists every permission, whether it can be limited to one company or to one
// dimension value, and the permissions that come with it.
var permissions = map[Permission]struct {
	perCompany, perValue bool
	includes             []Permission
}{
	ManageCompanies:  {},
	ManageUsers:      {},
	ManageRoles:      {},
	SeeActivity:      {},
	SeeAccounts:      {perCompany: true, perValue: true},
	ManageAccounts:   {perCompany: true, includes: []Permission{SeeAccounts}},
	ManageDimensions: {includes: []Permission{SeeAccounts}},
	SeePeriods:       {perCompany: true, perValue: true},
	SeeApprovals:     {perCompany: true},
	ManageApprovals:  {includes: []Permission{SeeApprovals}},
	ManagePeriods:    {perCompany: true, includes: []Permission{SeePeriods}},
	ReopenPeriods:    {perCompany: true, includes: []Permission{SeePeriods}},
	SeeJournals:      {perCompany: true, perValue: true},
	PostJournals:     {perCompany: true, perValue: true, includes: []Permission{SeeJournals, SeeAccounts, SeePeriods}},
	PostAdjustments: {perCompany: true, perValue: true,
		includes: []Permission{PostJournals, SeeJournals, SeeAccounts, SeePeriods}},
	ManagePostingRules: {perCompany: true, includes: []Permission{SeeAccounts}},
	ManageSubAccounts:  {perCompany: true, includes: []Permission{SeeAccounts}},
	SeeLedger:          {perCompany: true, perValue: true, includes: []Permission{SeeAccounts, SeePeriods}},
	SeeReports:         {perCompany: true, perValue: true, includes: []Permission{SeeAccounts, SeePeriods}},
	ManageReports:      {includes: []Permission{SeeReports, SeeAccounts, SeePeriods}},
}

// Place is where a permission counts: in one company or in all, and for one dimension value with
// everything below it or without a limit. A zero stands for all.
type Place struct{ CompanyID, ValueID int32 }

var everywhere = Place{}

// Reason tells the server how to answer a refused request.
type Reason int

const (
	Invalid Reason = iota
	SignedOut
	Forbidden
	NotFound
	TooMany
)

// Refusal is an answer that the user may read. Every other error stays in the log.
type Refusal struct {
	Reason  Reason
	Message string
}

func (r *Refusal) Error() string { return r.Message }

func refuse(reason Reason, format string, values ...any) error {
	return &Refusal{reason, fmt.Sprintf(format, values...)}
}

// Service answers sign-in and access requests.
type Service struct {
	db      *database.Clients
	secrets cipher.AEAD
	hashing chan struct{} // limits the memory that password checks can use at once
	now     func() time.Time
}

// New needs the 32-byte key that encrypts authenticator secrets.
func New(db *database.Clients, key []byte) (*Service, error) {
	if len(key) != 32 {
		return nil, errors.New("the secret key must have 32 bytes")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	secrets, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, err
	}
	return &Service{db: db, secrets: secrets, hashing: make(chan struct{}, runtime.NumCPU()), now: time.Now}, nil
}

// scope is one transaction inside one tenant.
type scope struct {
	ctx      context.Context
	tx       pgx.Tx
	q        *accessdb.Queries
	tenantID int32
	userID   *int32 // who is acting; empty for a command on the server
	recorded []accessdb.AddActivityParams
}

// record adds to the activity records.
func (s *scope) record(action, format string, values ...any) error {
	entry := accessdb.AddActivityParams{UserID: s.userID, Action: action, Detail: fmt.Sprintf(format, values...)}
	s.recorded = append(s.recorded, entry)
	return s.q.AddActivity(s.ctx, entry)
}

// tenantDB is one client's database, or all of them behind the directory.
type tenantDB interface {
	InTenant(ctx context.Context, tenantID int32, work func(pgx.Tx) error) error
}

// inTenant runs work in one transaction. Activity goes to the server log too, once it is saved,
// so that a copy can be kept where the database's users cannot reach it.
func inTenant(ctx context.Context, db tenantDB, tenantID int32, work func(*scope) error) error {
	s := &scope{ctx: ctx, tenantID: tenantID}
	err := db.InTenant(ctx, tenantID, func(tx pgx.Tx) error {
		s.tx, s.q = tx, accessdb.New(tx)
		return work(s)
	})
	if err != nil {
		return err
	}
	for _, a := range s.recorded {
		user := int32(0)
		if a.UserID != nil {
			user = *a.UserID
		}
		level := slog.LevelInfo
		if a.Action == "sign_in.paused" {
			level = slog.LevelWarn
		}
		slog.Log(ctx, level, "activity", "tenant", tenantID, "user", user, "action", a.Action, "detail", a.Detail)
	}
	return nil
}

// grant is one role that the user has, and where.
type grant struct {
	Place
	dimensionID   int32   // of the value that limits it
	within        []int32 // the value that limits it and everything below
	administrator bool
	permissions   []string
}

func (g grant) allows(p Permission) bool {
	return g.administrator || slices.Contains(g.permissions, string(p))
}

func (g grant) covers(at Place) bool {
	return (g.CompanyID == 0 || g.CompanyID == at.CompanyID) && (g.ValueID == 0 || slices.Contains(g.within, at.ValueID))
}

// Session is a signed-in user during one request.
type Session struct {
	*scope
	user   accessdb.GetSessionRow
	grants []grant
}

// User is the number of the signed-in user, which counts only within the tenant.
func (s *Session) User() int32 { return s.user.UserID }

// Tenant is the number of the user's tenant.
func (s *Session) Tenant() int32 { return s.tenantID }

// Can reports whether the user has the permission in the whole place.
func (s *Session) Can(p Permission, at Place) bool {
	return slices.ContainsFunc(s.grants, func(g grant) bool { return g.covers(at) && g.allows(p) })
}

// CanPartly reports whether the user has the permission in a company, or in any company when it is
// zero, even if only for some dimension values.
func (s *Session) CanPartly(p Permission, companyID int32) bool {
	return slices.ContainsFunc(s.grants, func(g grant) bool {
		return (companyID == 0 || g.CompanyID == 0 || g.CompanyID == companyID) && g.allows(p)
	})
}

// Values returns the values of a dimension for which the user has the permission. When limited is
// false the user has it for every value.
func (s *Session) Values(p Permission, dimensionID int32) (values []int32, limited bool) {
	for _, g := range s.grants {
		if !g.allows(p) {
			continue
		}
		if g.dimensionID != dimensionID {
			return nil, false
		}
		values = append(values, g.within...)
	}
	return values, true
}

// Reach returns the dimension values, over all dimensions, for which the user has the permission in
// a company. When everything is true, the user has it there without a limit.
func (s *Session) Reach(p Permission, companyID int32) (values []int32, everything bool) {
	values = []int32{}
	for _, g := range s.grants {
		if !g.allows(p) || (g.CompanyID != 0 && g.CompanyID != companyID) {
			continue
		}
		if g.ValueID == 0 {
			return []int32{}, true
		}
		values = append(values, g.within...)
	}
	return values, false
}

// LimitedIn reports whether any of the user's roles is limited to a value of the dimension.
func (s *Session) LimitedIn(dimensionID int32) bool {
	return slices.ContainsFunc(s.grants, func(g grant) bool { return g.dimensionID == dimensionID })
}

// CanSee reports whether the user has any role for a company.
func (s *Session) CanSee(companyID int32) bool {
	return slices.ContainsFunc(s.grants, func(g grant) bool {
		return g.CompanyID == 0 || g.CompanyID == companyID
	})
}

func (s *Session) isAdministrator() bool {
	return slices.ContainsFunc(s.grants, func(g grant) bool { return g.administrator })
}

// covers reports whether the user's own access includes everything the role allows there.
func (s *Session) covers(role accessdb.ListRolesRow, at Place) bool {
	if role.IsAdministrator {
		return s.isAdministrator()
	}
	return s.CanSee(at.CompanyID) && s.holds(role.Permissions, at)
}

func (s *Session) holds(names []string, at Place) bool {
	return !slices.ContainsFunc(names, func(p string) bool { return !s.Can(Permission(p), at) })
}

// Need says what a request requires.
type Need struct {
	Permission Permission // empty: being signed in is enough
	CompanyID  int32      // the company that the request is about, if it is about one
	// Partly accepts a user who has the permission for one company or for some dimension values
	// only. The work must then limit what it returns.
	Partly bool
	// ChangesSetup makes the request wait for other changes to access and setup in the tenant,
	// so that its own checks cannot be out of date.
	ChangesSetup bool
	// Automatic is a request that the page makes by itself. It does not keep the session alive.
	Automatic bool
}

// InSession checks the session and the permission, then does the work, all in one transaction.
func (s *Service) InSession(ctx context.Context, token string, need Need, work func(*Session) error) error {
	tenantID, hash, ok := readToken(token)
	if !ok {
		return errSignedOut
	}
	err := inTenant(ctx, s.db, tenantID, func(sc *scope) error {
		if need.ChangesSetup {
			if err := sc.q.LockSetup(ctx); err != nil {
				return err
			}
		}
		user, err := sc.q.GetSession(ctx, accessdb.GetSessionParams{TokenHash: hash, Idle: sessionIdle, Longest: sessionLongest})
		if errors.Is(err, pgx.ErrNoRows) {
			return errSignedOut
		}
		if err != nil {
			return err
		}
		if user.IsStale && !need.Automatic {
			if err := sc.q.TouchSession(ctx, hash); err != nil {
				return err
			}
		}
		sc.userID = &user.UserID
		session := &Session{scope: sc, user: user}
		if session.grants, err = sc.grantsOf(user.UserID); err != nil {
			return err
		}
		if !session.meets(need) {
			return refuse(Forbidden, "You do not have permission to do this.")
		}
		if need.CompanyID != 0 {
			companies, err := sc.q.ListCompanies(ctx)
			if err != nil {
				return err
			}
			if !slices.ContainsFunc(companies, func(c accessdb.ListCompaniesRow) bool { return c.CompanyID == need.CompanyID }) {
				return refuse(NotFound, "This company does not exist.")
			}
		}
		return work(session)
	})
	if errors.Is(err, database.ErrNoTenant) {
		return errSignedOut
	}
	return err
}

func (s *Session) meets(need Need) bool {
	if need.Permission == "" {
		return need.CompanyID == 0 || s.CanSee(need.CompanyID)
	}
	if need.Partly {
		return s.CanPartly(need.Permission, need.CompanyID)
	}
	return s.Can(need.Permission, Place{CompanyID: need.CompanyID})
}

func (s *scope) grantsOf(userID int32) ([]grant, error) {
	roles, err := s.rolesByID()
	if err != nil {
		return nil, err
	}
	assignments, err := s.q.ListAssignments(s.ctx, &userID)
	if err != nil {
		return nil, err
	}
	var limits []int32
	for _, a := range assignments {
		if a.ValueID != nil {
			limits = append(limits, *a.ValueID)
		}
	}
	within := map[int32][]int32{}
	if limits != nil {
		rows, err := s.q.ListValuesWithin(s.ctx, limits)
		if err != nil {
			return nil, err
		}
		for _, v := range rows {
			within[v.TopID] = append(within[v.TopID], v.ValueID)
		}
	}
	var grants []grant
	for _, a := range assignments {
		role := roles[a.RoleID]
		g := grant{administrator: role.IsAdministrator, permissions: slices.Clone(role.Permissions)}
		for _, p := range role.Permissions {
			for _, also := range permissions[Permission(p)].includes {
				g.permissions = append(g.permissions, string(also))
			}
		}
		if a.CompanyID != nil {
			g.CompanyID = *a.CompanyID
		}
		if a.ValueID != nil {
			g.ValueID, g.dimensionID, g.within = *a.ValueID, *a.DimensionID, within[*a.ValueID]
		}
		grants = append(grants, g)
	}
	return grants, nil
}

func (s *scope) rolesByID() (map[int32]accessdb.ListRolesRow, error) {
	list, err := s.q.ListRoles(s.ctx)
	if err != nil {
		return nil, err
	}
	roles := make(map[int32]accessdb.ListRolesRow, len(list))
	for _, r := range list {
		roles[r.RoleID] = r
	}
	return roles, nil
}

// Me is what the pages need to know about the signed-in user.
type Me struct {
	Organisation string       `json:"organisation"`
	UserID       int32        `json:"userId"`
	Name         string       `json:"name"`
	Email        string       `json:"email"`
	Permissions  []Permission `json:"permissions"` // held for the whole organisation
	Companies    []MyCompany  `json:"companies"`
}

// MyCompany is a company with what the user may do there, even if only for some dimension values.
type MyCompany struct {
	Company
	Permissions []Permission `json:"permissions"`
}

// Me describes the signed-in user.
func (s *Session) Me() (Me, error) {
	tenant, err := s.q.GetTenant(s.ctx)
	if err != nil {
		return Me{}, err
	}
	companies, err := s.Companies()
	if err != nil {
		return Me{}, err
	}
	mine := []MyCompany{}
	for _, c := range companies {
		mine = append(mine, MyCompany{c, held(func(p Permission) bool { return s.CanPartly(p, c.ID) })})
	}
	whole := held(func(p Permission) bool { return s.Can(p, everywhere) })
	return Me{tenant.Name, s.user.UserID, s.user.Name, s.user.Email, whole, mine}, nil
}

func held(has func(Permission) bool) []Permission {
	list := []Permission{}
	for p := range permissions {
		if has(p) {
			list = append(list, p)
		}
	}
	slices.Sort(list)
	return list
}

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
)

// permissions lists every permission, and whether it can be limited to one company.
var permissions = map[Permission]struct{ perCompany bool }{
	ManageCompanies: {},
	ManageUsers:     {},
	ManageRoles:     {},
	SeeActivity:     {},
}

// allCompanies stands for a role that is given for every company.
const allCompanies int32 = 0

// Reason tells the server how to answer a refused request.
type Reason int

const (
	Invalid Reason = iota
	SignedOut
	Forbidden
	NotFound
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
		s.q = accessdb.New(tx)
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

// grant is one role that the user has, for one company or for all.
type grant struct {
	companyID     int32
	administrator bool
	permissions   []string
}

// Session is a signed-in user during one request.
type Session struct {
	*scope
	user   accessdb.GetSessionRow
	grants []grant
}

// Can reports whether the user has the permission for a company.
func (s *Session) Can(p Permission, companyID int32) bool {
	return slices.ContainsFunc(s.grants, func(g grant) bool {
		return (g.companyID == allCompanies || g.companyID == companyID) &&
			(g.administrator || slices.Contains(g.permissions, string(p)))
	})
}

// CanSee reports whether the user has any role for a company.
func (s *Session) CanSee(companyID int32) bool {
	return slices.ContainsFunc(s.grants, func(g grant) bool {
		return g.companyID == allCompanies || g.companyID == companyID
	})
}

func (s *Session) isAdministrator() bool {
	return slices.ContainsFunc(s.grants, func(g grant) bool { return g.administrator })
}

// covers reports whether the user's own access includes everything the role allows there.
func (s *Session) covers(role accessdb.ListRolesRow, companyID int32) bool {
	if role.IsAdministrator {
		return s.isAdministrator()
	}
	return s.CanSee(companyID) && s.holds(role.Permissions, companyID)
}

func (s *Session) holds(names []string, companyID int32) bool {
	return !slices.ContainsFunc(names, func(p string) bool { return !s.Can(Permission(p), companyID) })
}

// Need says what a request requires.
type Need struct {
	Permission Permission // empty: being signed in is enough
	// ChangesAccess makes the request wait for other changes to users and roles in the tenant,
	// so that its own check cannot be out of date.
	ChangesAccess bool
}

// InSession checks the session and the permission, then does the work, all in one transaction.
func (s *Service) InSession(ctx context.Context, token string, need Need, work func(*Session) error) error {
	tenantID, hash, ok := readToken(token)
	if !ok {
		return errSignedOut
	}
	err := inTenant(ctx, s.db, tenantID, func(sc *scope) error {
		if need.ChangesAccess {
			if err := sc.q.LockAccess(ctx); err != nil {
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
		if user.IsStale {
			if err := sc.q.TouchSession(ctx, hash); err != nil {
				return err
			}
		}
		sc.userID = &user.UserID
		session := &Session{scope: sc, user: user}
		if session.grants, err = sc.grantsOf(user.UserID); err != nil {
			return err
		}
		if need.Permission != "" && !session.Can(need.Permission, allCompanies) {
			return refuse(Forbidden, "You do not have permission to do this.")
		}
		return work(session)
	})
	if errors.Is(err, database.ErrNoTenant) {
		return errSignedOut
	}
	return err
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
	var grants []grant
	for _, a := range assignments {
		role := roles[a.RoleID]
		g := grant{administrator: role.IsAdministrator, permissions: role.Permissions}
		if a.CompanyID != nil {
			g.companyID = *a.CompanyID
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
	Permissions  []Permission `json:"permissions"`
	Companies    []Company    `json:"companies"`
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
	held := []Permission{}
	for p := range permissions {
		if s.Can(p, allCompanies) {
			held = append(held, p)
		}
	}
	slices.Sort(held)
	return Me{tenant.Name, s.user.UserID, s.user.Name, s.user.Email, held, companies}, nil
}

package access

import (
	"context"
	"errors"
	"fmt"
	"regexp"

	"github.com/jackc/pgx/v5"

	"github.com/nyarunda/erp-platform/internal/access/accessdb"
	"github.com/nyarunda/erp-platform/internal/database"
)

var tenantCode = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,29}$`)

// CreateTenant makes a tenant's database with its first roles and administrator, and returns the
// token of the administrator's set-up link. It needs the owner's address of the directory.
func CreateTenant(ctx context.Context, directoryURL, code, name, adminName, adminEmail string) (string, error) {
	code = normalise(code)
	if !tenantCode.MatchString(code) {
		return "", errors.New("use an organisation code of 2 to 30 small letters, digits and hyphens")
	}
	name, errName := cleanName(name)
	adminName, errAdmin := cleanName(adminName)
	email, errEmail := cleanEmail(adminEmail)
	if err := errors.Join(errName, errAdmin, errEmail); err != nil {
		return "", err
	}
	token := ""
	err := database.CreateClient(ctx, directoryURL, code, func(db *database.DB, tenantID int32) (err error) {
		token, err = fillTenant(ctx, db, tenantID, code, name, adminName, email)
		return err
	})
	return token, err
}

func fillTenant(ctx context.Context, db *database.DB, tenantID int32, code, name, adminName, email string) (token string, err error) {
	err = inTenant(ctx, db, tenantID, func(s *scope) error {
		if err := s.q.AddTenant(ctx, accessdb.AddTenantParams{Code: code, Name: name}); err != nil {
			return err
		}
		administrator, err := s.q.AddRole(ctx, accessdb.AddRoleParams{Name: "Administrator", IsAdministrator: true})
		if err != nil {
			return err
		}
		auditor, err := s.q.AddRole(ctx, accessdb.AddRoleParams{Name: "Auditor"})
		if err != nil {
			return err
		}
		err = s.q.AddRolePermissions(ctx, accessdb.AddRolePermissionsParams{RoleID: auditor, Permissions: []string{string(SeeActivity)}})
		if err != nil {
			return err
		}
		userID, err := s.q.AddUser(ctx, accessdb.AddUserParams{Email: email, Name: adminName})
		if err != nil {
			return err
		}
		if err := s.q.AddAssignment(ctx, accessdb.AddAssignmentParams{UserID: userID, RoleID: administrator}); err != nil {
			return err
		}
		if err := s.record("organisation.added", "%s %s, administrator %s", code, name, email); err != nil {
			return err
		}
		token, err = s.issueLink(userID)
		return err
	})
	return token, err
}

// ResetFromServer makes a new set-up link for a user when no administrator can. It needs the
// owner connection.
func ResetFromServer(ctx context.Context, db *database.Clients, code, email string) (string, error) {
	tenantID, err := db.TenantByCode(ctx, normalise(code))
	if err != nil {
		return "", err
	}
	if tenantID == 0 {
		return "", fmt.Errorf("there is no organisation %q", code)
	}
	token := ""
	err = inTenant(ctx, db, tenantID, func(s *scope) error {
		user, err := s.q.GetUserByEmail(ctx, normalise(email))
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && !user.IsActive) {
			return fmt.Errorf("there is no active user %q", email)
		}
		if err != nil {
			return err
		}
		if err := s.record("user.reset", "%s", user.Email); err != nil {
			return err
		}
		token, err = s.issueLink(user.UserID)
		return err
	})
	return token, err
}

package access

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/nyarunda/erp-platform/internal/access/accessdb"
	"github.com/nyarunda/erp-platform/internal/database"
)

const (
	sessionIdle    = 30 * time.Minute
	sessionLongest = 12 * time.Hour
	setupValid     = 72 * time.Hour
	attemptPause   = 15 * time.Minute
	maxAttempts    = 5
)

var (
	errSignedOut = refuse(SignedOut, "Please sign in.")
	// One message for every cause, so that it does not show which accounts exist.
	errWrongDetails = refuse(SignedOut, "These details are not right. Check them and use a new code. After 5 wrong tries, sign-in pauses for 15 minutes.")
	errSetupLink    = refuse(NotFound, "This link does not work any more. Ask your administrator for a new one.")
)

// SignInDetails is what a user types to sign in.
type SignInDetails struct {
	Organisation string `json:"organisation"`
	Email        string `json:"email"`
	Password     string `json:"password"`
	Code         string `json:"code"`
}

// SignIn returns the token of a new session.
func (s *Service) SignIn(ctx context.Context, in SignInDetails) (string, error) {
	tenantID, err := s.db.TenantByCode(ctx, normalise(in.Organisation))
	if err != nil {
		return "", err
	}
	var user *accessdb.User
	if tenantID != 0 {
		if user, err = s.countAttempt(ctx, tenantID, normalise(in.Email)); err != nil {
			return "", err
		}
	}
	step, ok, err := s.checkDetails(ctx, user, in)
	if err != nil {
		return "", err
	}
	if user == nil {
		return "", errWrongDetails
	}
	token := ""
	err = inTenant(ctx, s.db, tenantID, func(sc *scope) error {
		sc.userID = &user.UserID
		if ok {
			changed, err := sc.q.AcceptSignIn(ctx, accessdb.AcceptSignInParams{
				Step: step, UserID: user.UserID, PasswordHash: user.PasswordHash})
			if err != nil {
				return err
			}
			if changed == 1 {
				token, err = sc.startSession(user.UserID)
				return err
			}
		}
		if user.FailedAttempts >= maxAttempts {
			return sc.record("sign_in.paused", "%s: %d wrong tries", user.Email, user.FailedAttempts)
		}
		return sc.record("sign_in.failed", "%s", user.Email)
	})
	if err != nil {
		return "", err
	}
	if token == "" {
		return "", errWrongDetails
	}
	return token, nil
}

// countAttempt returns nothing when there is no such user or sign-in is paused.
func (s *Service) countAttempt(ctx context.Context, tenantID int32, email string) (*accessdb.User, error) {
	var user accessdb.User
	err := inTenant(ctx, s.db, tenantID, func(sc *scope) (err error) {
		user, err = sc.q.CountAttempt(ctx, accessdb.CountAttemptParams{
			Pause: attemptPause, Email: email, MaxAttempts: maxAttempts})
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &user, nil
}

// checkDetails does the same slow work whether or not there is a user.
func (s *Service) checkDetails(ctx context.Context, user *accessdb.User, in SignInDetails) (step int64, ok bool, err error) {
	if len(in.Password) > 4*maxPassword {
		return 0, false, nil
	}
	release, err := s.hashingSlot(ctx)
	if err != nil {
		return 0, false, err
	}
	defer release()
	if user == nil {
		_, err = passwordMatches(in.Password, notHashed)
		return 0, false, err
	}
	matches, err := passwordMatches(in.Password, *user.PasswordHash)
	if err != nil || !matches {
		return 0, false, err
	}
	secret, err := s.decrypt(user.TotpSecret, user.TenantID, user.UserID)
	if err != nil {
		return 0, false, err
	}
	step, ok = findStep(secret, in.Code, s.now(), user.TotpLastStep)
	return step, ok, nil
}

func (s *scope) startSession(userID int32) (string, error) {
	err := s.q.DeleteOldSessions(s.ctx, accessdb.DeleteOldSessionsParams{Idle: sessionIdle, Longest: sessionLongest})
	if err != nil {
		return "", err
	}
	token, hash := newToken(s.tenantID)
	if err := s.q.AddSession(s.ctx, accessdb.AddSessionParams{TokenHash: hash, UserID: userID}); err != nil {
		return "", err
	}
	return token, s.record("sign_in", "")
}

// SignOut ends the session. A session that has ended already is not an error.
func (s *Service) SignOut(ctx context.Context, token string) error {
	tenantID, hash, ok := readToken(token)
	if !ok {
		return nil
	}
	err := s.InSession(ctx, token, Need{}, func(session *Session) error {
		if _, err := session.q.DeleteSession(ctx, hash); err != nil {
			return err
		}
		return session.record("sign_out", "")
	})
	if errors.Is(err, errSignedOut) {
		err = inTenant(ctx, s.db, tenantID, func(sc *scope) error {
			_, err := sc.q.DeleteSession(ctx, hash)
			return err
		})
	}
	if errors.Is(err, database.ErrNoTenant) {
		return nil
	}
	return err
}

// Setup is what the set-up page shows.
type Setup struct {
	Organisation     string `json:"organisation"`
	OrganisationCode string `json:"organisationCode"`
	Name             string `json:"name"`
	Email            string `json:"email"`
	Secret           string `json:"secret"`
	Address          string `json:"address"` // for the QR code
}

// StartSetup opens a one-time link. Opening it again shows the same authenticator secret.
func (s *Service) StartSetup(ctx context.Context, token string) (Setup, error) {
	var out Setup
	err := s.withSetupLink(ctx, token, func(sc *scope, tenant accessdb.Tenant, user accessdb.User) error {
		var secret []byte
		var err error
		if user.TotpSecret == nil {
			secret = newCodeSecret()
			err = sc.q.SetTotpSecret(ctx, accessdb.SetTotpSecretParams{
				TotpSecret: s.encrypt(secret, sc.tenantID, user.UserID), UserID: user.UserID})
		} else {
			secret, err = s.decrypt(user.TotpSecret, sc.tenantID, user.UserID)
		}
		out = Setup{tenant.Name, tenant.Code, user.Name, user.Email, secretText(secret),
			authenticatorAddress(secret, tenant.Name, user.Email)}
		return err
	})
	return out, err
}

// FinishSetup saves the password, ends the link and signs the user in.
func (s *Service) FinishSetup(ctx context.Context, token, password, code string) (string, error) {
	release, err := s.hashingSlot(ctx)
	if err != nil {
		return "", err
	}
	defer release()
	session := ""
	err = s.withSetupLink(ctx, token, func(sc *scope, tenant accessdb.Tenant, user accessdb.User) error {
		if user.TotpSecret == nil {
			return refuse(Invalid, "Open the link again and connect your authenticator app first.")
		}
		if err := checkNewPassword(password, user.Email, tenant.Code); err != nil {
			return err
		}
		secret, err := s.decrypt(user.TotpSecret, sc.tenantID, user.UserID)
		if err != nil {
			return err
		}
		step, ok := findStep(secret, code, s.now(), user.TotpLastStep)
		if !ok {
			return refuse(Invalid, "The 6-digit code is not right. Wait for a new code and try again.")
		}
		hash := hashPassword(password)
		if err := sc.q.FinishSetup(ctx, accessdb.FinishSetupParams{PasswordHash: &hash, Step: step, UserID: user.UserID}); err != nil {
			return err
		}
		sc.userID = &user.UserID
		if err := sc.record("user.set_up", "%s", user.Email); err != nil {
			return err
		}
		session, err = sc.startSession(user.UserID)
		return err
	})
	return session, err
}

func (s *Service) withSetupLink(ctx context.Context, token string, work func(*scope, accessdb.Tenant, accessdb.User) error) error {
	tenantID, hash, ok := readToken(token)
	if !ok {
		return errSetupLink
	}
	err := inTenant(ctx, s.db, tenantID, func(sc *scope) error {
		user, err := sc.q.UserBySetupToken(ctx, hash)
		if errors.Is(err, pgx.ErrNoRows) {
			return errSetupLink
		}
		if err != nil {
			return err
		}
		tenant, err := sc.q.GetTenant(ctx)
		if err != nil {
			return err
		}
		return work(sc, tenant, user)
	})
	if errors.Is(err, database.ErrNoTenant) {
		return errSetupLink
	}
	return err
}

// issueLink makes a new set-up link and ends the user's old password, authenticator and sessions.
func (s *scope) issueLink(userID int32) (string, error) {
	token, hash := newToken(s.tenantID)
	err := s.q.IssueSetupToken(s.ctx, accessdb.IssueSetupTokenParams{TokenHash: hash, Valid: setupValid, UserID: userID})
	if err != nil {
		return "", err
	}
	return token, s.q.DeleteUserSessions(s.ctx, userID)
}

func normalise(text string) string { return strings.ToLower(strings.TrimSpace(text)) }

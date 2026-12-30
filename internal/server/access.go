package server

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/nyarunda/erp-platform/internal/access"
	"github.com/nyarunda/erp-platform/internal/database"
)

// The __Host- prefix makes browsers insist on Secure and on this exact host.
const sessionCookie = "__Host-session"

const (
	maxBody         = 64 << 10  // before the user is known
	maxSignedInBody = 512 << 10 // a journal with many lines
)

type api struct {
	access   *access.Service
	wrong    *limit // from each network address
	postings *limit // of each user
	// Drafts of batches that each user posts or checks. The page sends them one by one.
	batchPostings *limit
}

// accessRoutes is the full list of addresses for sign-in and access.
func (a *api) accessRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/sign-in", a.signIn)
	mux.HandleFunc("POST /api/sign-out", a.signOut)
	mux.HandleFunc("POST /api/set-up", a.startSetup)
	mux.HandleFunc("POST /api/set-up/finish", a.finishSetup)

	mux.HandleFunc("GET /api/me", a.signedIn(access.Need{}, func(s *access.Session, _ *http.Request) (any, error) {
		return s.Me()
	}))

	mux.HandleFunc("GET /api/companies", a.signedIn(access.Need{}, func(s *access.Session, _ *http.Request) (any, error) {
		return s.Companies()
	}))
	companies := access.Need{Permission: access.ManageCompanies}
	mux.HandleFunc("POST /api/companies", a.signedIn(companies, add((*access.Session).AddCompany)))
	mux.HandleFunc("PUT /api/companies/{id}", a.signedIn(companies, change((*access.Session).ChangeCompany)))

	roles := access.Need{Permission: access.ManageRoles, ChangesSetup: true}
	// Roles checks the permission itself, because either of two permissions is enough.
	mux.HandleFunc("GET /api/roles", a.signedIn(access.Need{}, func(s *access.Session, _ *http.Request) (any, error) {
		return s.Roles()
	}))
	mux.HandleFunc("POST /api/roles", a.signedIn(roles, add((*access.Session).AddRole)))
	mux.HandleFunc("PUT /api/roles/{id}", a.signedIn(roles, change((*access.Session).ChangeRole)))
	mux.HandleFunc("DELETE /api/roles/{id}", a.signedIn(roles, remove((*access.Session).DeleteRole)))

	users := access.Need{Permission: access.ManageUsers, ChangesSetup: true}
	mux.HandleFunc("GET /api/users", a.signedIn(access.Need{Permission: access.ManageUsers}, func(s *access.Session, _ *http.Request) (any, error) {
		return s.Users()
	}))
	mux.HandleFunc("POST /api/users", a.signedIn(users, func(s *access.Session, r *http.Request) (any, error) {
		user, err := body[access.User](r)
		if err != nil {
			return nil, err
		}
		token, err := s.AddUser(user)
		return setupLink{token}, err
	}))
	mux.HandleFunc("PUT /api/users/{id}", a.signedIn(users, change((*access.Session).ChangeUser)))
	mux.HandleFunc("POST /api/users/{id}/reset", a.signedIn(users, func(s *access.Session, r *http.Request) (any, error) {
		id, err := pathID(r)
		if err != nil {
			return nil, err
		}
		token, err := s.ResetSignIn(id)
		return setupLink{token}, err
	}))

	mux.HandleFunc("GET /api/activity", a.signedIn(access.Need{Permission: access.SeeActivity}, func(s *access.Session, r *http.Request) (any, error) {
		text := r.URL.Query().Get("before")
		if text == "" {
			return s.Activity(nil)
		}
		before, err := strconv.ParseInt(text, 10, 64)
		if err != nil {
			return nil, errBadRequest
		}
		return s.Activity(&before)
	}))
}

type setupLink struct {
	Token string `json:"token"`
}

var errBadRequest = &access.Refusal{Reason: access.Invalid, Message: "The request is not complete. Reload the page and try again."}

// signedIn runs work for a signed-in user who has the permission. The answer is sent after
// the transaction has been saved.
func (a *api) signedIn(need access.Need, work func(*access.Session, *http.Request) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, maxSignedInBody)
		var answer any
		err := a.access.InSession(r.Context(), sessionToken(r), need, func(s *access.Session) (err error) {
			answer, err = work(s, r)
			return err
		})
		if err != nil {
			writeFailure(w, r, err)
			return
		}
		if answer == nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		writeJSON(w, http.StatusOK, answer)
	}
}

func (a *api) signIn(w http.ResponseWriter, r *http.Request) {
	a.open(w, r, func() (string, any, error) {
		in, err := body[access.SignInDetails](r)
		if err != nil {
			return "", nil, err
		}
		token, err := a.access.SignIn(r.Context(), in)
		return token, nil, err
	})
}

func (a *api) startSetup(w http.ResponseWriter, r *http.Request) {
	a.open(w, r, func() (string, any, error) {
		in, err := body[setupLink](r)
		if err != nil {
			return "", nil, err
		}
		setup, err := a.access.StartSetup(r.Context(), in.Token)
		return "", setup, err
	})
}

func (a *api) finishSetup(w http.ResponseWriter, r *http.Request) {
	a.open(w, r, func() (string, any, error) {
		in, err := body[struct {
			Token    string `json:"token"`
			Password string `json:"password"`
			Code     string `json:"code"`
		}](r)
		if err != nil {
			return "", nil, err
		}
		token, err := a.access.FinishSetup(r.Context(), in.Token, in.Password, in.Code)
		return token, nil, err
	})
}

// open answers requests that need no session. It limits wrong tries from one network address.
func (a *api) open(w http.ResponseWriter, r *http.Request, work func() (session string, answer any, err error)) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	address := networkAddress(r)
	if !a.wrong.start(address) {
		slog.Warn("too many wrong tries from one address", "address", address)
		writeError(w, http.StatusTooManyRequests, "Too many tries. Wait a few minutes and try again.")
		return
	}
	session, answer, err := work()
	if err != nil {
		writeFailure(w, r, err)
		return
	}
	a.wrong.succeeded(address)
	if session != "" {
		setSession(w, session, 0)
	}
	if answer == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	writeJSON(w, http.StatusOK, answer)
}

func (a *api) signOut(w http.ResponseWriter, r *http.Request) {
	if err := a.access.SignOut(r.Context(), sessionToken(r)); err != nil {
		writeFailure(w, r, err)
		return
	}
	setSession(w, "", -1)
	w.WriteHeader(http.StatusNoContent)
}

func setSession(w http.ResponseWriter, token string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: token, Path: "/", MaxAge: maxAge,
		Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode})
}

func sessionToken(r *http.Request) string {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil {
		return ""
	}
	return cookie.Value
}

// writeFailure shows a refusal to the user. Any other error goes to the log only.
func writeFailure(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, database.ErrBehind) {
		slog.Error("a client is kept out until its database is updated", "path", r.URL.Path, "error", err)
		writeError(w, http.StatusServiceUnavailable, "Your organisation's system is being updated. Please try again in a few minutes.")
		return
	}
	refusal, ok := errors.AsType[*access.Refusal](err)
	if !ok {
		slog.Error("a request failed", "path", r.URL.Path, "error", err)
		writeError(w, http.StatusInternalServerError, "Something went wrong. Please try again.")
		return
	}
	status := http.StatusUnprocessableEntity
	switch refusal.Reason {
	case access.SignedOut:
		status = http.StatusUnauthorized
	case access.Forbidden:
		status = http.StatusForbidden
	case access.NotFound:
		status = http.StatusNotFound
	case access.TooMany:
		status = http.StatusTooManyRequests
	}
	writeError(w, status, refusal.Message)
}

func add[T any](work func(*access.Session, T) error) func(*access.Session, *http.Request) (any, error) {
	return func(s *access.Session, r *http.Request) (any, error) {
		in, err := body[T](r)
		if err != nil {
			return nil, err
		}
		return nil, work(s, in)
	}
}

func change[T any](work func(*access.Session, int32, T) error) func(*access.Session, *http.Request) (any, error) {
	return func(s *access.Session, r *http.Request) (any, error) {
		id, err := pathID(r)
		if err != nil {
			return nil, err
		}
		in, err := body[T](r)
		if err != nil {
			return nil, err
		}
		return nil, work(s, id, in)
	}
}

func remove(work func(*access.Session, int32) error) func(*access.Session, *http.Request) (any, error) {
	return func(s *access.Session, r *http.Request) (any, error) {
		id, err := pathID(r)
		if err != nil {
			return nil, err
		}
		return nil, work(s, id)
	}
}

func body[T any](r *http.Request) (T, error) {
	var in T
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		return in, errBadRequest
	}
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&in); err != nil {
		return in, errBadRequest
	}
	return in, nil
}

// pathBatch reads the number of a ledger batch, of which there can be very many.
func pathBatch(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("batch"), 10, 64)
	if err != nil || id <= 0 {
		return 0, &access.Refusal{Reason: access.NotFound, Message: "This address does not exist."}
	}
	return id, nil
}

func pathID(r *http.Request) (int32, error) { return pathNumber(r, "id") }

func pathNumber(r *http.Request, name string) (int32, error) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 32)
	if err != nil || id <= 0 {
		return 0, &access.Refusal{Reason: access.NotFound, Message: "This address does not exist."}
	}
	return int32(id), nil
}

package server

import (
	"net/http"
	"strconv"

	"github.com/nyarunda/erp-platform/internal/access"
	"github.com/nyarunda/erp-platform/internal/approval"
	"github.com/nyarunda/erp-platform/internal/notify"
)

// approvalRoutes is the full list of addresses for approvals, substitutes and notifications.
func (a *api) approvalRoutes(mux *http.ServeMux) {
	manage := access.Need{Permission: access.ManageApprovals, ChangesSetup: true}
	mux.HandleFunc("GET /api/approval-setup", a.signedIn(access.Need{Permission: access.ManageApprovals}, func(s *access.Session, _ *http.Request) (any, error) {
		return approval.ReadSetup(s)
	}))
	mux.HandleFunc("POST /api/approval-flows", a.signedIn(manage, add(approval.AddFlow)))
	mux.HandleFunc("PUT /api/approval-flows/{id}", a.signedIn(manage, change(approval.ChangeFlow)))
	mux.HandleFunc("DELETE /api/approval-flows/{id}", a.signedIn(manage, remove(approval.RemoveFlow)))
	mux.HandleFunc("PUT /api/approval-order", a.signedIn(manage, add(approval.OrderFlows)))
	mux.HandleFunc("PUT /api/approval-managers", a.signedIn(manage, add(approval.SetManager)))
	mux.HandleFunc("POST /api/approvals/{id}/approvers", a.signedIn(access.Need{Permission: access.ManageApprovals}, change(approval.AddApprover)))

	// These need no permission. Each one checks what the request has to do with the user.
	anyone := access.Need{}
	mux.HandleFunc("GET /api/approvals", a.signedIn(anyone, func(s *access.Session, r *http.Request) (any, error) {
		number, err := queryNumber(r, "before", 32)
		if err != nil {
			return nil, err
		}
		var before *int32
		if number != nil {
			short := int32(*number)
			before = &short
		}
		return approval.Requests(s, r.URL.Query().Get("list"), before)
	}))
	mux.HandleFunc("GET /api/approvals/{id}", a.signedIn(anyone, func(s *access.Session, r *http.Request) (any, error) {
		id, err := pathID(r)
		if err != nil {
			return nil, err
		}
		return approval.Read(s, id)
	}))
	mux.HandleFunc("POST /api/approvals/{id}/approve", a.signedIn(anyone, change(approval.Approve)))
	mux.HandleFunc("POST /api/approvals/{id}/reject", a.signedIn(anyone, change(approval.Reject)))
	mux.HandleFunc("POST /api/approvals/{id}/pass", a.signedIn(anyone, change(approval.PassOn)))
	mux.HandleFunc("POST /api/approvals/{id}/withdraw", a.signedIn(anyone, remove(approval.Withdraw)))

	mux.HandleFunc("GET /api/colleagues", a.signedIn(anyone, func(s *access.Session, _ *http.Request) (any, error) {
		return approval.Colleagues(s)
	}))
	mux.HandleFunc("GET /api/substitutes", a.signedIn(anyone, func(s *access.Session, _ *http.Request) (any, error) {
		return approval.Absences(s)
	}))
	mux.HandleFunc("POST /api/substitutes", a.signedIn(anyone, add(approval.AddAbsence)))
	mux.HandleFunc("DELETE /api/substitutes/{id}", a.signedIn(anyone, remove(approval.RemoveAbsence)))

	mux.HandleFunc("GET /api/notifications", a.signedIn(anyone, func(s *access.Session, r *http.Request) (any, error) {
		before, err := queryNumber(r, "before", 64)
		if err != nil {
			return nil, err
		}
		return notify.List(s, before)
	}))
	mux.HandleFunc("GET /api/notifications/unread", a.signedIn(access.Need{Automatic: true}, func(s *access.Session, _ *http.Request) (any, error) {
		return notify.CountUnread(s)
	}))
	mux.HandleFunc("POST /api/notifications/read", a.signedIn(anyone, add(notify.MarkRead)))
}

// queryNumber reads a number from the address, or returns nil when it is not there.
func queryNumber(r *http.Request, name string, bits int) (*int64, error) {
	text := r.URL.Query().Get(name)
	if text == "" {
		return nil, nil
	}
	number, err := strconv.ParseInt(text, 10, bits)
	if err != nil {
		return nil, errBadRequest
	}
	return &number, nil
}

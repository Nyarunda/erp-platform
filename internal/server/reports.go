package server

import (
	"net/http"

	"github.com/nyarunda/erp-platform/internal/access"
	"github.com/nyarunda/erp-platform/internal/finance"
)

// reportRoutes is the full list of addresses for statements and their definitions.
func (a *api) reportRoutes(mux *http.ServeMux) {
	// A definition holds no figures, so a limited role may read it. A statement limits itself to the user's reach.
	see := access.Need{Permission: access.SeeReports, Partly: true}
	manage := access.Need{Permission: access.ManageReports, ChangesSetup: true}

	mux.HandleFunc("GET /api/reports", a.signedIn(see, func(s *access.Session, _ *http.Request) (any, error) {
		return finance.Reports(s)
	}))
	mux.HandleFunc("GET /api/reports/{id}", a.signedIn(access.Need{Permission: access.ManageReports}, func(s *access.Session, r *http.Request) (any, error) {
		id, err := pathID(r)
		if err != nil {
			return nil, err
		}
		version, err := askedNumber(r.URL.Query(), "version")
		if err != nil {
			return nil, err
		}
		return finance.OpenReport(s, id, version)
	}))
	mux.HandleFunc("POST /api/reports", a.signedIn(manage, func(s *access.Session, r *http.Request) (any, error) {
		in, err := body[finance.ReportCopy](r)
		if err != nil {
			return nil, err
		}
		return finance.CopyReport(s, in)
	}))
	mux.HandleFunc("PUT /api/reports/{id}", a.signedIn(manage, func(s *access.Session, r *http.Request) (any, error) {
		id, err := pathID(r)
		if err != nil {
			return nil, err
		}
		in, err := body[finance.ReportChange](r)
		if err != nil {
			return nil, err
		}
		return finance.SaveReport(s, id, in)
	}))
	mux.HandleFunc("POST /api/reports/{id}/use", a.signedIn(manage, change(finance.ActivateReport)))
	mux.HandleFunc("POST /api/reports/{id}/retire", a.signedIn(manage, remove(finance.RetireReport)))
	mux.HandleFunc("DELETE /api/reports/{id}/draft", a.signedIn(manage, remove(finance.RemoveReportDraft)))

	mux.HandleFunc("GET /api/companies/{company}/statement", a.inCompany(see, func(s *access.Session, company int32, r *http.Request) (any, error) {
		asked := r.URL.Query()
		report, err := askedNumber(asked, "report")
		if err != nil {
			return nil, err
		}
		version, err := askedNumber(asked, "version")
		if err != nil {
			return nil, err
		}
		only, err := askedOnly(asked)
		if err != nil {
			return nil, err
		}
		split, fits := finance.ReadSplit(asked.Get("split"))
		if report == nil || !fits {
			return nil, errBadRequest
		}
		return finance.RunStatement(s, company, finance.StatementQuery{ReportID: *report, Version: version, To: asked.Get("to"),
			Compare: asked.Get("compare"), Split: split, Only: only})
	}))
}

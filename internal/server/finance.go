package server

import (
	"net/http"

	"github.com/nyarunda/erp-platform/internal/access"
	"github.com/nyarunda/erp-platform/internal/finance"
)

// financeRoutes is the full list of addresses for the finance setup.
func (a *api) financeRoutes(mux *http.ServeMux) {
	// Accounts and categories are the same for every branch, so a limited role may read them all.
	see := access.Need{Permission: access.SeeAccounts, Partly: true}
	shared := access.Need{Permission: access.ManageDimensions, ChangesSetup: true}
	accounts := access.Need{Permission: access.ManageAccounts, ChangesSetup: true}

	mux.HandleFunc("GET /api/categories", a.signedIn(see, func(s *access.Session, _ *http.Request) (any, error) {
		return finance.Categories(s)
	}))
	mux.HandleFunc("POST /api/categories", a.signedIn(shared, add(finance.AddCategory)))
	mux.HandleFunc("PUT /api/categories/{id}", a.signedIn(shared, change(finance.ChangeCategory)))
	mux.HandleFunc("DELETE /api/categories/{id}", a.signedIn(shared, remove(finance.RemoveCategory)))

	mux.HandleFunc("GET /api/companies/{company}/accounts", a.inCompany(see, func(s *access.Session, company int32, _ *http.Request) (any, error) {
		return finance.Accounts(s, company)
	}))
	mux.HandleFunc("POST /api/companies/{company}/accounts", a.inCompany(accounts, func(s *access.Session, company int32, r *http.Request) (any, error) {
		return add(func(s *access.Session, in finance.Account) error { return finance.AddAccount(s, company, in) })(s, r)
	}))
	mux.HandleFunc("PUT /api/companies/{company}/accounts/{id}", a.inCompany(accounts, func(s *access.Session, company int32, r *http.Request) (any, error) {
		return change(func(s *access.Session, id int32, in finance.Account) error {
			return finance.ChangeAccount(s, company, id, in)
		})(s, r)
	}))
	mux.HandleFunc("DELETE /api/companies/{company}/accounts/{id}", a.inCompany(accounts, func(s *access.Session, company int32, r *http.Request) (any, error) {
		return remove(func(s *access.Session, id int32) error { return finance.RemoveAccount(s, company, id) })(s, r)
	}))

	// Dimensions and Combinations check the permission themselves, because any of three permissions is enough.
	mux.HandleFunc("GET /api/dimensions", a.signedIn(access.Need{}, func(s *access.Session, _ *http.Request) (any, error) {
		return finance.Dimensions(s)
	}))
	mux.HandleFunc("POST /api/dimensions", a.signedIn(shared, add(finance.AddDimension)))
	mux.HandleFunc("PUT /api/dimensions/{id}", a.signedIn(shared, change(finance.ChangeDimension)))
	mux.HandleFunc("DELETE /api/dimensions/{id}", a.signedIn(shared, remove(finance.RemoveDimension)))
	mux.HandleFunc("POST /api/dimension-values", a.signedIn(shared, add(finance.AddValue)))
	mux.HandleFunc("PUT /api/dimension-values/{id}", a.signedIn(shared, change(finance.ChangeValue)))
	mux.HandleFunc("DELETE /api/dimension-values/{id}", a.signedIn(shared, remove(finance.RemoveValue)))
	mux.HandleFunc("GET /api/dimension-combinations", a.signedIn(access.Need{}, func(s *access.Session, _ *http.Request) (any, error) {
		return finance.Combinations(s)
	}))
	mux.HandleFunc("POST /api/dimension-combinations", a.signedIn(shared, add(finance.AddCombination)))
	mux.HandleFunc("DELETE /api/dimension-combinations/{id}", a.signedIn(shared, remove(finance.RemoveCombination)))

	// Periods are the same for every branch, so a limited role may read them all.
	periods := access.Need{Permission: access.ManagePeriods, ChangesSetup: true}
	reopen := access.Need{Permission: access.ReopenPeriods, ChangesSetup: true}
	mux.HandleFunc("GET /api/companies/{company}/years", a.inCompany(access.Need{Permission: access.SeePeriods, Partly: true},
		func(s *access.Session, company int32, _ *http.Request) (any, error) {
			return finance.Years(s, company)
		}))
	mux.HandleFunc("POST /api/companies/{company}/years", a.inCompany(periods, func(s *access.Session, company int32, r *http.Request) (any, error) {
		return add(func(s *access.Session, in finance.NewYear) error { return finance.AddYear(s, company, in) })(s, r)
	}))
	mux.HandleFunc("DELETE /api/companies/{company}/years/{id}", a.inCompany(periods, func(s *access.Session, company int32, r *http.Request) (any, error) {
		return remove(func(s *access.Session, id int32) error { return finance.RemoveYear(s, company, id) })(s, r)
	}))
	mux.HandleFunc("PUT /api/companies/{company}/periods/{id}", a.inCompany(periods, func(s *access.Session, company int32, r *http.Request) (any, error) {
		return change(func(s *access.Session, id int32, in periodStatus) error {
			return finance.ChangePeriod(s, company, id, in.Status)
		})(s, r)
	}))
	mux.HandleFunc("POST /api/companies/{company}/periods/{id}/reopen", a.inCompany(reopen, func(s *access.Session, company int32, r *http.Request) (any, error) {
		return change(func(s *access.Session, id int32, in reopening) error {
			return finance.ReopenPeriod(s, company, id, in.Reason)
		})(s, r)
	}))
}

type periodStatus struct {
	Status string `json:"status"`
}

type reopening struct {
	Reason string `json:"reason"`
}

// inCompany is signedIn for an address with a {company}. The permission is checked for that company.
func (a *api) inCompany(need access.Need, work func(*access.Session, int32, *http.Request) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		company, err := pathNumber(r, "company")
		if err != nil {
			writeFailure(w, r, err)
			return
		}
		need := need
		need.CompanyID = company
		a.signedIn(need, func(s *access.Session, r *http.Request) (any, error) { return work(s, company, r) })(w, r)
	}
}

package server

import (
	"net/http"

	"github.com/nyarunda/erp-platform/internal/access"
	"github.com/nyarunda/erp-platform/internal/finance"
)

// subAccountRoutes is the full list of addresses for customers, suppliers, bank accounts and their groups.
func (a *api) subAccountRoutes(mux *http.ServeMux) {
	groups := access.Need{Permission: access.ManagePostingRules, ChangesSetup: true}
	manage := access.Need{Permission: access.ManageSubAccounts, ChangesSetup: true}
	// They are the same for every branch, so a limited role may read them all. Their balances are limited.
	mux.HandleFunc("GET /api/companies/{company}/sub-accounts", a.inCompany(access.Need{Permission: access.SeeAccounts, Partly: true},
		func(s *access.Session, company int32, _ *http.Request) (any, error) {
			return finance.ReadSubAccounts(s, company)
		}))
	mux.HandleFunc("GET /api/companies/{company}/sub-balances", a.inCompany(access.Need{Permission: access.SeeLedger, Partly: true},
		func(s *access.Session, company int32, _ *http.Request) (any, error) {
			return finance.SubBalances(s, company)
		}))
	mux.HandleFunc("POST /api/companies/{company}/sub-accounts", a.inCompany(manage, func(s *access.Session, company int32, r *http.Request) (any, error) {
		return add(func(s *access.Session, in finance.SubAccount) error { return finance.AddSubAccount(s, company, in) })(s, r)
	}))
	mux.HandleFunc("PUT /api/companies/{company}/sub-accounts/{id}", a.inCompany(manage, func(s *access.Session, company int32, r *http.Request) (any, error) {
		return change(func(s *access.Session, id int32, in finance.SubAccount) error {
			return finance.ChangeSubAccount(s, company, id, in)
		})(s, r)
	}))
	mux.HandleFunc("DELETE /api/companies/{company}/sub-accounts/{id}", a.inCompany(manage, func(s *access.Session, company int32, r *http.Request) (any, error) {
		return remove(func(s *access.Session, id int32) error { return finance.RemoveSubAccount(s, company, id) })(s, r)
	}))
	mux.HandleFunc("POST /api/companies/{company}/posting-groups", a.inCompany(groups, func(s *access.Session, company int32, r *http.Request) (any, error) {
		return add(func(s *access.Session, in finance.PostingGroup) error { return finance.AddPostingGroup(s, company, in) })(s, r)
	}))
	mux.HandleFunc("PUT /api/companies/{company}/posting-groups/{id}", a.inCompany(groups, func(s *access.Session, company int32, r *http.Request) (any, error) {
		return change(func(s *access.Session, id int32, in finance.PostingGroup) error {
			return finance.ChangePostingGroup(s, company, id, in)
		})(s, r)
	}))
	mux.HandleFunc("DELETE /api/companies/{company}/posting-groups/{id}", a.inCompany(groups, func(s *access.Session, company int32, r *http.Request) (any, error) {
		return remove(func(s *access.Session, id int32) error { return finance.RemovePostingGroup(s, company, id) })(s, r)
	}))
}

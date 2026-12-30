package server

import (
	"net/http"

	"github.com/nyarunda/erp-platform/internal/access"
	"github.com/nyarunda/erp-platform/internal/finance"
)

// policyRoutes is the full list of addresses for tax codes and for the rules that choose accounts and tax.
func (a *api) policyRoutes(mux *http.ServeMux) {
	// The rules are the same for every branch, so a limited role may read them all.
	see := access.Need{Permission: access.SeeAccounts, Partly: true}
	manage := access.Need{Permission: access.ManagePostingRules, ChangesSetup: true}

	// All companies share these lists, so changing them needs the permission for all companies.
	mux.HandleFunc("GET /api/item-setup", a.signedIn(see, func(s *access.Session, _ *http.Request) (any, error) {
		return finance.ReadItemSetup(s)
	}))
	mux.HandleFunc("POST /api/tax-groups", a.signedIn(manage, add(finance.AddTaxGroup)))
	mux.HandleFunc("PUT /api/tax-groups/{id}", a.signedIn(manage, change(finance.ChangeTaxGroup)))
	mux.HandleFunc("DELETE /api/tax-groups/{id}", a.signedIn(manage, remove(finance.RemoveTaxGroup)))
	mux.HandleFunc("POST /api/item-categories", a.signedIn(manage, add(finance.AddItemCategory)))
	mux.HandleFunc("PUT /api/item-categories/{id}", a.signedIn(manage, change(finance.ChangeItemCategory)))
	mux.HandleFunc("DELETE /api/item-categories/{id}", a.signedIn(manage, remove(finance.RemoveItemCategory)))

	mux.HandleFunc("GET /api/companies/{company}/tax", a.inCompany(see, func(s *access.Session, company int32, _ *http.Request) (any, error) {
		return finance.ReadTaxSetup(s, company)
	}))
	mux.HandleFunc("PUT /api/companies/{company}/tax", a.inCompany(manage, addIn(finance.ChangeTaxSettings)))
	mux.HandleFunc("POST /api/companies/{company}/tax-codes", a.inCompany(manage, addIn(finance.AddTaxCode)))
	mux.HandleFunc("PUT /api/companies/{company}/tax-codes/{id}", a.inCompany(manage, changeIn(finance.ChangeTaxCode)))
	mux.HandleFunc("DELETE /api/companies/{company}/tax-codes/{id}", a.inCompany(manage, removeIn(finance.RemoveTaxCode)))
	mux.HandleFunc("POST /api/companies/{company}/tax-rules", a.inCompany(manage, addIn(finance.AddTaxRule)))
	mux.HandleFunc("PUT /api/companies/{company}/tax-rules/{id}", a.inCompany(manage, changeIn(finance.ChangeTaxRule)))
	mux.HandleFunc("DELETE /api/companies/{company}/tax-rules/{id}", a.inCompany(manage, removeIn(finance.RemoveTaxRule)))

	mux.HandleFunc("GET /api/companies/{company}/account-rules", a.inCompany(see, func(s *access.Session, company int32, _ *http.Request) (any, error) {
		return finance.ReadAccountRules(s, company)
	}))
	mux.HandleFunc("POST /api/companies/{company}/account-rules", a.inCompany(manage, addIn(finance.AddAccountRule)))
	mux.HandleFunc("PUT /api/companies/{company}/account-rules/{id}", a.inCompany(manage, changeIn(finance.ChangeAccountRule)))
	mux.HandleFunc("DELETE /api/companies/{company}/account-rules/{id}", a.inCompany(manage, removeIn(finance.RemoveAccountRule)))
	// This posts nothing and shows no amounts of the ledger, so seeing the rules is enough.
	mux.HandleFunc("POST /api/companies/{company}/try-rules", a.inCompany(see, func(s *access.Session, company int32, r *http.Request) (any, error) {
		in, err := body[finance.NewDocument](r)
		if err != nil {
			return nil, err
		}
		return finance.BuildDocument(s, company, in)
	}))
}

// addIn, changeIn and removeIn are add, change and remove for something of one company.

func addIn[T any](work func(*access.Session, int32, T) error) companyWork {
	return func(s *access.Session, company int32, r *http.Request) (any, error) {
		return add(func(s *access.Session, in T) error { return work(s, company, in) })(s, r)
	}
}

func changeIn[T any](work func(*access.Session, int32, int32, T) error) companyWork {
	return func(s *access.Session, company int32, r *http.Request) (any, error) {
		return change(func(s *access.Session, id int32, in T) error { return work(s, company, id, in) })(s, r)
	}
}

func removeIn(work func(*access.Session, int32, int32) error) companyWork {
	return func(s *access.Session, company int32, r *http.Request) (any, error) {
		return remove(func(s *access.Session, id int32) error { return work(s, company, id) })(s, r)
	}
}

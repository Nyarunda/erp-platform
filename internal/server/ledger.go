package server

import (
	"net/http"
	"net/url"
	"strconv"

	"github.com/nyarunda/erp-platform/internal/access"
	"github.com/nyarunda/erp-platform/internal/finance"
)

// ledgerRoutes is the full list of addresses for reading balances and ledger lines.
func (a *api) ledgerRoutes(mux *http.ServeMux) {
	// Both limit themselves to the lines within the user's reach.
	see := access.Need{Permission: access.SeeLedger, Partly: true}
	mux.HandleFunc("GET /api/companies/{company}/trial-balance", a.inCompany(see, func(s *access.Session, company int32, r *http.Request) (any, error) {
		asked := r.URL.Query()
		value, err := askedNumber(asked, "value")
		if err != nil {
			return nil, err
		}
		return finance.ReadTrialBalance(s, company, finance.BalanceQuery{From: asked.Get("from"), To: asked.Get("to"), ValueID: value})
	}))
	mux.HandleFunc("GET /api/companies/{company}/ledger", a.inCompany(see, func(s *access.Session, company int32, r *http.Request) (any, error) {
		asked := r.URL.Query()
		value, err := askedNumber(asked, "value")
		if err != nil {
			return nil, err
		}
		account, err := askedNumber(asked, "account")
		if err != nil {
			return nil, err
		}
		sub, err := askedNumber(asked, "sub")
		if err != nil {
			return nil, err
		}
		if account == nil && sub == nil {
			return nil, &access.Refusal{Reason: access.Invalid, Message: "Choose an account."}
		}
		if account == nil {
			account = new(int32)
		}
		return finance.ReadLedger(s, company, finance.LedgerQuery{AccountID: *account, SubID: sub, From: asked.Get("from"), To: asked.Get("to"),
			ValueID: value, After: asked.Get("after")})
	}))
}

// askedNumber reads a number after the question mark of an address. It is empty when it is not there.
func askedNumber(asked url.Values, name string) (*int32, error) {
	text := asked.Get(name)
	if text == "" {
		return nil, nil
	}
	number, err := strconv.ParseInt(text, 10, 32)
	if err != nil {
		return nil, errBadRequest
	}
	id := int32(number)
	return &id, nil
}

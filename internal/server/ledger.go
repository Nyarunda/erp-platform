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
		only, err := askedOnly(asked)
		if err != nil {
			return nil, err
		}
		return finance.ReadTrialBalance(s, company, finance.BalanceQuery{From: asked.Get("from"), To: asked.Get("to"), Only: only})
	}))
	mux.HandleFunc("GET /api/companies/{company}/ledger", a.inCompany(see, func(s *access.Session, company int32, r *http.Request) (any, error) {
		asked := r.URL.Query()
		only, err := askedOnly(asked)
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
		figure, err := askedFigure(asked)
		if err != nil {
			return nil, err
		}
		if account == nil && sub == nil && figure == nil {
			return nil, &access.Refusal{Reason: access.Invalid, Message: "Choose an account."}
		}
		if account == nil {
			account = new(int32)
		}
		return finance.ReadLedger(s, company, finance.LedgerQuery{AccountID: *account, SubID: sub, From: asked.Get("from"), To: asked.Get("to"),
			Figure: figure, Only: only, After: asked.Get("after")})
	}))
}

// askedOnly reads the dimension values that limit an answer. value can be there several times.
func askedOnly(asked url.Values) (only finance.Only, err error) {
	for _, text := range asked["value"] {
		id, err := askedNumber(url.Values{"value": {text}}, "value")
		if err != nil {
			return only, err
		}
		if id != nil {
			only.ValueIDs = append(only.ValueIDs, *id)
		}
	}
	only.Without, err = askedNumber(asked, "without")
	return only, err
}

// askedFigure reads the line of a statement that an address names, if it names one.
func askedFigure(asked url.Values) (*finance.Figure, error) {
	report, err := askedNumber(asked, "report")
	if err != nil || report == nil {
		return nil, err
	}
	version, err := askedNumber(asked, "version")
	if err != nil {
		return nil, err
	}
	category, err := askedNumber(asked, "category")
	return &finance.Figure{ReportID: *report, Version: version, Row: asked.Get("row"), CategoryID: category, Own: asked.Get("own") == "true"}, err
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

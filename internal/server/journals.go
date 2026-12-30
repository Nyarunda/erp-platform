package server

import (
	"fmt"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/nyarunda/erp-platform/internal/access"
	"github.com/nyarunda/erp-platform/internal/finance"
)

// journalRoutes is the full list of addresses for posting rules and journals.
func (a *api) journalRoutes(mux *http.ServeMux) {
	rules := access.Need{Permission: access.ManagePostingRules, ChangesSetup: true}
	// The rules are the same for every branch, so a limited role may read them all.
	mux.HandleFunc("GET /api/companies/{company}/posting-rules", a.inCompany(access.Need{Permission: access.SeeAccounts, Partly: true},
		func(s *access.Session, company int32, _ *http.Request) (any, error) {
			return finance.ReadPostingRules(s, company)
		}))
	mux.HandleFunc("PUT /api/companies/{company}/posting-rules", a.inCompany(rules, func(s *access.Session, company int32, r *http.Request) (any, error) {
		return add(func(s *access.Session, in finance.ChangedSettings) error {
			return finance.ChangePostingSettings(s, company, in)
		})(s, r)
	}))
	mux.HandleFunc("POST /api/companies/{company}/dimension-rules", a.inCompany(rules, func(s *access.Session, company int32, r *http.Request) (any, error) {
		return add(func(s *access.Session, in finance.DimensionRule) error {
			return finance.AddDimensionRule(s, company, in)
		})(s, r)
	}))
	mux.HandleFunc("PUT /api/companies/{company}/dimension-rules/{id}", a.inCompany(rules, func(s *access.Session, company int32, r *http.Request) (any, error) {
		return change(func(s *access.Session, id int32, in finance.DimensionRule) error {
			return finance.ChangeDimensionRule(s, company, id, in)
		})(s, r)
	}))
	mux.HandleFunc("DELETE /api/companies/{company}/dimension-rules/{id}", a.inCompany(rules, func(s *access.Session, company int32, r *http.Request) (any, error) {
		return remove(func(s *access.Session, id int32) error { return finance.RemoveDimensionRule(s, company, id) })(s, r)
	}))

	// These limit themselves to the lines within the user's reach.
	see := access.Need{Permission: access.SeeJournals, Partly: true}
	post := access.Need{Permission: access.PostJournals, Partly: true}
	mux.HandleFunc("GET /api/companies/{company}/journals", a.inCompany(see, func(s *access.Session, company int32, r *http.Request) (any, error) {
		text := r.URL.Query().Get("before")
		if text == "" {
			return finance.Journals(s, company, nil)
		}
		before, err := strconv.ParseInt(text, 10, 64)
		if err != nil {
			return nil, errBadRequest
		}
		return finance.Journals(s, company, &before)
	}))
	mux.HandleFunc("GET /api/companies/{company}/journals/{batch}", a.inCompany(see, func(s *access.Session, company int32, r *http.Request) (any, error) {
		id, err := pathBatch(r)
		if err != nil {
			return nil, err
		}
		return finance.ReadJournal(s, company, id)
	}))
	mux.HandleFunc("GET /api/companies/{company}/journal-reference", a.inCompany(see, func(s *access.Session, company int32, r *http.Request) (any, error) {
		return finance.FindReference(s, company, r.URL.Query().Get("text"))
	}))
	mux.HandleFunc("POST /api/companies/{company}/journals", a.inCompany(post, posting(a.postings, func(s *access.Session, company int32, r *http.Request) (any, error) {
		in, err := body[finance.NewJournal](r)
		if err != nil {
			return nil, err
		}
		return finance.PostJournal(s, company, in)
	})))
	mux.HandleFunc("POST /api/companies/{company}/journals/{batch}/reverse", a.inCompany(post, posting(a.postings, func(s *access.Session, company int32, r *http.Request) (any, error) {
		id, err := pathBatch(r)
		if err != nil {
			return nil, err
		}
		in, err := body[finance.Reversal](r)
		if err != nil {
			return nil, err
		}
		return finance.ReverseJournal(s, company, id, in)
	})))

	mux.HandleFunc("GET /api/companies/{company}/journal-drafts", a.inCompany(post, func(s *access.Session, company int32, _ *http.Request) (any, error) {
		return finance.Drafts(s, company)
	}))
	mux.HandleFunc("POST /api/companies/{company}/journal-drafts", a.inCompany(post, func(s *access.Session, company int32, r *http.Request) (any, error) {
		in, err := body[finance.NewDraft](r)
		if err != nil {
			return nil, err
		}
		return finance.AddDraft(s, company, in)
	}))
	mux.HandleFunc("PUT /api/companies/{company}/journal-drafts/{id}", a.inCompany(post, func(s *access.Session, company int32, r *http.Request) (any, error) {
		return change(func(s *access.Session, id int32, in finance.ChangedDraft) error {
			return finance.ChangeDraft(s, company, id, in)
		})(s, r)
	}))
	mux.HandleFunc("DELETE /api/companies/{company}/journal-drafts/{id}", a.inCompany(post, func(s *access.Session, company int32, r *http.Request) (any, error) {
		return remove(func(s *access.Session, id int32) error { return finance.RemoveDraft(s, company, id) })(s, r)
	}))
	// A page posts a batch with one of these requests for each draft, so that every journal is saved by itself.
	mux.HandleFunc("POST /api/companies/{company}/journal-drafts/{id}/post", a.inCompany(post, posting(a.batchPostings,
		func(s *access.Session, company int32, r *http.Request) (any, error) {
			id, err := pathID(r)
			if err != nil {
				return nil, err
			}
			in, err := body[struct {
				Version int32 `json:"version"`
				Check   bool  `json:"check"`
			}](r)
			if err != nil {
				return nil, err
			}
			draft := finance.DraftVersion{ID: id, Version: in.Version}
			if in.Check {
				return finance.CheckDraft(s, company, draft)
			}
			return finance.PostDraft(s, company, draft, false)
		})))

	// Sending tries the journal first, so it counts as a posting.
	mux.HandleFunc("POST /api/companies/{company}/journal-drafts/{id}/send", a.inCompany(post, posting(a.batchPostings,
		func(s *access.Session, company int32, r *http.Request) (any, error) {
			id, err := pathID(r)
			if err != nil {
				return nil, err
			}
			in, err := body[finance.SentDraft](r)
			if err != nil {
				return nil, err
			}
			return finance.SendDraft(s, company, id, in)
		})))
	mux.HandleFunc("GET /api/companies/{company}/journal-approval", a.inCompany(post, func(s *access.Session, company int32, _ *http.Request) (any, error) {
		return finance.ReadJournalApproval(s, company)
	}))

	mux.HandleFunc("GET /api/companies/{company}/journal-batches", a.inCompany(post, func(s *access.Session, company int32, _ *http.Request) (any, error) {
		return finance.JournalBatches(s, company)
	}))
	mux.HandleFunc("POST /api/companies/{company}/journal-batches", a.inCompany(post, func(s *access.Session, company int32, r *http.Request) (any, error) {
		return add(func(s *access.Session, in finance.JournalBatch) error { return finance.AddJournalBatch(s, company, in) })(s, r)
	}))
	mux.HandleFunc("PUT /api/companies/{company}/journal-batches/{id}", a.inCompany(post, func(s *access.Session, company int32, r *http.Request) (any, error) {
		return change(func(s *access.Session, id int32, in finance.JournalBatch) error {
			return finance.ChangeJournalBatch(s, company, id, in)
		})(s, r)
	}))
	mux.HandleFunc("DELETE /api/companies/{company}/journal-batches/{id}", a.inCompany(post, func(s *access.Session, company int32, r *http.Request) (any, error) {
		return remove(func(s *access.Session, id int32) error { return finance.RemoveJournalBatch(s, company, id) })(s, r)
	}))

	// Templates are the company's setup, so everyone who posts there may read them all.
	mux.HandleFunc("GET /api/companies/{company}/journal-templates", a.inCompany(access.Need{Permission: access.SeeAccounts, Partly: true},
		func(s *access.Session, company int32, _ *http.Request) (any, error) {
			return finance.JournalTemplates(s, company)
		}))
	mux.HandleFunc("POST /api/companies/{company}/journal-templates", a.inCompany(rules, func(s *access.Session, company int32, r *http.Request) (any, error) {
		return add(func(s *access.Session, in finance.JournalTemplate) error {
			return finance.AddJournalTemplate(s, company, in)
		})(s, r)
	}))
	mux.HandleFunc("PUT /api/companies/{company}/journal-templates/{id}", a.inCompany(rules, func(s *access.Session, company int32, r *http.Request) (any, error) {
		return change(func(s *access.Session, id int32, in finance.JournalTemplate) error {
			return finance.ChangeJournalTemplate(s, company, id, in)
		})(s, r)
	}))
	mux.HandleFunc("DELETE /api/companies/{company}/journal-templates/{id}", a.inCompany(rules, func(s *access.Session, company int32, r *http.Request) (any, error) {
		return remove(func(s *access.Session, id int32) error { return finance.RemoveJournalTemplate(s, company, id) })(s, r)
	}))
}

type companyWork = func(*access.Session, int32, *http.Request) (any, error)

// posting stops a user, or a program in the user's name, that posts unusually often.
func posting(allowed *limit, work companyWork) companyWork {
	return func(s *access.Session, company int32, r *http.Request) (any, error) {
		if !allowed.start(fmt.Sprint(s.Tenant(), "/", s.User())) {
			slog.Warn("a user posts unusually often", "tenant", s.Tenant(), "user", s.User(), "company", company)
			return nil, &access.Refusal{Reason: access.TooMany, Message: "You have posted very often in the last minute. Wait a minute and try again."}
		}
		return work(s, company, r)
	}
}

package finance

import (
	"errors"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"github.com/nyarunda/erp-platform/internal/access"
	"github.com/nyarunda/erp-platform/internal/finance/financedb"
)

// PostingSettings are the choices of a company for all its postings.
type PostingSettings struct {
	Balancing *Balancing `json:"balancing"`
	// JournalLimit is the largest total of one journal. Empty means no limit.
	JournalLimit *string `json:"journalLimit"`
	// TodayIn is the time zone in which a date after today is refused. Empty means that later dates are fine.
	TodayIn *string `json:"todayIn"`
}

// ChangedSettings are new settings, with the reason when the balancing changes after the first posting.
type ChangedSettings struct {
	PostingSettings
	Reason string `json:"reason"`
}

// Balancing makes every value of a dimension, such as each branch, balance by itself.
type Balancing struct {
	DimensionID       int32 `json:"dimensionId"`
	ClearingAccountID int32 `json:"clearingAccountId"`
}

// DimensionRule says what lines on an account need for a dimension.
type DimensionRule struct {
	ID          int32  `json:"id"`
	AccountID   *int32 `json:"accountId"` // an account or a group; empty: all accounts
	DimensionID int32  `json:"dimensionId"`
	Rule        string `json:"rule"`    // required, default, blocked, within or optional
	ValueID     *int32 `json:"valueId"` // for default and within
	// Document limits the rule to one kind of document, such as journal. Empty: all.
	Document *string `json:"document"`
}

// PostingRules is everything that a company has set for posting.
type PostingRules struct {
	PostingSettings
	Posted bool            `json:"posted"` // whether the company has postings
	Rules  []DimensionRule `json:"rules"`
	// Documents are the kinds of document that a rule can be limited to.
	Documents []DocumentType `json:"documents"`
}

// ReadPostingRules returns the settings and dimension rules of a company.
func ReadPostingRules(s *access.Session, companyID int32) (PostingRules, error) {
	q, out := queries(s), PostingRules{Rules: []DimensionRule{}, Documents: documentTypes}
	balancing, err := q.GetBalancing(s.Context(), companyID)
	if err == nil {
		out.Balancing = &Balancing{balancing.DimensionID, balancing.ClearingAccountID}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return out, err
	}
	limit, err := q.GetJournalLimit(s.Context(), companyID)
	if err == nil {
		text := limit.String()
		out.JournalLimit = &text
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return out, err
	}
	zone, err := q.GetTimeZone(s.Context(), companyID)
	if err == nil {
		out.TodayIn = &zone
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return out, err
	}
	if out.Posted, err = q.HasPostings(s.Context(), companyID); err != nil {
		return out, err
	}
	rules, err := q.ListDimensionRules(s.Context(), companyID)
	for _, r := range rules {
		out.Rules = append(out.Rules, DimensionRule{r.RuleID, r.AccountID, r.DimensionID, r.Rule, r.ValueID, r.Document})
	}
	return out, err
}

// ChangePostingSettings sets the balancing dimension, the largest journal and the latest date of a company.
func ChangePostingSettings(s *access.Session, companyID int32, in ChangedSettings) error {
	q := queries(s)
	reason, err := cleanText(in.Reason, 500)
	if err != nil {
		return err
	}
	old, err := ReadPostingRules(s, companyID)
	if err != nil {
		return err
	}
	names, err := readNames(s, companyID)
	if err != nil {
		return err
	}
	balancing, limit := "no balancing dimension", "no limit for a journal"
	if in.Balancing == nil {
		err = q.DeleteBalancing(s.Context(), companyID)
	} else {
		if err := checkClearingAccount(names, in.Balancing.ClearingAccountID); err != nil {
			return err
		}
		balancing = "every " + names.dimensions[in.Balancing.DimensionID] + " balances through " + names.accounts[in.Balancing.ClearingAccountID].Code
		err = q.SetBalancing(s.Context(), financedb.SetBalancingParams{CompanyID: companyID,
			DimensionID: in.Balancing.DimensionID, ClearingAccountID: in.Balancing.ClearingAccountID})
	}
	if err != nil {
		return explain(err, map[string]string{"balancing_dimensions_dimension": "Choose a dimension that this company uses."})
	}
	if in.JournalLimit == nil {
		err = q.DeleteJournalLimit(s.Context(), companyID)
	} else {
		amount, bad := decimal.NewFromString(*in.JournalLimit)
		if bad != nil || !amountFormat.MatchString(*in.JournalLimit) || amount.IsZero() || !amount.Equal(amount.Truncate(4)) || amount.GreaterThanOrEqual(decimal.New(1, 16)) {
			return access.Refuse(access.Invalid, "Enter the largest journal as a plain number, such as 500000, or leave it empty.")
		}
		limit = "largest journal " + amount.String()
		err = q.SetJournalLimit(s.Context(), financedb.SetJournalLimitParams{CompanyID: companyID, Amount: amount})
	}
	if err != nil {
		return err
	}
	dates := "any date"
	if in.TodayIn == nil {
		err = q.DeleteTimeZone(s.Context(), companyID)
	} else {
		known, bad := q.IsTimeZone(s.Context(), *in.TodayIn)
		if bad != nil {
			return bad
		}
		if !known {
			return access.Refuse(access.Invalid, "Choose a time zone from the list.")
		}
		dates = "no date after today in " + *in.TodayIn
		err = q.SetTimeZone(s.Context(), financedb.SetTimeZoneParams{CompanyID: companyID, TimeZone: *in.TodayIn})
	}
	if err != nil {
		return err
	}
	limit += ", " + dates
	if same := in.Balancing == old.Balancing || (in.Balancing != nil && old.Balancing != nil && *in.Balancing == *old.Balancing); old.Posted && !same {
		if reason == "" {
			return access.Refuse(access.Invalid, "This company already has postings. Give a reason for changing how they balance.")
		}
		limit += ". Reason: " + reason
	}
	return s.Record("posting_settings.changed", "%s: %s, %s", names.company.Code, balancing, limit)
}

func checkClearingAccount(names names, id int32) error {
	a, ok := names.accounts[id]
	if !ok || a.Group || a.Control || a.KeptFor != "" || !a.Active || (a.Currency != nil && *a.Currency != names.company.Currency) {
		return access.Refuse(access.Invalid, "Choose a clearing account that is switched on, is in the company's currency, and is not a group or control account. It cannot be one that is kept for customers, suppliers or bank accounts.")
	}
	return nil
}

// AddDimensionRule adds a rule to a company.
func AddDimensionRule(s *access.Session, companyID int32, r DimensionRule) error {
	return saveDimensionRule(s, companyID, 0, r)
}

// ChangeDimensionRule changes a rule of a company.
func ChangeDimensionRule(s *access.Session, companyID, id int32, r DimensionRule) error {
	return saveDimensionRule(s, companyID, id, r)
}

func saveDimensionRule(s *access.Session, companyID, id int32, r DimensionRule) error {
	if !slices.Contains([]string{"required", "default", "blocked", "within", "optional"}, r.Rule) {
		return access.Refuse(access.Invalid, "This rule does not exist.")
	}
	documents := ""
	if r.Document != nil {
		document, ok := findDocumentType(*r.Document)
		if !ok {
			return access.Refuse(access.Invalid, "This kind of document does not exist.")
		}
		documents = ", only for the document " + document.Name
	}
	q, action := queries(s), "dimension_rule.added"
	var err error
	if id == 0 {
		err = q.AddDimensionRule(s.Context(), financedb.AddDimensionRuleParams{CompanyID: companyID,
			AccountID: r.AccountID, DimensionID: r.DimensionID, Rule: r.Rule, ValueID: r.ValueID, Document: r.Document})
	} else {
		action = "dimension_rule.changed"
		var changed int64
		changed, err = q.UpdateDimensionRule(s.Context(), financedb.UpdateDimensionRuleParams{CompanyID: companyID, RuleID: id,
			AccountID: r.AccountID, DimensionID: r.DimensionID, Rule: r.Rule, ValueID: r.ValueID, Document: r.Document})
		if err == nil && changed == 0 {
			return access.Refuse(access.NotFound, "This rule does not exist.")
		}
	}
	if err != nil {
		return explain(err, map[string]string{
			"dimension_rules_once":      "There is already a rule for this dimension and document on this account. Change that one.",
			"dimension_rules_value":     "Choose a value for Default and Within, and none for the other rules.",
			"dimension_rules_account":   "Choose an account of this company.",
			"dimension_rules_dimension": "Choose a dimension that this company uses.",
			"dimension_rules_own_value": "Choose a value of this dimension.",
			"dimension_rules_default":   "A default must be a single value, not a group.",
		})
	}
	names, err := readNames(s, companyID)
	if err != nil {
		return err
	}
	value := ""
	if r.ValueID != nil {
		value = " " + names.values[*r.ValueID]
	}
	return s.Record(action, "%s: %s %s%s on %s%s", names.company.Code, names.dimensions[r.DimensionID], r.Rule, value, names.place(r.AccountID), documents)
}

// RemoveDimensionRule removes a rule of a company.
func RemoveDimensionRule(s *access.Session, companyID, id int32) error {
	row, err := queries(s).DeleteDimensionRule(s.Context(), financedb.DeleteDimensionRuleParams{CompanyID: companyID, RuleID: id})
	if err != nil {
		return explainRemoval(err, "rule", nil)
	}
	names, err := readNames(s, companyID)
	if err != nil {
		return err
	}
	return s.Record("dimension_rule.removed", "%s: %s on %s", names.company.Code, names.dimensions[row.DimensionID], names.place(row.AccountID))
}

// names holds what the activity records call things.
type names struct {
	company            access.Company
	accounts           map[int32]Account
	dimensions, values map[int32]string
}

func readNames(s *access.Session, companyID int32) (names, error) {
	n := names{accounts: map[int32]Account{}, dimensions: map[int32]string{}, values: map[int32]string{}}
	companies, err := s.Companies()
	if err != nil {
		return n, err
	}
	for _, c := range companies {
		if c.ID == companyID {
			n.company = c
		}
	}
	accounts, err := Accounts(s, companyID)
	if err != nil {
		return n, err
	}
	for _, a := range accounts {
		n.accounts[a.ID] = a
	}
	dimensions, err := queries(s).ListDimensions(s.Context())
	if err != nil {
		return n, err
	}
	for _, d := range dimensions {
		n.dimensions[d.DimensionID] = d.Code
	}
	values, err := queries(s).ListValues(s.Context())
	if err != nil {
		return n, err
	}
	for _, v := range values {
		n.values[v.ValueID] = v.Code
	}
	return n, nil
}

func (n names) place(accountID *int32) string {
	if accountID == nil {
		return "all accounts"
	}
	return n.accounts[*accountID].Code
}

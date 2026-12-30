package finance

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/nyarunda/erp-platform/internal/access"
	"github.com/nyarunda/erp-platform/internal/finance/financedb"
)

// TaxCode says how something is taxed, and which accounts hold the tax.
type TaxCode struct {
	ID   int32  `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
	Kind string `json:"kind"` // taxed, exempt or reverse
	// OutputAccountID holds tax on sales, and what is owed under reverse charge.
	OutputAccountID *int32 `json:"outputAccountId"`
	// InputAccountID holds tax on purchases.
	InputAccountID *int32    `json:"inputAccountId"`
	Active         bool      `json:"active"`
	Rates          []TaxRate `json:"rates"` // oldest first
}

// TaxRate counts from its day until the next one starts.
type TaxRate struct {
	From string          `json:"from"`
	Rate decimal.Decimal `json:"rate"` // in percent
	// Recoverable is how much of the tax on purchases comes back, in percent. The rest is part of the cost.
	Recoverable decimal.Decimal `json:"recoverable"`
}

// TaxRule says which tax code counts. An empty group fits all, and an empty code means no tax.
type TaxRule struct {
	ID           int32  `json:"id"`
	Side         string `json:"side"` // sales or purchases
	PartyGroupID *int32 `json:"partyGroupId"`
	ItemGroupID  *int32 `json:"itemGroupId"`
	Priority     int16  `json:"priority"`
	TaxCodeID    *int32 `json:"taxCodeId"`
}

// TaxSettings are the choices of a company for all its tax.
type TaxSettings struct {
	Rounding string `json:"rounding"` // line or document
}

// TaxSetup is everything that a company has set for tax.
type TaxSetup struct {
	TaxSettings
	Codes []TaxCode `json:"codes"`
	Rules []TaxRule `json:"rules"`
}

// ReadTaxSetup returns the tax codes, rates and rules of a company.
func ReadTaxSetup(s *access.Session, companyID int32) (TaxSetup, error) {
	q, out := queries(s), TaxSetup{Codes: []TaxCode{}, Rules: []TaxRule{}}
	var err error
	if out.Rounding, err = q.GetTaxRounding(s.Context(), companyID); err != nil {
		return out, err
	}
	rates, err := q.ListTaxRates(s.Context(), companyID)
	if err != nil {
		return out, err
	}
	of := map[int32][]TaxRate{}
	for _, r := range rates {
		of[r.TaxCodeID] = append(of[r.TaxCodeID], TaxRate{r.ValidFrom, r.Rate, r.Recoverable})
	}
	codes, err := q.ListTaxCodes(s.Context(), companyID)
	if err != nil {
		return out, err
	}
	for _, c := range codes {
		out.Codes = append(out.Codes, TaxCode{c.TaxCodeID, c.Code, c.Name, c.Kind, c.OutputAccountID, c.InputAccountID, c.IsActive, append([]TaxRate{}, of[c.TaxCodeID]...)})
	}
	rules, err := q.ListTaxRules(s.Context(), companyID)
	for _, r := range rules {
		out.Rules = append(out.Rules, TaxRule{r.RuleID, r.Side, r.PartyGroupID, r.ItemGroupID, r.Priority, r.TaxCodeID})
	}
	return out, err
}

func (t TaxSetup) code(id int32) *TaxCode {
	for i := range t.Codes {
		if t.Codes[i].ID == id {
			return &t.Codes[i]
		}
	}
	return nil
}

// on checks that a code can be used for a side on a day, and returns its rate then.
func (c *TaxCode) on(side, day string) (TaxRate, error) {
	what := "The tax code " + c.Code
	switch {
	case !c.Active:
		return TaxRate{}, access.Refuse(access.Invalid, "%s is switched off.", what)
	case c.Kind == exempt:
		return TaxRate{}, nil
	case c.Kind == reverseCharge && side == sales:
		return TaxRate{}, access.Refuse(access.Invalid, "%s is for reverse charge, which counts only for purchases.", what)
	case (side == sales && c.OutputAccountID == nil) || (side == purchases && c.InputAccountID == nil):
		return TaxRate{}, access.Refuse(access.Invalid, "%s has no account for tax on %s. Add it on the Tax page.", what, side)
	}
	for _, r := range slices.Backward(c.Rates) {
		if r.From <= day {
			return r, nil
		}
	}
	return TaxRate{}, access.Refuse(access.Invalid, "%s has no rate on %s. Add it on the Tax page.", what, day)
}

// account returns the account that holds the tax in a direction.
func (c *TaxCode) account(direction string) int32 {
	id := c.InputAccountID
	if direction == outputTax {
		id = c.OutputAccountID
	}
	if id == nil {
		return 0
	}
	return *id
}

// ChangeTaxSettings sets how a company rounds tax.
func ChangeTaxSettings(s *access.Session, companyID int32, in TaxSettings) error {
	if in.Rounding != "line" && in.Rounding != "document" {
		return access.Refuse(access.Invalid, "Choose how to round tax.")
	}
	if err := queries(s).SetTaxRounding(s.Context(), financedb.SetTaxRoundingParams{CompanyID: companyID, Rounding: in.Rounding}); err != nil {
		return err
	}
	return recordFor(s, companyID, "tax_settings.changed", "tax is rounded by "+in.Rounding)
}

// AddTaxCode adds a tax code with its rates.
func AddTaxCode(s *access.Session, companyID int32, c TaxCode) error {
	return saveTaxCode(s, companyID, 0, c)
}

// ChangeTaxCode changes a tax code and its rates. What posted documents used stays.
func ChangeTaxCode(s *access.Session, companyID, id int32, c TaxCode) error {
	return saveTaxCode(s, companyID, id, c)
}

func saveTaxCode(s *access.Session, companyID, id int32, c TaxCode) error {
	code, name, err := cleanCodeAndName(c.Code, c.Name)
	if err != nil {
		return err
	}
	switch c.Kind {
	case taxed, reverseCharge:
		if len(c.Rates) == 0 {
			return access.Refuse(access.Invalid, "Add a rate with the day it starts.")
		}
	case exempt:
		c.OutputAccountID, c.InputAccountID, c.Rates = nil, nil, nil
	default:
		return access.Refuse(access.Invalid, "Choose what kind of tax code this is.")
	}
	days := []string{}
	for _, r := range c.Rates {
		if day, err := time.Parse(time.DateOnly, r.From); err != nil || day.Year() < 1900 || day.Year() > 2200 {
			return access.Refuse(access.Invalid, "Choose the day on which each rate starts.")
		}
		if slices.Contains(days, r.From) {
			return access.Refuse(access.Invalid, "Two rates start on %s. Keep one of them.", r.From)
		}
		days = append(days, r.From)
		for _, percent := range []decimal.Decimal{r.Rate, r.Recoverable} {
			if percent.IsNegative() || percent.GreaterThan(hundred) || !percent.Equal(percent.Truncate(4)) {
				return access.Refuse(access.Invalid, "A percentage is from 0 to 100, with up to four decimals.")
			}
		}
	}
	names, err := readNames(s, companyID)
	if err != nil {
		return err
	}
	for _, account := range []*int32{c.OutputAccountID, c.InputAccountID} {
		if account == nil {
			continue
		}
		if a, ok := names.accounts[*account]; !ok || a.Type != "tax" || !a.Active || (a.Currency != nil && *a.Currency != names.company.Currency) {
			return access.Refuse(access.Invalid, "Choose accounts of the type Tax that are switched on and in the company's currency.")
		}
	}
	q, action := queries(s), "tax_code.added"
	if id == 0 {
		id, err = q.AddTaxCode(s.Context(), financedb.AddTaxCodeParams{CompanyID: companyID, Code: code, Name: name, Kind: c.Kind,
			OutputAccountID: c.OutputAccountID, InputAccountID: c.InputAccountID, IsActive: c.Active})
	} else {
		action = "tax_code.changed"
		var changed int64
		changed, err = q.UpdateTaxCode(s.Context(), financedb.UpdateTaxCodeParams{CompanyID: companyID, TaxCodeID: id, Code: code, Name: name, Kind: c.Kind,
			OutputAccountID: c.OutputAccountID, InputAccountID: c.InputAccountID, IsActive: c.Active})
		if err == nil && changed == 0 {
			return access.Refuse(access.NotFound, "This tax code does not exist.")
		}
	}
	if err != nil {
		return explainTaxCode(err)
	}
	if err := q.DeleteOtherTaxRates(s.Context(), financedb.DeleteOtherTaxRatesParams{CompanyID: companyID, TaxCodeID: id, Keep: days}); err != nil {
		return explainTaxCode(err)
	}
	slices.SortFunc(c.Rates, func(a, b TaxRate) int { return cmp.Compare(a.From, b.From) })
	text := []string{}
	for _, r := range c.Rates {
		if err := q.SetTaxRate(s.Context(), financedb.SetTaxRateParams{CompanyID: companyID, TaxCodeID: id, ValidFrom: r.From, Rate: r.Rate, Recoverable: r.Recoverable}); err != nil {
			return explainTaxCode(err)
		}
		one := fmt.Sprintf("%s%% from %s", r.Rate, r.From)
		if !r.Recoverable.Equal(hundred) {
			one += fmt.Sprintf(" with %s%% recovered", r.Recoverable)
		}
		text = append(text, one)
	}
	if !c.Active {
		text = append(text, "switched off")
	}
	return s.Record(action, "%s: %s", names.company.Code, strings.Join(append([]string{code + " " + name, c.Kind}, text...), ", "))
}

func explainTaxCode(err error) error {
	return explain(err, map[string]string{
		"tax_codes_code":     "Another tax code has this code.",
		"tax_codes_accounts": "Choose the accounts that hold the tax. Reverse charge needs both, and other codes at least one.",
		"tax_entries_code":   "Posted documents use this tax code, so its kind cannot change. Add another code.",
		"tax_entries_rate":   "Posted documents use this rate, so it stays as it is. Add a new rate with the day it starts.",
	})
}

// RemoveTaxCode removes a tax code that nothing uses.
func RemoveTaxCode(s *access.Session, companyID, id int32) error {
	const posted = "Posted documents use this tax code, so it cannot be removed. Switch it off instead."
	row, err := queries(s).DeleteTaxCode(s.Context(), financedb.DeleteTaxCodeParams{CompanyID: companyID, TaxCodeID: id})
	if err != nil {
		return explainRemoval(err, "tax code", map[string]string{
			"tax_rules_code": "A tax rule uses this code. Change that rule first.", "tax_entries_code": posted, "tax_entries_rate": posted})
	}
	return recordFor(s, companyID, "tax_code.removed", row.Code+" "+row.Name)
}

// AddTaxRule adds a rule, unless it ties with another one.
func AddTaxRule(s *access.Session, companyID int32, r TaxRule) error {
	return saveTaxRule(s, companyID, 0, r)
}

// ChangeTaxRule changes a rule, unless it then ties with another one.
func ChangeTaxRule(s *access.Session, companyID, id int32, r TaxRule) error {
	return saveTaxRule(s, companyID, id, r)
}

func saveTaxRule(s *access.Session, companyID, id int32, r TaxRule) error {
	if r.Side != sales && r.Side != purchases {
		return access.Refuse(access.Invalid, "Choose sales or purchases.")
	}
	if err := checkPriority(r.Priority); err != nil {
		return err
	}
	b, err := readBook(s, companyID)
	if err != nil {
		return err
	}
	if r.TaxCodeID != nil {
		code := b.tax.code(*r.TaxCodeID)
		if code == nil {
			return access.Refuse(access.Invalid, "Choose a tax code of this company, or No tax.")
		}
		// Whether it has a rate depends on the day of each document.
		if len(code.Rates) > 0 {
			if _, err := code.on(r.Side, code.Rates[len(code.Rates)-1].From); err != nil {
				return err
			}
		}
	}
	r.ID = id
	for _, other := range b.tax.Rules {
		if other.ID != id && other.ties(r) {
			return refuseTie(b.taxRule(other))
		}
	}
	q, action := queries(s), "tax_rule.added"
	if id == 0 {
		_, err = q.AddTaxRule(s.Context(), financedb.AddTaxRuleParams{CompanyID: companyID, Side: r.Side, PartyGroupID: r.PartyGroupID,
			ItemGroupID: r.ItemGroupID, Priority: r.Priority, TaxCodeID: r.TaxCodeID})
	} else {
		action = "tax_rule.changed"
		var changed int64
		changed, err = q.UpdateTaxRule(s.Context(), financedb.UpdateTaxRuleParams{CompanyID: companyID, RuleID: id, Side: r.Side, PartyGroupID: r.PartyGroupID,
			ItemGroupID: r.ItemGroupID, Priority: r.Priority, TaxCodeID: r.TaxCodeID})
		if err == nil && changed == 0 {
			return errNoRule
		}
	}
	if err != nil {
		return explain(err, map[string]string{
			"tax_rules_party_group": "Choose a tax group of customers and suppliers.",
			"tax_rules_item_group":  "Choose a tax group of goods and services.",
		})
	}
	return recordFor(s, companyID, action, b.taxRule(r))
}

// RemoveTaxRule removes a rule.
func RemoveTaxRule(s *access.Session, companyID, id int32) error {
	b, err := readBook(s, companyID)
	if err != nil {
		return err
	}
	row, err := queries(s).DeleteTaxRule(s.Context(), financedb.DeleteTaxRuleParams{CompanyID: companyID, RuleID: id})
	if err != nil {
		return explainRemoval(err, "rule", nil)
	}
	return recordFor(s, companyID, "tax_rule.removed", b.taxRule(TaxRule{id, row.Side, row.PartyGroupID, row.ItemGroupID, row.Priority, row.TaxCodeID}))
}

// TaxGroup is what customers and suppliers, or goods and services, have in common for tax.
type TaxGroup struct {
	ID   int32  `json:"id"`
	Kind string `json:"kind"` // party or item
	Code string `json:"code"`
	Name string `json:"name"`
}

// ItemCategory groups goods and services. Accounts follow from it through the account rules.
type ItemCategory struct {
	ID         int32  `json:"id"`
	Code       string `json:"code"`
	Name       string `json:"name"`
	TaxGroupID *int32 `json:"taxGroupId"`
}

// ItemSetup is what all companies of the organisation share.
type ItemSetup struct {
	TaxGroups  []TaxGroup     `json:"taxGroups"`
	Categories []ItemCategory `json:"categories"`
}

// ReadItemSetup lists the tax groups, and the categories of goods and services.
func ReadItemSetup(s *access.Session) (ItemSetup, error) {
	out := ItemSetup{TaxGroups: []TaxGroup{}, Categories: []ItemCategory{}}
	groups, err := queries(s).ListTaxGroups(s.Context())
	if err != nil {
		return out, err
	}
	for _, g := range groups {
		out.TaxGroups = append(out.TaxGroups, TaxGroup{g.TaxGroupID, g.Kind, g.Code, g.Name})
	}
	categories, err := queries(s).ListItemCategories(s.Context())
	for _, c := range categories {
		out.Categories = append(out.Categories, ItemCategory{c.ItemCategoryID, c.Code, c.Name, c.TaxGroupID})
	}
	return out, err
}

// AddTaxGroup adds a tax group.
func AddTaxGroup(s *access.Session, g TaxGroup) error { return saveTaxGroup(s, 0, g) }

// ChangeTaxGroup changes the code and name of a tax group. What it is for stays.
func ChangeTaxGroup(s *access.Session, id int32, g TaxGroup) error { return saveTaxGroup(s, id, g) }

func saveTaxGroup(s *access.Session, id int32, g TaxGroup) error {
	code, name, err := cleanCodeAndName(g.Code, g.Name)
	if err != nil {
		return err
	}
	if g.Kind != "party" && g.Kind != "item" {
		return access.Refuse(access.Invalid, "Choose what this group is for.")
	}
	q, action := queries(s), "tax_group.added"
	if id == 0 {
		err = q.AddTaxGroup(s.Context(), financedb.AddTaxGroupParams{Kind: g.Kind, Code: code, Name: name})
	} else {
		action = "tax_group.changed"
		var changed int64
		changed, err = q.UpdateTaxGroup(s.Context(), financedb.UpdateTaxGroupParams{TaxGroupID: id, Kind: g.Kind, Code: code, Name: name})
		if err == nil && changed == 0 {
			return access.Refuse(access.NotFound, "This tax group does not exist.")
		}
	}
	if err != nil {
		return explain(err, map[string]string{"tax_groups_code": "Another tax group has this code."})
	}
	return s.Record(action, "%s %s", code, name)
}

// RemoveTaxGroup removes a tax group that nothing uses.
func RemoveTaxGroup(s *access.Session, id int32) error {
	const rule = "A tax rule uses this group. Change that rule first."
	row, err := queries(s).DeleteTaxGroup(s.Context(), id)
	if err != nil {
		return explainRemoval(err, "tax group", map[string]string{"tax_rules_party_group": rule, "tax_rules_item_group": rule,
			"sub_accounts_tax_group":    "Some customers or suppliers are in this group. Change them first.",
			"item_categories_tax_group": "A category of goods and services uses this group. Change it first."})
	}
	return s.Record("tax_group.removed", "%s %s", row.Code, row.Name)
}

// AddItemCategory adds a category of goods and services.
func AddItemCategory(s *access.Session, c ItemCategory) error { return saveItemCategory(s, 0, c) }

// ChangeItemCategory changes a category of goods and services.
func ChangeItemCategory(s *access.Session, id int32, c ItemCategory) error {
	return saveItemCategory(s, id, c)
}

func saveItemCategory(s *access.Session, id int32, c ItemCategory) error {
	code, name, err := cleanCodeAndName(c.Code, c.Name)
	if err != nil {
		return err
	}
	q, action := queries(s), "item_category.added"
	if id == 0 {
		err = q.AddItemCategory(s.Context(), financedb.AddItemCategoryParams{Code: code, Name: name, TaxGroupID: c.TaxGroupID})
	} else {
		action = "item_category.changed"
		var changed int64
		changed, err = q.UpdateItemCategory(s.Context(), financedb.UpdateItemCategoryParams{ItemCategoryID: id, Code: code, Name: name, TaxGroupID: c.TaxGroupID})
		if err == nil && changed == 0 {
			return access.Refuse(access.NotFound, "This category does not exist.")
		}
	}
	if err != nil {
		return explain(err, map[string]string{
			"item_categories_code":      "Another category of goods and services has this code.",
			"item_categories_tax_group": "Choose a tax group of goods and services.",
		})
	}
	return s.Record(action, "%s %s", code, name)
}

// RemoveItemCategory removes a category that nothing uses.
func RemoveItemCategory(s *access.Session, id int32) error {
	row, err := queries(s).DeleteItemCategory(s.Context(), id)
	if err != nil {
		return explainRemoval(err, "category", map[string]string{"account_rules_category": "An account rule uses this category. Change that rule first."})
	}
	return s.Record("item_category.removed", "%s %s", row.Code, row.Name)
}

func recordFor(s *access.Session, companyID int32, action, what string) error {
	company, err := queries(s).GetCompanyCode(s.Context(), companyID)
	if err != nil {
		return err
	}
	return s.Record(action, "%s: %s", company, what)
}

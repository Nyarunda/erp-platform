package server

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"github.com/nyarunda/erp-platform/internal/access"
	"github.com/nyarunda/erp-platform/internal/approval"
	"github.com/nyarunda/erp-platform/internal/finance"
	"github.com/nyarunda/erp-platform/internal/testdb"
)

// taxShop is a shop with tax accounts and income, where VAT is 16% from the start of the year.
type taxShop struct {
	*shop
	vatIn, vatOut, sales, repairs finance.Account
	vat                           finance.TaxCode
}

func percent(from, rate string) finance.TaxRate {
	return finance.TaxRate{From: from, Rate: decimal.RequireFromString(rate), Recoverable: decimal.NewFromInt(100)}
}

func newTaxShop(t *testing.T) (*taxShop, testdb.URLs) {
	t.Helper()
	inner, urls := newShop(t)
	s := &taxShop{shop: inner}
	debts, income := s.category(finance.Category{Code: "DEBTS", Name: "Debts", Kind: "liability"}), s.category(finance.Category{Code: "INCOME", Name: "Income", Kind: "income"})
	open := func(code, name, kind string, category int32) finance.Account {
		return s.account(s.id, finance.Account{Code: code, Name: name, CategoryID: category, Type: kind, Active: true})
	}
	s.vatOut, s.vatIn = open("2200", "VAT on sales", "tax", debts), open("1300", "VAT on purchases", "tax", s.bank.CategoryID)
	s.sales, s.repairs = open("4000", "Sales", "general", income), open("4010", "Repairs", "general", income)
	s.vat = s.code(finance.TaxCode{Code: "vat", Name: "VAT", Kind: "taxed", OutputAccountID: &s.vatOut.ID, InputAccountID: &s.vatIn.ID, Active: true,
		Rates: []finance.TaxRate{percent("2026-01-01", "16")}})
	return s, urls
}

func (s *taxShop) setup() finance.TaxSetup {
	s.t.Helper()
	return fetch[finance.TaxSetup](s.browser, s.path+"/tax")
}

func (s *taxShop) code(c finance.TaxCode) finance.TaxCode {
	s.t.Helper()
	s.save("POST", s.path+"/tax-codes", c)
	for _, one := range s.setup().Codes {
		if one.Code == strings.ToUpper(c.Code) {
			return one
		}
	}
	s.t.Fatalf("%s was not added", c.Code)
	return c
}

func with(l finance.JournalLine, code finance.TaxCode, side string) finance.JournalLine {
	l.Tax = &finance.LineTax{CodeID: code.ID, Side: side}
	return l
}

// lines writes a posted journal, such as "6100 1000/0 VAT 16 of 1160; 1300 160/0 tax of 1".
func (s *taxShop) lines(ref finance.JournalRef) string {
	s.t.Helper()
	var out []string
	for _, e := range s.read(s.browser, ref.ID).Entries {
		code, _, _ := strings.Cut(e.Account, " ")
		text := code + " " + sides(finance.Sides{Debit: e.Debit, Credit: e.Credit})
		if e.Tax != nil {
			rate := "exempt"
			if e.Tax.Rate != nil {
				rate = e.Tax.Rate.String()
			}
			text += fmt.Sprintf(" %s %s of %s", e.Tax.Code, rate, e.Tax.Typed)
		}
		if e.TaxOf != nil {
			text += fmt.Sprint(" tax of ", *e.TaxOf)
		}
		out = append(out, text)
	}
	return strings.Join(out, "; ")
}

func TestTaxOnJournals(t *testing.T) {
	s, _ := newTaxShop(t)
	half := percent("2026-01-01", "16")
	half.Recoverable = decimal.NewFromInt(50)
	mixed := s.code(finance.TaxCode{Code: "HALF", Name: "Mixed use", Kind: "taxed", InputAccountID: &s.vatIn.ID, Active: true, Rates: []finance.TaxRate{half}})
	reverse := s.code(finance.TaxCode{Code: "REV", Name: "Imported services", Kind: "reverse", InputAccountID: &s.vatIn.ID, OutputAccountID: &s.vatOut.ID, Active: true, Rates: []finance.TaxRate{percent("2026-01-01", "16")}})
	free := s.code(finance.TaxCode{Code: "EXEMPT", Name: "Exempt", Kind: "exempt", Active: true})

	cost := s.post(s.browser, s.journal(with(line(s.rent, "1160", "", s.nairobi), s.vat, "purchases"), line(s.bank, "", "1160")))
	s.equal("a cost", s.lines(cost), "6100 1000/0 VAT 16 of 1160; 1010 0/1160; 1300 160/0 tax of 1")
	if values := s.read(s.browser, cost.ID).Entries[2].Values; len(values) != 1 || values[0].ID != s.nairobi.ID {
		t.Errorf("the tax line has the values %v", values)
	}
	s.equal("income", s.lines(s.post(s.browser, s.journal(line(s.bank, "116", ""), with(line(s.sales, "", "116"), s.vat, "sales")))),
		"1010 116/0; 4000 0/100 VAT 16 of -116; 2200 0/16 tax of 2")
	s.equal("half recovered", s.lines(s.post(s.browser, s.journal(with(line(s.rent, "1160", ""), mixed, "purchases"), line(s.bank, "", "1160")))),
		"6100 1080/0 HALF 16 of 1160; 1010 0/1160; 1300 80/0 tax of 1")
	s.equal("reverse charge", s.lines(s.post(s.browser, s.journal(with(line(s.rent, "1000", ""), reverse, "purchases"), line(s.bank, "", "1000")))),
		"6100 1000/0 REV 16 of 1000; 1010 0/1000; 1300 160/0 tax of 1; 2200 0/160 tax of 1")
	s.equal("exempt", s.lines(s.post(s.browser, s.journal(with(line(s.rent, "500", ""), free, "purchases"), line(s.bank, "", "500")))),
		"6100 500/0 EXEMPT exempt of 500; 1010 0/500")

	var back finance.JournalRef
	if status := s.send("POST", fmt.Sprint(s.path, "/journals/", cost.ID, "/reverse"), finance.Reversal{Key: s.key(), Date: "2026-01-31", Reason: "Wrong"}, &back); status != 200 {
		t.Fatalf("reverse: %d", status)
	}
	s.equal("the reversal", s.lines(back), "6100 0/1000 VAT 16 of -1160; 1010 1160/0; 1300 0/160 tax of 1")

	// By line, each of three amounts of 0.10 has 0.01 of tax. By document, their total of 0.30 has 0.04.
	cents := func() finance.JournalRef {
		l := with(line(s.rent, "0.10", ""), s.vat, "purchases")
		return s.post(s.browser, s.journal(l, l, l, line(s.bank, "", "0.30")))
	}
	taxOf := func(ref finance.JournalRef) (sum decimal.Decimal) {
		for _, e := range s.read(s.browser, ref.ID).Entries {
			if e.TaxOf != nil {
				sum = sum.Add(e.Debit)
			}
		}
		return sum
	}
	s.equal("tax by line", taxOf(cents()).String(), "0.03")
	s.save("PUT", s.path+"/tax", finance.TaxSettings{Rounding: "document"})
	s.equal("tax by document", taxOf(cents()).String(), "0.04")

	wrong := func(l finance.JournalLine, text string) {
		t.Helper()
		s.refused("POST", s.path+"/journals", s.journal(line(s.bank, "10", ""), l), 422, text)
	}
	amina := s.sub("customer", "C1", "Amina Stores", s.debtors)
	wrong(with(subLine(amina, "", "10"), s.vat, "sales"), "Line 2: only a G/L account")
	wrong(with(line(s.sales, "", "10"), mixed, "sales"), "Line 2: The tax code HALF has no account for tax on sales")
	wrong(with(line(s.sales, "", "10"), reverse, "sales"), "counts only for purchases")
	wrong(with(line(s.sales, "", "10"), finance.TaxCode{ID: 999}, "sales"), "Line 2: choose a tax code")
	wrong(with(line(s.sales, "", "10"), s.vat, "gifts"), "Line 2: choose whether the tax is for a sale or a purchase")
	early := s.journal(line(s.bank, "10", ""), with(line(s.sales, "", "10"), s.vat, "sales"))
	early.Date = "2025-12-31"
	s.refused("POST", s.path+"/journals", early, 422, "Line 2: The tax code VAT has no rate on 2025-12-31")

	// A user of one branch can post there, because the tax line is in the branch too.
	limited := s.colleague("limited", &s.id, &s.nairobi.ID, access.PostJournals)
	s.post(limited, s.journal(with(line(s.rent, "116", "", s.nairobi), s.vat, "purchases"), line(s.bank, "", "116", s.nairobi)))
	limited.refused("POST", s.path+"/tax-codes", s.vat, 403, "")

	// The approver sees the tax, and another rate ends the approval.
	s.save("POST", "/api/approval-flows", approval.Flow{Kind: "journal", Name: "All", Active: true, AllowOwn: true, Steps: []approval.Step{step("One", 1, user(s.browser))}})
	draft := s.draft(nil, with(line(s.rent, "116", ""), s.vat, "purchases"), line(s.bank, "", "116"))
	sent := s.sendDraft(draft)
	rows := s.browser.read(sent.RequestID).Picture.Rows
	if len(rows) != 3 || !strings.Contains(rows[0][1], "VAT 16%") || !strings.Contains(rows[2][1], "tax of line 1") {
		t.Errorf("the approver sees %v", rows)
	}
	s.approve(sent.RequestID, 1)
	corrected := s.vat
	corrected.Rates = []finance.TaxRate{percent("2026-01-01", "16"), percent("2026-01-10", "8")}
	s.save("PUT", fmt.Sprint(s.path, "/tax-codes/", s.vat.ID), corrected)
	s.refused("POST", fmt.Sprint(s.path, "/journal-drafts/", draft.ID, "/post"), map[string]int32{"version": draft.Version}, 422, "approval")
}

func TestNewRateChangesNothingPosted(t *testing.T) {
	s, _ := newTaxShop(t)
	on := func(date string) finance.JournalRef {
		j := s.journal(with(line(s.rent, "1160", ""), s.vat, "purchases"), line(s.bank, "", "1160"))
		j.Date = date
		return s.post(s.browser, j)
	}
	old := on("2026-01-31")
	before := s.lines(old)
	address := fmt.Sprint(s.path, "/tax-codes/", s.vat.ID)
	changed := s.vat
	changed.Rates = []finance.TaxRate{percent("2026-02-01", "14"), percent("2026-01-01", "16")}
	s.save("PUT", address, changed)

	s.equal("the posted journal", s.lines(old), before)
	s.equal("on the first day", s.lines(on("2026-02-01")), "6100 1017.54/0 VAT 14 of 1160; 1010 0/1160; 1300 142.46/0 tax of 1")
	s.equal("the day before", s.lines(on("2026-01-31")), before)

	const used = "Posted documents use this rate"
	for name, rates := range map[string][]finance.TaxRate{
		"another rate":  {percent("2026-01-01", "15"), percent("2026-02-01", "14")},
		"another start": {percent("2026-01-02", "16"), percent("2026-02-01", "14")},
		"removed":       {percent("2026-02-01", "14")},
	} {
		c := s.vat
		c.Rates = rates
		t.Log(name)
		s.refused("PUT", address, c, 422, used)
	}
	c := changed
	c.Kind = "reverse"
	s.refused("PUT", address, c, 422, "its kind cannot change")
	s.refused("DELETE", address, nil, 422, "Switch it off instead")
	c = changed
	c.Active = false
	s.save("PUT", address, c)
	s.refused("POST", s.path+"/journals", s.journal(with(line(s.rent, "10", ""), s.vat, "purchases"), line(s.bank, "", "10")), 422, "Line 1: The tax code VAT is switched off")
	s.equal("after switching off", s.lines(old), before)
	s.recorded("tax_code.added", "tax_code.changed")
}

func ref[T any](v T) *T { return &v }

func (s *taxShop) items(kind string, codes ...string) (groups []int32) {
	s.t.Helper()
	for _, code := range codes {
		s.save("POST", "/api/tax-groups", finance.TaxGroup{Kind: kind, Code: code, Name: "Group " + code})
		for _, g := range fetch[finance.ItemSetup](s.browser, "/api/item-setup").TaxGroups {
			if g.Kind == kind && g.Code == code {
				groups = append(groups, g.ID)
			}
		}
	}
	return groups
}

func (s *taxShop) goods(code string, group *int32) int32 {
	s.t.Helper()
	s.save("POST", "/api/item-categories", finance.ItemCategory{Code: code, Name: "Category " + code, TaxGroupID: group})
	for _, c := range fetch[finance.ItemSetup](s.browser, "/api/item-setup").Categories {
		if c.Code == code {
			return c.ID
		}
	}
	s.t.Fatalf("%s was not added", code)
	return 0
}

func TestTiesAreRefused(t *testing.T) {
	s, _ := newTaxShop(t)
	repairs := s.goods("REPAIRS", nil)
	shops := s.sub("customer", "C1", "Amina Stores", s.debtors).GroupID
	rules := s.path + "/account-rules"
	income := func(account finance.Account) finance.AccountRule {
		return finance.AccountRule{Role: "income", AccountID: account.ID}
	}
	s.save("POST", rules, income(s.sales))
	s.refused("POST", rules, income(s.repairs), 422, "ties with another one: Income for everything goes to 4000 Sales.")

	byCategory := income(s.repairs)
	byCategory.CategoryID = &repairs
	s.save("POST", rules, byCategory)
	byGroup := income(s.sales)
	byGroup.GroupID = &shops
	s.refused("POST", rules, byGroup, 422, "Income for Category REPAIRS goes to 4010 Repairs")
	byGroup.Priority = 5
	s.save("POST", rules, byGroup)
	byValue := income(s.sales)
	byValue.ValueID = &s.coast.ID
	s.refused("POST", rules, byValue, 422, "Category REPAIRS")
	byValue.Priority = 1
	s.save("POST", rules, byValue)
	byValue.ValueID = &s.mombasa.ID // inside the coast, so it is more specific
	s.save("POST", rules, byValue)

	saved := fetch[finance.AccountRules](s.browser, rules).Rules
	raised := saved[1]
	raised.Priority = 5
	s.refused("PUT", fmt.Sprint(rules, "/", raised.ID), raised, 422, "priority 5")
	s.save("PUT", fmt.Sprint(rules, "/", saved[1].ID), saved[1]) // a rule does not tie with itself

	// Another place in the tree gives another winner, and never two.
	in := finance.NewDocument{Document: "sales_invoice", Date: "2026-01-15", PartyID: s.sub("customer", "C2", "Juma Traders", s.account(s.id, finance.Account{Code: "1110", Name: "Others", CategoryID: s.debtors.CategoryID, Type: "receivable", Active: true})).ID,
		Lines: []finance.NewDocumentLine{{Amount: "10", ValueIDs: []int32{s.mombasa.ID}}}}
	why := func() string { return s.try(in).Lines[0].Why }
	if got := why(); !strings.HasPrefix(got, "Income for Mombasa, priority 1") {
		t.Errorf("got %s", got)
	}
	moved := s.mombasa
	moved.ParentID = nil
	s.save("PUT", fmt.Sprint("/api/dimension-values/", moved.ID), moved)
	if got := why(); !strings.HasPrefix(got, "Income for Mombasa, priority 1") {
		t.Errorf("after the move: %s", got)
	}
	s.refused("DELETE", fmt.Sprint("/api/dimension-values/", moved.ID), nil, 422, "An account rule uses this value")
	s.refused("DELETE", fmt.Sprint("/api/item-categories/", repairs), nil, 422, "An account rule uses this category")
	s.refused("DELETE", fmt.Sprint(s.path, "/accounts/", s.repairs.ID), nil, 422, "An account rule uses this account")

	groups, goods := s.items("party", "EXPORT"), s.items("item", "FOOD")
	tax := s.path + "/tax-rules"
	s.save("POST", tax, finance.TaxRule{Side: "sales", TaxCodeID: &s.vat.ID})
	s.save("POST", tax, finance.TaxRule{Side: "purchases", TaxCodeID: &s.vat.ID})
	s.save("POST", tax, finance.TaxRule{Side: "sales", PartyGroupID: &groups[0]})
	s.refused("POST", tax, finance.TaxRule{Side: "sales", ItemGroupID: &goods[0], TaxCodeID: &s.vat.ID}, 422, "Tax on sales for Group EXPORT: no tax")
	s.save("POST", tax, finance.TaxRule{Side: "sales", ItemGroupID: &goods[0], TaxCodeID: &s.vat.ID, Priority: 1})
	s.refused("DELETE", fmt.Sprint("/api/tax-groups/", goods[0]), nil, 422, "A tax rule uses this group")
	s.refused("DELETE", fmt.Sprint(s.path, "/tax-codes/", s.vat.ID), nil, 422, "A tax rule uses this code")
	s.recorded("account_rule.added", "account_rule.changed", "tax_rule.added", "tax_group.added", "item_category.added")
}

func (s *taxShop) try(in finance.NewDocument) (out finance.BuiltDocument) {
	s.t.Helper()
	var refused struct{ Error string }
	if status := s.send("POST", s.path+"/try-rules", in, &out); status != 200 {
		s.send("POST", s.path+"/try-rules", in, &refused)
		s.t.Fatalf("try the rules: %d %s", status, refused.Error)
	}
	return out
}

func builtLines(d finance.BuiltDocument) string {
	var out []string
	for _, l := range d.Lines {
		code, _, _ := strings.Cut(l.AccountName, " ")
		out = append(out, code+" "+l.Amount)
	}
	return strings.Join(out, "; ")
}

func TestTryTheRules(t *testing.T) {
	s, urls := newTaxShop(t)
	export, food := s.items("party", "EXPORT")[0], s.items("item", "FOOD")[0]
	repairs, bread := s.goods("REPAIRS", nil), s.goods("BREAD", &food)
	amina := s.sub("customer", "C1", "Amina Stores", s.debtors)
	in := finance.NewDocument{Document: "sales_invoice", Date: "2026-01-15", PartyID: amina.ID, Lines: []finance.NewDocumentLine{{Amount: "1000", CategoryID: &repairs}, {Amount: "50", CategoryID: &bread}}}
	try := s.path + "/try-rules"
	s.refused("POST", try, in, 422, "Line 1: no account rule for income fits")

	rule := func(r finance.AccountRule) { s.save("POST", s.path+"/account-rules", r) }
	rule(finance.AccountRule{Role: "income", AccountID: s.sales.ID})
	rule(finance.AccountRule{Role: "income", AccountID: s.repairs.ID, CategoryID: &repairs})
	s.equal("without tax rules", builtLines(s.try(in)), "4010 -1000; 4000 -50; 1100 1050")

	tax := func(r finance.TaxRule) { s.save("POST", s.path+"/tax-rules", r) }
	tax(finance.TaxRule{Side: "sales", ItemGroupID: &food})
	s.refused("POST", try, in, 422, "Line 1: no tax rule for sales fits")
	tax(finance.TaxRule{Side: "sales", TaxCodeID: &s.vat.ID})
	built := s.try(in)
	s.equal("with tax", builtLines(built), "4010 -1000; 4000 -50; 2200 -160; 1100 1210")
	for i, want := range []string{"Income for Category REPAIRS goes to 4010 Repairs. Tax on sales for everything: VAT", "Income for everything goes to 4000 Sales. Tax on sales for Group FOOD: no tax",
		"Tax code VAT, 16% of line 1", "The account of the group Group on 1100"} {
		if built.Lines[i].Why != want {
			t.Errorf("line %d: %s", i+1, built.Lines[i].Why)
		}
	}
	in.Included, in.Lines = true, in.Lines[:1]
	in.Lines[0].Amount = "1160"
	s.equal("including tax", builtLines(s.try(in)), "4010 -1000; 2200 -160; 1100 1160")
	in.Document = "sales_credit_note"
	s.equal("a credit note", builtLines(s.try(in)), "4010 1000; 2200 160; 1100 -1160")

	// An export customer has no tax, whatever is sold.
	tax(finance.TaxRule{Side: "sales", PartyGroupID: &export, Priority: 9})
	amina.TaxGroupID = &export
	s.save("PUT", fmt.Sprint(s.path, "/sub-accounts/", amina.ID), amina)
	s.equal("export", builtLines(s.try(in)), "4010 1160; 1100 -1160")
	s.refused("DELETE", fmt.Sprint("/api/tax-groups/", export), nil, 422, "")

	// A document type that a rule names wins over the rule for all.
	owed := s.account(s.id, finance.Account{Code: "2100", Name: "Suppliers", CategoryID: s.vatOut.CategoryID, Type: "payable", Active: true})
	supplier := s.sub("supplier", "S1", "City Power", owed)
	rule(finance.AccountRule{Role: "cost", AccountID: s.rent.ID, Document: ref("purchase_invoice")})
	tax(finance.TaxRule{Side: "purchases", TaxCodeID: &s.vat.ID})
	in.Document, in.PartyID = "purchase_invoice", supplier.ID
	bought := s.try(in)
	s.equal("a purchase", builtLines(bought), "6100 1000; 1300 160; 2100 -1160")
	in.Document = "purchase_credit_note"
	s.refused("POST", try, in, 422, "no account rule for cost fits")

	// What it returns is what the posting service reads.
	lines, err := json.Marshal(bought.Lines)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := pgx.Connect(context.Background(), testdb.ClientOf(t, urls, "alpha").App)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(context.Background())
	var batch int64
	if _, err := conn.Exec(context.Background(), "SELECT set_config('app.tenant_id', (SELECT $1::text), false)", fmt.Sprint(s.tenant())); err != nil {
		t.Fatal(err)
	}
	if err := conn.QueryRow(context.Background(), "SELECT post_batch($1, NULL, 'try', '2026-01-15', 'normal', 'purchase_invoice', 'PI-1', '', 'Power', $2)", s.id, lines).Scan(&batch); err != nil {
		t.Fatal(err)
	}
	s.equal("the supplier", written(s.subLedger(s.browser, supplier).Amounts), "0/0 0/1160 0/1160")

	in.PartyID = amina.ID
	s.refused("POST", try, in, 422, "Choose a supplier")
	in.Document = "journal"
	s.refused("POST", try, in, 422, "Choose a kind of document")
	in.Document, in.Lines = "sales_invoice", []finance.NewDocumentLine{{Amount: "-5"}}
	s.refused("POST", try, in, 422, "Line 1: enter the amount")
	in.Lines = []finance.NewDocumentLine{{Amount: "5", ValueIDs: []int32{99999}}}
	s.refused("POST", try, in, 422, "this dimension value does not exist")
}

func (b *browser) tenant() (id int32) {
	b.t.Helper()
	if err := b.in(func(s *access.Session) error { id = s.Tenant(); return nil }); err != nil {
		b.t.Fatal(err)
	}
	return id
}

func TestWrongTaxSetupIsRefused(t *testing.T) {
	s, _ := newTaxShop(t)
	codes := s.path + "/tax-codes"
	good := finance.TaxCode{Code: "NEW", Name: "New", Kind: "taxed", OutputAccountID: &s.vatOut.ID, Active: true, Rates: []finance.TaxRate{percent("2026-01-01", "8")}}
	bad := func(change func(*finance.TaxCode), text string) {
		t.Helper()
		c := good
		change(&c)
		s.refused("POST", codes, c, 422, text)
	}
	bad(func(c *finance.TaxCode) { c.Code = "VAT" }, "Another tax code has this code")
	bad(func(c *finance.TaxCode) { c.Kind = "other" }, "Choose what kind")
	bad(func(c *finance.TaxCode) { c.Rates = nil }, "Add a rate")
	bad(func(c *finance.TaxCode) { c.Rates = []finance.TaxRate{percent("soon", "8")} }, "Choose the day")
	bad(func(c *finance.TaxCode) { c.Rates = append(c.Rates, percent("2026-01-01", "9")) }, "Two rates start on 2026-01-01")
	bad(func(c *finance.TaxCode) { c.Rates = []finance.TaxRate{percent("2026-01-01", "101")} }, "from 0 to 100")
	bad(func(c *finance.TaxCode) { c.Rates = []finance.TaxRate{percent("2026-01-01", "8.00001")} }, "from 0 to 100")
	bad(func(c *finance.TaxCode) { c.OutputAccountID = &s.sales.ID }, "accounts of the type Tax")
	bad(func(c *finance.TaxCode) { c.OutputAccountID = nil }, "Choose the accounts that hold the tax")
	bad(func(c *finance.TaxCode) { c.Kind = "reverse" }, "Reverse charge needs both")
	s.refused("PUT", fmt.Sprint(s.path, "/accounts/", s.vatOut.ID), finance.Account{Code: "2200", Name: "X", CategoryID: s.vatOut.CategoryID, Type: "general", Active: true}, 422, "A tax code uses this account")
	s.refused("PUT", s.path+"/tax", finance.TaxSettings{Rounding: "up"}, 422, "how to round")
	s.refused("PUT", codes+"/999", good, 404, "does not exist")

	rules := s.path + "/account-rules"
	wrong := func(r finance.AccountRule, text string) {
		t.Helper()
		s.refused("POST", rules, r, 422, text)
	}
	wrong(finance.AccountRule{Role: "gift", AccountID: s.sales.ID}, "Choose what the rule is for")
	wrong(finance.AccountRule{Role: "income", AccountID: s.rent.ID}, "Choose an account for income")
	wrong(finance.AccountRule{Role: "income", AccountID: s.vatOut.ID}, "Choose an account for income")
	wrong(finance.AccountRule{Role: "income", AccountID: s.sales.ID, Document: ref("purchase_invoice")}, "Choose a kind of document")
	wrong(finance.AccountRule{Role: "income", AccountID: s.sales.ID, Priority: 100}, "0 to 99")
	wrong(finance.AccountRule{Role: "cost", AccountID: s.rent.ID, GroupID: ref(s.sub("customer", "C1", "Amina", s.debtors).GroupID)}, "Choose a group of suppliers")
	wrong(finance.AccountRule{Role: "income", AccountID: s.sales.ID, CategoryID: ref(int32(99))}, "Choose a category")
	wrong(finance.AccountRule{Role: "income", AccountID: s.sales.ID, ValueID: ref(int32(99999))}, "Choose a value")

	party := s.items("party", "P")[0]
	s.refused("POST", s.path+"/tax-rules", finance.TaxRule{Side: "sales", ItemGroupID: &party}, 422, "tax group of goods and services")
	s.refused("POST", "/api/item-categories", finance.ItemCategory{Code: "X", Name: "X", TaxGroupID: &party}, 422, "tax group of goods and services")
	bank := s.sub("bank", "B1", "City Bank", s.bank)
	bank.TaxGroupID = &party
	s.refused("PUT", fmt.Sprint(s.path, "/sub-accounts/", bank.ID), bank, 422, "has no tax group")
	s.refused("POST", s.path+"/dimension-rules", finance.DimensionRule{DimensionID: s.nairobi.DimensionID, Rule: "required", Document: ref("letter")}, 422, "This kind of document does not exist")
}

func TestSharedListsNeedAllCompanies(t *testing.T) {
	s, _ := newTaxShop(t)
	one := s.colleague("one", &s.id, nil, access.ManagePostingRules)
	one.refused("POST", "/api/tax-groups", finance.TaxGroup{Kind: "party", Code: "X", Name: "X"}, 403, "")
	one.refused("POST", "/api/item-categories", finance.ItemCategory{Code: "X", Name: "X"}, 403, "")
	one.save("POST", s.path+"/account-rules", finance.AccountRule{Role: "income", AccountID: s.sales.ID})
	one.refused("POST", fmt.Sprintf("/api/companies/%d/account-rules", s.other), finance.AccountRule{Role: "income", AccountID: s.sales.ID}, 403, "")
	// The accounts and codes of one company mean nothing in another.
	s.refused("POST", fmt.Sprintf("/api/companies/%d/account-rules", s.other), finance.AccountRule{Role: "income", AccountID: s.sales.ID}, 422, "Choose an account")
	s.refused("POST", fmt.Sprintf("/api/companies/%d/tax-rules", s.other), finance.TaxRule{Side: "sales", TaxCodeID: &s.vat.ID}, 422, "Choose a tax code")
	reader := s.colleague("reader", &s.id, &s.nairobi.ID, access.SeeAccounts)
	if rules := fetch[finance.AccountRules](reader, s.path+"/account-rules"); len(rules.Rules) != 1 || len(rules.Documents) < 5 {
		t.Errorf("got %+v", rules)
	}
}

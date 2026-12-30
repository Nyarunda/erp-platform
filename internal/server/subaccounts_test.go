package server

import (
	"fmt"
	"strings"
	"testing"

	"github.com/nyarunda/erp-platform/internal/access"
	"github.com/nyarunda/erp-platform/internal/approval"
	"github.com/nyarunda/erp-platform/internal/finance"
)

// The posting service has never heard of this type. An industry app adds its own in the same way.
func init() {
	finance.RegisterSubType(finance.SubType{Code: "test_savings", Name: "Savings account", Plural: "Savings accounts", AccountTypes: []string{"payable"}})
}

func (s *shop) subAccounts() finance.SubAccounts {
	s.t.Helper()
	return fetch[finance.SubAccounts](s.browser, s.path+"/sub-accounts")
}

// sub adds an account of a type, with a group on a ledger account when the type has none there yet.
func (s *shop) sub(kind, code, name string, account finance.Account) finance.SubAccount {
	s.t.Helper()
	group := func() int32 {
		for _, g := range s.subAccounts().Groups {
			if g.Type == kind && g.AccountID == account.ID {
				return g.ID
			}
		}
		return 0
	}
	if group() == 0 {
		s.save("POST", s.path+"/posting-groups", finance.PostingGroup{Type: kind, Name: "Group on " + account.Code, AccountID: account.ID})
	}
	s.save("POST", s.path+"/sub-accounts", finance.SubAccount{Type: kind, GroupID: group(), Code: code, Name: name, Active: true})
	for _, a := range s.subAccounts().Accounts {
		if a.Type == kind && a.Code == strings.ToUpper(code) {
			return a
		}
	}
	s.t.Fatalf("%s was not added", code)
	return finance.SubAccount{}
}

func subLine(a finance.SubAccount, debit, credit string, values ...finance.Value) finance.JournalLine {
	l := line(finance.Account{ID: a.ID}, debit, credit, values...)
	l.Type = a.Type
	return l
}

func (s *shop) subLedger(as *browser, sub finance.SubAccount) finance.Ledger {
	s.t.Helper()
	return fetch[finance.Ledger](as, fmt.Sprint(s.path, "/ledger?sub=", sub.ID, "&to=2026-12-31"))
}

func TestAccountTypes(t *testing.T) {
	s, _ := newShop(t)
	amina, juma := s.sub("customer", "c1", "Amina Stores", s.debtors), s.sub("customer", "C2", "Juma Traders", s.debtors)
	first := s.post(s.browser, s.journal(subLine(amina, "100", "", s.nairobi), subLine(amina, "40", "", s.mombasa), subLine(juma, "5", ""), line(s.rent, "", "145")))
	got := s.read(s.browser, first.ID).Entries[0]
	if got.Account != "1100 Customers" || got.Sub == nil || *got.Sub != (finance.EntrySub{Type: "customer", TypeName: "Customer", ID: amina.ID, Code: "C1", Name: "Amina Stores"}) {
		t.Errorf("got %+v, %+v", got, got.Sub)
	}

	of := func(b []finance.SubBalance) string {
		out := []string{}
		for _, one := range b {
			out = append(out, one.Balance.String())
		}
		return strings.Join(out, " ")
	}
	s.equal("balances", of(fetch[[]finance.SubBalance](s.browser, s.path+"/sub-balances")), "140 5")
	s.equal("the control account", written(s.ledger(s.browser, s.debtors.ID, "to=2026-12-31").Amounts), "0/0 145/0 145/0")
	ledger := s.subLedger(s.browser, amina)
	s.equal("the customer", written(ledger.Amounts), "0/0 140/0 140/0")
	if len(ledger.Lines) != 2 || sides(ledger.Lines[1].Balance) != "140/0" || *ledger.Sub != (finance.LedgerSub{TypeName: "Customer", Name: "C1 Amina Stores", AccountID: s.debtors.ID}) {
		t.Errorf("got %+v, %+v", ledger.Sub, ledger.Lines)
	}
	later := fetch[finance.Ledger](s.browser, fmt.Sprint(s.path, "/ledger?sub=", amina.ID, "&from=2026-02-01&to=2026-12-31"))
	s.equal("the customer later", written(later.Amounts), "140/0 0/0 140/0")

	// A role that is limited to a branch counts only that branch.
	limited := s.colleague("limited", &s.id, &s.nairobi.ID, access.SeeLedger, access.SeeAccounts)
	s.equal("balances of a branch", of(fetch[[]finance.SubBalance](limited, s.path+"/sub-balances")), "100")
	if l := s.subLedger(limited, amina); written(l.Amounts) != "0/0 100/0 100/0" || l.Complete {
		t.Errorf("got %+v", l)
	}
	limited.refused("POST", s.path+"/sub-accounts", amina, 403, "")

	wrong := func(l finance.JournalLine, text string) {
		t.Helper()
		s.refused("POST", s.path+"/journals", s.journal(line(s.rent, "10", ""), l), 422, text)
	}
	wrong(line(s.debtors, "", "10"), "Line 2: 1100 Customers is kept for each customer. Choose the type Customer on this line, and then the account.")
	asSupplier := subLine(amina, "", "10")
	asSupplier.Type = "supplier"
	wrong(asSupplier, "Line 2: choose a supplier.")
	asSupplier.Type = "nothing"
	wrong(asSupplier, "This account type does not exist.")
	s.save("PUT", fmt.Sprint(s.path, "/sub-accounts/", juma.ID), finance.SubAccount{Type: "customer", GroupID: juma.GroupID, Code: "C2", Name: "Juma Traders"})
	wrong(subLine(juma, "", "10"), "Line 2: C2 Juma Traders is switched off.")

	// Setup that would let the detail and the ledger differ.
	s.refused("DELETE", fmt.Sprint(s.path, "/sub-accounts/", amina.ID), nil, 422, "Switch it off instead")
	s.refused("POST", s.path+"/sub-accounts", finance.SubAccount{Type: "customer", GroupID: amina.GroupID, Code: "C1", Name: "Twice"}, 422, "Another customer has this code")
	s.refused("POST", s.path+"/posting-groups", finance.PostingGroup{Type: "customer", Name: "X", AccountID: s.bank.ID}, 422, "receivable")
	s.refused("PUT", fmt.Sprint(s.path, "/accounts/", s.debtors.ID), finance.Account{Code: "1100", Name: "Customers", CategoryID: s.debtors.CategoryID, Type: "general", Active: true}, 422, "")
	s.refused("PUT", s.path+"/posting-rules", finance.ChangedSettings{PostingSettings: finance.PostingSettings{Balancing: &finance.Balancing{DimensionID: s.nairobi.DimensionID, ClearingAccountID: s.debtors.ID}}, Reason: "x"}, 422, "clearing account")

	// An approval counts for the customer too.
	s.save("POST", "/api/approval-flows", approval.Flow{Kind: "journal", Name: "All", Active: true, AllowOwn: true, Steps: []approval.Step{step("One", 1, user(s.browser))}})
	var draft finance.DraftVersion
	text := s.journal(subLine(amina, "30", ""), line(s.rent, "", "30")).JournalText
	if status := s.send("POST", s.path+"/journal-drafts", finance.NewDraft{JournalText: text}, &draft); status != 200 {
		t.Fatalf("save a draft: %d", status)
	}
	address := fmt.Sprint(s.path, "/journal-drafts/", draft.ID)
	var sent finance.Sent
	if status := s.send("POST", address+"/send", finance.SentDraft{Version: draft.Version}, &sent); status != 200 || sent.RequestID == 0 {
		t.Fatalf("send it: %d %+v", status, sent)
	}
	if row := s.browser.read(sent.RequestID).Picture.Rows[0]; row[0] != "Customer C1 Amina Stores (1100 Customers)" {
		t.Errorf("the approver sees %v", row)
	}
	s.approve(sent.RequestID, 1)
	other := s.sub("customer", "C4", "Another", s.debtors)
	text.Lines[0].AccountID = other.ID
	s.save("PUT", address, finance.ChangedDraft{NewDraft: finance.NewDraft{JournalText: text}, Version: draft.Version})
	s.refused("POST", address+"/post", map[string]int32{"version": draft.Version + 1}, 422, "approval")
}

func TestAnotherType(t *testing.T) {
	s, _ := newShop(t)
	owed := s.account(s.id, finance.Account{Code: "2100", Name: "Members' savings", CategoryID: s.category(finance.Category{Code: "DEBTS", Name: "Debts", Kind: "liability"}), Type: "payable", Active: true})
	savings := s.sub("test_savings", "S-1", "Wanjiku, ordinary savings", owed)
	s.post(s.browser, s.journal(line(s.bank, "500", ""), subLine(savings, "", "500")))
	s.equal("the member", written(s.subLedger(s.browser, savings).Amounts), "0/0 0/500 0/500")
	s.refused("POST", s.path+"/posting-groups", finance.PostingGroup{Type: "supplier", Name: "X", AccountID: owed.ID}, 422, "already used for another account type")
}

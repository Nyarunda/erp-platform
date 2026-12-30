package finance

import (
	"slices"
	"strings"

	"github.com/shopspring/decimal"

	"github.com/nyarunda/erp-platform/internal/access"
	"github.com/nyarunda/erp-platform/internal/finance/financedb"
)

// SubType is a type of account on a journal line that has its detail below a ledger account, such
// as a customer. The posting service knows no types, so an industry app only has to register its own.
type SubType struct {
	Code   string `json:"code"`   // such as customer
	Name   string `json:"name"`   // such as Customer
	Plural string `json:"plural"` // such as Customers
	// AccountTypes are the types of ledger account that a group of this type can use.
	AccountTypes []string `json:"accountTypes"`
	// Taxed says that tax rules can depend on it, so it can have a tax group.
	Taxed bool `json:"taxed"`
}

var subTypes = []SubType{
	{"customer", "Customer", "Customers", []string{"receivable"}, true},
	{"supplier", "Supplier", "Suppliers", []string{"payable"}, true},
	{"bank", "Bank account", "Bank accounts", []string{"bank", "cash"}, false},
}

// RegisterSubType adds a type. An app calls it when the program starts.
func RegisterSubType(t SubType) { subTypes = append(subTypes, t) }

func findSubType(code string) (SubType, bool) {
	i := slices.IndexFunc(subTypes, func(t SubType) bool { return t.Code == code })
	if i < 0 {
		return SubType{}, false
	}
	return subTypes[i], true
}

var errNoSubType = access.Refuse(access.Invalid, "This account type does not exist.")

// PostingGroup says which ledger account some customers, suppliers or others post to.
type PostingGroup struct {
	ID        int32  `json:"id"`
	Type      string `json:"type"`
	Name      string `json:"name"`
	AccountID int32  `json:"accountId"`
}

// SubAccount is one customer, supplier, bank account or other account with a type.
type SubAccount struct {
	ID      int32  `json:"id"`
	Type    string `json:"type"`
	GroupID int32  `json:"groupId"`
	Code    string `json:"code"`
	Name    string `json:"name"`
	Active  bool   `json:"active"`
	// TaxGroupID is what it has in common with others for tax, if anything.
	TaxGroupID *int32 `json:"taxGroupId"`
}

// SubAccounts is everything of a company that a journal line can name besides its ledger accounts.
type SubAccounts struct {
	Types    []SubType      `json:"types"`
	Groups   []PostingGroup `json:"groups"`
	Accounts []SubAccount   `json:"accounts"`
}

// ReadSubAccounts lists the types, groups and sub-accounts of a company.
func ReadSubAccounts(s *access.Session, companyID int32) (SubAccounts, error) {
	out := SubAccounts{Types: subTypes, Groups: []PostingGroup{}, Accounts: []SubAccount{}}
	groups, err := queries(s).ListPostingGroups(s.Context(), companyID)
	if err != nil {
		return out, err
	}
	for _, g := range groups {
		out.Groups = append(out.Groups, PostingGroup{g.GroupID, g.SubType, g.Name, g.AccountID})
	}
	accounts, err := queries(s).ListSubAccounts(s.Context(), companyID)
	for _, a := range accounts {
		out.Accounts = append(out.Accounts, SubAccount{a.SubAccountID, a.SubType, a.GroupID, a.Code, a.Name, a.IsActive, a.TaxGroupID})
	}
	return out, err
}

// SubBalance is what the lines of a sub-account add up to. A debit is positive.
type SubBalance struct {
	ID      int32           `json:"id"`
	Balance decimal.Decimal `json:"balance"`
}

// SubBalances adds up the lines of every sub-account, as far as the user may see them.
func SubBalances(s *access.Session, companyID int32) ([]SubBalance, error) {
	reach, everything := s.Reach(access.SeeLedger, companyID)
	rows, err := queries(s).ListSubBalances(s.Context(), financedb.ListSubBalancesParams{CompanyID: companyID, Reach: reach, Everything: everything})
	list := []SubBalance{}
	for _, r := range rows {
		list = append(list, SubBalance{r.SubAccountID, r.Balance})
	}
	return list, err
}

// AddPostingGroup adds a group.
func AddPostingGroup(s *access.Session, companyID int32, g PostingGroup) error {
	return savePostingGroup(s, companyID, 0, g)
}

// ChangePostingGroup changes the name of a group, and its account while nothing is posted in it.
func ChangePostingGroup(s *access.Session, companyID, id int32, g PostingGroup) error {
	return savePostingGroup(s, companyID, id, g)
}

func savePostingGroup(s *access.Session, companyID, id int32, g PostingGroup) error {
	name, err := cleanName(g.Name)
	if err != nil {
		return err
	}
	kind, ok := findSubType(g.Type)
	if !ok {
		return errNoSubType
	}
	names, err := readNames(s, companyID)
	if err != nil {
		return err
	}
	account, ok := names.accounts[g.AccountID]
	if !ok || account.Group || !slices.Contains(kind.AccountTypes, account.Type) {
		return access.Refuse(access.Invalid, "Choose an account of this type: %s.", strings.ReplaceAll(strings.Join(kind.AccountTypes, " or "), "_", " "))
	}
	if account.KeptFor != "" && account.KeptFor != g.Type {
		return access.Refuse(access.Invalid, "%s %s is already used for another account type.", account.Code, account.Name)
	}
	rules, err := ReadPostingRules(s, companyID)
	if err != nil {
		return err
	}
	if rules.Balancing != nil && rules.Balancing.ClearingAccountID == g.AccountID {
		return access.Refuse(access.Invalid, "%s %s is the clearing account of this company, so a group cannot use it.", account.Code, account.Name)
	}
	q, action := queries(s), "posting_group.added"
	var saved int64
	if id == 0 {
		saved, err = q.AddPostingGroup(s.Context(), financedb.AddPostingGroupParams{CompanyID: companyID, SubType: g.Type, Name: name, AccountID: g.AccountID})
	} else {
		action = "posting_group.changed"
		saved, err = q.UpdatePostingGroup(s.Context(), financedb.UpdatePostingGroupParams{CompanyID: companyID, GroupID: id, SubType: g.Type, Name: name, AccountID: g.AccountID})
	}
	if err != nil {
		return explain(err, map[string]string{
			"posting_groups_name":         "Another group of this type has this name.",
			"posting_groups_posted":       "This group has postings, so its account cannot change. Add another group for new ones.",
			"posting_groups_account_used": "This account already has lines without a " + strings.ToLower(kind.Name) + ". Add a new ledger account for the group, and move the balance with a journal.",
		})
	}
	if saved == 0 {
		return access.Refuse(access.NotFound, "This group does not exist.")
	}
	return s.Record(action, "%s: %s, %s on %s", names.company.Code, name, strings.ToLower(kind.Plural), account.Code)
}

// RemovePostingGroup removes a group that nothing uses.
func RemovePostingGroup(s *access.Session, companyID, id int32) error {
	row, err := queries(s).DeletePostingGroup(s.Context(), financedb.DeletePostingGroupParams{CompanyID: companyID, GroupID: id})
	if err != nil {
		return explainRemoval(err, "group", map[string]string{"account_rules_group": "An account rule uses this group. Change that rule first."})
	}
	return recordSub(s, companyID, "posting_group.removed", row.SubType, row.Name)
}

// AddSubAccount adds a customer, supplier, bank account or other account with a type.
func AddSubAccount(s *access.Session, companyID int32, a SubAccount) error {
	return saveSubAccount(s, companyID, 0, a)
}

// ChangeSubAccount changes one. Its type always stays, and its group once something is posted.
func ChangeSubAccount(s *access.Session, companyID, id int32, a SubAccount) error {
	return saveSubAccount(s, companyID, id, a)
}

func saveSubAccount(s *access.Session, companyID, id int32, a SubAccount) error {
	code, name, err := cleanCodeAndName(a.Code, a.Name)
	if err != nil {
		return err
	}
	kind, ok := findSubType(a.Type)
	if !ok {
		return errNoSubType
	}
	what := strings.ToLower(kind.Name)
	if a.TaxGroupID != nil && !kind.Taxed {
		return access.Refuse(access.Invalid, "A %s has no tax group.", what)
	}
	q, action := queries(s), "sub_account.added"
	if id == 0 {
		err = q.AddSubAccount(s.Context(), financedb.AddSubAccountParams{CompanyID: companyID, SubType: a.Type, GroupID: a.GroupID, Code: code, Name: name, IsActive: a.Active, TaxGroupID: a.TaxGroupID})
	} else {
		action = "sub_account.changed"
		var changed int64
		changed, err = q.UpdateSubAccount(s.Context(), financedb.UpdateSubAccountParams{CompanyID: companyID, SubAccountID: id, SubType: a.Type, GroupID: a.GroupID, Code: code, Name: name, IsActive: a.Active, TaxGroupID: a.TaxGroupID})
		if err == nil && changed == 0 {
			return access.Refuse(access.NotFound, "This %s does not exist.", what)
		}
	}
	if err != nil {
		return explain(err, map[string]string{
			"sub_accounts_code":      "Another " + what + " has this code.",
			"sub_accounts_group":     "Choose a group.",
			"sub_accounts_tax_group": "Choose a tax group of customers and suppliers.",
			"sub_accounts_posted":    "This " + what + " has postings, so the group cannot change.",
		})
	}
	state := ""
	if !a.Active {
		state = ", switched off"
	}
	return recordSub(s, companyID, action, a.Type, code+" "+name+state)
}

// RemoveSubAccount removes one that nothing uses.
func RemoveSubAccount(s *access.Session, companyID, id int32) error {
	row, err := queries(s).DeleteSubAccount(s.Context(), financedb.DeleteSubAccountParams{CompanyID: companyID, SubAccountID: id})
	if err != nil {
		return explainRemoval(err, "account", map[string]string{"gl_entries_sub_account": "This one has postings, so it cannot be removed. Switch it off instead."})
	}
	return recordSub(s, companyID, "sub_account.removed", row.SubType, row.Code+" "+row.Name)
}

func recordSub(s *access.Session, companyID int32, action, subType, what string) error {
	company, err := queries(s).GetCompanyCode(s.Context(), companyID)
	if err != nil {
		return err
	}
	kind, _ := findSubType(subType)
	return s.Record(action, "%s: %s %s", company, strings.ToLower(kind.Name), what)
}

// lineAccount is what a typed line posts to.
type lineAccount struct {
	id       int32
	currency *string // empty: the company's
}

// lineAccounts finds the account of each typed line, by its type and number.
func lineAccounts(s *access.Session, companyID int32, lines []JournalLine) (map[subKey]lineAccount, error) {
	found := map[subKey]lineAccount{}
	accounts, err := Accounts(s, companyID)
	if err != nil {
		return nil, err
	}
	for _, a := range accounts {
		found[subKey{"", a.ID}] = lineAccount{a.ID, a.Currency}
	}
	wanted := []int32{}
	for _, l := range lines {
		if l.Type != "" {
			wanted = append(wanted, l.AccountID)
		}
	}
	if len(wanted) == 0 {
		return found, nil
	}
	rows, err := queries(s).FindSubAccounts(s.Context(), financedb.FindSubAccountsParams{CompanyID: companyID, SubAccountIds: wanted})
	for _, r := range rows {
		found[subKey{r.SubType, r.SubAccountID}] = lineAccount{r.SubAccountID, r.Currency}
	}
	return found, err
}

// subKey is how a typed line names its account. The type is empty for a ledger account.
type subKey struct {
	subType string
	id      int32
}

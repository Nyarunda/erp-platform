package finance

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/nyarunda/erp-platform/internal/access"
	"github.com/nyarunda/erp-platform/internal/finance/financedb"
)

// DocumentType is a kind of document that posts. The posting service knows none of them, so a module
// or an industry app only has to register its own.
type DocumentType struct {
	Code string `json:"code"` // such as sales_invoice, also the source type of its postings
	Name string `json:"name"`
	// The others are empty for a document that names its accounts itself, such as a journal.
	Party  string `json:"party"`  // the type of account it is for, such as customer
	Side   string `json:"side"`   // sales or purchases
	Role   string `json:"role"`   // what its lines are, such as income
	Credit bool   `json:"credit"` // takes back what the document without it does
}

var documentTypes = []DocumentType{
	{Code: journalKind, Name: "Journal"},
	{"sales_invoice", "Sales invoice", "customer", sales, "income", false},
	{"sales_credit_note", "Sales credit note", "customer", sales, "income", true},
	{"purchase_invoice", "Purchase invoice", "supplier", purchases, "cost", false},
	{"purchase_credit_note", "Purchase credit note", "supplier", purchases, "cost", true},
}

// RegisterDocumentType adds a kind of document. A module calls it when the program starts.
func RegisterDocumentType(t DocumentType) { documentTypes = append(documentTypes, t) }

func findDocumentType(code string) (DocumentType, bool) {
	i := slices.IndexFunc(documentTypes, func(t DocumentType) bool { return t.Code == code })
	if i < 0 {
		return DocumentType{}, false
	}
	return documentTypes[i], true
}

// LineRole is what a line of a document is for. Rules choose one account for each.
type LineRole struct {
	Code  string   `json:"code"`
	Name  string   `json:"name"`
	Party string   `json:"party"`
	Kinds []string `json:"kinds"` // of the accounts that fit
}

var lineRoles = []LineRole{
	{"income", "Income", "customer", []string{"income", "liability"}}, // a liability for income that is not earned yet
	{"cost", "Cost", "supplier", []string{"expense", "asset"}},
}

// RegisterLineRole adds a role. A module calls it when the program starts.
func RegisterLineRole(r LineRole) { lineRoles = append(lineRoles, r) }

func findLineRole(code string) (LineRole, bool) {
	i := slices.IndexFunc(lineRoles, func(r LineRole) bool { return r.Code == code })
	if i < 0 {
		return LineRole{}, false
	}
	return lineRoles[i], true
}

// AccountRule says which account a line role uses. Each empty condition fits everything.
type AccountRule struct {
	ID         int32   `json:"id"`
	Role       string  `json:"role"`
	Document   *string `json:"document"`
	GroupID    *int32  `json:"groupId"`    // of customers or suppliers
	CategoryID *int32  `json:"categoryId"` // of goods and services
	ValueID    *int32  `json:"valueId"`    // of a dimension, with everything inside it
	Priority   int16   `json:"priority"`
	AccountID  int32   `json:"accountId"`
}

// AccountRules is what the page for account rules shows.
type AccountRules struct {
	Documents []DocumentType `json:"documents"`
	Roles     []LineRole     `json:"roles"`
	Rules     []AccountRule  `json:"rules"`
}

// ReadAccountRules returns the account rules of a company, and what they can name.
func ReadAccountRules(s *access.Session, companyID int32) (AccountRules, error) {
	rules, err := listAccountRules(s, &companyID)
	return AccountRules{documentTypes, lineRoles, append([]AccountRule{}, rules[companyID]...)}, err
}

// listAccountRules returns the rules of one company, or of all.
func listAccountRules(s *access.Session, companyID *int32) (map[int32][]AccountRule, error) {
	rows, err := queries(s).ListAccountRules(s.Context(), companyID)
	out := map[int32][]AccountRule{}
	for _, r := range rows {
		out[r.CompanyID] = append(out[r.CompanyID], AccountRule{r.RuleID, r.Role, r.Document, r.GroupID, r.ItemCategoryID, r.ValueID, r.Priority, r.AccountID})
	}
	return out, err
}

// A rule wins by the number of its conditions, then by its priority, then by how deep its dimension
// value is. That is one fixed order, so rules can never beat each other in a circle. Two rules tie
// when a document can fit both and they have equal conditions and priority. The only exception is two
// values of one dimension: a line has one of them, so either nothing fits both, or one is inside the
// other. Moving a value in its tree can therefore never make a tie.

// tree finds the place of a dimension value.
type tree map[int32]financedb.ListValuesRow

// within reports whether a value is another one, or somewhere inside it.
func (t tree) within(id, top int32) bool {
	for at := &id; at != nil; at = t[*at].ParentID {
		if *at == top {
			return true
		}
	}
	return false
}

func (t tree) depth(id *int32) (steps int) {
	for ; id != nil; id = t[*id].ParentID {
		steps++
	}
	return steps
}

func count(conditions ...bool) (n int) {
	for _, c := range conditions {
		if c {
			n++
		}
	}
	return n
}

// meet reports whether something can fit two conditions at once.
func meet[T comparable](a, b *T) bool { return a == nil || b == nil || *a == *b }

func fits[T comparable](condition, given *T) bool {
	return condition == nil || (given != nil && *condition == *given)
}

func (r AccountRule) conditions() int {
	return count(r.Document != nil, r.GroupID != nil, r.CategoryID != nil, r.ValueID != nil)
}

func (r AccountRule) ties(o AccountRule, values tree) bool {
	if r.Role != o.Role || r.conditions() != o.conditions() || r.Priority != o.Priority ||
		!meet(r.Document, o.Document) || !meet(r.GroupID, o.GroupID) || !meet(r.CategoryID, o.CategoryID) {
		return false
	}
	if r.ValueID == nil || o.ValueID == nil || values[*r.ValueID].DimensionID != values[*o.ValueID].DimensionID {
		return true
	}
	return *r.ValueID == *o.ValueID // two values of one dimension fit nothing together, or one is deeper
}

func (r AccountRule) before(o AccountRule, values tree) int {
	return cmp.Or(cmp.Compare(o.conditions(), r.conditions()), cmp.Compare(o.Priority, r.Priority), cmp.Compare(values.depth(o.ValueID), values.depth(r.ValueID)))
}

func (r TaxRule) conditions() int { return count(r.PartyGroupID != nil, r.ItemGroupID != nil) }

func (r TaxRule) ties(o TaxRule) bool {
	return r.Side == o.Side && r.conditions() == o.conditions() && r.Priority == o.Priority &&
		meet(r.PartyGroupID, o.PartyGroupID) && meet(r.ItemGroupID, o.ItemGroupID)
}

func (r TaxRule) before(o TaxRule) int {
	return cmp.Or(cmp.Compare(o.conditions(), r.conditions()), cmp.Compare(o.Priority, r.Priority))
}

// accountCase is a line for which an account is needed.
type accountCase struct {
	role, document string
	groupID        int32
	categoryID     *int32
	valueIDs       []int32
}

// chooseAccount returns the rule that wins, and one that ties with it if there is any. Without a rule
// that fits, it returns nothing.
func chooseAccount(rules []AccountRule, values tree, c accountCase) (won, tied *AccountRule) {
	fitting := []AccountRule{}
	for _, r := range rules {
		if r.Role == c.role && fits(r.Document, &c.document) && fits(r.GroupID, &c.groupID) && fits(r.CategoryID, c.categoryID) &&
			(r.ValueID == nil || slices.ContainsFunc(c.valueIDs, func(v int32) bool { return values.within(v, *r.ValueID) })) {
			fitting = append(fitting, r)
		}
	}
	if len(fitting) == 0 {
		return nil, nil
	}
	slices.SortStableFunc(fitting, func(a, b AccountRule) int { return a.before(b, values) })
	for i := range fitting[1:] {
		if other := &fitting[i+1]; fitting[0].ties(*other, values) {
			return &fitting[0], other
		}
	}
	return &fitting[0], nil
}

// chooseTax does the same for the tax. some says whether there are rules for this side at all.
func chooseTax(rules []TaxRule, side string, party, item *int32) (won, tied *TaxRule, some bool) {
	fitting := []TaxRule{}
	for _, r := range rules {
		if r.Side != side {
			continue
		}
		some = true
		if fits(r.PartyGroupID, party) && fits(r.ItemGroupID, item) {
			fitting = append(fitting, r)
		}
	}
	if len(fitting) == 0 {
		return nil, nil, some
	}
	slices.SortStableFunc(fitting, TaxRule.before)
	if len(fitting) > 1 && fitting[0].ties(fitting[1]) {
		return &fitting[0], &fitting[1], some
	}
	return &fitting[0], nil, some
}

var errNoRule = access.Refuse(access.NotFound, "This rule does not exist.")

func checkPriority(p int16) error {
	if p < 0 || p > 99 {
		return access.Refuse(access.Invalid, "The priority is a number from 0 to 99.")
	}
	return nil
}

func refuseTie(other string) error {
	return access.Refuse(access.Invalid, "This rule ties with another one: %s. A document could fit both, and nothing says which one counts. Give one of them a higher priority, or another condition.", other)
}

// book is the whole setup that chooses the accounts and tax of a document.
type book struct {
	names
	subs    SubAccounts
	items   ItemSetup
	values  tree
	kinds   map[int32]string // of the account categories
	tax     TaxSetup
	account []AccountRule
}

func readBook(s *access.Session, companyID int32) (b book, err error) {
	if b.names, err = readNames(s, companyID); err != nil {
		return b, err
	}
	if b.subs, err = ReadSubAccounts(s, companyID); err != nil {
		return b, err
	}
	if b.items, err = ReadItemSetup(s); err != nil {
		return b, err
	}
	if b.tax, err = ReadTaxSetup(s, companyID); err != nil {
		return b, err
	}
	rules, err := listAccountRules(s, &companyID)
	if err != nil {
		return b, err
	}
	b.account = rules[companyID]
	categories, err := Categories(s)
	if err != nil {
		return b, err
	}
	b.kinds = map[int32]string{}
	for _, c := range categories {
		b.kinds[c.ID] = c.Kind
	}
	values, err := queries(s).ListValues(s.Context())
	b.values = tree{}
	for _, v := range values {
		b.values[v.ValueID] = v
	}
	return b, err
}

func (b book) taxGroup(id int32) string {
	for _, g := range b.items.TaxGroups {
		if g.ID == id {
			return g.Name
		}
	}
	return ""
}

func (b book) group(id int32) PostingGroup {
	for _, g := range b.subs.Groups {
		if g.ID == id {
			return g
		}
	}
	return PostingGroup{}
}

func (b book) category(id int32) *ItemCategory {
	for i := range b.items.Categories {
		if b.items.Categories[i].ID == id {
			return &b.items.Categories[i]
		}
	}
	return nil
}

func withPriority(conditions []string, priority int16) string {
	if len(conditions) == 0 {
		conditions = []string{"everything"}
	}
	text := strings.Join(conditions, ", ")
	if priority > 0 {
		text += fmt.Sprintf(", priority %d", priority)
	}
	return text
}

// accountRule writes a rule in words, such as "Income of Repairs goes to 4010 Workshop".
func (b book) accountRule(r AccountRule) string {
	conditions := []string{}
	if r.Document != nil {
		document, _ := findDocumentType(*r.Document)
		conditions = append(conditions, document.Name)
	}
	if r.GroupID != nil {
		conditions = append(conditions, b.group(*r.GroupID).Name)
	}
	if r.CategoryID != nil {
		if c := b.category(*r.CategoryID); c != nil {
			conditions = append(conditions, c.Name)
		}
	}
	if r.ValueID != nil {
		conditions = append(conditions, b.values[*r.ValueID].Name)
	}
	role, _ := findLineRole(r.Role)
	account := b.accounts[r.AccountID]
	return fmt.Sprintf("%s for %s goes to %s %s", role.Name, withPriority(conditions, r.Priority), account.Code, account.Name)
}

// taxRule writes a rule in words, such as "Tax on sales for Export: VAT0".
func (b book) taxRule(r TaxRule) string {
	conditions := []string{}
	if r.PartyGroupID != nil {
		conditions = append(conditions, b.taxGroup(*r.PartyGroupID))
	}
	if r.ItemGroupID != nil {
		conditions = append(conditions, b.taxGroup(*r.ItemGroupID))
	}
	code := "no tax"
	if r.TaxCodeID != nil {
		if c := b.tax.code(*r.TaxCodeID); c != nil {
			code = c.Code
		}
	}
	return fmt.Sprintf("Tax on %s for %s: %s", r.Side, withPriority(conditions, r.Priority), code)
}

// AddAccountRule adds a rule, unless it ties with another one.
func AddAccountRule(s *access.Session, companyID int32, r AccountRule) error {
	return saveAccountRule(s, companyID, 0, r)
}

// ChangeAccountRule changes a rule, unless it then ties with another one.
func ChangeAccountRule(s *access.Session, companyID, id int32, r AccountRule) error {
	return saveAccountRule(s, companyID, id, r)
}

func saveAccountRule(s *access.Session, companyID, id int32, r AccountRule) error {
	b, err := readBook(s, companyID)
	if err != nil {
		return err
	}
	if err := b.check(s, r); err != nil {
		return err
	}
	r.ID = id
	for _, other := range b.account {
		if other.ID != id && other.ties(r, b.values) {
			return refuseTie(b.accountRule(other))
		}
	}
	q, action := queries(s), "account_rule.added"
	if id == 0 {
		_, err = q.AddAccountRule(s.Context(), financedb.AddAccountRuleParams{CompanyID: companyID, Role: r.Role, Document: r.Document, GroupID: r.GroupID,
			ItemCategoryID: r.CategoryID, ValueID: r.ValueID, Priority: r.Priority, AccountID: r.AccountID})
	} else {
		action = "account_rule.changed"
		var changed int64
		changed, err = q.UpdateAccountRule(s.Context(), financedb.UpdateAccountRuleParams{CompanyID: companyID, RuleID: id, Role: r.Role, Document: r.Document, GroupID: r.GroupID,
			ItemCategoryID: r.CategoryID, ValueID: r.ValueID, Priority: r.Priority, AccountID: r.AccountID})
		if err == nil && changed == 0 {
			return errNoRule
		}
	}
	if err != nil {
		return err
	}
	return recordFor(s, companyID, action, b.accountRule(r))
}

// check refuses a rule that names something it cannot use.
func (b book) check(s *access.Session, r AccountRule) error {
	role, ok := findLineRole(r.Role)
	if !ok {
		return access.Refuse(access.Invalid, "Choose what the rule is for.")
	}
	if err := checkPriority(r.Priority); err != nil {
		return err
	}
	if r.Document != nil {
		if document, ok := findDocumentType(*r.Document); !ok || document.Role != r.Role {
			return access.Refuse(access.Invalid, "Choose a kind of document that has lines for %s.", strings.ToLower(role.Name))
		}
	}
	if r.GroupID != nil && b.group(*r.GroupID).Type != role.Party {
		kind, _ := findSubType(role.Party)
		return access.Refuse(access.Invalid, "Choose a group of %s.", strings.ToLower(kind.Plural))
	}
	if r.CategoryID != nil && b.category(*r.CategoryID) == nil {
		return access.Refuse(access.Invalid, "Choose a category of goods and services.")
	}
	if r.ValueID != nil {
		value, ok := b.values[*r.ValueID]
		dimensions, err := queries(s).ListDimensions(s.Context())
		if err != nil {
			return err
		}
		if !ok || !slices.ContainsFunc(dimensions, func(d financedb.ListDimensionsRow) bool {
			return d.DimensionID == value.DimensionID && slices.Contains(d.CompanyIds, b.company.ID)
		}) {
			return access.Refuse(access.Invalid, "Choose a value of a dimension that this company uses.")
		}
	}
	a, ok := b.accounts[r.AccountID]
	if !ok || a.Group || a.Control || a.KeptFor != "" || !a.Active || a.Type == "tax" || (a.Currency != nil && *a.Currency != b.company.Currency) || !slices.Contains(role.Kinds, b.kinds[a.CategoryID]) {
		return access.Refuse(access.Invalid, "Choose an account for %s that is switched on and in the company's currency. It cannot be a group, a tax account, a control account, or one that is kept for customers, suppliers or bank accounts.", strings.ToLower(role.Name))
	}
	return nil
}

// RemoveAccountRule removes a rule.
func RemoveAccountRule(s *access.Session, companyID, id int32) error {
	b, err := readBook(s, companyID)
	if err != nil {
		return err
	}
	row, err := queries(s).DeleteAccountRule(s.Context(), financedb.DeleteAccountRuleParams{CompanyID: companyID, RuleID: id})
	if err != nil {
		return explainRemoval(err, "rule", nil)
	}
	return recordFor(s, companyID, "account_rule.removed",
		b.accountRule(AccountRule{id, row.Role, row.Document, row.GroupID, row.ItemCategoryID, row.ValueID, row.Priority, row.AccountID}))
}

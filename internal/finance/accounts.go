// Package finance holds the finance setup: account categories, accounts, dimensions, fiscal years and periods.
// It also holds the posting service, its rules and journals.
package finance

import (
	"cmp"
	"errors"
	"regexp"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/text/currency"

	"github.com/nyarunda/erp-platform/internal/access"
	"github.com/nyarunda/erp-platform/internal/finance/financedb"
)

// Category groups accounts for statements, for the whole organisation.
type Category struct {
	ID            int32   `json:"id"`
	Code          string  `json:"code"`
	Name          string  `json:"name"`
	ParentID      *int32  `json:"parentId"`
	Kind          string  `json:"kind"`
	CashFlowClass *string `json:"cashFlowClass"`
	IFRS18Class   *string `json:"ifrs18Class"`
}

var (
	kinds           = []string{"asset", "liability", "equity", "income", "expense"}
	cashFlowClasses = []string{"cash", "operating", "investing", "financing"}
	ifrs18Classes   = []string{"operating", "investing", "financing", "income_tax", "discontinued"}
)

// Categories lists the account categories.
func Categories(s *access.Session) ([]Category, error) {
	rows, err := queries(s).ListCategories(s.Context())
	if err != nil {
		return nil, err
	}
	list := []Category{}
	for _, c := range rows {
		list = append(list, Category{c.CategoryID, c.Code, c.Name, c.ParentID, c.Kind, c.CashFlowClass, c.Ifrs18Class})
	}
	return list, nil
}

// AddCategory adds a category.
func AddCategory(s *access.Session, c Category) error { return saveCategory(s, 0, c) }

// ChangeCategory changes a category.
func ChangeCategory(s *access.Session, id int32, c Category) error { return saveCategory(s, id, c) }

func saveCategory(s *access.Session, id int32, c Category) error {
	code, name, err := cleanCodeAndName(c.Code, c.Name)
	if err != nil {
		return err
	}
	if !slices.Contains(kinds, c.Kind) {
		return access.Refuse(access.Invalid, "Choose what kind of category this is.")
	}
	if c.CashFlowClass != nil && !slices.Contains(cashFlowClasses, *c.CashFlowClass) {
		return access.Refuse(access.Invalid, "This cash flow class does not exist.")
	}
	if c.IFRS18Class != nil && !slices.Contains(ifrs18Classes, *c.IFRS18Class) {
		return access.Refuse(access.Invalid, "This IFRS 18 class does not exist.")
	}
	q, action := queries(s), "category.added"
	if id == 0 {
		err = q.AddCategory(s.Context(), financedb.AddCategoryParams{Code: code, Name: name, ParentID: c.ParentID,
			Kind: c.Kind, CashFlowClass: c.CashFlowClass, Ifrs18Class: c.IFRS18Class})
	} else {
		action = "category.changed"
		list, errList := Categories(s)
		if errList != nil {
			return errList
		}
		parents := map[int32]*int32{}
		for _, one := range list {
			parents[one.ID] = one.ParentID
		}
		if err := checkMove(parents, id, c.ParentID, "category"); err != nil {
			return err
		}
		_, err = q.UpdateCategory(s.Context(), financedb.UpdateCategoryParams{Code: code, Name: name, ParentID: c.ParentID,
			Kind: c.Kind, CashFlowClass: c.CashFlowClass, Ifrs18Class: c.IFRS18Class, CategoryID: id})
	}
	if err != nil {
		return explain(err, map[string]string{
			"account_categories_tenant_id_code_key": "Another category has this code.",
			"account_categories_parent":             "A category and everything inside it must be of the same kind, such as asset.",
			"accounts_category":                     "Some accounts use this category, so its kind cannot change.",
			"account_categories_ifrs18":             "Only income and expense categories have an IFRS 18 class.",
		})
	}
	return s.Record(action, "%s %s, %s", code, name, c.Kind)
}

// RemoveCategory removes a category that nothing uses.
func RemoveCategory(s *access.Session, id int32) error {
	row, err := queries(s).DeleteCategory(s.Context(), id)
	if err != nil {
		return explainRemoval(err, "category", map[string]string{
			"account_categories_parent":  "There are other categories inside this one. Move or remove them first.",
			"accounts_category":          "Some accounts use this category. Give them another one first.",
			"report_categories_category": "A statement uses this category, so it stays. An older version of a statement counts too.",
		})
	}
	return s.Record("category.removed", "%s %s", row.Code, row.Name)
}

// Account is one line in a company's chart of accounts. A group only holds other accounts.
type Account struct {
	ID         int32   `json:"id"`
	Code       string  `json:"code"`
	Name       string  `json:"name"`
	ParentID   *int32  `json:"parentId"`
	Group      bool    `json:"group"`
	CategoryID int32   `json:"categoryId"`
	Type       string  `json:"type"`
	Currency   *string `json:"currency"` // empty: the company's
	Active     bool    `json:"active"`
	Control    bool    `json:"control"` // follows from the type; ignored when saving
	// KeptFor is the type that every line must name, such as customer, when a group uses this account.
	KeptFor string `json:"keptFor"`
}

var accountTypes = []string{"general", "bank", "cash", "receivable", "payable", "inventory",
	"received_not_invoiced", "fixed_asset", "accumulated_depreciation", "tax"}

const usedForTax = "A tax code uses this account. Change the tax code first."

// Accounts lists the accounts of a company.
func Accounts(s *access.Session, companyID int32) ([]Account, error) {
	rows, err := queries(s).ListAccounts(s.Context(), companyID)
	if err != nil {
		return nil, err
	}
	list := []Account{}
	for _, a := range rows {
		list = append(list, Account{a.AccountID, a.Code, a.Name, a.ParentID, a.IsGroup, a.CategoryID, a.AccountType, a.Currency, a.IsActive, a.IsControl, a.KeptFor})
	}
	return list, nil
}

// AddAccount adds an account to a company.
func AddAccount(s *access.Session, companyID int32, a Account) error {
	return saveAccount(s, companyID, 0, a)
}

// ChangeAccount changes an account of a company.
func ChangeAccount(s *access.Session, companyID, id int32, a Account) error {
	return saveAccount(s, companyID, id, a)
}

func saveAccount(s *access.Session, companyID, id int32, a Account) error {
	code, name, err := cleanCodeAndName(a.Code, a.Name)
	if err != nil {
		return err
	}
	if a.Currency != nil {
		text := strings.ToUpper(strings.TrimSpace(*a.Currency))
		if _, err := currency.ParseISO(text); err != nil {
			return access.Refuse(access.Invalid, "Use a three-letter currency code, such as KES, or leave it empty.")
		}
		a.Currency = &text
	}
	if !slices.Contains(accountTypes, a.Type) {
		return access.Refuse(access.Invalid, "This account type does not exist.")
	}
	q, action := queries(s), "account.added"
	var saved int64
	if id == 0 {
		saved, err = q.AddAccount(s.Context(), financedb.AddAccountParams{CompanyID: companyID, Code: code, Name: name, ParentID: a.ParentID,
			IsGroup: a.Group, CategoryID: a.CategoryID, AccountType: a.Type, Currency: a.Currency, IsActive: a.Active})
	} else {
		action = "account.changed"
		list, errList := Accounts(s, companyID)
		if errList != nil {
			return errList
		}
		parents := map[int32]*int32{}
		for _, one := range list {
			parents[one.ID] = one.ParentID
		}
		if err := checkMove(parents, id, a.ParentID, "account"); err != nil {
			return err
		}
		saved, err = q.UpdateAccount(s.Context(), financedb.UpdateAccountParams{CompanyID: companyID, AccountID: id, Code: code, Name: name, ParentID: a.ParentID,
			IsGroup: a.Group, CategoryID: a.CategoryID, AccountType: a.Type, Currency: a.Currency, IsActive: a.Active})
	}
	if err != nil {
		return explain(err, map[string]string{
			"accounts_tenant_id_company_id_code_key": "Another account of this company has this code.",
			"accounts_parent":                        "Only a group can hold other accounts, and all of them must be of the same kind, such as asset.",
			"accounts_type":                          "This account type does not fit the kind of the category. A receivable account, for example, needs an asset category.",
			"accounts_posted":                        "This account has posted entries, so its category, type, currency and group setting cannot change.",
			"posting_groups_account":                 "A group of customers, suppliers or bank accounts uses this account, so its type cannot change.",
			"tax_codes_output_account":               usedForTax,
			"tax_codes_input_account":                usedForTax,
			"account_rules_account":                  "An account rule uses this account, so it cannot become a group.",
			"accounts_group":                         "A group has no type or currency of its own and cannot be switched off.",
		})
	}
	if saved == 0 {
		return access.Refuse(access.Invalid, "Choose a category for this account.")
	}
	company, err := q.GetCompanyCode(s.Context(), companyID)
	if err != nil {
		return err
	}
	state := ""
	if !a.Active {
		state = ", switched off"
	}
	return s.Record(action, "%s: %s %s%s", company, code, name, state)
}

// RemoveAccount removes an account that nothing uses.
func RemoveAccount(s *access.Session, companyID, id int32) error {
	q := queries(s)
	row, err := q.DeleteAccount(s.Context(), financedb.DeleteAccountParams{CompanyID: companyID, AccountID: id})
	if err != nil {
		return explainRemoval(err, "account", map[string]string{
			"accounts_parent":          "There are other accounts in this group. Move or remove them first.",
			"account_rules_account":    "An account rule uses this account. Change that rule first.",
			"tax_codes_output_account": usedForTax,
			"tax_codes_input_account":  usedForTax,
		})
	}
	company, err := q.GetCompanyCode(s.Context(), companyID)
	if err != nil {
		return err
	}
	return s.Record("account.removed", "%s: %s %s", company, row.Code, row.Name)
}

func queries(s *access.Session) *financedb.Queries { return financedb.New(s.Tx()) }

var codeFormat = regexp.MustCompile(`^[A-Z0-9][A-Z0-9.-]{0,19}$`)

func cleanCodeAndName(code, name string) (string, string, error) {
	code = strings.ToUpper(strings.TrimSpace(code))
	if !codeFormat.MatchString(code) {
		return "", "", access.Refuse(access.Invalid, "Use a code of up to 20 letters, digits, points and hyphens.")
	}
	name, err := access.CleanName(name)
	return code, name, err
}

// checkMove refuses a row that does not exist and a move that would put a row inside itself.
// parents holds the row above each row of the tree.
func checkMove(parents map[int32]*int32, id int32, to *int32, what string) error {
	if _, ok := parents[id]; !ok {
		return access.Refuse(access.NotFound, "This %s does not exist.", what)
	}
	for ; to != nil; to = parents[*to] {
		if *to == id {
			return access.Refuse(access.Invalid, "This %s cannot be moved inside itself.", what)
		}
	}
	return nil
}

// explain turns a database rule that was broken into its message for the user.
func explain(err error, messages map[string]string) error {
	broken, ok := errors.AsType[*pgconn.PgError](err)
	if !ok || messages[broken.ConstraintName] == "" {
		return err
	}
	return access.Refuse(access.Invalid, "%s", messages[broken.ConstraintName])
}

// explainRemoval also covers a row that is gone, or that something else still refers to.
func explainRemoval(err error, what string, messages map[string]string) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return access.Refuse(access.NotFound, "This %s does not exist.", what)
	}
	const foreignKeyViolation = "23503"
	if broken, ok := errors.AsType[*pgconn.PgError](err); ok && broken.Code == foreignKeyViolation {
		return access.Refuse(access.Invalid, "%s", cmp.Or(messages[broken.ConstraintName], "This "+what+" is in use, so it cannot be removed."))
	}
	return err
}

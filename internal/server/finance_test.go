package server

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/nyarunda/erp-platform/internal/access"
	"github.com/nyarunda/erp-platform/internal/finance"
)

// save sends a change that has to succeed.
func (b *browser) save(method, address string, in any) {
	b.t.Helper()
	var refused struct{ Error string }
	if status := b.send(method, address, in, nil); status != 204 {
		b.send(method, address, in, &refused)
		b.t.Fatalf("%s %s: %d %s", method, address, status, refused.Error)
	}
}

// refused sends a change that must be refused with this text.
func (b *browser) refused(method, address string, in any, status int, text string) {
	b.t.Helper()
	var answer struct{ Error string }
	if got := b.send(method, address, in, &answer); got != status || !strings.Contains(answer.Error, text) {
		b.t.Errorf("%s %s: got %d %q, want %d with %q", method, address, got, answer.Error, status, text)
	}
}

func list[T any](b *browser, address string) (out []T) {
	b.t.Helper()
	if status := b.send("GET", address, nil, &out); status != 200 {
		b.t.Fatalf("GET %s: %d", address, status)
	}
	return out
}

func (b *browser) company(code string) int32 {
	b.t.Helper()
	b.save("POST", "/api/companies", access.Company{Code: code, Name: "Company " + code, Currency: "KES"})
	all := list[access.Company](b, "/api/companies")
	return all[slices.IndexFunc(all, func(c access.Company) bool { return c.Code == code })].ID
}

func (b *browser) category(c finance.Category) int32 {
	b.t.Helper()
	b.save("POST", "/api/categories", c)
	all := list[finance.Category](b, "/api/categories")
	return all[slices.IndexFunc(all, func(o finance.Category) bool { return o.Code == c.Code })].ID
}

func (b *browser) account(company int32, a finance.Account) finance.Account {
	b.t.Helper()
	address := fmt.Sprintf("/api/companies/%d/accounts", company)
	b.save("POST", address, a)
	all := list[finance.Account](b, address)
	return all[slices.IndexFunc(all, func(o finance.Account) bool { return o.Code == a.Code })]
}

func (b *browser) dimension(code string) finance.Dimension {
	b.t.Helper()
	all := list[finance.Dimension](b, "/api/dimensions")
	return all[slices.IndexFunc(all, func(d finance.Dimension) bool { return d.Code == code })]
}

func (b *browser) value(dimension string, v finance.Value) finance.Value {
	b.t.Helper()
	v.DimensionID, v.Active = b.dimension(dimension).ID, true
	b.save("POST", "/api/dimension-values", v)
	all := b.dimension(dimension).Values
	return all[slices.IndexFunc(all, func(o finance.Value) bool { return o.Code == v.Code })]
}

// colleague adds a user with one new role and signs them in.
func (b *browser) colleague(name string, company, value *int32, permissions ...access.Permission) *browser {
	b.t.Helper()
	role := access.Role{Name: "Role of " + name}
	for _, p := range permissions {
		role.Permissions = append(role.Permissions, string(p))
	}
	b.save("POST", "/api/roles", role)
	roles := list[access.Role](b, "/api/roles")
	id := roles[slices.IndexFunc(roles, func(r access.Role) bool { return r.Name == role.Name })].ID
	var added setupLink
	in := access.User{Name: name, Email: name + "@alpha.example", Roles: []access.Assignment{{RoleID: id, CompanyID: company, ValueID: value}}}
	if status := b.send("POST", "/api/users", in, &added); status != 200 {
		b.t.Fatalf("add %s: %d", name, status)
	}
	other := &browser{t: b.t, server: b.server, urls: b.urls, users: b.users}
	other.setUp(added.Token)
	return other
}

func codes(values []finance.Value) (out []string) {
	for _, v := range values {
		out = append(out, v.Code)
	}
	return out
}

func (b *browser) recorded(actions ...string) {
	b.t.Helper()
	for _, action := range actions {
		if !slices.ContainsFunc(list[access.Activity](b, "/api/activity"), func(a access.Activity) bool { return a.Action == action && a.Detail != "" }) {
			b.t.Errorf("%s is not in the activity records", action)
		}
	}
}

func TestAccountsAndCategories(t *testing.T) {
	admin, link := start(t)
	admin.setUp(link)
	one := admin.company("ONE")
	anna := admin.colleague("anna", nil, nil, access.ManageAccounts, access.ManageDimensions)

	cash := "cash"
	assets := anna.category(finance.Category{Code: "ASSETS", Name: "Assets", Kind: "asset"})
	bank := anna.category(finance.Category{Code: "CASH", Name: "Cash and bank", Kind: "asset", ParentID: &assets, CashFlowClass: &cash})
	usd := " usd "
	first := anna.account(one, finance.Account{Code: "1000", Name: "Current", Group: true, CategoryID: assets, Type: "general", Active: true})
	second := anna.account(one, finance.Account{Code: "1500", Name: "Other", Group: true, CategoryID: assets, Type: "general", Active: true})
	main := anna.account(one, finance.Account{Code: "1010", Name: "Main bank", ParentID: &first.ID, CategoryID: bank, Type: "bank", Currency: &usd, Active: true})
	if main.Currency == nil || *main.Currency != "USD" || main.Control || *main.ParentID != first.ID {
		t.Errorf("got %+v", main)
	}
	if debtors := anna.account(one, finance.Account{Code: "1100", Name: "Customers", CategoryID: assets, Type: "receivable", Active: true}); !debtors.Control {
		t.Error("a receivable account must be a control account")
	}

	main.ParentID, main.Active = &second.ID, false
	address := fmt.Sprintf("/api/companies/%d/accounts/", one)
	anna.save("PUT", fmt.Sprint(address, main.ID), main)
	all := list[finance.Account](anna, fmt.Sprintf("/api/companies/%d/accounts", one))
	moved := all[slices.IndexFunc(all, func(a finance.Account) bool { return a.ID == main.ID })]
	if *moved.ParentID != second.ID || moved.Active {
		t.Errorf("after the move: %+v", moved)
	}
	anna.save("DELETE", fmt.Sprint(address, first.ID), nil)
	anna.save("PUT", fmt.Sprint("/api/categories/", bank), finance.Category{Code: "BANK", Name: "Bank", Kind: "asset"})
	spare := anna.category(finance.Category{Code: "SPARE", Name: "Spare", Kind: "income"})
	anna.save("DELETE", fmt.Sprint("/api/categories/", spare), nil)
	admin.recorded("category.added", "category.changed", "category.removed", "account.added", "account.changed", "account.removed")
}

func TestWrongAccountsAreRefused(t *testing.T) {
	admin, link := start(t)
	admin.setUp(link)
	one, two := admin.company("ONE"), admin.company("TWO")
	assets := admin.category(finance.Category{Code: "ASSETS", Name: "Assets", Kind: "asset"})
	cash := admin.category(finance.Category{Code: "CASH", Name: "Cash", Kind: "asset", ParentID: &assets})
	sales := admin.category(finance.Category{Code: "SALES", Name: "Sales", Kind: "income"})
	group := admin.account(one, finance.Account{Code: "1000", Name: "Assets", Group: true, CategoryID: assets, Type: "general", Active: true})
	inner := admin.account(one, finance.Account{Code: "1100", Name: "Inner", Group: true, ParentID: &group.ID, CategoryID: assets, Type: "general", Active: true})
	leaf := admin.account(one, finance.Account{Code: "1110", Name: "Bank", ParentID: &inner.ID, CategoryID: cash, Type: "bank", Active: true})
	other := admin.account(two, finance.Account{Code: "1000", Name: "Assets", Group: true, CategoryID: assets, Type: "general", Active: true})

	accounts := fmt.Sprintf("/api/companies/%d/accounts", one)
	good := finance.Account{Code: "9", Name: "X", CategoryID: assets, Type: "general", Active: true}
	missing, bad, class := int32(999), "XQZ", "operating"
	for text, change := range map[string]func(*finance.Account){
		"Another account":            func(a *finance.Account) { a.Code = "1000" },
		"Use a code":                 func(a *finance.Account) { a.Code = "a b" },
		"Enter a name":               func(a *finance.Account) { a.Name = " " },
		"Choose a category":          func(a *finance.Account) { a.CategoryID = missing },
		"type does not exist":        func(a *finance.Account) { a.Type = "wallet" },
		"does not fit the kind":      func(a *finance.Account) { a.Type = "payable" },
		"three-letter currency":      func(a *finance.Account) { a.Currency = &bad },
		"A group has no type":        func(a *finance.Account) { a.Group, a.Type = true, "bank" },
		"of the same kind":           func(a *finance.Account) { a.ParentID, a.CategoryID = &group.ID, sales },
		"Only a group can hold":      func(a *finance.Account) { a.ParentID = &leaf.ID },
		"Only a group can hold oth":  func(a *finance.Account) { a.ParentID = &missing },
		"Only a group can hold othe": func(a *finance.Account) { a.ParentID = &other.ID },
	} {
		in := good
		change(&in)
		admin.refused("POST", accounts, in, 422, text)
	}
	looped := group
	looped.ParentID = &inner.ID
	admin.refused("PUT", fmt.Sprint(accounts, "/", group.ID), looped, 422, "inside itself")
	inner.Group = false
	admin.refused("PUT", fmt.Sprint(accounts, "/", inner.ID), inner, 422, "Only a group can hold")
	admin.refused("DELETE", fmt.Sprint(accounts, "/", inner.ID), nil, 422, "other accounts in this group")
	admin.refused("PUT", fmt.Sprint(accounts, "/", other.ID), good, 404, "does not exist")
	admin.refused("DELETE", fmt.Sprint(accounts, "/", other.ID), nil, 404, "does not exist")
	admin.refused("POST", "/api/companies/999/accounts", good, 404, "company does not exist")

	for text, in := range map[string]finance.Category{
		"Another category":   {Code: "cash", Name: "X", Kind: "asset"},
		"Choose what kind":   {Code: "X", Name: "X", Kind: "other"},
		"cash flow class":    {Code: "X", Name: "X", Kind: "asset", CashFlowClass: &bad},
		"18 class does not":  {Code: "X", Name: "X", Kind: "income", IFRS18Class: &bad},
		"Only income and":    {Code: "X", Name: "X", Kind: "asset", IFRS18Class: &class},
		"must be of the sam": {Code: "X", Name: "X", Kind: "income", ParentID: &assets},
	} {
		admin.refused("POST", "/api/categories", in, 422, text)
	}
	admin.refused("PUT", fmt.Sprint("/api/categories/", assets), finance.Category{Code: "ASSETS", Name: "X", Kind: "asset", ParentID: &cash}, 422, "inside itself")
	admin.refused("PUT", fmt.Sprint("/api/categories/", cash), finance.Category{Code: "CASH", Name: "X", Kind: "income"}, 422, "kind cannot change")
	admin.refused("PUT", "/api/categories/999", finance.Category{Code: "X", Name: "X", Kind: "asset"}, 404, "does not exist")
	admin.refused("DELETE", fmt.Sprint("/api/categories/", assets), nil, 422, "first")
	admin.refused("DELETE", fmt.Sprint("/api/categories/", cash), nil, 422, "Some accounts")
}

func TestDimensions(t *testing.T) {
	admin, link := start(t)
	admin.setUp(link)
	one, two := admin.company("ONE"), admin.company("TWO")
	admin.save("POST", "/api/dimensions", finance.Dimension{Code: "branch", Name: "Branch", CompanyIDs: []int32{one, two, one}})
	coast := admin.value("BRANCH", finance.Value{Code: "COAST", Name: "Coast", Group: true})
	west := admin.value("BRANCH", finance.Value{Code: "WEST", Name: "West", Group: true})
	mombasa := admin.value("BRANCH", finance.Value{Code: "MSA", Name: "Mombasa", ParentID: &coast.ID})
	mombasa.ParentID, mombasa.Active = &west.ID, false
	admin.save("PUT", fmt.Sprint("/api/dimension-values/", mombasa.ID), mombasa)
	admin.save("DELETE", fmt.Sprint("/api/dimension-values/", coast.ID), nil)

	branch := admin.dimension("BRANCH")
	admin.save("PUT", fmt.Sprint("/api/dimensions/", branch.ID), finance.Dimension{Code: "BRANCH", Name: "Branches", CompanyIDs: []int32{two}})
	branch = admin.dimension("BRANCH")
	if branch.Name != "Branches" || !slices.Equal(branch.CompanyIDs, []int32{two}) || len(branch.Values) != 2 ||
		*branch.Values[0].ParentID != west.ID || branch.Values[0].Active {
		t.Errorf("got %+v", branch)
	}
	admin.save("POST", "/api/dimensions", finance.Dimension{Code: "SPARE", Name: "Spare"})
	admin.save("DELETE", fmt.Sprint("/api/dimensions/", admin.dimension("SPARE").ID), nil)
	admin.recorded("dimension.added", "dimension.changed", "dimension.removed", "dimension_value.added", "dimension_value.changed", "dimension_value.removed")
}

func TestWrongDimensionsAreRefused(t *testing.T) {
	admin, link := start(t)
	admin.setUp(link)
	for _, code := range []string{"BRANCH", "PRODUCT"} {
		admin.save("POST", "/api/dimensions", finance.Dimension{Code: code, Name: code})
	}
	coast := admin.value("BRANCH", finance.Value{Code: "COAST", Name: "Coast", Group: true})
	north := admin.value("BRANCH", finance.Value{Code: "NORTH", Name: "North coast", Group: true, ParentID: &coast.ID})
	malindi := admin.value("BRANCH", finance.Value{Code: "MLD", Name: "Malindi", ParentID: &north.ID})
	admin.colleague("jane", nil, &malindi.ID, access.SeeAccounts)
	branch, product := admin.dimension("BRANCH").ID, admin.dimension("PRODUCT").ID

	for text, in := range map[string]finance.Value{
		"Another value":        {DimensionID: branch, Code: "mld", Name: "X", Active: true},
		"dimension does not":   {DimensionID: 999, Code: "X", Name: "X", Active: true},
		"Only a group":         {DimensionID: branch, Code: "X", Name: "X", Active: true, ParentID: &malindi.ID},
		"of the same dimensio": {DimensionID: product, Code: "X", Name: "X", Active: true, ParentID: &coast.ID},
		"cannot be switched":   {DimensionID: branch, Code: "X", Name: "X", Group: true},
	} {
		admin.refused("POST", "/api/dimension-values", in, 422, text)
	}
	looped := coast
	looped.ParentID = &north.ID
	admin.refused("PUT", fmt.Sprint("/api/dimension-values/", coast.ID), looped, 422, "inside itself")
	admin.refused("PUT", "/api/dimension-values/999", coast, 404, "does not exist")
	admin.refused("DELETE", fmt.Sprint("/api/dimension-values/", coast.ID), nil, 422, "other values in this group")
	admin.refused("DELETE", fmt.Sprint("/api/dimension-values/", malindi.ID), nil, 422, "limited to this value")
	admin.refused("DELETE", fmt.Sprint("/api/dimensions/", branch), nil, 422, "still has values")
	admin.refused("POST", "/api/dimensions", finance.Dimension{Code: "branch", Name: "X"}, 422, "Another dimension")
	admin.refused("POST", "/api/dimensions", finance.Dimension{Code: "X", Name: "X", CompanyIDs: []int32{999}}, 422, "company does not exist")
	admin.refused("PUT", "/api/dimensions/999", finance.Dimension{Code: "X", Name: "X"}, 404, "does not exist")
}

func TestLimitedUserSeesOwnBranches(t *testing.T) {
	admin, link := start(t)
	admin.setUp(link)
	one, two := admin.company("ONE"), admin.company("TWO")
	admin.save("POST", "/api/dimensions", finance.Dimension{Code: "BRANCH", Name: "Branch", CompanyIDs: []int32{one, two}})
	admin.save("POST", "/api/dimensions", finance.Dimension{Code: "PRODUCT", Name: "Product", CompanyIDs: []int32{one}})
	admin.save("POST", "/api/dimensions", finance.Dimension{Code: "FUND", Name: "Fund", CompanyIDs: []int32{two}})
	admin.value("PRODUCT", finance.Value{Code: "LOANS", Name: "Loans"})
	kenya := admin.value("BRANCH", finance.Value{Code: "KENYA", Name: "Kenya", Group: true})
	coast := admin.value("BRANCH", finance.Value{Code: "COAST", Name: "Coast", Group: true, ParentID: &kenya.ID})
	admin.value("BRANCH", finance.Value{Code: "MSA", Name: "Mombasa", ParentID: &coast.ID})
	admin.value("BRANCH", finance.Value{Code: "NBO", Name: "Nairobi", ParentID: &kenya.ID})

	jane := admin.colleague("jane", &one, &coast.ID, access.SeeAccounts)
	seen := list[finance.Dimension](jane, "/api/dimensions")
	if len(seen) != 2 || seen[0].Code != "BRANCH" || seen[1].Code != "PRODUCT" {
		t.Fatalf("got %+v", seen)
	}
	if !slices.Equal(codes(seen[0].Values), []string{"COAST", "MSA"}) || seen[0].Values[0].ParentID != nil || !slices.Equal(seen[0].CompanyIDs, []int32{one}) {
		t.Errorf("Branch: got %+v", seen[0])
	}
	if !slices.Equal(codes(seen[1].Values), []string{"LOANS"}) {
		t.Errorf("Product: got %+v", seen[1])
	}
	jane.refused("PUT", fmt.Sprint("/api/dimension-values/", coast.ID), coast, 403, "permission")
}

func TestLimitedManagerCannotMoveValues(t *testing.T) {
	admin, link := start(t)
	admin.setUp(link)
	admin.save("POST", "/api/dimensions", finance.Dimension{Code: "BRANCH", Name: "Branch"})
	coast := admin.value("BRANCH", finance.Value{Code: "COAST", Name: "Coast", Group: true})
	nairobi := admin.value("BRANCH", finance.Value{Code: "NBO", Name: "Nairobi"})
	jane := admin.colleague("jane", nil, &coast.ID, access.SeeAccounts)
	manager := admin.colleague("omar", nil, nil, access.ManageDimensions)

	// Jane also gets the manager's role.
	roles, users := list[access.Role](admin, "/api/roles"), list[access.User](admin, "/api/users")
	role := roles[slices.IndexFunc(roles, func(r access.Role) bool { return r.Name == "Role of omar" })].ID
	user := users[slices.IndexFunc(users, func(u access.User) bool { return u.Name == "jane" })]
	user.Roles = append(user.Roles, access.Assignment{RoleID: role})
	admin.save("PUT", fmt.Sprint("/api/users/", user.ID), user)

	address := fmt.Sprint("/api/dimension-values/", nairobi.ID)
	nairobi.Name = "Nairobi city"
	jane.save("PUT", address, nairobi)
	nairobi.ParentID = &coast.ID
	jane.refused("PUT", address, nairobi, 403, "cannot move")
	manager.save("PUT", address, nairobi)
}

func TestRoleForOneCompany(t *testing.T) {
	admin, link := start(t)
	admin.setUp(link)
	one, two := admin.company("ONE"), admin.company("TWO")
	assets := admin.category(finance.Category{Code: "ASSETS", Name: "Assets", Kind: "asset"})
	jane := admin.colleague("jane", &one, nil, access.ManageAccounts)
	in := finance.Account{Code: "1000", Name: "Bank", CategoryID: assets, Type: "bank", Active: true}
	jane.account(one, in)
	other := fmt.Sprintf("/api/companies/%d/accounts", two)
	jane.refused("GET", other, nil, 403, "permission")
	jane.refused("POST", other, in, 403, "permission")
	jane.refused("POST", "/api/categories", finance.Category{Code: "X", Name: "X", Kind: "asset"}, 403, "permission")
	var me access.Me
	jane.send("GET", "/api/me", nil, &me)
	if len(me.Permissions) != 0 || !slices.Equal(me.Companies[0].Permissions, []access.Permission{access.ManageAccounts, access.SeeAccounts}) {
		t.Errorf("got %+v", me)
	}
}

// TestSetupOfAnotherOrganisation uses the numbers of one client's rows in the other.
func TestSetupOfAnotherOrganisation(t *testing.T) {
	alpha, link := start(t)
	alpha.setUp(link)
	beta := &browser{t: t, server: alpha.server, urls: alpha.urls}
	beta.setUp(alpha.organisation("beta"))

	// Each client's numbers start at 1. Beta gets extra rows first, so that a number shows whose it is.
	for i, code := range []string{"X1", "X2", "X3"} {
		company := beta.company(code)
		category := beta.category(finance.Category{Code: code, Name: "Extra", Kind: "asset"})
		beta.account(company, finance.Account{Code: code, Name: "Extra", CategoryID: category, Type: "general", Active: true})
		beta.save("POST", "/api/dimensions", finance.Dimension{Code: code, Name: "Extra"})
		if i == 0 {
			beta.value(code, finance.Value{Code: code, Name: "Extra"})
		}
	}
	theirs := beta.company("ONE")
	category := beta.category(finance.Category{Code: "ASSETS", Name: "Assets", Kind: "asset"})
	account := beta.account(theirs, finance.Account{Code: "1", Name: "X", Group: true, CategoryID: category, Type: "general", Active: true})
	beta.save("POST", "/api/dimensions", finance.Dimension{Code: "BRANCH", Name: "Branch"})
	value := beta.value("BRANCH", finance.Value{Code: "COAST", Name: "Coast", Group: true})
	dimension := value.DimensionID

	mine := alpha.company("ONE")
	own := alpha.category(finance.Category{Code: "ASSETS", Name: "Assets", Kind: "asset"})
	alpha.save("POST", "/api/dimensions", finance.Dimension{Code: "BRANCH", Name: "Branch"})
	accounts := fmt.Sprintf("/api/companies/%d/accounts", mine)
	in := finance.Account{Code: "2", Name: "X", CategoryID: own, Type: "general", Active: true}
	with := func(change func(*finance.Account)) finance.Account { a := in; change(&a); return a }

	alpha.refused("GET", fmt.Sprintf("/api/companies/%d/accounts", theirs), nil, 404, "does not exist")
	alpha.refused("POST", fmt.Sprintf("/api/companies/%d/accounts", theirs), in, 404, "does not exist")
	alpha.refused("POST", accounts, with(func(a *finance.Account) { a.CategoryID = category }), 422, "Choose a category")
	alpha.refused("POST", accounts, with(func(a *finance.Account) { a.ParentID = &account.ID }), 422, "Only a group")
	alpha.refused("PUT", fmt.Sprint(accounts, "/", account.ID), in, 404, "does not exist")
	alpha.refused("DELETE", fmt.Sprint(accounts, "/", account.ID), nil, 404, "does not exist")
	alpha.refused("POST", "/api/categories", finance.Category{Code: "X", Name: "X", Kind: "asset", ParentID: &category}, 422, "same kind")
	alpha.refused("PUT", fmt.Sprint("/api/categories/", category), finance.Category{Code: "X", Name: "X", Kind: "asset"}, 404, "does not exist")
	alpha.refused("DELETE", fmt.Sprint("/api/categories/", category), nil, 404, "does not exist")
	alpha.refused("POST", "/api/dimensions", finance.Dimension{Code: "X", Name: "X", CompanyIDs: []int32{theirs}}, 422, "does not exist")
	alpha.refused("PUT", fmt.Sprint("/api/dimensions/", dimension), finance.Dimension{Code: "X", Name: "X"}, 404, "does not exist")
	alpha.refused("DELETE", fmt.Sprint("/api/dimensions/", dimension), nil, 404, "does not exist")
	alpha.refused("POST", "/api/dimension-values", finance.Value{DimensionID: dimension, Code: "X", Name: "X", Active: true}, 422, "does not exist")
	alpha.refused("POST", "/api/dimension-values", finance.Value{DimensionID: alpha.dimension("BRANCH").ID, Code: "X", Name: "X", Active: true, ParentID: &value.ID}, 422, "Only a group")
	alpha.refused("PUT", fmt.Sprint("/api/dimension-values/", value.ID), value, 404, "does not exist")
	alpha.refused("DELETE", fmt.Sprint("/api/dimension-values/", value.ID), nil, 404, "does not exist")

	if got := alpha.dimension("BRANCH").Values; len(got) != 0 {
		t.Errorf("sees the other client's values: %v", got)
	}
	if got := list[finance.Category](beta, "/api/categories"); len(got) != 4 || got[0].Name != "Assets" {
		t.Errorf("the other client's categories changed: %+v", got)
	}
}

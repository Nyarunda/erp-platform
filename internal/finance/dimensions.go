package finance

import (
	"fmt"
	"slices"
	"strings"

	"github.com/nyarunda/erp-platform/internal/access"
	"github.com/nyarunda/erp-platform/internal/finance/financedb"
)

// Dimension is something to analyse results by, such as branch.
type Dimension struct {
	ID         int32   `json:"id"`
	Code       string  `json:"code"`
	Name       string  `json:"name"`
	Column     *int32  `json:"column"`     // its place on lines; empty: shown only when needed
	CompanyIDs []int32 `json:"companyIds"` // the companies that use it
	Values     []Value `json:"values"`     // ignored when saving
}

// Value is one entry in the tree of a dimension. A group only holds other values.
type Value struct {
	ID          int32  `json:"id"`
	DimensionID int32  `json:"dimensionId"` // cannot change
	Code        string `json:"code"`
	Name        string `json:"name"`
	ParentID    *int32 `json:"parentId"`
	Group       bool   `json:"group"`
	Active      bool   `json:"active"`
}

// Dimensions lists the dimensions of the user's companies, with the values that the user may see.
// Someone who manages users sees everything, to be able to choose a limit for them.
func Dimensions(s *access.Session) ([]Dimension, error) {
	all := s.Can(access.ManageUsers, access.Place{}) || s.Can(access.ManageDimensions, access.Place{})
	if !all && !s.CanPartly(access.SeeAccounts, 0) {
		return nil, access.Refuse(access.Forbidden, "You do not have permission to do this.")
	}
	q := queries(s)
	dimensions, err := q.ListDimensions(s.Context())
	if err != nil {
		return nil, err
	}
	values, err := q.ListValues(s.Context())
	if err != nil {
		return nil, err
	}
	byDimension := map[int32][]Value{}
	for _, v := range values {
		byDimension[v.DimensionID] = append(byDimension[v.DimensionID], Value{v.ValueID, v.DimensionID, v.Code, v.Name, v.ParentID, v.IsGroup, v.IsActive})
	}
	list := []Dimension{}
	for _, d := range dimensions {
		one := Dimension{d.DimensionID, d.Code, d.Name, d.ColumnNo, d.CompanyIds, append([]Value{}, byDimension[d.DimensionID]...)}
		if !all {
			one.CompanyIDs = slices.DeleteFunc(one.CompanyIDs, func(c int32) bool { return !s.CanPartly(access.SeeAccounts, c) })
			if len(one.CompanyIDs) == 0 {
				continue
			}
			if allowed, limited := s.Values(access.SeeAccounts, d.DimensionID); limited {
				one.Values = only(one.Values, allowed)
			}
		}
		list = append(list, one)
	}
	return list, nil
}

// only keeps the allowed values. One whose parent is left out moves to the top.
func only(values []Value, allowed []int32) []Value {
	kept := slices.DeleteFunc(values, func(v Value) bool { return !slices.Contains(allowed, v.ID) })
	for i, v := range kept {
		if v.ParentID != nil && !slices.Contains(allowed, *v.ParentID) {
			kept[i].ParentID = nil
		}
	}
	return kept
}

// AddDimension adds a dimension.
func AddDimension(s *access.Session, d Dimension) error { return saveDimension(s, 0, d) }

// ChangeDimension changes a dimension.
func ChangeDimension(s *access.Session, id int32, d Dimension) error { return saveDimension(s, id, d) }

func saveDimension(s *access.Session, id int32, d Dimension) error {
	code, name, err := cleanCodeAndName(d.Code, d.Name)
	if err != nil {
		return err
	}
	if d.Column != nil && *d.Column < 1 {
		return access.Refuse(access.Invalid, "The column number is 1 or higher. Leave it empty to show this dimension only when it is needed.")
	}
	q, action := queries(s), "dimension.added"
	if id == 0 {
		id, err = q.AddDimension(s.Context(), financedb.AddDimensionParams{Code: code, Name: name, ColumnNo: d.Column})
	} else {
		action = "dimension.changed"
		var changed int64
		changed, err = q.UpdateDimension(s.Context(), financedb.UpdateDimensionParams{Code: code, Name: name, ColumnNo: d.Column, DimensionID: id})
		if err == nil && changed == 0 {
			return access.Refuse(access.NotFound, "This dimension does not exist.")
		}
	}
	if err != nil {
		return explain(err, map[string]string{"dimensions_tenant_id_code_key": "Another dimension has this code."})
	}
	err = q.DeleteDimensionCompanies(s.Context(), financedb.DeleteDimensionCompaniesParams{DimensionID: id, Keep: append([]int32{}, d.CompanyIDs...)})
	if err != nil {
		const used = "The posting rules of a company use this dimension. Change those rules first."
		return explain(err, map[string]string{"dimension_rules_dimension": used, "balancing_dimensions_dimension": used})
	}
	err = q.AddDimensionCompanies(s.Context(), financedb.AddDimensionCompaniesParams{DimensionID: id, CompanyIds: d.CompanyIDs})
	if err != nil {
		return explain(err, map[string]string{"dimension_companies_company": "This company does not exist."})
	}
	companies, err := q.ListCompanyCodes(s.Context(), d.CompanyIDs)
	if err != nil {
		return err
	}
	used := "no companies"
	if len(companies) > 0 {
		used = strings.Join(companies, ", ")
	}
	column := "no column"
	if d.Column != nil {
		column = fmt.Sprintf("column %d", *d.Column)
	}
	return s.Record(action, "%s %s, %s, used by %s", code, name, column, used)
}

// RemoveDimension removes a dimension that has no values.
func RemoveDimension(s *access.Session, id int32) error {
	row, err := queries(s).DeleteDimension(s.Context(), id)
	if err != nil {
		return explainRemoval(err, "dimension", map[string]string{
			"dimension_values_dimension": "This dimension still has values. Remove them first.",
		})
	}
	return s.Record("dimension.removed", "%s %s", row.Code, row.Name)
}

// AddValue adds a value to a dimension.
func AddValue(s *access.Session, v Value) error {
	code, name, err := cleanCodeAndName(v.Code, v.Name)
	if err != nil {
		return err
	}
	err = queries(s).AddValue(s.Context(), financedb.AddValueParams{DimensionID: v.DimensionID, Code: code, Name: name,
		ParentID: v.ParentID, IsGroup: v.Group, IsActive: v.Active})
	if err != nil {
		return explainValue(err)
	}
	return recordValue(s, "dimension_value.added", v.DimensionID, code, name, v)
}

// ChangeValue changes a value. Its dimension stays the same.
func ChangeValue(s *access.Session, id int32, v Value) error {
	code, name, err := cleanCodeAndName(v.Code, v.Name)
	if err != nil {
		return err
	}
	q := queries(s)
	list, err := q.ListValues(s.Context())
	if err != nil {
		return err
	}
	parents := map[int32]*int32{}
	var old financedb.ListValuesRow
	for _, one := range list {
		parents[one.ValueID] = one.ParentID
		if one.ValueID == id {
			old = one
		}
	}
	if err := checkMove(parents, id, v.ParentID, "value"); err != nil {
		return err
	}
	moved := (old.ParentID == nil) != (v.ParentID == nil) || (v.ParentID != nil && *v.ParentID != *old.ParentID)
	if moved && s.LimitedIn(old.DimensionID) {
		// The move could put the value inside the user's own limit.
		return access.Refuse(access.Forbidden, "Your own access is limited in this dimension, so you cannot move its values.")
	}
	err = q.UpdateValue(s.Context(), financedb.UpdateValueParams{ValueID: id, Code: code, Name: name, ParentID: v.ParentID, IsGroup: v.Group, IsActive: v.Active})
	if err != nil {
		return explainValue(err)
	}
	return recordValue(s, "dimension_value.changed", old.DimensionID, code, name, v)
}

func explainValue(err error) error {
	return explain(err, map[string]string{
		"dimension_values_tenant_id_dimension_id_code_key": "Another value of this dimension has this code.",
		"dimension_values_dimension":                       "This dimension does not exist.",
		"dimension_values_parent":                          "Only a group of the same dimension can hold other values.",
		"dimension_values_group":                           "A group cannot be switched off.",
		"dimension_set_entries_value":                      "This value is in use, so it cannot become a group.",
		"dimension_rules_default":                          "A posting rule fills in this value, so it cannot become a group.",
	})
}

// recordValue also says where the value is, because a move changes who can see it.
func recordValue(s *access.Session, action string, dimensionID int32, code, name string, v Value) error {
	q := queries(s)
	dimensions, err := q.ListDimensions(s.Context())
	if err != nil {
		return err
	}
	values, err := q.ListValues(s.Context())
	if err != nil {
		return err
	}
	dimension, place, state := "", "at the top", ""
	for _, d := range dimensions {
		if d.DimensionID == dimensionID {
			dimension = d.Code
		}
	}
	for _, one := range values {
		if v.ParentID != nil && one.ValueID == *v.ParentID {
			place = "inside " + one.Code
		}
	}
	if !v.Active {
		state = ", switched off"
	}
	return s.Record(action, "%s: %s %s, %s%s", dimension, code, name, place, state)
}

// RemoveValue removes a value that nothing uses.
func RemoveValue(s *access.Session, id int32) error {
	row, err := queries(s).DeleteValue(s.Context(), id)
	if err != nil {
		return explainRemoval(err, "value", map[string]string{
			"dimension_values_parent":             "There are other values in this group. Move or remove them first.",
			"dimension_combinations_first_value":  usedInCombination,
			"dimension_combinations_second_value": usedInCombination,
			"account_rules_value":                 "An account rule uses this value. Change that rule first.",
			"role_assignments_value":              "The access of some users is limited to this value. Change those users first.",
		})
	}
	return s.Record("dimension_value.removed", "%s %s", row.Code, row.Name)
}

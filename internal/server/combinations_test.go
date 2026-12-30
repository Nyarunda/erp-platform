package server

import (
	"fmt"
	"slices"
	"testing"

	"github.com/nyarunda/erp-platform/internal/access"
	"github.com/nyarunda/erp-platform/internal/finance"
)

const combinations = "/api/dimension-combinations"

func column(n int32) *int32 { return &n }

func TestManyDimensions(t *testing.T) {
	s, _ := newShop(t)
	branch := s.dimension("BRANCH")
	branch.Column = column(1)
	s.save("PUT", fmt.Sprint("/api/dimensions/", branch.ID), branch)
	values := []finance.Value{s.mombasa}
	for _, d := range []finance.Dimension{{Code: "FUND", Name: "Fund", Column: column(3)}, {Code: "CLASS", Name: "Class"},
		{Code: "ACTIVITY", Name: "Activity", Column: column(2)}, {Code: "PROJECT", Name: "Project"}} {
		d.CompanyIDs = []int32{s.id}
		s.save("POST", "/api/dimensions", d)
		values = append(values, s.value(d.Code, finance.Value{Code: d.Code + "-1", Name: d.Name + " one"}))
	}
	var order []string
	for _, d := range list[finance.Dimension](s.browser, "/api/dimensions") {
		order = append(order, d.Code)
	}
	if !slices.Equal(order, []string{"BRANCH", "ACTIVITY", "FUND", "CLASS", "PROJECT"}) {
		t.Errorf("got the order %v", order)
	}

	in := s.journal(line(s.rent, "10", "", values...), line(s.bank, "", "10", values...))
	for _, e := range s.read(s.browser, s.post(s.browser, in).ID).Entries {
		if len(e.Values) != 5 || e.Values[0].Dimension != "Branch" || e.Values[1].Dimension != "Activity" {
			t.Errorf("got %+v", e.Values)
		}
	}
	activity := values[3]
	s.save("POST", combinations, finance.Combination{FirstDimensionID: activity.DimensionID, FirstValueID: &activity.ID,
		SecondDimensionID: branch.ID, SecondValueID: &s.coast.ID})
	in.Key = s.key()
	s.refused("POST", s.path+"/journals", in, 422, "Mombasa (Branch) and Activity one (Activity) cannot be used together")

	all := list[finance.Combination](s.browser, combinations)
	if len(all) != 1 || all[0].FirstDimensionID != branch.ID || *all[0].FirstValueID != s.coast.ID {
		t.Fatalf("got %+v", all)
	}
	s.save("DELETE", fmt.Sprint(combinations, "/", all[0].ID), nil)
	s.post(s.browser, in)
	s.recorded("dimension_combination.added", "dimension_combination.removed")
}

func TestWrongCombinationsAreRefused(t *testing.T) {
	s, _ := newShop(t)
	s.save("POST", "/api/dimensions", finance.Dimension{Code: "ACTIVITY", Name: "Activity"})
	fishing := s.value("ACTIVITY", finance.Value{Code: "FISH", Name: "Fishing"})
	branch, activity := s.nairobi.DimensionID, fishing.DimensionID
	s.save("POST", combinations, finance.Combination{FirstDimensionID: branch, FirstValueID: &s.nairobi.ID, SecondDimensionID: activity})
	for text, in := range map[string]finance.Combination{
		"two different dimensions": {FirstDimensionID: branch, FirstValueID: &s.nairobi.ID, SecondDimensionID: branch, SecondValueID: &s.mombasa.ID},
		"already in the list":      {FirstDimensionID: activity, SecondDimensionID: branch, SecondValueID: &s.nairobi.ID}, // the other way round
		"value of this dimension":  {FirstDimensionID: branch, FirstValueID: &fishing.ID, SecondDimensionID: activity},
		"dimension does not exist": {FirstDimensionID: branch, SecondDimensionID: 999},
	} {
		s.refused("POST", combinations, in, 422, text)
	}
	s.refused("DELETE", combinations+"/999", nil, 404, "does not exist")
	s.refused("DELETE", fmt.Sprint("/api/dimension-values/", s.nairobi.ID), nil, 422, "Remove that combination first")
	s.refused("POST", "/api/dimensions", finance.Dimension{Code: "X", Name: "X", Column: column(0)}, 422, "column number is 1 or higher")

	beta := &browser{t: t, server: s.server, urls: s.urls}
	beta.setUp(s.organisation("beta"))
	if all := list[finance.Combination](beta, combinations); len(all) != 0 {
		t.Errorf("another organisation sees %+v", all)
	}
	beta.refused("DELETE", combinations+"/1", nil, 404, "does not exist")
}

func TestLimitedUserSeesOwnCombinations(t *testing.T) {
	s, _ := newShop(t)
	s.save("POST", "/api/dimensions", finance.Dimension{Code: "ACTIVITY", Name: "Activity", CompanyIDs: []int32{s.id}})
	activity := s.dimension("ACTIVITY").ID
	for _, v := range []finance.Value{s.mombasa, s.nairobi} {
		s.save("POST", combinations, finance.Combination{FirstDimensionID: v.DimensionID, FirstValueID: &v.ID, SecondDimensionID: activity})
	}
	jane := s.colleague("jane", &s.id, &s.nairobi.ID, access.SeeAccounts)
	if all := list[finance.Combination](jane, combinations); len(all) != 1 || *all[0].FirstValueID != s.nairobi.ID {
		t.Errorf("got %+v", all)
	}
}

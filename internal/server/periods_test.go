package server

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/nyarunda/erp-platform/internal/access"
	"github.com/nyarunda/erp-platform/internal/finance"
)

// years lists the fiscal years of a company.
func (b *browser) years(company int32) []finance.Year {
	b.t.Helper()
	return list[finance.Year](b, fmt.Sprintf("/api/companies/%d/years", company))
}

func (b *browser) addYear(company int32, starts string) finance.Year {
	b.t.Helper()
	b.save("POST", fmt.Sprintf("/api/companies/%d/years", company), finance.NewYear{Starts: starts, Months: 12})
	years := b.years(company)
	return years[len(years)-1]
}

func periodAddress(company int32, p finance.Period) string {
	return fmt.Sprintf("/api/companies/%d/periods/%d", company, p.ID)
}

func TestYearsAndPeriods(t *testing.T) {
	admin, link := start(t)
	admin.setUp(link)
	one := admin.company("ONE")
	if got := admin.years(one); len(got) != 0 {
		t.Errorf("a new company has years: %+v", got)
	}
	year := admin.addYear(one, "2026-07-01")
	if year.Starts != "2026-07-01" || year.Ends != "2027-06-30" || len(year.Periods) != 12 {
		t.Fatalf("got %+v", year)
	}
	if p := year.Periods[7]; p.Number != 8 || p.Starts != "2027-02-01" || p.Ends != "2027-02-28" || p.Status != "future" {
		t.Errorf("got %+v", p)
	}
	july, august := periodAddress(one, year.Periods[0]), periodAddress(one, year.Periods[1])
	admin.save("PUT", august, periodStatus{"open"})
	admin.save("PUT", july, periodStatus{"adjusting"})
	admin.save("PUT", july, periodStatus{"closed"})
	admin.save("POST", july+"/reopen", reopening{"  Late audit entry "})
	if got := admin.years(one)[0].Periods; got[0].Status != "adjusting" || got[1].Status != "open" || got[2].Status != "future" {
		t.Errorf("got %+v", got)
	}
	next := admin.addYear(one, "2027-07-01")
	admin.save("DELETE", fmt.Sprintf("/api/companies/%d/years/%d", one, next.ID), nil)
	if got := admin.years(one); len(got) != 1 {
		t.Errorf("after removing: %+v", got)
	}

	admin.recorded("fiscal_year.added", "fiscal_year.removed", "period.opened", "period.adjusting", "period.closed", "period.reopened")
	for _, want := range []string{
		"ONE: July 2026 to June 2027", "ONE: every period up to August 2026", "ONE: July 2026. Reason: Late audit entry",
	} {
		if !slices.ContainsFunc(list[access.Activity](admin, "/api/activity"), func(a access.Activity) bool { return a.Detail == want }) {
			t.Errorf("%q is not in the activity records", want)
		}
	}
}

func TestWrongPeriodChangesAreRefused(t *testing.T) {
	admin, link := start(t)
	admin.setUp(link)
	one := admin.company("ONE")
	years := fmt.Sprintf("/api/companies/%d/years", one)
	for text, in := range map[string]finance.NewYear{
		"Choose the month": {Starts: "", Months: 12}, "Choose the month and": {Starts: "July", Months: 12},
		"Choose the month and year": {Starts: "0026-07-01", Months: 12},
		"first day":                 {Starts: "2026-07-15", Months: 12},
		"1 to 18":                   {Starts: "2026-07-01", Months: 19}, "has 1 to 18": {Starts: "2026-07-01"},
	} {
		admin.refused("POST", years, in, 422, text)
	}
	first := admin.addYear(one, "2026-07-01")
	admin.refused("POST", years, finance.NewYear{Starts: "2027-08-01", Months: 12}, 422, "day after the last one ends")
	admin.addYear(one, "2027-07-01")
	admin.refused("DELETE", fmt.Sprint(years, "/", first.ID), nil, 422, "Only the last")
	admin.refused("DELETE", years+"/999", nil, 404, "does not exist")

	july, august := periodAddress(one, first.Periods[0]), periodAddress(one, first.Periods[1])
	admin.refused("PUT", july, periodStatus{"closed"}, 422, "cannot change in this way")
	admin.refused("PUT", july, periodStatus{"other"}, 422, "cannot change in this way")
	admin.save("PUT", august, periodStatus{"open"})
	admin.refused("PUT", august, periodStatus{"closed"}, 422, "earlier periods first")
	admin.refused("POST", july+"/reopen", reopening{"x"}, 422, "not closed")
	admin.save("PUT", july, periodStatus{"closed"})
	admin.refused("PUT", july, periodStatus{"adjusting"}, 422, "is closed")
	admin.refused("POST", july+"/reopen", reopening{" "}, 422, "Give a reason")
	admin.refused("POST", july+"/reopen", reopening{strings.Repeat("x", 501)}, 422, "up to 500")
	admin.save("PUT", august, periodStatus{"closed"})
	admin.refused("POST", july+"/reopen", reopening{"x"}, 422, "later period is closed")
	missing := fmt.Sprintf("/api/companies/%d/periods/999", one)
	admin.refused("PUT", missing, periodStatus{"open"}, 404, "does not exist")
	admin.refused("POST", missing+"/reopen", reopening{"x"}, 404, "does not exist")
}

func TestWhoMayChangePeriods(t *testing.T) {
	admin, link := start(t)
	admin.setUp(link)
	one, two := admin.company("ONE"), admin.company("TWO")
	year, other := admin.addYear(one, "2026-01-01"), admin.addYear(two, "2026-01-01")
	january, theirs := periodAddress(one, year.Periods[0]), periodAddress(two, other.Periods[0])
	admin.save("POST", "/api/dimensions", finance.Dimension{Code: "BRANCH", Name: "Branch", CompanyIDs: []int32{one}})
	branch := admin.value("BRANCH", finance.Value{Code: "MSA", Name: "Mombasa"})

	jane := admin.colleague("jane", &one, &branch.ID, access.SeePeriods)
	omar := admin.colleague("omar", &one, nil, access.ManagePeriods)
	lucy := admin.colleague("lucy", &one, nil, access.ReopenPeriods)
	for name, b := range map[string]*browser{"jane": jane, "omar": omar, "lucy": lucy} {
		if got := b.years(one); len(got) != 1 {
			t.Errorf("%s sees %+v", name, got)
		}
		b.refused("GET", fmt.Sprintf("/api/companies/%d/years", two), nil, 403, "permission")
	}
	for _, b := range []*browser{jane, lucy} {
		b.refused("PUT", january, periodStatus{"open"}, 403, "permission")
		b.refused("POST", fmt.Sprintf("/api/companies/%d/years", one), finance.NewYear{Starts: "2027-01-01", Months: 12}, 403, "permission")
		b.refused("DELETE", fmt.Sprintf("/api/companies/%d/years/%d", one, year.ID), nil, 403, "permission")
	}
	omar.refused("PUT", theirs, periodStatus{"open"}, 403, "permission")
	omar.save("PUT", january, periodStatus{"open"})
	omar.save("PUT", january, periodStatus{"closed"})
	for _, b := range []*browser{jane, omar} {
		b.refused("POST", january+"/reopen", reopening{"x"}, 403, "permission")
	}
	lucy.refused("POST", theirs+"/reopen", reopening{"x"}, 403, "permission")
	lucy.save("POST", january+"/reopen", reopening{"x"})
}

// TestPeriodsOfAnotherCompany uses the numbers of one company's rows in the address of another.
func TestPeriodsOfAnotherCompany(t *testing.T) {
	admin, link := start(t)
	admin.setUp(link)
	one, two := admin.company("ONE"), admin.company("TWO")
	theirs := admin.addYear(two, "2026-01-01")
	period := periodAddress(one, theirs.Periods[0])
	admin.refused("PUT", period, periodStatus{"open"}, 404, "does not exist")
	admin.refused("POST", period+"/reopen", reopening{"x"}, 404, "does not exist")
	admin.refused("DELETE", fmt.Sprintf("/api/companies/%d/years/%d", one, theirs.ID), nil, 404, "does not exist")
	if got := admin.years(two)[0].Periods[0].Status; got != "future" || len(admin.years(one)) != 0 {
		t.Errorf("the other company's period is %s", got)
	}
}

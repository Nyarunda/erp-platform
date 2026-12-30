package finance

import (
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/nyarunda/erp-platform/internal/access"
	"github.com/nyarunda/erp-platform/internal/finance/financedb"
)

// Year is a fiscal year of a company. Dates are text, such as 2026-07-01.
type Year struct {
	ID      int32    `json:"id"`
	Starts  string   `json:"starts"`
	Ends    string   `json:"ends"`
	Periods []Period `json:"periods"`
}

// Period is one month of a fiscal year.
type Period struct {
	ID     int32  `json:"id"`
	Number int32  `json:"number"`
	Starts string `json:"starts"`
	Ends   string `json:"ends"`
	Status string `json:"status"` // future, open, adjusting or closed
}

// NewYear is what a user chooses when adding a year.
type NewYear struct {
	Starts string `json:"starts"`
	Months int32  `json:"months"`
}

// periodRules explains the rules that the database functions for years and periods name.
var periodRules = map[string]string{
	"fiscal_years_first_day":  "A fiscal year starts on the first day of a month.",
	"fiscal_years_length":     "A fiscal year has 1 to 18 periods.",
	"fiscal_years_follow_on":  "A new year must start on the day after the last one ends. Reload the page to see the last year.",
	"fiscal_years_last":       "Only the last fiscal year can be removed.",
	"fiscal_years_closed":     "This year has closed periods, so it cannot be removed.",
	"periods_move":            "This period cannot change in this way. Reload the page to see its status.",
	"periods_close_in_order":  "Close the earlier periods first.",
	"periods_reopen_in_order": "A later period is closed. Reopen that one first.",
	"periods_reason":          "Give a reason for reopening this period.",
}

// Years lists the fiscal years of a company with their periods, oldest first.
func Years(s *access.Session, companyID int32) ([]Year, error) {
	q := queries(s)
	years, err := q.ListYears(s.Context(), companyID)
	if err != nil {
		return nil, err
	}
	periods, err := q.ListPeriods(s.Context(), companyID)
	if err != nil {
		return nil, err
	}
	list := []Year{}
	for _, y := range years {
		year := Year{y.YearID, y.Starts, y.Ends, []Period{}}
		for _, p := range periods {
			if p.YearID == y.YearID {
				year.Periods = append(year.Periods, Period{p.PeriodID, p.PeriodNo, p.Starts, p.Ends, p.Status})
			}
		}
		list = append(list, year)
	}
	return list, nil
}

// AddYear adds the next fiscal year of a company. None of its periods is open yet.
func AddYear(s *access.Session, companyID int32, in NewYear) error {
	starts, err := time.Parse(time.DateOnly, in.Starts)
	if err != nil || starts.Year() < 1900 || starts.Year() > 2200 {
		return access.Refuse(access.Invalid, "Choose the month and year in which the fiscal year starts.")
	}
	q := queries(s)
	if err := q.AddYear(s.Context(), financedb.AddYearParams{CompanyID: companyID, Starts: in.Starts, Months: in.Months}); err != nil {
		return explain(err, periodRules)
	}
	company, err := q.GetCompanyCode(s.Context(), companyID)
	if err != nil {
		return err
	}
	return s.Record("fiscal_year.added", "%s: %s to %s", company, month(in.Starts), starts.AddDate(0, int(in.Months)-1, 0).Format(monthFormat))
}

// RemoveYear removes the last fiscal year of a company while none of its periods is closed.
func RemoveYear(s *access.Session, companyID, id int32) error {
	years, err := Years(s, companyID)
	if err != nil {
		return err
	}
	for _, y := range years {
		if y.ID != id {
			continue
		}
		q := queries(s)
		if err := q.RemoveYear(s.Context(), financedb.RemoveYearParams{CompanyID: companyID, YearID: id}); err != nil {
			return explainRemoval(explain(err, periodRules), "year", nil)
		}
		company, err := q.GetCompanyCode(s.Context(), companyID)
		if err != nil {
			return err
		}
		return s.Record("fiscal_year.removed", "%s: %s to %s", company, month(y.Starts), month(y.Ends))
	}
	return access.Refuse(access.NotFound, "This fiscal year does not exist.")
}

// ChangePeriod opens, adjusts or closes a period. Opening one opens the earlier ones too.
func ChangePeriod(s *access.Session, companyID, id int32, status string) error {
	period, err := findPeriod(s, companyID, id)
	if err != nil {
		return err
	}
	if period.Status == "closed" { // reopening has its own permission
		return access.Refuse(access.Invalid, "This period is closed.")
	}
	return setStatus(s, companyID, period, status, "")
}

// ReopenPeriod moves the latest closed period back to adjusting.
func ReopenPeriod(s *access.Session, companyID, id int32, reason string) error {
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) > 500 || strings.ContainsFunc(reason, unicode.IsControl) {
		return access.Refuse(access.Invalid, "Give a reason of up to 500 characters, on one line.")
	}
	period, err := findPeriod(s, companyID, id)
	if err != nil {
		return err
	}
	if period.Status != "closed" {
		return access.Refuse(access.Invalid, "This period is not closed.")
	}
	return setStatus(s, companyID, period, "adjusting", reason)
}

func setStatus(s *access.Session, companyID int32, p Period, status, reason string) error {
	q := queries(s)
	err := q.SetPeriodStatus(s.Context(), financedb.SetPeriodStatusParams{CompanyID: companyID, PeriodID: p.ID, Status: status, Reason: reason})
	if err != nil {
		return explain(err, periodRules)
	}
	company, err := q.GetCompanyCode(s.Context(), companyID)
	if err != nil {
		return err
	}
	name := month(p.Starts)
	switch {
	case reason != "":
		return s.Record("period.reopened", "%s: %s. Reason: %s", company, name, reason)
	case p.Status == "future":
		return s.Record("period.opened", "%s: every period up to %s", company, name)
	case status == "open":
		return s.Record("period.opened", "%s: %s, back from adjusting", company, name)
	case status == "adjusting":
		return s.Record("period.adjusting", "%s: %s", company, name)
	}
	return s.Record("period.closed", "%s: %s", company, name)
}

func findPeriod(s *access.Session, companyID, id int32) (Period, error) {
	years, err := Years(s, companyID)
	if err != nil {
		return Period{}, err
	}
	for _, y := range years {
		for _, p := range y.Periods {
			if p.ID == id {
				return p, nil
			}
		}
	}
	return Period{}, access.Refuse(access.NotFound, "This period does not exist.")
}

const monthFormat = "January 2006"

// month names the month of a date from the database.
func month(date string) string {
	day, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return date
	}
	return day.Format(monthFormat)
}

# Fiscal years and periods: plan

## Changes

| Part | Change |
| --- | --- |
| `db/migrations/00005_periods.sql` | Tables `fiscal_years` and `periods` with row security, and the functions `add_fiscal_year`, `remove_fiscal_year` and `set_period_status` |
| `internal/finance/periods.go` | Reads years and periods, calls the functions, explains refusals and records each change |
| `internal/access` | Three permissions |
| `internal/server` | API addresses, all for one company |
| `web` | A **Periods** page |

## How it works

- **The functions are the only writers.** Each one names the rule it refuses with, in the way a broken table rule does, so the server turns it into words for the user in one place.
- **One change at a time.** Each function first locks the company's row. The lock lets postings go on, because they only refer to the company.
- **Closing and posting.** A status change updates the period's row. That waits for every transaction that has locked the row for sharing, which is what posting will do.
- **Dates** travel as text, such as `2026-07-01`, so a browser's time zone cannot move them by a day.

## Slices

1. Tables and functions, with tests
2. Permissions, rules and API, with tests
3. Page, with tests, then the whole flow in a real browser
4. Guides, changelog and roadmap

## Risks

- **A posting that hangs would hold up closing.** Postings are short transactions. Item 5 sets a time limit for them.
- **Someone opens too many months at once.** The page asks first and names the last month. An open month can be closed again, in order.

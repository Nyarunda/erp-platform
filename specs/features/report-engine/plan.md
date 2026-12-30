# Report engine and common statements: plan

## Changes

| Part | Change |
| --- | --- |
| `db/migrations/00013_reports.sql` | Definitions, versions and the categories they use, and the four standard statements |
| `internal/finance/formula.go` | The formula language |
| `internal/finance/reports.go` | Definitions: list, copy, save, put into use |
| `internal/finance/reportcheck.go` | The check of accounts, and the proof |
| `internal/finance/statement.go` | Column dates, and running a statement |
| `internal/finance/ledger.go` | The ledger takes several values, a “not set” part, and the accounts of a statement row |
| `internal/access` | Permissions `reports.view` and `reports.manage` |
| `internal/server/reports.go` | The addresses |
| `web` | Pages **Statements** and **Statement setup**, and the Excel writer |

## How it works

- **The definition is one JSON document for each version.** The design has a table for rows and one for columns. A version is always read and written as a whole and never changes after use, so one document is simpler. A link table with real keys keeps every category that any version uses from being removed.
- **The standard statements are data**, added by the migration, also for each new organisation. They choose accounts by kind and cash flow class, never by category code, so they fit every chart of accounts. A later migration can add a new version.
- **One query gives all columns and parts** from the period balances, so everything on a statement is from the same moment. The ledger lines are read only for the detail.
- **A dimension set belongs to one part.** The parts and the values become a list of values with their part, and the query finds the part of each set.
- **The check works on accounts, not on figures.** Each statement kind says which amounts it needs of which account exactly once:

  | Statement | Needs once |
  | --- | --- |
  | Balance sheet | Every account: this year and earlier years. Balance at the end has both |
  | Income statement | Income and expense: movement |
  | Cash flow | Cash accounts: balance at the start and at the end. All others: movement |
  | Changes in equity | Equity, income and expense: start, movement and end |

- **The proof is tested with invented amounts** that balance as real postings do. When both sides are equal for them, they are equal for all.
- **The server calculates everything.** The browser writes the amounts, also into the workbook.

## Slices

1. Migration, formulas, definitions and the check, with tests
2. Running statements, with every report case marked 7
3. Ledger lines behind a figure
4. Pages with tests, then Excel and print
5. Speed on 5 million lines, and a real browser
6. Guide, changelog and roadmap

## Risks

- **A cost that moves no cash**, such as depreciation. Its balance sheet category shows it when that has the class Operating. Otherwise a copy uses memo rows and formulas. A test does this.
- **Closing a year (item 20)** posts batches that Movement leaves out, but the ledger page shows. Item 20 must mark or leave out those lines when a figure is opened.
- **A calculated number can grow without end** through rows that multiply each other. Such a result becomes blank.

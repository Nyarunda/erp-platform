# Account rules and tax codes: plan

## Changes

| Part | Change |
| --- | --- |
| `db/migrations/00014_policies.sql` | Tables for tax codes, rates, tax groups, categories, tax rules, account rules, rounding and tax entries. New versions of `post_batch`, `reverse_batch`, `rules_of_accounts` and `ledger_differences` |
| `internal/finance/tax.go` | Tax codes, rates, groups and rules |
| `internal/finance/taxsplit.go` | The calculation of tax, for every document |
| `internal/finance/policies.go` | Kinds of documents, categories, account rules, and which rule wins |
| `internal/finance/preview.go` | Building the ledger lines of a document. Item 9 posts what this returns |
| `internal/finance/journals.go` | A tax code on a line |
| `internal/server/policies.go` | The addresses |
| `web` | Pages **Tax** and **Account rules**, linked from **Finance setup**. A tax column on journals, and the document on dimension rules |

## How it works

- **One way to find the winner.** Account rules and tax rules share the order: number of conditions, priority, depth of the dimension value. This is one fixed order, so three rules can never beat each other in a circle. Two rules tie when they fit the same document and are equal in it.
- **Ties are checked while saving**, under the lock that all changes of setup share. A unique key in the database also refuses two rules with the same conditions and priority. Finding the winner checks again and refuses a tie.
- **A document type is registered**, as account types are: its party, side of tax and line role. An app or a later module adds its own. The posting service knows none of them.
- **Tax is calculated in Go and checked in the database.** A line carries its taxes to `post_batch`. That function accepts them only when the account is that of the code, the rate is the one of the tax date, the amount fits the rate, and the record equals its ledger line. It writes `tax_entries` itself.
- **Used rates stay by a key.** `tax_entries` refers to the rate with its value and to the code with its kind, so the database refuses a change of either.
- **Rounding by document** rounds the running total, so the lines add up to the rounded tax of the document, and no line is off by more than one cent.
- **Amounts in `tax_entries` have the sign of the ledger:** a debit is positive.

## Slices

1. Migration and the posting service, tested in the database
2. Tax codes, groups and rules
3. Account rules, the winner and **Try the rules**
4. Tax on journals
5. Pages with tests, then a real browser
6. Guide, changelog, roadmap and handover note

## Risks

- **`post_batch` is copied whole into the migration**, as before, because PostgreSQL cannot change a part of a function. The old tests run on the new version.
- **A tie that appears later**, when the tree of a dimension changes. It cannot happen: two rules with different values of one dimension either never fit the same line, or one value is inside the other and wins. So moving a value needs no check.

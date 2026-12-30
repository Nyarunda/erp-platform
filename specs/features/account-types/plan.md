# Account types on journal lines: plan

| Part | Change |
| --- | --- |
| `db/migrations/00012_sub_accounts.sql` | Tables `posting_groups` and `sub_accounts`, the column `gl_entries.sub_account_id`, and new versions of `post_batch`, `reverse_batch`, `write_batch` and `ledger_differences` |
| `internal/finance/subaccounts.go` | The list of types, and reading and changing groups and sub-accounts |
| `internal/finance/journals.go`, `journalapproval.go` | The type on a typed line, and the sub-account on a posted one |
| `internal/finance/ledger.go` | The ledger of one sub-account, and the balances of all |
| `internal/server/subaccounts.go` | The addresses |
| `web/src/pages/SubAccountsPage.vue` | Customers, suppliers and bank accounts, one page for all types |
| `web/src/components/PostingGroups.vue` | The groups in **Finance setup** |
| New journal, journal, ledger and Excel lines | The type |

## Decisions

- **In the code, a customer, supplier or bank account is a sub-account.** Users never see that word.
- **The posted line itself is the detail.** `gl_entries.sub_account_id` names the customer. A second table with the same amounts could differ from the ledger; this cannot. It takes the place of `party_id` in the finance design, because one member can have several savings accounts and loans.
- **The posting service knows no types.** It gets a sub-account, finds the control account through its group, and checks that an account with a group never gets a line without one. The types and which ledger accounts they may use are a list in Go, like the kinds of documents for approvals.
- **Locks.** A posting locks its sub-accounts, then their groups, then the accounts. A change of a group or sub-account waits for it and then sees its lines, so the rules for posted ones hold when both happen at once.
- **Balances of sub-accounts are added up from the lines**, through their own index. No other total is stored.

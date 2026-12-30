# Posting and journals: plan

## Changes

| Part | Change |
| --- | --- |
| `db/migrations/00006_posting.sql` | Tables `gl_batches`, `gl_entries`, `gl_balances`, `dimension_rules`, `balancing_dimensions`, `journal_limits`, `document_numbers`, `journal_drafts`. Functions `post_batch`, `reverse_batch` and `ledger_differences` |
| `internal/finance` | `posting.go` explains refusals, `journals.go` and `postingrules.go` hold the rest |
| `internal/access` | Four permissions. A permission can include several others |
| `internal/server` | API addresses, and the limit on postings |
| `cmd/erp` | `check-ledger` |
| `web` | Pages **Journals**, one journal, and **Posting rules** |
| `internal/ledgertrial` | Removed. Its tests now run on the real ledger |

## How it works

- **One function writes.** `post_batch` checks, fills in defaults and adds clearing lines. `reverse_batch` turns the old lines round. Both end in `write_batch`, which the server's role cannot call.
- **Refusals** name a rule, like the period functions. They also carry the line, account and dimension, and the server makes the sentence.
- **Order of locks:** the request key, the accounts, the period, the journal number, then the balances sorted by account. The same order everywhere prevents most deadlocks.
- **The period row is locked for sharing**, so closing waits for a posting, and a later posting sees the closed period.
- **Accounts are locked for sharing** while posting, so that a change of type cannot slip in between.
- **A limited user** is checked after posting and before saving: every line written, defaults and clearing lines included, must be inside the user's limit. Otherwise everything is undone.
- **Journal numbers** come from a counter that is locked until the posting is saved. That gives no gaps, and lets journals of one company post one after the other. Modules give their own document number, so they do not wait there.
- **Amounts** travel as text and are added up with whole numbers in the browser, only to show the difference while typing.

## Differences from the finance design

- `gl_entries.party_id` comes with parties in item 9. It can be added without touching posted rows.
- `gl_batches` also holds the reference, description, company currency and a fingerprint of the request. `gl_entries` also holds the note, and whether the line was added automatically.
- Dimension rules belong to accounts and account groups, not to categories, because categories are shared by all companies.

## Slices

1. Tables and functions, with a test for each refusal, repeated requests, reversal, balances and many users at once
2. Permissions, rules, journals and API, with tests
3. Pages, with tests, then the whole flow in a real browser
4. Guides, changelog and roadmap

## Risks

- **`posted_xid` belongs to one database server.** After a restore on another server, old numbers can be higher than new ones. Item 20 uses this column for issued reports, and must deal with that first.
- **A run that posts several batches in one transaction** can lock balances in another order than its neighbour. PostgreSQL then stops one of them, and the user is asked to try again.
- **A combination of dimension values that nobody used before** is added by its first posting. Another posting with the same new combination waits for it. This happens once for each combination.

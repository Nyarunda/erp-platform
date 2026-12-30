# Working rules

| | |
| --- | --- |
| Project | Core ERP on one finance engine, with industry apps built around it later |
| State | Built: organisations, access, accounts, dimensions, periods, posting, journals, approvals, customers, suppliers, bank accounts, the trial balance, ledger detail, statements, account rules and tax codes. Next: roadmap item 9, invoices and open items. See the [handover note](docs/handover.md) |
| Stack | PostgreSQL, Go, Vue with Tailwind CSS. Libraries: see [tech-design](specs/tech-design.md#go-vue-and-the-ledger) |
| Tests and commands | See [Commands](#commands). Setup is in [docs/running.md](docs/running.md) |

These rules are for everyone who changes this repository, people and coding agents of any make. This file wins over surrounding code and general standards. If a rule is wrong, change it here first.

## Read before you start

| Document | Holds |
| --- | --- |
| [docs/handover.md](docs/handover.md) | Where the work stands, how to start, and known traps. Read it first when you are new here |
| [specs/brief.md](specs/brief.md) | The business: problem, users, what the product must do |
| [specs/tech-design.md](specs/tech-design.md) | How it is solved, with decisions and reasons |
| [specs/roadmap.md](specs/roadmap.md) | Ordered work with done criteria |
| [docs/finance/design.md](docs/finance/design.md) | Read before any finance change |
| [docs/finance/report-cases.md](docs/finance/report-cases.md) | Read before any change to reports: the cases that every statement must pass |
| [docs/finance/processes.md](docs/finance/processes.md) | Read before any change to tax, payments, bank, currency, collections or period-end runs |
| [docs/core/design.md](docs/core/design.md) | Read before any change to items, inventory, procurement, assets, payables, receivables or budgets |

## Git

- Never touch, stage or revert someone else's uncommitted files.
- Work on `feature/<slug>`, started from the latest `main`, one pull request per feature. Split a large feature into pull requests that each work by themselves.
- Never push to `main`. The owner merges, or tells you to merge a named pull request.
- A pull request says in plain language what changes for users, what was checked and how, what was not checked, and what to do after deploying. All checks on it must be green.
- When two open branches both add a migration, give them different numbers and say in the pull request which one merges first.
- Never commit secrets, client data or real personal data. Test data is invented.

## Working with the owner

- The owner decides the goal, reads plain language, and tries the pages. Explain a choice by what users will notice, not by code.
- Ask only when the answer changes the goal or cannot be undone later. Otherwise take the sensible default, write it under **Open questions** in the spec, and go on.
- Record each answer in the spec, and in the [owner decisions](specs/roadmap.md#owner-decisions) when it counts for more than one feature.
- Report honestly. Say which checks you ran, which failed, and which you could not run.

## Commands

| To | Run |
| --- | --- |
| Test the server and database rules | `go test ./...`, with `ERP_TEST_DATABASE_URL` set. Without a database the tests fail; they never skip |
| Check and test the pages | `npm run check` and `npm test` in `web` |
| Build everything | `npm run build` in `web`, then `go build -o bin/ ./cmd/erp` |
| Update generated code after changing SQL | `go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.32.0 generate` |

All of these also run on every pull request, the Go tests with `-race`, together with a check for weak dependencies and for secrets. See [checks.yml](.github/workflows/checks.yml).

## Code rules

- Each client has an own database. Read and write tenant data only through `InTenant`, which finds it. Never add a table or query that spans clients.
- Put business data in `db/migrations`, never in the directory (`db/directory`).
- Add an API address with `signedIn` or, for one company, `inCompany` in `internal/server`, and state the permission it needs. Add it to the lists in `access_test.go`.
- A role can be limited to a dimension value, such as a branch. An address that accepts part of the access (`Partly`) must limit what it returns. Check a single record with `Can` and its place.
- Add a permission in `internal/access/access.go` and its words in `web/src/permissions.ts`.
- Record changes to access and setup with `record`.
- Build pages from the shared classes and named colours in `web/src/style.css`. Never use a fixed colour such as `slate-600` in a page, because dark mode would break. Take icons from `@lucide/vue`.
- Give `run` of `useAction` a short text, such as `Account saved`, so that the user sees that a change worked. For work on many items, call `runAll` of `useProgress`, one request for each item. Each request must be safe to repeat.
- Add a type of account for journal lines, such as savings accounts, with `RegisterSubType` in `internal/finance/subaccounts.go`. Never add a type to the posting service.
- Add a kind of document with `RegisterDocumentType` and a new kind of line account with `RegisterLineRole`, both in `internal/finance/policies.go`. Get its accounts and tax from `BuildDocument`. Never choose an account or calculate tax anywhere else.
- Give a document that can need approval its own type in `internal/approval`. Call `Submit`, `Require`, `Finish` and `Free` as [its plan](specs/features/approvals/plan.md#how-a-module-uses-it) shows. Never build a second approval path.
- Tell users something only through `notify.Send`.
- Put settings of the finance module on **Finance setup**, or link to their page from there.
- Give a new page a `group` and an `icon` in `web/src/router.ts`. Add a menu group only with its first page.
- Post to the ledger only through `post_batch` and `reverse_batch`. Add a new refusal as a named rule in SQL and its words in `internal/finance/posting.go`.
- Add database changes as a new file in `db/migrations`. Never edit a migration that is on `main`.
- Never edit generated code in an sqlc folder, such as `financedb`. Change the SQL and generate it again.

## Finance rules

1. Only the posting service writes ledger entries, period balances, open items, and stock, asset and budget control entries. A document's detail and its ledger lines are written in one transaction.
2. Posted rows are never updated or deleted. Corrections are new batches: reversal, reclassification or adjustment.
3. Every batch balances, in total and for each value of the balancing dimension.
4. Period balances and stock balances are the only stored totals allowed. They are written in the same transaction as their entries, can be rebuilt from them, and are compared with them every night. Do not store any other balance.
5. Every table has `tenant_id` in its key and row security switched on, as a second safeguard next to own databases. Every key between tables includes it.
6. Money is a decimal type, never floating point: no `float64` in Go, and amounts travel to the browser as text. Store transaction, account and company amounts.
7. Members, students, tenants, customers, suppliers and policies are sub-accounts or contracts, and items are items. None of them is a dimension. The posted line itself names the sub-account, so never store its balance anywhere else.
8. Account choice, tax, statement layout and country rules are setup. Do not write them into code, and do not copy the posting service for a country or client.
9. Stock never goes negative, and a late cost is a new entry. Never recalculate posted stock movements.
10. A year is closed and reopened only through its functions, with a logged reason.
11. Period-end work uses the one run pattern: preview, post once, reverse as a whole.
12. Matching, tax returns and bank matching add link rows. They never change the entry they point to.

## Security rules

- Set the tenant inside each database transaction, for that transaction only. Connections are shared between requests.
- The server checks permission on every request, including which companies and dimension values the user may see.
- The application's database role can read ledger tables but cannot write to them.
- Limit rates and amounts on posting, payment, export and login. Alert on unusual volumes or record-by-record lookups.
- Errors shown to users carry no SQL, stack trace or internal path.
- Formulas entered by users run in the report formula language only, never as program code.

## Licences

Learn from ERPNext's structure but never copy its code: it is under GNU GPL version 3. Business Central's published code is under the MIT licence; keep its notice if any is reused.

## Feature loop

Each feature lives in `specs/features/<slug>/`, copied from [`_template`](specs/features/_template).

1. **Spec:** write requirements, plan and acceptance. No code before the spec.
2. **Implement:** small slices; build and test after each. If the code must differ, change the spec first.
3. **Test:** all tests pass. Then start the program and go through the whole feature in a real browser, also at a phone's width and in dark mode. List what needs a manual check. Never weaken or skip a test.
4. **Docs:** update the user guide and the changelog.
5. **User test scripts:** write `user-tests.json` in plain words, for the owner to follow.
6. **Finalise:** in the same pull request, move the feature to **Done** in the roadmap, adjust later items that it changed, update the handover note, and update the technical design if a decision changed. Then open the pull request. The owner merges.

## Before finishing a change

- [ ] Acceptance criteria are met, each by a test or a user script
- [ ] Tests pass, including tenant isolation and ledger immutability
- [ ] No rule above is broken
- [ ] The feature was tried in a real browser
- [ ] User guide, changelog, roadmap and handover note are updated
- [ ] No secrets or real client data are in the change

Write for the real users: plain English, short sentences, button names in **bold**.

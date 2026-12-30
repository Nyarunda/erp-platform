# Working rules

| | |
| --- | --- |
| Project | Core ERP on one finance engine, with industry apps built around it later |
| State | Design. No application code yet |
| Stack | PostgreSQL, Go, Vue with Tailwind CSS. Libraries are proposals until roadmap item 1 is done: see [tech-design](specs/tech-design.md) |
| Tests and commands | None yet. Roadmap item 1 adds them here |

This file wins over surrounding code and general standards. If a rule is wrong, change it here first.

## Read before you start

| Document | Holds |
| --- | --- |
| [specs/brief.md](specs/brief.md) | The business: problem, users, what the product must do |
| [specs/tech-design.md](specs/tech-design.md) | How it is solved, with decisions and reasons |
| [specs/roadmap.md](specs/roadmap.md) | Ordered work with done criteria |
| [docs/finance/design.md](docs/finance/design.md) | Read before any finance change |
| [docs/finance/processes.md](docs/finance/processes.md) | Read before any change to tax, payments, bank, currency, collections or period-end runs |
| [docs/core/design.md](docs/core/design.md) | Read before any change to items, inventory, procurement, assets, payables, receivables or budgets |

## Git

- Never touch, stage or revert someone else's uncommitted files.
- Work on `feature/<slug>`, one pull request per feature. Merge only when the owner says so.
- Never commit secrets, client data or real personal data. Test data is invented.

## Finance rules

1. Only the posting service writes ledger entries, period balances, open items, and stock, asset and budget control entries. A document's detail and its ledger lines are written in one transaction.
2. Posted rows are never updated or deleted. Corrections are new batches: reversal, reclassification or adjustment.
3. Every batch balances, in total and for each value of the balancing dimension.
4. Period balances and stock balances are the only stored totals allowed. They are written in the same transaction as their entries, can be rebuilt from them, and are compared with them every night. Do not store any other balance.
5. Every table has `tenant_id` in its key and row security switched on. Every key between tables includes it.
6. Money is a decimal type, never floating point: no `float64` in Go, and amounts travel to the browser as text. Store transaction, account and company amounts.
7. Members, students, tenants, suppliers and policies are parties or contracts, and items are items. None of them is a dimension.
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
3. **Test:** all tests pass. List what needs a manual check. Never weaken or skip a test.
4. **Docs:** update the user guide and the changelog.
5. **User test scripts:** write `user-tests.json` in plain words.
6. **Finalise:** merge on the owner's word, update the roadmap, and update the technical design if a decision changed.

## Before finishing a change

- [ ] Acceptance criteria are met, each by a test or a user script
- [ ] Tests pass, including tenant isolation and ledger immutability
- [ ] No rule above is broken
- [ ] User guide, changelog and roadmap are updated
- [ ] No secrets or real client data are in the change

Write for the real users: plain English, short sentences, button names in **bold**.

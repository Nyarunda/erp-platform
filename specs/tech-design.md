# Technical design

The full finance design, with tables and test results, is in [docs/finance/design.md](../docs/finance/design.md). This page holds the decisions that every feature must follow.

## Shape

One application with clear internal modules. It is not split into separate services.

```mermaid
flowchart TD
  subgraph Apps[Industry apps]
    sacco[SACCO] ~~~ ins[Insurance] ~~~ prop[Property] ~~~ sch[Schools]
  end
  Apps -->|posting request| core
  subgraph core[Finance core]
    pol[Posting policies] --> dim[Dimensions] --> posting[Posting service] --> gl[Ledger, balances, open items]
    gl --> rep[Report engine]
  end
  core --> plat[Platform: tenants, access, audit, app install]
```

Apps call the core through its interfaces and never write to its tables.

| Interface | Does |
| --- | --- |
| Post | Checks and writes one balanced batch; a repeated request posts once |
| Reverse | Posts the opposite batch and frees what the original settled |
| Settle | Applies receipts and payments to open items |
| Periods | Opens, closes and reopens periods and years |
| Report | Runs a report definition for a company, period and breakdown |

## Decisions

| Decision | Choice | Why | Status |
| --- | --- | --- | --- |
| Database | PostgreSQL | Row security and exact snapshots are built in | Recommended, prototyped |
| Tenant isolation | Shared tables with row security; own database for clients who need it | One schema for cloud and client servers | Recommended, prototyped |
| Ledger | Entries are never edited; reversal is recorded on the new batch | Clean audit trail | Decided |
| Period balances | Stored, in the same transaction as the ledger | Statements took under 0.1 seconds instead of up to 6 on 5 million lines | Recommended, prototyped |
| Busy accounts | Each balance may be spread over up to four rows | Users posting to one bank account wait less | Recommended, prototyped |
| Dimensions | Unlimited, in trees, stored as dimension sets | New analysis without new columns | Decided |
| Branch or fund balance | Clearing lines are added automatically | Each branch has its own balance sheet | Recommended, prototyped |
| Posting policies | Several may contribute; one winner per line role, most specific first | Avoids large setup tables; ties are found when saving | Recommended |
| Currency | Transaction, account and company amounts from day one | Adding them later means rewriting history | Recommended |
| Reports | Rows, columns and breakdowns are versioned setup | No code for a new statement | Recommended, engine prototyped |
| Backend | Go | Owner's choice. One program file to install, in our cloud or on a client's server | Decided 30 December 2026 |
| Frontend | Vue with Tailwind CSS | Owner's choice | Decided 30 December 2026 |
| Libraries | See [Go, Vue and the ledger](#go-vue-and-the-ledger) | Small, widely used parts instead of a large framework | Proposal, tested in roadmap item 1 |

### Stored balances are an exception

Our general rule is to compute balances and never store them twice. Period balances break it for speed, under three conditions: only the posting service writes them, they can be rebuilt from the ledger, and a nightly check reports any difference.

### Go, Vue and the ledger

The database holds the posting functions, row security and balances, so the finance design does not change with the stack. Finance tables and functions are written as SQL migrations, and Go calls the functions.

| Need | Proposal |
| --- | --- |
| Database access | pgx, with sqlc to generate Go code from our SQL. No object mapper: keys have several columns and the SQL must stay visible |
| Migrations | goose, with plain SQL files |
| Money in Go | shopspring/decimal. Go has no built-in decimal type, and `float64` is never used for money |
| Money in the browser | The API sends amounts as text, because JavaScript numbers lose precision. The server does every calculation that is saved or reported |
| Screens | Vue 3 with TypeScript, Vite, Vue Router, Pinia and Tailwind CSS |

**Tenant setting.** Database connections are shared between requests. Set the tenant inside each transaction, for that transaction only, so that it can never carry over to the next request. A query without a tenant returns no rows. Test both.

**What we now build ourselves.** Go has no ready-made administration screens, user accounts or permissions. Roadmap item 1 covers the application skeleton and item 2 covers sign-in, roles and permissions. Setup screens are built with each feature.

**Report engine.** The prototype engine is Python and was always throwaway. Item 7 writes it in Go, with the same test cases. The measured speeds come mainly from the database, but measure them again in Go.

## Security baseline

Attack tools now automate a whole intrusion, and financial services are a target. These points apply from the first release:

| Risk | What we do |
| --- | --- |
| Reading another client's or branch's records | Row security in the database and a permission check on every request |
| Forged or stolen sign-in | Multi-factor sign-in for finance and administrator roles; short sessions; signed single sign-on responses are verified |
| Direct change to the ledger | The application role cannot write ledger tables; the audit log is copied outside the database |
| Fast automated posting or data export | Limits on rate, amount and volume, with alerts |
| Injection through formulas, filters or uploads | A small formula language, parameterised queries, checked file types |
| Secrets in code or builds | A secret store, and scanning in every build |
| Forgotten entry points | One list of all public addresses; administration is not on the public internet |
| Weak supplier or package | Locked versions, dependency checks and least access for integrations |
| Details leaked in errors | Plain messages for users; detail stays in internal logs |

## Testing

- **Finance rules:** tested against a real PostgreSQL database, including two users posting at once.
- **Every table:** a test shows that one tenant cannot see another's rows.
- **Statements:** balance sheet balances, cash flow agrees with cash, aged balances agree with the control account.
- **Speed:** a year-to-date statement within 2 seconds at the 95th percentile, on 5 million ledger lines on the target server.

## Not designed in detail yet

Posting policy format, tax, bank matching, revaluation, budget approval, access roles, app installation and client-server deployment. Each gets its own feature spec.

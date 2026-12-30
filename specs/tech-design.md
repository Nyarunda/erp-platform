# Technical design

The full designs are in [finance](../docs/finance/design.md), with test results, [finance processes](../docs/finance/processes.md) and [core modules](../docs/core/design.md). This page holds the decisions that every feature must follow.

## Shape

One application with clear internal modules. It is not split into separate services.

```mermaid
flowchart TD
  subgraph Apps[Industry apps: later, by client]
    sacco[SACCO] ~~~ ins[Insurance] ~~~ prop[Property] ~~~ sch[Schools]
  end
  subgraph Mods[Core modules]
    items[Items] ~~~ inv[Inventory] ~~~ proc[Procurement] ~~~ fa[Fixed assets]
    ap[Payables] ~~~ ar[Receivables] ~~~ bud[Budgets]
  end
  Apps -->|documents| Mods
  Apps -->|posting request| core
  Mods -->|posting request| core
  subgraph core[Finance engine]
    pol[Posting policies] --> dim[Dimensions] --> posting[Posting service] --> gl[Ledger, balances, open items]
    gl --> rep[Report engine]
  end
  core --> plat[Platform: tenants, access, audit, app install]
```

Modules and apps call the finance engine through its interfaces and never write to its tables. Apps call the core modules in the same way.

| Interface | Does | State |
| --- | --- | --- |
| Post | Checks and writes one balanced batch; a repeated request posts once | Built, except closing a year |
| Reverse | Posts the opposite batch and frees what the original settled | Built. Settled items come in item 9 |
| Settle | Matches receipts, payments, credits and advances to open items, and unmatches them | Items 9 and 10 |
| Run | Previews, posts and reverses a period-end run | Item 14 |
| Check budget | Checks the available amount and reserves it in one step | Item 15 |
| Periods | Opens, closes and reopens periods and years | Built for periods. Closing a year is item 20 |
| Report | Runs a report definition for a company, period and breakdown | Built, `RunStatement` |
| Approve | Asks for approval of a document and refuses it without one | Built |

## Where the code is

| Folder | Holds |
| --- | --- |
| `cmd/erp` | The program and its commands |
| `internal/server` | Every web address, with the permission it needs |
| `internal/access` | Sign-in, users, roles, permissions and the activity records |
| `internal/finance` | Accounts, dimensions, periods, posting, journals, sub-accounts and the ledger |
| `internal/approval`, `internal/notify` | The approval engine, and notifications |
| `internal/database`, `db/directory` | Finding, creating and updating each client's database |
| `db/migrations` | Tables and database functions of a client's database |
| `internal/testdb` | A fresh database for each test |
| `web/src` | Pages, shared components, and `style.css` with the look |

A file named `queries.sql` in a module is turned into Go code by sqlc, in the folder next to it that ends in `db`.

## Decisions

| Decision | Choice | Why | Status |
| --- | --- | --- | --- |
| Database | PostgreSQL | Row security and exact snapshots are built in | Built in item 1 |
| Tenant isolation | An own database for each client, found through a small directory. `tenant_id` and row security stay as a second safeguard | Owner's choice. One client can be backed up, restored or moved alone, and one client's fault stays with that client | Decided 30 December 2026, replacing shared tables. Built |
| Ledger | Entries are never edited; reversal is recorded on the new batch | Clean audit trail | Built in item 5 |
| Period balances | Stored, in the same transaction as the ledger | Statements took under 0.1 seconds instead of up to 6 on 5 million lines | Built in item 5 |
| Busy accounts | Each balance may be spread over up to four rows | Users posting to one bank account wait less | Built in item 5 |
| Dimensions | Unlimited, in trees, stored as dimension sets | New analysis without new columns | Built in item 3 |
| Branch or fund balance | Clearing lines are added automatically | Each branch has its own balance sheet | Built in item 5 |
| Module detail | Stock, assets and open items are written in the same transaction as the ledger | Each module always agrees with its control account | Recommended |
| Customers, suppliers and bank accounts | A sub-account on the ledger line itself. Its group gives the control account, which then takes no other lines. An app registers its own types, such as savings accounts | The detail cannot differ from the ledger, and a new type needs no change to the posting service | Built with account types |
| Stock value | Weighted average for each location; no negative stock; late costs are new entries | Exact cost, and nothing posted is rewritten | Recommended, rules simulated |
| Goods received | Posted at once against goods received not invoiced | Stock and debts are right before the invoice arrives | Recommended |
| Depreciation | Main book posts, other books report; one run with a preview | Tax and accounting lives can differ | Recommended |
| Budget control | Requests reserve and orders commit, under a lock | Overspending is stopped before the order | Recommended |
| Period-end work | One run pattern for depreciation, deferrals, allocations, revaluation and provisions | Each run posts once and reverses as a whole | Recommended |
| Currency revaluation | Restates each open item, no reversal next period | Every document shows its current value | Recommended, rules simulated |
| Matching and tax returns | Link rows; the entries never change | Filed returns and matched items can be proved later | Recommended |
| Posting policies | One winner per line role: most conditions, then priority, then the deepest dimension value | Avoids large setup tables; ties are refused when saving | [Built](features/posting-policies/plan.md) |
| Currency | Transaction, account and company amounts from day one | Adding them later means rewriting history | Built in item 5. Rates and revaluation come in item 18 |
| Reports | Rows, columns and breakdowns are versioned setup | No code for a new statement | Built in item 7 |
| Sign-in | Organisation code, email, password and a phone code for every user, in one step | A stolen password is not enough, and a wrong answer shows nothing | Built in item 2 |
| Permissions | Fixed list in code; roles are each tenant's setup, given for all companies or for one | New clients need no code | Built in item 2 |
| Limits by branch | A role is given for one dimension value and everything below it. A check for the whole company fails for a limited user | A feature that forgets about limits refuses, and does not show too much | Built in item 3 |
| Accounts and categories | Accounts form a tree for each company; categories form one tree for the organisation. The category gives the kind | Reports keep working when a chart changes | Built in item 3 |
| Periods | A period is not open yet, open, adjusting or closed. Only database functions change it, and they refuse a wrong order | A wrong date cannot post into a future month, and no program mistake can reopen a reported one | Built in item 4 |
| Posting | Two database functions write the ledger, `post_batch` and `reverse_batch`. The server's role can only call them. A refusal names a rule, and the server makes the sentence | No program mistake can write a wrong entry, and every module gets the same checks | Built in item 5 |
| Balance on any date | The stored balances of earlier periods plus the entries of the current one. One statement reads the balances and the lines | Ledger detail stays fast on a large ledger, and its lines always add up | Built in item 6 |
| Work on many documents | The page sends one request for each and shows the progress. Each document is saved by itself | Nobody waits for a long job, it can stop at any point, and there is no background job to get stuck | Built with journal batches |
| Approvals | One engine for every document. A document gives its amount, the dimension values of its lines and a fingerprint of its content, and asks again when it is completed. A request copies its steps from the setup | A new document type needs no new approval code, a later change of the document or the setup cannot pass unseen, and amounts come from the ledger lines | Built with journals |
| Substitutes | Looked up when someone answers. Nothing is reassigned | They work at once for older requests too, and end by themselves | Built with approvals |
| Notifications and reminders | In the app, written by one function. The server sends reminders every hour, and several servers can do it at once | No separate job to install, and email can be added in one place | Built with approvals |
| Backend | Go | Owner's choice. One program file to install, in our cloud or on a client's server | Decided 30 December 2026 |
| Frontend | Vue with Tailwind CSS | Owner's choice | Decided 30 December 2026 |
| Libraries | See [Go, Vue and the ledger](#go-vue-and-the-ledger) | Small, widely used parts instead of a large framework | Tested in roadmap item 1 |

### Stored balances are an exception

Our general rule is to compute balances and never store them twice. Period balances and stock balances break it for speed and safe checking of quantity, under three conditions: only the posting service writes them, they can be rebuilt from their entries, and a nightly check reports any difference.

### Go, Vue and the ledger

The database holds the posting functions, row security and balances, so the finance design does not change with the stack. Finance tables and functions are written as SQL migrations, and Go calls the functions.

| Need | Choice |
| --- | --- |
| Database access | pgx, with sqlc to generate Go code from our SQL. No object mapper: keys have several columns and the SQL must stay visible |
| Migrations | goose, with plain SQL files |
| Money in Go | shopspring/decimal. Go has no built-in decimal type, and `float64` is never used for money |
| Money in the browser | The API sends amounts as text, because JavaScript numbers lose precision. The server does every calculation that is saved or reported |
| Screens | Vue 3 with TypeScript, Vite, Vue Router, Pinia and Tailwind CSS |
| Look | Named colours for light and dark in `style.css`, the Geist font and Lucide icons, all from our own server. See [app design](features/app-design/requirements.md) |
| Web server | Go's standard library. No web framework is needed |

**What the trial showed.** On PostgreSQL 16 and 18, Go kept tenants apart on shared connections, and 20-digit amounts stayed exact through pgx, sqlc, decimal and JSON. The trial is gone since item 5, and its tests run on the real ledger. Two points to know:

- PostgreSQL silently rounds an amount with more than four decimals when it is stored. The posting function refuses it.
- TypeScript stays on version 6 for now, because the Vue type checker does not work with version 7.0 and later yet.

**Finding a client's database.** The directory database holds only organisation codes, tenant numbers and database names. Sign-in starts from the code; the session cookie carries the number. The server opens a client's database when its first user arrives, and checks that its role is safe, its tables are up to date and it holds that client. `erp create-tenant` creates the database, and `erp migrate` updates all of them one by one. See [own databases](features/own-databases/requirements.md).

**What it costs.** Every table change runs once for each client, connections are shared between fewer users, and there are no queries across clients. Connections are limited to 80 in all. A busy system with many active clients will need a larger PostgreSQL limit or a connection pooler; measure this in the hosting feature. One server role reaches every client's database for now, so each client needs a separate database password before real clients go live. The hosting feature adds it.

**Tenant setting.** Database connections are shared between requests. Set the tenant inside each transaction, for that transaction only, so that it can never carry over to the next request. A query without a tenant returns no rows. Test both.

**Access.** Each API request runs in one transaction that sets the tenant, reads the session and permissions, checks them and does the work. Changes to access in one tenant wait for each other. Tenants and their databases are created only by a command with the owner role, so no web address can do it. Every activity record is also a line in the server log; hosting must send that log to another place.

**What we now build ourselves.** Go has no ready-made administration screens, user accounts or permissions. Roadmap item 1 covers the application skeleton and item 2 covers sign-in, roles and permissions. Setup screens are built with each feature.

**Report engine.** The prototype engine is Python and was always throwaway. The engine in `internal/finance` was written new in Go. It passes the same [report cases](../docs/finance/report-cases.md), and its [speed](features/report-engine/plan.md#speed) was measured again.

## Security baseline

Attack tools now automate a whole intrusion, and financial services are a target. These points apply from the first release:

| Risk | What we do |
| --- | --- |
| Reading another client's or branch's records | An own database for each client, row security in it, and a permission check on every request |
| Forged or stolen sign-in | A second factor for every user; short sessions; signed single sign-on responses are verified |
| Direct change to the ledger | The application role cannot write ledger tables, and nobody can change a posted row; the audit log is copied outside the database |
| Fast automated posting or data export | Limits on rate, amount and volume, with alerts |
| Injection through formulas, filters or uploads | A small formula language, parameterised queries, checked file types |
| Secrets in code or builds | A secret store, and scanning in every build |
| Forgotten entry points | One list of all public addresses; administration is not on the public internet |
| Weak supplier or package | Locked versions, dependency checks and least access for integrations |
| Details leaked in errors | Plain messages for users; detail stays in internal logs |

## Testing

- **Finance rules:** tested against a real PostgreSQL database, including two users posting at once.
- **Every table:** a test shows that one tenant cannot see another's rows, in its own database or in the wrong one.
- **Modules:** each one agrees with its control account after random sequences of receipts, issues, invoices, reversals and runs.
- **Statements:** balance sheet balances, cash flow agrees with cash, aged balances agree with the control account.
- **Speed:** a year-to-date statement within 2 seconds at the 95th percentile, on 5 million ledger lines on the target server.

## Not designed in detail yet

Country packs with ready tax codes, bank file formats, app installation and client-server deployment. Each gets its own feature spec.

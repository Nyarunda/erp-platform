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
| Application stack | Python with Django, React with TypeScript | The prototype engine is Python; Django brings admin, access and migrations | **Proposal, to confirm** |

### Stored balances are an exception

Our general rule is to compute balances and never store them twice. Period balances break it for speed, under three conditions: only the posting service writes them, they can be rebuilt from the ledger, and a nightly check reports any difference.

### Django and the ledger

Finance tables use keys made of several columns, row security and database functions. Write them as SQL migrations and call the functions from Django. Test this in roadmap item 1 before confirming the stack.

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

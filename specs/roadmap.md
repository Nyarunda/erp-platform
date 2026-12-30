# Roadmap

Work from top to bottom. Each item becomes a feature in `specs/features/<slug>/` before any code is written. New here? Start with the [handover note](../docs/handover.md).

**Done** always means the [checklist in the working rules](../AGENTS.md#before-finishing-a-change), and what the table says for the item.

## Done

All of this is built, tested and on `main`. The right column is for the owner, and holds up nothing.

| Item | Left to check |
| --- | --- |
| Finance and reporting design, revision 2 | Owner's review of the recommended decisions |
| Core modules design | Owner's review of the [decisions to confirm](../docs/core/design.md#decisions-to-confirm) |
| Finance processes check, 42 processes | Owner's review of the [decisions to confirm](../docs/finance/processes.md#decisions-to-confirm) |
| Core ERP first, industry apps by client | Nothing |
| Application stack: Go, Vue and Tailwind CSS | Nothing |
| [An own database for each client](features/own-databases/requirements.md), decided by the owner on 30 December 2026 in place of shared tables | The two [user scripts](features/own-databases/user-tests.json) |
| Item 1, [project foundation](features/project-foundation/requirements.md) | The two [user scripts](features/project-foundation/user-tests.json) |
| Item 2, [tenants, companies, sign-in and access](features/tenants-and-access/requirements.md) | The four [user scripts](features/tenants-and-access/user-tests.json), and the [open questions](features/tenants-and-access/requirements.md#open-questions) |
| Item 3, [accounts, categories and dimensions](features/accounts-and-dimensions/requirements.md) | The three [user scripts](features/accounts-and-dimensions/user-tests.json), and the [open questions](features/accounts-and-dimensions/requirements.md#open-questions) |
| Item 4, [fiscal years and periods](features/fiscal-years-and-periods/requirements.md) | The two [user scripts](features/fiscal-years-and-periods/user-tests.json), and the [open questions](features/fiscal-years-and-periods/requirements.md#open-questions) |
| Item 5, [posting service and journals](features/posting-and-journals/requirements.md) | The three [user scripts](features/posting-and-journals/user-tests.json) |
| Item 6, [trial balance and ledger detail](features/trial-balance-and-ledger/requirements.md) | The two [user scripts](features/trial-balance-and-ledger/user-tests.json), and the [open questions](features/trial-balance-and-ledger/requirements.md#open-questions) |
| [Journal templates, batches and progress](features/journal-batches/requirements.md), asked for by the owner | The three [user scripts](features/journal-batches/user-tests.json) |
| [Dimension order and combinations](features/dimension-combinations/requirements.md), asked for by the owner on 30 December 2026 | The two [user scripts](features/dimension-combinations/user-tests.json), and the [open question](features/dimension-combinations/requirements.md#open-questions) |
| [Journals from Excel, vouchers and more checks](features/journal-files-and-checks/requirements.md), asked for by the owner | The three [user scripts](features/journal-files-and-checks/user-tests.json) |
| Item 5a, [approvals, substitutes and notifications](features/approvals/requirements.md), asked for by the owner on 30 December 2026. Journals use it first | The four [user scripts](features/approvals/user-tests.json), and the [open questions](features/approvals/requirements.md#open-questions) |
| [Account types on journal lines](features/account-types/requirements.md): customers, suppliers and bank accounts, asked for by the owner on 30 December 2026. Taken forward from items 9 and 16 | The three [user scripts](features/account-types/user-tests.json), and the [open question](features/account-types/requirements.md#open-questions) |
| [App design](features/app-design/requirements.md): side menu, light and dark colours, phone width | The two [user scripts](features/app-design/user-tests.json) |

## Next, in order

| No. | Feature | Why now | Done when |
| --- | --- | --- | --- |
| 7 | Report engine and common statements. [More](#item-7-report-engine-and-common-statements) | The main improvement over other products; written new in Go | Balance sheet, income statement, cash flow and changes in equity run from setup, and pass the [report cases](../docs/finance/report-cases.md) |
| 8 | Posting policies and tax codes | Every module needs automatic accounts, and invoices need tax | A finance administrator changes an account rule or a tax rate without code, a tie between two rules is refused when saving, and a new rate changes no posted document |
| 9 | Invoices and open items, on the customers and suppliers that exist already | Procurement ends in a supplier invoice, so this comes first | Service invoices, credit notes and instalments post, and aged balances equal the control account on any date |
| 10 | Payments and matching, on the bank accounts that exist already | Completes payables and receivables | Payments, advances, discounts and withholding tax post, can be unmatched, and a payment batch needs two people through the approval engine |
| 11 | Items, categories and units | Shared by inventory, procurement and assets | One item list serves buying, selling, stock and assets |
| 12 | Inventory | Procurement needs somewhere to receive goods | Stock is received, issued, transferred and counted, never goes below nil, and its value equals the ledger |
| 13 | Procurement | Joins items, stock and payables | A request becomes an approved order, receipt, matched invoice and payment |
| 14 | Period-end runs, with fixed assets first | One pattern serves depreciation and every later run | A bought asset is depreciated each month and sold, the register equals the ledger, and a repeated run posts nothing new |
| 15 | Budgets and spending control | Needs actual costs and orders to compare | An order above the available budget is stopped, also when two people order at once, and one report shows budget, actual, commitments and available |
| 16 | Bank matching, on the bank accounts that exist already | Needed before a client goes live | A statement is imported and matched, the difference is nil, and a statement imported twice counts once |
| 17 | Tax return and settlement | Needed before a client goes live | A filed return equals the tax accounts and never changes |
| 18 | Accruals, deferrals, allocations and currency | The remaining period-end runs | Each run previews, posts once and reverses as a whole |
| 19 | Collections and bad debts | Keeps receivables at their real value | Reminders go out, and the provision equals the aged table |
| 20 | Year end and issued reports | Completes the accounting cycle | A year closes, reopens with a reason, and issued reports stay unchanged |
| 21 | Opening balances | The last step before the first client | A client's old balances load, and the opening clearing account ends at nil |

The setup screens for each area are part of its feature. So is its [period lock](../docs/finance/processes.md#period-locks), starting with item 9. Items 1 to 21 together are the first release. The tests for items 8 to 21 start from the list [accepted when](../docs/finance/processes.md#accepted-when).

### Item 7: report engine and common statements

Being built now. See the [handover note](../docs/handover.md#where-it-stands).

Done when:

1. Finance staff copy a standard statement, change its rows and columns on screen, and use it, with no code.
2. The balance sheet, income statement, cash flow and changes in equity run for any company from setup.
3. A definition cannot be activated while an account is missing or counted twice. The answer names the accounts.
4. Every change makes a new version, and an older one can still be opened.
5. Columns compare periods and years. A column without earlier data stays blank.
6. A statement can be split by any level of a dimension, with a “not set” part, and limited to several values at once.
7. Every figure opens the ledger lines behind it, on the ledger page that exists.
8. A user who is limited to a branch gets that branch only, also behind a figure and in a file.
9. A statement can be saved as Excel and PDF.
10. A year-to-date statement on 5 million ledger lines appears within 2 seconds at the 95th percentile.

Not in item 7: budget columns (item 15), issued reports that never change (item 20), statistics in formulas, scheduled reports, consolidation and IFRS 18 layouts.

### What the features built along the way change

| Item | What exists already | What is left for it |
| --- | --- | --- |
| 8 | [Groups](features/account-types/requirements.md#setup) choose the control account of a customer, supplier or bank account. [Dimension rules](features/posting-and-journals/requirements.md#dimension-rules-and-the-balancing-dimension) set defaults for each account | Policies choose the other accounts of a document. Do not choose the control account a second time. Add dimension rules by type of document |
| 9 | Customers and suppliers for each company, with their balance on the ledger line itself | Addresses, tax numbers, terms and credit limits; one shared record for someone who is both customer and supplier; usual dimension values; open items and ageing; a search on the server for long lists |
| 9, 10, 13 | The [approval engine](features/approvals/plan.md#how-a-module-uses-it), with substitutes, reminders and notifications | Register the document type and call the engine. A payment batch, an order and later documents need no approval code of their own |
| 10, 16 | Bank accounts as records, also in another currency | Payments and statement lines point to them. Do not add a second list |
| 9, 11 | Order of dimensions, and combinations that are not allowed. Both count for every module | Usual dimension values on customers, suppliers and items |
| 14, 18 | Journal templates and batches, and the shared progress window | Recurring and reversing journals as runs. Templates never post by themselves |
| 20 | `post_batch` refuses the class for closing a year, and `gl_batches.posted_xid` is stored for issued reports | A function that closes and reopens a year. Solve the [restore problem](features/posting-and-journals/plan.md#risks) of `posted_xid` first |
| 21 | Journal lines from Excel | Loading open documents, stock and assets one by one, with a preview |

### Small things left open

Add each to the feature that needs it, or ask the owner: figures and tasks on the first page, a search over everything, the company and period choices in the menu, attached files on documents, a balancing account on the same journal line, many journals from one workbook, and a chart of accounts from a file.

## Later

- Industry apps with their report packs, such as SACCO, insurance, schools and property. Client demand sets the order. Each must work with no change to the posting service
- Sales quotations, orders and price lists
- First in, first out stock value
- Group consolidation with eliminations and minority shares
- Trade between own companies
- Cash forecast, staff expense claims, asset maintenance, and electronic invoicing by country
- IFRS 18 and country statement layouts
- Scheduled reports by email, after email itself

## Before the first real client goes live

The hosting feature brings most of these. It can be built at any time before go-live, next to items 7 to 21.

| Needed | Why |
| --- | --- |
| A separate database password for each client | One server role reaches every client's database for now |
| HTTPS | Sign-in works without it only on `localhost` |
| The real network address of each user | Behind a proxy, wrong tries by one person would stop sign-in for everyone |
| Scheduled backups of every client's database and the directory, with a tested restore | The [steps](../docs/backup.md) are done by hand for now |
| Email | For set-up links, notifications and reminders. See [what it needs](features/approvals/requirements.md#what-email-would-need) |
| `erp check-ledger` every night, with an alert | It is run by hand for now |
| The server log, with every activity record, sent to another place | Someone who breaks in could otherwise remove the traces |
| Limits on database connections, measured with many clients | See [what it costs](tech-design.md#go-vue-and-the-ledger) |
| An installer for a client's own server | The same product runs in our cloud or at the client |

## Owner decisions

### Decided on 30 December 2026

| Decision | Where |
| --- | --- |
| Go, Vue and Tailwind CSS | [Technical design](tech-design.md#go-vue-and-the-ledger) |
| A separate database for each client | [Own databases](features/own-databases/requirements.md) |
| The core ERP first. Industry apps come later, in the order clients need them | [Brief](brief.md#limits) |
| Approval of journals is off until a client switches it on | [Approvals](features/approvals/requirements.md) |
| A reversal is never dated before its journal | [Posting and journals](features/posting-and-journals/requirements.md#open-questions) |
| The balancing dimension is changed only in **Finance setup**. After the first posting it needs a reason, and is recorded | [Journal batches](features/journal-batches/requirements.md#finance-setup-in-one-place) |
| Screens follow the style of Studio Admin | [App design](features/app-design/requirements.md) |
| Journal lines have a type: G/L account, customer, supplier or bank account | [Account types](features/account-types/requirements.md) |

### Still open

Work goes on with the recommendation until the owner answers. Ask again before the item in the last column.

| Question | Recommendation | Needed before |
| --- | --- | --- |
| Must a reversal be approved when approvals are on? | No. It needs a reason and is recorded | A client switches approvals on |
| Is Kenya the main market? | Yes, so shillings, M-Pesa and KRA rules come first | Item 8, for tax |
| Which accounting standard? | A general layout first, then the first client's | Country layouts. Item 7 can start without it |
| Average cost for stock? | Weighted average for each location, and no negative stock | Item 12 |

Smaller questions with a default stand under **Open questions** in each feature, and under decisions to confirm in the [core](../docs/core/design.md#decisions-to-confirm) and [finance processes](../docs/finance/processes.md#decisions-to-confirm) designs.

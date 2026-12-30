# Roadmap

Work from top to bottom. Each item becomes a feature in `specs/features/<slug>/` before any code is written.

## Done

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
| 7 | Report engine and common statements | The main improvement over other products; written new in Go | Balance sheet, income statement, cash flow and changes in equity run from setup |
| 8 | Posting policies and tax codes | Every module needs automatic accounts, and invoices need tax | A finance administrator changes an account rule or a tax rate without code |
| 9 | Invoices and open items, on the customers and suppliers that exist already | Procurement ends in a supplier invoice, so this comes first | Service invoices, credit notes and instalments post, and aged balances equal the control account on any date |
| 10 | Payments and matching | Completes payables and receivables | Payments, advances, discounts and withholding tax post, can be unmatched, and a payment batch needs two people through the approval engine |
| 11 | Items, categories and units | Shared by inventory, procurement and assets | One item list serves buying, selling, stock and assets |
| 12 | Inventory | Procurement needs somewhere to receive goods | Stock is received, issued, transferred and counted, and its value equals the ledger |
| 13 | Procurement | Joins items, stock and payables | A request becomes an approved order, receipt, matched invoice and payment |
| 14 | Period-end runs, with fixed assets first | One pattern serves depreciation and every later run | A bought asset is depreciated each month and sold, and the register equals the ledger |
| 15 | Budgets and spending control | Needs actual costs and orders to compare | An order above the available budget is stopped, and one report shows budget, actual, commitments and available |
| 16 | Bank matching | Needed before a client goes live | A statement is imported and matched, and the difference is nil |
| 17 | Tax return and settlement | Needed before a client goes live | A filed return equals the tax accounts and never changes |
| 18 | Accruals, deferrals, allocations and currency | The remaining period-end runs | Each run previews, posts once and reverses as a whole |
| 19 | Collections and bad debts | Keeps receivables at their real value | Reminders go out, and the provision equals the aged table |
| 20 | Year end and issued reports | Completes the accounting cycle | A year closes, reopens with a reason, and issued reports stay unchanged |
| 21 | Opening balances | The last step before the first client | A client's old balances load, and the opening clearing account ends at nil |

The setup screens for each area are part of its feature. So is its [period lock](../docs/finance/processes.md#period-locks), starting with item 9. Items 1 to 21 together are the first release.

## Later

- Industry apps with their report packs, such as SACCO, insurance, schools and property. Client demand sets the order. Each must work with no change to the posting service
- Sales quotations, orders and price lists
- First in, first out stock value
- Group consolidation with eliminations and minority shares
- Trade between own companies
- Cash forecast, staff expense claims, asset maintenance, and electronic invoicing by country
- IFRS 18 and country statement layouts
- Notifications by email. See [what it needs](features/approvals/requirements.md#what-email-would-need)
- Scheduled reports by email
- Client-server installer and hosting, with HTTPS, the real network address of each user, scheduled backups of every client's database, connection limits, and a separate database password for each client. All of this is needed before the first real client goes live

## Owner decisions

| Decision | Recommendation | Needed before |
| --- | --- | --- |
| Stock value method | Weighted average, no negative stock | Item 12 |
| Countries and accounting standard | General layout first, then the first client's | Item 8 for tax |

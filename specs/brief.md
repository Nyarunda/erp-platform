# Brief

## Problem

We supply separate systems to insurers, property managers, SACCOs and schools. Each needs the same accounting, purchasing, stock and asset records, and building them again for each one is slow and gives different answers. General products fit parts of the need, but clients then depend on code changes for their own structure and reports.

## What we are building

A core ERP that any business can use by itself, with industry apps built around it later. The core covers finance, items, inventory, procurement, fixed assets with depreciation, payables, receivables and budgets. All of them post through one finance engine.

A client is set up, not programmed: companies, accounts, dimensions, posting rules, items, approvals, periods and reports are all configuration. The same product runs in our cloud or on a client's own servers.

## Who uses it

| User | Needs to |
| --- | --- |
| Finance administrator | Set up accounts, dimensions, posting rules, periods and reports |
| Accountant | Post journals, pay suppliers, collect from customers, run depreciation, close periods, issue statements |
| Buyer and approver | Raise and approve requests and orders within budget |
| Storekeeper | Receive, issue, transfer and count stock |
| Industry user, such as a teller or school bursar | Record daily documents without knowing the accounting |
| Manager | See results and remaining budget for their own branch, product or property |
| Auditor | Trace any figure to its source and see who did what |
| Platform administrator | Create tenants, install apps, manage access |

## What it must do

1. Keep each client's data separate from every other client's.
2. Post every business document as balanced entries, by rules that finance staff can change.
3. Never change a posted entry. Correct it with a new one.
4. Analyse results by any dimension, such as branch, product, fund, class or property, at any level of its tree.
5. Give every client the common reports: trial balance, balance sheet, income statement, cash flow, changes in equity, ledger detail, aged balances and budget against actual.
6. Let finance staff build and change statements without a developer, and prove that no account is missing.
7. Handle periods the same way everywhere: open, close in order, adjust, close the year, and reopen with a reason.
8. Keep issued reports as they were issued.
9. Consolidate companies in different currencies.
10. Keep one list of items for buying, selling, stock and assets.
11. Know the quantity and value of stock at every location, and agree it with the ledger.
12. Control buying from request to payment, matching order, receipt and invoice.
13. Keep an asset register and post depreciation each month.
14. Show who owes us and whom we owe, by age, on any date.
15. Check spending against the budget before it is committed, not only afterwards.
16. Handle tax from the document to the filed return, match bank statements, and restate foreign currency.
17. Move a new client in from their old system, with proof that the balances agree.
18. Add an industry as an app that sends documents to the core, without changing the core.

## Limits

- **First release:** the core ERP described above. SACCO, insurance, school and other apps follow, in the order clients need them.
- **Not in the first release:** payroll, manufacturing, sales orders and price lists, trade between own companies, and consolidation runs. The tables allow for consolidation from the start.
- **Accounting standard:** not chosen yet. Reports start with a general layout. IFRS and country layouts are added as setup.
- **Security:** clients include financial institutions, so the system must withstand fast automated attacks.

## Success looks like

- A new client's core is set up with no code.
- Stock, assets, payables and receivables always agree with the ledger.
- A new industry app needs no change to the posting service.
- Any figure on a statement can be traced to its source document.

## Assumptions to confirm

The owner has not confirmed these. What is decided is in the [roadmap](roadmap.md#owner-decisions).

- Clients are mainly in Kenya, so shillings, M-Pesa and KRA rules come first.
- English is the first language of the product.

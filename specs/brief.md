# Brief

## Problem

We supply separate systems to insurers, property managers, SACCOs and schools. Each needs the same accounting, and building it again for each one is slow and gives different answers. General products fit parts of the need, but clients then depend on code changes for their own structure and reports.

## What we are building

One platform with a shared finance core and an app for each industry. A client is set up, not programmed: companies, accounts, dimensions, posting rules, periods and reports are all configuration. The same product runs in our cloud or on a client's own servers.

## Who uses it

| User | Needs to |
| --- | --- |
| Finance administrator | Set up accounts, dimensions, posting rules, periods and reports |
| Accountant | Post journals, settle balances, close periods, issue statements |
| Industry user, such as a teller or school bursar | Record daily documents without knowing the accounting |
| Manager | See results for their own branch, product or property |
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
10. Add an industry as an app that sends documents to the core, without changing the core.

## Limits

- **First release:** the shared finance core. Industry apps follow.
- **Not in the first release:** payroll, stock valuation, manufacturing and consolidation runs. The tables allow for consolidation from the start.
- **Accounting standard:** reports start with a general layout. IFRS and country layouts are added as setup.
- **Security:** clients include financial institutions, so the system must withstand fast automated attacks.

## Success looks like

- A new client's finance core is set up with no code.
- A new industry app needs no change to the posting service.
- Any figure on a statement can be traced to its source document.

## Assumptions to confirm

- The first industry app is for SACCOs.
- Clients are mainly in Kenya, so shillings, M-Pesa and KRA rules come first.
- English is the first language of the product.

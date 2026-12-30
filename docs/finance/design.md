# Finance core and reporting design, revision 2

Revision 2 replaces the two documents in [`docs/source`](../source) where they differ. The prototype it mentions is a throwaway kept outside this repository. What it proved about statements is in [report cases](report-cases.md). Where the built tables differ from this page, the migrations in `db/migrations` are right, and the plan of each feature says why.

Dec 30, 2026 · @Swart

## What to change

The shared finance core stays. Reporting becomes a designed part of it, and the first version needs nine changes before anyone builds.

1. **Store period balances beside the ledger.** Statements read totals per account, period and dimension set. In the prototype a two-year profit and loss took 89 ms this way and 5.9 seconds from 5 million ledger lines.
2. **Spread busy balances over several rows.** Many cashiers posting to one bank account otherwise wait for each other. Four rows per balance raised throughput from 189 to 710 postings a second.
3. **Make reports setup data.** Rows, columns and dimension breakdowns are records with versions, so a new statement needs no code.
4. **Prove each statement is complete.** A report cannot be activated if an account is missing or counted twice.
5. **Keep issued reports reproducible.** Each issued report stores its figures, its definition version and the exact ledger point it read.
6. **Correct the ledger tables.** Add the tenant to every table, hold three currency amounts, and record a reversal only on the new entry.
7. **Balance every branch or fund.** When one posting crosses branches, the posting service adds clearing lines, so each branch has its own balance sheet.
8. **Keep people and contracts out of dimensions.** Members, students, tenants and policies belong in subledgers. As dimensions they would make period balances almost as large as the ledger.
9. **Consolidate in full, with minority shares and elimination rules.** Intercompany differences stop the run instead of passing through.

## Reporting compared

Both products already let finance staff define statements without code. The room for improvement is in completeness checks, reproducible reports, dimension breakdowns and consolidation.

| Topic | Business Central | ERPNext version 16 | Our design |
| --- | --- | --- | --- |
| Custom statements | [Row and column definitions](https://learn.microsoft.com/en-us/dynamics365/business-central/bi-how-work-account-schedule), up to 15 columns | [Financial Report Template](https://docs.frappe.io/erpnext/financial-report-template) with account rows and formulas | Row, column and breakdown definitions, no fixed column limit |
| Rows that survive chart changes | [Account categories](https://learn.microsoft.com/en-us/dynamics365/business-central/bi-row-definitions) | Account categories | Account categories in a tree |
| Breakdown by dimension | [Dimension perspectives](https://learn.microsoft.com/en-us/dynamics365/business-central/bi-analyze-data-dimension-perspective) give one report per value | Standard statements can group by dimension; [custom templates cannot](https://github.com/frappe/erpnext/blob/version-16/erpnext/accounts/doctype/financial_report_template/financial_report_engine.py) | Any statement, at any level of the tree |
| Presentation currency | [Local and additional reporting currency](https://learn.microsoft.com/en-us/dynamics365/release-plan/2025wave2/smb/dynamics365-business-central/use-enhanced-financial-reporting) | [Not supported in custom templates](https://github.com/frappe/erpnext/blob/version-16/erpnext/accounts/doctype/financial_report_template/financial_report_engine.py) | Company and group currency |
| Definition history | [Not versioned](https://learn.microsoft.com/en-us/dynamics365/business-central/bi-how-work-account-schedule); [changes are logged](https://learn.microsoft.com/en-us/dynamics365/business-central/dev-itpro/whatsnew/whatsnew-update-29-0) since 29.0 | No version field on the template | Every change makes a new version |
| Completeness | [Account usage can be traced](https://learn.microsoft.com/en-us/dynamics365/business-central/dev-itpro/whatsnew/whatsnew-update-29-0) since 29.0 | [Manual check advised](https://docs.frappe.io/erpnext/financial-report-template) | Checked automatically before activation |
| Stored totals | [Analysis views](https://learn.microsoft.com/en-us/dynamics365/business-central/bi-how-analyze-data-dimension) with four main dimensions, plus [summed indexes](https://github.com/microsoft/BCApps/blob/c550b847f72a7b0c5feba70d43eb2348adb85d90/src/Layers/W1/BaseApp/Finance/GeneralLedger/Ledger/GLEntry.Table.al#L797-L839) on the ledger, including one by date, account and dimension set | [Closing balances](https://github.com/frappe/erpnext/blob/version-16/erpnext/accounts/doctype/account_closing_balance/account_closing_balance.py) written at period close | One period balance table for every report, updated inside each posting |
| Eliminations | [A manual process](https://learn.microsoft.com/en-us/dynamics365/business-central/finance-consolidated-company-reporting) | [No elimination step](https://github.com/frappe/erpnext/blob/version-16/erpnext/accounts/report/consolidated_financial_statement/consolidated_financial_statement.py) in the consolidated statement | Rules that post elimination entries |

### Statements in the first version to correct

- **“Hierarchical dimensions improve on both products.”** Both have them. Business Central documents [hierarchical dimension values](https://learn.microsoft.com/en-us/dynamics365/business-central/finance-dimensions), and ERPNext [includes child values](https://github.com/frappe/erpnext/blob/develop/erpnext/accounts/doctype/accounting_dimension/accounting_dimension.py) when a tree dimension is filtered. Our gain is that one tree works in every report and every rule.
- **“ERPNext’s ledger is immutable once posted.”** That is an [optional setting](https://github.com/frappe/erpnext/blob/version-16/erpnext/accounts/doctype/accounts_settings/accounts_settings.json). Without it, cancelling a document marks the original rows as cancelled.
- **“Business Central is only multi-company.”** It also supports [one database per tenant](https://learn.microsoft.com/en-us/dynamics365/business-central/dev-itpro/deployment/multitenant-deployment-architecture).
- **“Premium receipt credits premium income.”** Under IFRS 17, insurance revenue is [reported as it is earned](https://www.ifrs.org/content/dam/ifrs/project/insurance-contracts/ifrs-standard/ifrs-17-effects-analysis.pdf), not when cash arrives. The receipt should credit the policyholder balance or insurance liability.

## What the source code shows

Microsoft publishes Business Central’s full finance code, and Frappe publishes ERPNext’s. Reading both confirmed most of this design, added three things to it, and showed that neither product keeps posted rows untouched.

| Found in the code | What this design does |
| --- | --- |
| Business Central gives a dimension set its number through a [tree of values](https://github.com/microsoft/BCApps/blob/c550b847f72a7b0c5feba70d43eb2348adb85d90/src/Layers/W1/BaseApp/Finance/Dimension/DimensionSetTreeNode.Table.al), and locks that table when the set is new | Same idea, one unique key on the sorted values, no table lock |
| Business Central splits its account totals into [five buckets](https://github.com/microsoft/BCApps/blob/c550b847f72a7b0c5feba70d43eb2348adb85d90/src/Layers/W1/BaseApp/Finance/GeneralLedger/Ledger/GLEntry.Table.al#L863) so users wait less | **Added:** each balance is spread over up to four rows |
| Business Central’s reversal [edits the original row](https://github.com/microsoft/BCApps/blob/c550b847f72a7b0c5feba70d43eb2348adb85d90/src/Layers/W1/BaseApp/Finance/GeneralLedger/Reversal/GenJnlPostReverse.Codeunit.al#L240-L266), and its dimension correction [rewrites posted entries](https://github.com/microsoft/BCApps/blob/c550b847f72a7b0c5feba70d43eb2348adb85d90/src/Layers/W1/BaseApp/Finance/Dimension/Correction/DimCorrectionRun.Codeunit.al) | A reversal or a dimension change is always a new batch; the database refuses edits |
| ERPNext can add [balancing lines per dimension](https://github.com/frappe/erpnext/blob/version-16/erpnext/accounts/general_ledger.py) | **Added:** `balancing_dimensions`, for branch or fund |
| ERPNext can [limit dimension values](https://github.com/frappe/erpnext/blob/version-16/erpnext/accounts/doctype/accounting_dimension_filter/accounting_dimension_filter.py) by account | **Added:** a “within” rule that names a point in the tree |
| Business Central can stop [two dimensions or two values](https://learn.microsoft.com/en-us/dynamics365/business-central/finance-dimensions) from being used together | **Added:** `dimension_combinations`, which also takes a group and everything in it |
| ERPNext keeps receivables and payables in a [payment ledger](https://github.com/frappe/erpnext/blob/version-16/erpnext/accounts/doctype/payment_ledger_entry/payment_ledger_entry.json) and has a [health monitor](https://github.com/frappe/erpnext/blob/version-16/erpnext/accounts/doctype/ledger_health_monitor/ledger_health_monitor.json) that compares it with the ledger | Same split with `open_items`, and the nightly check covers it too |
| ERPNext refuses to close a period while an [earlier one is open](https://github.com/frappe/erpnext/blob/version-16/erpnext/accounts/doctype/period_closing_voucher/period_closing_voucher.py) | Same rule |
| Business Central’s consolidation posts any rounding difference to a [residual account](https://github.com/microsoft/BCApps/blob/c550b847f72a7b0c5feba70d43eb2348adb85d90/src/Layers/W1/BaseApp/Finance/Consolidation/Consolidate.Codeunit.al) | Translation difference has its own reserve; anything above the tolerance stops the run |
| Business Central’s report log keeps [who, when and which format](https://github.com/microsoft/BCApps/blob/c550b847f72a7b0c5feba70d43eb2348adb85d90/src/Layers/W1/BaseApp/Finance/FinancialReports/FinancialReportAuditLog.Table.al), not the figures | Issued reports store the figures |

### Country rules must stay in setup

Business Central’s main posting file has 11,417 lines. Ten country or region versions each keep their own full copy of it, and Russia’s differs by about 3,200 lines. Our posting service should have one copy, with country tax and reporting rules in policies, report definitions and add-on modules.

### Licences

- **Business Central’s published code** uses the [MIT licence](https://github.com/microsoft/BCApps/blob/main/LICENSE). Reuse is allowed if the notice is kept, though its AL language would not run in our system.
- **ERPNext** uses the [GNU GPL, version 3](https://github.com/frappe/erpnext/blob/version-16/license.txt). Copying its code into a product installed at client sites would normally require offering that product’s source under the same licence. Learn from its structure and write our own code. Ask a lawyer before copying anything.

The prototype contains no code from either product.

## Reporting architecture

```mermaid
flowchart TD
  apps[Core modules and industry apps] --> post[Posting service]
  post --> led[Ledger entries: never changed]
  post --> bal[Period balances: same transaction]
  post --> items[Subledger open items]
  defs[Report definitions: versioned] --> eng[Report engine]
  led --> eng
  bal --> eng
  items --> eng
  bud[Budgets and statistics] --> eng
  eng --> scr[On screen, with drill-down]
  eng --> exp[Export and schedule]
  eng --> iss[Issued report: stored figures]
```

The posting service is the only writer of ledger entries and period balances. Statements read balances; ledger entries are read for drill-down and for a report as it stood at an earlier point.

## Shared core for every client

Accounting periods, closing and the main statements work the same way in every industry, so they are built first. Industry reports are add-ons that use the same engine.

### Common report pack

| Report | What proves it is right | Prototype |
| --- | --- | --- |
| Trial balance | Nets to nil | Shown |
| Balance sheet | Assets equal liabilities, equity and the result not yet closed | Shown |
| Income statement | Every income and cost account appears once | Shown |
| Cash flow, indirect method | Net flow equals the movement in cash accounts | Shown |
| Changes in equity | One year’s closing figure is the next year’s opening figure | Shown |
| General ledger detail | Lines add up to the statement figure | Total shown, no screen |
| Aged balances | Total equals the control account on any date | Shown |
| Budget against actual | Actual less budget equals the variance | Shown |

Every statement can use the same column rules: this period, previous period, year to date, same period last year, last year to date, full last year and rolling 12 months. A column with no earlier data stays blank instead of showing zero.

### One period cycle

1. Open a fiscal year from any start month. It must follow the last year without a gap.
2. Post daily work. The next year can start trading before the old one is closed.
3. Close periods in order. Closing waits for any posting still in progress.
4. Set the last period to adjusting and post accruals and audit entries.
5. Close the year. The result moves to retained earnings, split by branch and other dimensions.
6. If an audit correction arrives late, reopen the year with a reason, post it and close again. The next year’s opening equity follows by itself, and statements already issued keep their original figures.

### What still differs by client

| Difference | Where it is set |
| --- | --- |
| Year start month | Fiscal year |
| Company and group currency | Company |
| Statement layout, IFRS or local | Report definitions |
| Tax rates and return layout | Tax setup and report definitions |
| School terms, seasons, policy years | A dimension, because they do not match accounting months |
| Industry reports | Add-on report pack |

## Report definitions

A report is three pieces of setup: rows, columns and an optional breakdown. Finance staff copy a standard report and change it; they never edit a query.

- **Rows** pick account categories, or calculate from other rows. Each row sets its sign and whether it shows movement, opening or closing balance.
- **Columns** set the period, the comparison (prior year, year to date, budget, variance) and any dimension filter.
- **Breakdown** names a point in a dimension tree, such as all regions, and repeats the report for each child.
- **Formulas** allow row codes, numbers, + − × ÷ and brackets only. Division by zero shows blank.

### Example: SACCO income statement

| Code | Row | Source | Sign |
| --- | --- | --- | --- |
| INT\_INC | Loan interest | Category: interest income | Reverse |
| INT\_EXP | Interest on deposits | Category: interest expense | Reverse |
| NET\_INT | Net interest income | INT\_INC + INT\_EXP |  |
| FEES | Fees | Category: fee income | Reverse |
| IMPAIR | Loan impairment | Category: impairment | Reverse |
| OPEX | Operating costs | Categories: staff, administration | Reverse |
| SURPLUS | Surplus | NET\_INT + FEES + IMPAIR + OPEX |  |
| COST\_INCOME | Cost to income, % | −OPEX ÷ (NET\_INT + FEES) × 100 |  |

### Standard pack for each industry

All industries share the trial balance, balance sheet, income statement, cash flow, changes in equity, general ledger detail, aged balances and budget against actual. Each app adds its own definitions:

| Industry | Added reports | Usual breakdown | Data from outside the ledger |
| --- | --- | --- | --- |
| SACCO | Net interest margin, loan portfolio at risk, deposits by product | Branch, product | Days in arrears, member count |
| Insurance | Insurance service result, claims ratio | Product line, region | Policies in force, coverage period |
| Schools | Fee income and collection rate | Campus, class, term | Student count |
| Property | Net operating income, rent arrears, occupancy | Property, cost centre | Units let and vacant |

Tag each account category with its IFRS 18 class: operating, investing, financing, income tax or discontinued. [IFRS 18](https://www.ifrs.org/content/dam/ifrs/project/primary-financial-statements/ifrs-standard/projectsummary-ifrs18-april2024.pdf) applies to years starting on or after 1 January 2027 and restates the comparative year. Banks and insurers put their main business income and costs in operating, so the class must be set per company.

## Ledger and schema corrections

These tables replace section 7 of the first version where they overlap. Every table carries `tenant_id` in its key, and every key between tables includes it, so a row cannot point to another tenant’s data.

| First version | Problem | Correction |
| --- | --- | --- |
| No `tenant_id` on accounts or ledger | Isolation is required but cannot be enforced | `tenant_id` in every key, plus database row security |
| `is_reversed`, `reversed_by_id` on ledger rows | Setting them edits a posted row | New batch holds `reverses_batch_id`, unique; “reversed” is looked up |
| Two currency amounts | The requirements ask for three | Transaction, account and company amounts |
| Voucher fields on every line | Repeated, with no record of the posting itself | `gl_batches` header with source, class, user and retry key |
| Dimension set found by hash | Two sets could share a hash | Unique on the sorted list of value ids |
| Mandatory flags for P&L and balance sheet only | Rules are needed per account group and document | `dimension_rules`: required, default, blocked or within a point in the tree |
| Dimensions and values per company | Group reports need shared values | Owned by the tenant, enabled per company |
| `subledger_entries` with no columns | Aged balances cannot be produced | `open_items` and `open_item_applications` |
| No tax, budget or bank matching tables | Tax return, budget and bank reports have no source | `tax_entries`, `budget_entries`, `bank_statement_lines`, `bank_matches` |

### Ledger and balances

```sql
gl_batches (
  tenant_id, company_id, id, period_id, posting_date,
  batch_class,          -- normal | adjustment | closing
  source_type, source_id,
  idempotency_key,      -- unique: a retry posts once
  reverses_batch_id,    -- unique: one reversal per batch
  posted_at, posted_by,
  posted_xid            -- fixes what an issued report could see
)

gl_entries (
  tenant_id, company_id, batch_id, line_no,
  account_id, posting_date, period_id, dimension_set_id,
  sub_account_id,       -- customer, supplier, bank account, savings account, loan...
  amount,               -- company currency, debit positive
  debit, credit,        -- calculated from amount
  txn_currency, txn_amount, account_amount
)

gl_balances (           -- written in the same transaction
  tenant_id, company_id, period_id, account_id,
  dimension_set_id, batch_class,
  slot,                 -- spreads busy rows; reports add them up
  debit, credit
)

balancing_dimensions (  -- e.g. branch or fund
  tenant_id, company_id, dimension_id, clearing_account_id
)
```

Applications can read these tables but not write to them. They call the posting service, which checks and writes in one transaction. A nightly job compares balances with the ledger and raises an alert on any difference.

### Reporting tables

```sql
account_categories (tenant_id, id, code, name, parent_id,
  kind,                 -- asset | liability | equity | income | expense
  statement, normal_sign, -- calculated from kind
  ifrs18_class, cash_flow_class)

report_definitions (tenant_id, id, code, name, statement)
report_versions (tenant_id, report_id, version, status,
  approved_by, approved_at)   -- draft | active | retired
report_rows (tenant_id, report_id, version, line_no, code, label,
  row_type, categories, expression, measure, sign, is_memo, style)
report_columns (tenant_id, report_id, version, col_no, code, label,
  source,               -- actual | budget | statistic | formula
  period_rule, expression)
report_filters (tenant_id, report_id, version, col_no, line_no,
  dimension_value_id)

report_runs (tenant_id, id, report_id, version, company_id,
  parameters, ledger_snapshot, status, run_by, run_at)
report_run_cells (tenant_id, run_id, line_no, col_no,
  breakdown_value_id, amount)

statistical_entries (tenant_id, company_id, posting_date, measure,
  dimension_set_id, quantity)
```

### What may be a dimension

Use a dimension for something with a limited list that people compare: branch, product, fund, class, property. Use a sub-account on the ledger line for individual members, students, policies and tenants. In the test data, adding 20,000 members as a dimension raised balance rows from 129,600 to 4,989,319, against 5,000,000 ledger lines.

### Posting policies

Let several policies contribute to one document, and allow only one winner per line role (receivable, income, tax). The most specific match wins, then priority. A tie is an error when the policy is saved.

## Consolidation, currency and period close

### Consolidation

The group is a company of its own that receives only consolidation batches. Each run follows the same order:

1. Take each company’s closing balances and map accounts to group categories.
2. Translate them: closing rate for assets and liabilities, average rate for income and costs, historical rate for capital.
3. Post the translation difference to its own equity reserve.
4. Match intercompany balances by partner. Stop if the difference is above the tolerance.
5. Post eliminations from rules: intercompany balances, intercompany income and cost, investment against capital.
6. Post the minority share of result and reserves.

Business Central’s [consolidation percentage](https://learn.microsoft.com/en-us/dynamics365/business-central/finance-consolidated-company-reporting-setup) includes only the owned part of each transaction. This design includes a controlled subsidiary in full and shows the minority share separately.

Tested example: a parent owns 80% of a subsidiary with net assets of UGX 1,200,000. Rates are 0.035 closing, 0.034 average and 0.036 historical.

| Result, KES | Amount |
| --- | --- |
| Subsidiary net assets at closing rate | 42,000 |
| Minority share, 20% | 8,400 |
| Translation loss, group share | 640 |
| Intercompany and investment balances left | 0 |
| Group balance sheet difference | 0 |

### Period close

| Period status | Who can post | Used for |
| --- | --- | --- |
| Not open yet | Nobody | Months of a new year, until someone opens them |
| Open | Normal posting | Daily work |
| Adjusting | Adjustment and closing batches only | Accruals, revaluation, year end |
| Closed | Nobody | Issued statements |

Year-end closing batches have their own class. The income statement leaves them out, so it still shows the year after closing, while the balance sheet includes them.

## Reporting requirements

These replace section A3.7 of the requirements document, which had five short lines on reporting. “Shown” in the last column means the prototype demonstrated the behaviour.

| No. | Requirement | Accepted when | Prototype |
| --- | --- | --- | --- |
| R1 | Finance staff create and change statements through setup | A new income statement is built with no code release | Engine shown, no screens |
| R2 | Each account appears exactly once in a statement, except memo rows | Activation is refused and lists the missing or repeated accounts | Check shown |
| R3 | Every change to a definition creates a version | An older version can be opened and run | Not built |
| R4 | Any statement can be split by any dimension level | The parts add up to the total, including a “not set” part | Shown |
| R5 | Columns support prior year, year to date, budget and variance | One report shows all four | Shown |
| R6 | Any figure opens the ledger lines behind it, then the source document | The lines add up to the figure | Total shown, no screens |
| R7 | An issued report never changes | Rerunning it after a backdated entry gives the same figures | Shown |
| R8 | The balance sheet must balance | An unbalanced one cannot be issued | Balance shown |
| R9 | Users see only the dimension values they are allowed | A branch manager’s report and drill-down show that branch only | Not built |
| R10 | Cash flow uses the direct or indirect method | Closing cash equals the bank and cash accounts | Indirect shown |
| R11 | Reports go to Excel and PDF, and can be scheduled | A file has one sheet or page set per branch | Not built |
| R12 | Aged balances come from open items | The total equals the control account | Shown |
| R13 | Statistics can be used in formulas | Cost per student uses ledger cost and student count | Not built |
| R14 | Consolidation posts eliminations from rules | Unmatched intercompany balances stop the run | Shown |
| R15 | A year-to-date statement appears within 2 seconds on 5 million ledger lines | Measured at the 95th percentile, on the target server | Median shown |
| R16 | Each branch or fund can have its own balance sheet | It balances after a loan booked in one branch and paid from another | Shown |

## Prototype results

The corrected ledger and the report engine work together on PostgreSQL 16. All 70 checks passed: 33 on posting and reporting, 5 on consolidation, and 32 on periods and the common reports. Closing a year with 5 million ledger lines on file took half a second.

| Report, 5 million ledger lines | From balances, ms | From ledger, ms |
| --- | --- | --- |
| Income statement, year and prior year | 89 | 5,944 |
| Income statement by region | 71 | 3,970 |
| Income statement, one region | 30 | 2,095 |
| Balance sheet | 48 | 3,527 |

Both routes gave identical figures. If every balance were spread over four rows, the same reports would take 108 to 279 ms. Merging the rows when a period closes would bring that back down; the merge is not built.

Posting was tested with 12 users at once, each holding its transaction open for 5 ms as a real document save would:

| Case | Postings a second | 95th percentile, ms |
| --- | --- | --- |
| Different branches | 2,052 | 6 |
| Same branch and account, one row per balance | 189 | 194 |
| Same branch and account, up to four rows | 710 | 38 |

Afterwards, no balance row disagreed with the ledger.

Read these as evidence for the approach, not as a capacity promise:

- The data was invented: 24 months, 9 active accounts, 600 dimension sets, two lines per batch.
- Database and test program shared one 4-core, 15 GB machine, with data already in memory. Times are medians.
- Report definitions were held in the test program, not yet in tables.
- Account-currency rules, posting policies, budget approval, tax and bank matching were not tested. Fiscal years were 12 calendar months.

## Open decisions

Each has a recommendation that the design above already assumes. Decided on 30 December 2026: the core ERP comes first, and industry apps follow in the order clients need them. The other core modules are in the [core modules design](../core/design.md). Tax, bank, payments, currency and period-end runs are in the [finance processes design](processes.md).

| Decision | Recommendation | Why |
| --- | --- | --- |
| Tenant isolation | Decided 30 December 2026: a separate database for each client, with `tenant_id` and row security kept in every table | Same schema for cloud and on-premises |
| Database | PostgreSQL | Row security and exact snapshots are built in; the prototype uses both |
| Currency in the first release | All three amounts stored from day one; revaluation is in the first release | Adding amounts later means rewriting history |
| Consolidation in the first release | Tables now, consolidation run second | Single-company statements come first |
| Accounting standard and regulator formats | Start with a general layout; add country and standard layouts as setup when the first client is known | The shared core does not depend on it |

## Sources

Pages were read on 30 December 2026; some were stored copies from October to December 2026. ERPNext was checked in its source code, version 16.64.1 and the development branch. Business Central was checked in Microsoft’s published source as of 29 December 2026.

- Business Central: [financial reports](https://learn.microsoft.com/en-us/dynamics365/business-central/bi-how-work-account-schedule), [row definitions](https://learn.microsoft.com/en-us/dynamics365/business-central/bi-row-definitions), [perspectives](https://learn.microsoft.com/en-us/dynamics365/business-central/bi-analyze-data-dimension-perspective), [analysis views](https://learn.microsoft.com/en-us/dynamics365/business-central/bi-how-analyze-data-dimension), [dimensions](https://learn.microsoft.com/en-us/dynamics365/business-central/finance-dimensions), [consolidation](https://learn.microsoft.com/en-us/dynamics365/business-central/finance-consolidated-company-reporting), [consolidation setup](https://learn.microsoft.com/en-us/dynamics365/business-central/finance-consolidated-company-reporting-setup), [update 29.0](https://learn.microsoft.com/en-us/dynamics365/business-central/dev-itpro/whatsnew/whatsnew-update-29-0)
- ERPNext: [report template guide](https://docs.frappe.io/erpnext/financial-report-template), [accounts source code](https://github.com/frappe/erpnext/tree/version-16/erpnext/accounts)
- IFRS Foundation: [IFRS 18 summary](https://www.ifrs.org/content/dam/ifrs/project/primary-financial-statements/ifrs-standard/projectsummary-ifrs18-april2024.pdf), [IFRS 17 effects analysis](https://www.ifrs.org/content/dam/ifrs/project/insurance-contracts/ifrs-standard/ifrs-17-effects-analysis.pdf)
- Business Central source: [microsoft/BCApps, finance folder](https://github.com/microsoft/BCApps/tree/c550b847f72a7b0c5feba70d43eb2348adb85d90/src/Layers/W1/BaseApp/Finance)

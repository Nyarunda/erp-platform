# Finance processes check and design

Every finance process in Business Central and ERPNext, compared with our design. Then the design for each process that was missing or thin. Read it with the [finance design](design.md) and the [core modules design](../core/design.md).

**State:** designed, not built. The currency rules were run through 2,000 random simulations of invoices, payments, unmatching and revaluation. The control account and the open documents agreed at every step. Other examples were checked by calculation.

## Result

We compared 42 processes in the source code of both products.

| Our design | Before | Now |
| --- | --- | --- |
| Covered | 9 | 39 |
| Thin | 13 | 0 |
| Missing | 20 | 0 |
| Left for later on purpose | 0 | 3 |

The largest gaps were tax returns, withholding tax, currency revaluation, bank matching, deferred costs and income, bad debts, and opening balances for a new client.

Three habits of the other products are worth avoiding:

- **Changing posted rows.** Business Central [marks tax entries as closed](https://github.com/microsoft/BCApps/blob/c550b847f72a7b0c5feba70d43eb2348adb85d90/src/Layers/W1/BaseApp/Finance/VAT/Reporting/CalcandPostVATSettlement.Report.al#L966) when a return is settled. ERPNext [changes payment ledger rows](https://github.com/frappe/erpnext/blob/3eb2a9435466b6b12667f37d0ef8318ba4f0ca35/erpnext/accounts/utils.py#L2424) when a payment is unmatched. We add a new row instead.
- **Posting into the future.** Business Central [posts every month of a deferral](https://github.com/microsoft/BCApps/blob/c550b847f72a7b0c5feba70d43eb2348adb85d90/src/Layers/W1/BaseApp/Finance/GeneralLedger/Posting/GenJnlPostLine.Codeunit.al#L8359) when the invoice is posted, so later months must already accept those entries. We post each month when it is due.
- **Separate logic for each run.** Depreciation, deferrals and revaluation each work differently. We use one pattern for all of them.

## Comparison

"Before" is our design before this check. "Added" means the design below now covers it.

### Ledger and closing

| Process | Business Central | ERPNext version 16 | Before | Now |
| --- | --- | --- | --- | --- |
| Journals and approval | Journal batches with approval | Journal entry with templates | Covered | Covered |
| Recurring and reversing journals | [Nine methods](https://github.com/microsoft/BCApps/blob/c550b847f72a7b0c5feba70d43eb2348adb85d90/src/Layers/W1/BaseApp/Finance/GeneralLedger/Journal/GenJournalRecurringMethod.Enum.al), including reversing and by dimension | Repeat a journal; reverse by hand | Missing | [Added](#period-end-runs) |
| Cost allocation | [Allocation accounts](https://github.com/microsoft/BCApps/blob/c550b847f72a7b0c5feba70d43eb2348adb85d90/src/Layers/W1/BaseApp/Finance/AllocationAccount/AllocAccountDistribution.Table.al) with fixed or variable shares | [Split by cost centre](https://github.com/frappe/erpnext/blob/3eb2a9435466b6b12667f37d0ef8318ba4f0ca35/erpnext/accounts/general_ledger.py#L210) at posting | Missing | [Added](#period-end-runs) |
| Deferred cost and income | [Template and schedule](https://github.com/microsoft/BCApps/blob/c550b847f72a7b0c5feba70d43eb2348adb85d90/src/Layers/W1/BaseApp/Finance/Deferral/DeferralTemplate.Table.al), all posted at once | [Monthly run](https://github.com/frappe/erpnext/blob/3eb2a9435466b6b12667f37d0ef8318ba4f0ca35/erpnext/accounts/deferred_revenue.py#L434) from service dates | Missing | [Added](#period-end-runs) |
| Locks by area | Dates for the company and each user | [By document type](https://github.com/frappe/erpnext/blob/3eb2a9435466b6b12667f37d0ef8318ba4f0ca35/erpnext/accounts/doctype/accounting_period/accounting_period.json), with an exempt role | Thin | [Added](#period-locks) |
| Year end and reopening | Closing journal | Closing voucher | Covered | Covered |
| Wrong dimension on a posted entry | Rewrites the entry | Reposts the entry | Covered | Covered |
| Opening balances | Journals | [Tool for open invoices](https://github.com/frappe/erpnext/blob/3eb2a9435466b6b12667f37d0ef8318ba4f0ca35/erpnext/accounts/doctype/opening_invoice_creation_tool/opening_invoice_creation_tool.json) and opening entries | Missing | [Added](#opening-balances) |
| Audit trail and ledger health | Registers and change log | Ledger health monitor | Covered | Covered |

### Tax

| Process | Business Central | ERPNext version 16 | Before | Now |
| --- | --- | --- | --- | --- |
| Tax on documents | [Matrix of party and product groups](https://github.com/microsoft/BCApps/blob/c550b847f72a7b0c5feba70d43eb2348adb85d90/src/Layers/W1/BaseApp/Finance/VAT/Setup/VATPostingSetup.Table.al) | Tax templates and [rules](https://github.com/frappe/erpnext/blob/3eb2a9435466b6b12667f37d0ef8318ba4f0ca35/erpnext/accounts/doctype/tax_rule/tax_rule.json) | Thin | [Added](#tax) |
| Tax that cannot be recovered | Percentage on the tax setup | Tax added to item cost | Missing | [Added](#tax) |
| Reverse charge | Yes | Add and deduct rows | Missing | [Added](#tax) |
| Tax due when cash is paid | Unrealised tax, by several methods | Not found in the core | Missing | [Added](#tax) |
| Tax return and settlement | Return periods, statement and settlement | Reports for some countries; no settlement run found | Missing | [Added](#tax) |
| Withholding tax | [Separate add-on](https://github.com/microsoft/BCApps/tree/c550b847f72a7b0c5feba70d43eb2348adb85d90/src/Apps/W1/WithholdingTax) | [Rates, thresholds and certificates](https://github.com/frappe/erpnext/blob/3eb2a9435466b6b12667f37d0ef8318ba4f0ca35/erpnext/accounts/doctype/tax_withholding_category/tax_withholding_category.json) | Thin | [Added](#tax) |

### Cash and bank

| Process | Business Central | ERPNext version 16 | Before | Now |
| --- | --- | --- | --- | --- |
| Payment and matching to invoices | Application, in detailed ledger entries | Payment entry with references | Covered | Covered |
| Unmatching | Opposite entries, and [the originals are marked](https://github.com/microsoft/BCApps/blob/c550b847f72a7b0c5feba70d43eb2348adb85d90/src/Layers/W1/BaseApp/Finance/GeneralLedger/Posting/GenJnlPostLine.Codeunit.al#L6198) | [Rows are changed](https://github.com/frappe/erpnext/blob/3eb2a9435466b6b12667f37d0ef8318ba4f0ca35/erpnext/accounts/utils.py#L2424) | Missing | [Added](#payments-and-matching) |
| Advances | Prepayment invoices | Optional separate advance accounts | Thin | [Added](#payments-and-matching) |
| Early payment discount | Yes, with tax adjustment | Yes, in payment terms | Missing | [Added](#payments-and-matching) |
| Small differences | Payment tolerance | Write-off in the payment | Missing | [Added](#payments-and-matching) |
| Supplier payment run | [Suggested payments](https://github.com/microsoft/BCApps/blob/c550b847f72a7b0c5feba70d43eb2348adb85d90/src/Layers/W1/BaseApp/Purchases/Payables/SuggestVendorPayments.Report.al) and bank files | Payment order | Thin | [Added](#payments-and-matching) |
| Bank matching | [Scored rules](https://github.com/microsoft/BCApps/blob/c550b847f72a7b0c5feba70d43eb2348adb85d90/src/Layers/W1/BaseApp/Bank/Reconciliation/BankPmtApplRule.Table.al) and text-to-account mapping | [Rules](https://github.com/frappe/erpnext/blob/3eb2a9435466b6b12667f37d0ef8318ba4f0ca35/erpnext/accounts/doctype/bank_transaction_rule/bank_transaction_rule.json), party matching and automatic matching | Missing | [Added](#bank-matching) |
| Transfers, cheques, petty cash | Bank ledger and cheque ledger | Internal transfer and cheque details | Missing | [Added](#payments-and-matching) |
| Cash forecast | [From many sources](https://github.com/microsoft/BCApps/blob/c550b847f72a7b0c5feba70d43eb2348adb85d90/src/Layers/W1/BaseApp/CashFlow/Setup/CashFlowSourceType.Enum.al), such as open items, orders and tax | Not found in the core | Missing | [Later](#left-for-later) |

### Receivables and payables

| Process | Business Central | ERPNext version 16 | Before | Now |
| --- | --- | --- | --- | --- |
| Credit and debit notes | Yes, with corrective documents | Returns against an invoice | Thin | [Added](#invoices-and-credit-notes) |
| Payment by instalments | Yes | Payment schedule on the invoice | Missing | [Added](#invoices-and-credit-notes) |
| Credit limit | [Warning](https://github.com/microsoft/BCApps/blob/c550b847f72a7b0c5feba70d43eb2348adb85d90/src/Layers/W1/BaseApp/Sales/Customer/CustCheckCrLimit.Codeunit.al) | [Stops the document](https://github.com/frappe/erpnext/blob/3eb2a9435466b6b12667f37d0ef8318ba4f0ca35/erpnext/selling/doctype/customer/customer.py#L715) unless a role overrides | Thin | [Added](#collections-and-bad-debts) |
| Invoice on hold or disputed | On hold and dispute status | Hold with a release date | Missing | [Added](#invoices-and-credit-notes) |
| Reminders and interest | [Levels and fees](https://github.com/microsoft/BCApps/blob/c550b847f72a7b0c5feba70d43eb2348adb85d90/src/Layers/W1/BaseApp/Sales/Reminder/ReminderLevel.Table.al), [finance charges](https://github.com/microsoft/BCApps/blob/c550b847f72a7b0c5feba70d43eb2348adb85d90/src/Layers/W1/BaseApp/Sales/FinanceCharge/FinanceChargeTerms.Table.al) | [Dunning](https://github.com/frappe/erpnext/blob/3eb2a9435466b6b12667f37d0ef8318ba4f0ca35/erpnext/accounts/doctype/dunning/dunning.py) | Thin | [Added](#collections-and-bad-debts) |
| Bad debts and expected loss | No provision run found | Write-off entry; no provision run found | Missing | [Added](#collections-and-bad-debts) |
| Customer who is also a supplier | [Net balances](https://github.com/microsoft/BCApps/blob/c550b847f72a7b0c5feba70d43eb2348adb85d90/src/Layers/W1/BaseApp/Finance/ReceivablesPayables/NetCustVendBalancesMgt.Codeunit.al) | [Linked parties](https://github.com/frappe/erpnext/blob/3eb2a9435466b6b12667f37d0ef8318ba4f0ca35/erpnext/controllers/accounts_controller.py#L3457) | Covered | Covered |
| Staff advances and expense claims | Employee ledger; [spend request](https://github.com/microsoft/BCApps/blob/c550b847f72a7b0c5feba70d43eb2348adb85d90/src/Layers/W1/BaseApp/Finance/SpendRequest/SpendRequest.Table.al) | In a separate HR app | Missing | [Later](#left-for-later) |

### Currency and group

| Process | Business Central | ERPNext version 16 | Before | Now |
| --- | --- | --- | --- | --- |
| Exchange rates | Rate table and online service | Rate table and online service | Thin | [Added](#currency) |
| Gain or loss on payment | Realised entries | Separate journal | Thin | [Added](#currency) |
| Period-end revaluation | [Adjusts each open entry](https://github.com/microsoft/BCApps/blob/c550b847f72a7b0c5feba70d43eb2348adb85d90/src/Layers/W1/BaseApp/Finance/Currency/ExchRateAdjmtProcess.Codeunit.al) | Journal, with a [draft reversal](https://github.com/frappe/erpnext/blob/3eb2a9435466b6b12667f37d0ef8318ba4f0ca35/erpnext/accounts/doctype/exchange_rate_revaluation/exchange_rate_revaluation.py#L598) | Missing | [Added](#currency) |
| Trade between own companies | [Inbox and outbox](https://github.com/microsoft/BCApps/blob/c550b847f72a7b0c5feba70d43eb2348adb85d90/src/Layers/W1/BaseApp/Finance/Intercompany/ICInboxOutboxMgt.Codeunit.al) between companies | Linked invoices and journals | Thin | [Added](#intercompany) |
| Consolidation | Import and manual eliminations | Report only | Covered | Covered |

### Procurement, stock, assets and budgets

| Process | Business Central | ERPNext version 16 | Before | Now |
| --- | --- | --- | --- | --- |
| Request to payment | Quote, order, receipt, invoice | Request, quote, order, receipt, invoice | Covered | Covered |
| Freight and other landed cost | Item charges | [Landed cost voucher](https://github.com/frappe/erpnext/blob/3eb2a9435466b6b12667f37d0ef8318ba4f0ca35/erpnext/stock/doctype/landed_cost_voucher/landed_cost_voucher.py) | Thin | [Added](#stock-and-asset-details) |
| Stock value, counting and write-down | Cost adjustment, counting, revaluation | Reposting, reconciliation | Covered | Covered |
| Asset improvement, revaluation and part sale | Appreciation, write-down, partial disposal | [Value adjustment](https://github.com/frappe/erpnext/blob/3eb2a9435466b6b12667f37d0ef8318ba4f0ca35/erpnext/assets/doctype/asset_value_adjustment/asset_value_adjustment.json), capitalisation, split | Thin | [Added](#stock-and-asset-details) |
| Asset maintenance and insurance | Registers for both | Maintenance schedule, repair, insurance fields | Missing | [Later](#left-for-later) |

## Period-end runs

Depreciation, deferrals, allocations, recurring journals, revaluation and bad debt provisions all use one pattern:

1. Choose the company, period and scope.
2. Preview every line, with a list of anything that cannot be calculated.
3. Post. The run keeps one detail line for each source and writes its ledger batches.
4. Running it again posts only what is missing or changed.
5. A wrong run is reversed as a whole.

The close page lists each run, and a period cannot close while a required one is missing.

| Run | What it does | Notes |
| --- | --- | --- |
| Deferred cost and income | Moves one month from the balance sheet to cost or income | Schedule comes from the invoice line: start, end, by month or by day |
| Recurring journal | Posts a saved journal | Fixed, variable or balance amounts |
| Reversing journal | Posts an accrual now and its reversal on the first day of the next period | The reversal waits until that period opens |
| Allocation | Shares a cost pool over dimension values | By fixed percentages, by a statistic such as staff count, or by another account's balance |
| Revaluation | Restates open foreign balances | See [Currency](#currency) |
| Bad debt provision | Adjusts the provision to the required amount | See [Collections](#collections-and-bad-debts) |

**Deferral example:** insurance of 12,000 for 12 months goes to prepaid costs. Each month, 1,000 moves to insurance cost. If the policy is cancelled after 5 months, the remaining 7,000 is credited or expensed in one entry.

An allocation posts new lines that take the cost out of the pool and into each target. The original entry stays visible.

## Period locks

- Each area has its own lock: sales, purchases, stock, assets, bank and journals. The ledger period closes last.
- A named role can be let in for a limited time, with a reason. The system logs it and removes the access by itself.
- The posting date, document date and tax date are separate. A late supplier invoice can carry its own date and still post in the open period.

## Opening balances

Moving a new client in uses the normal documents, marked as opening, against one **opening clearing account**:

| Loaded | Source |
| --- | --- |
| Trial balance at the start date | All accounts except the ones below |
| Unpaid customer and supplier documents | One by one, with their original dates, so ageing is right |
| Stock | Quantity and value for each item and location |
| Assets | Cost, accumulated depreciation and remaining life |
| Bank | Ledger balance and items not yet on the statement |

The clearing account must end at nil. Anything left shows a difference between the old system's detail and its trial balance. Opening entries create no tax and no new income. Files are checked and previewed before posting.

## Tax

### Setup

- A **tax code** has a kind, accounts, and rates with start dates. A new rate never changes posted documents.
- The code is chosen by rule from the party's tax group and the item's tax category. Users with permission can change it on a line.
- Prices may include or exclude tax. Rounding is by line or by document.

| Kind | Effect |
| --- | --- |
| Standard, reduced or zero | Output tax on sales, input tax on purchases |
| Exempt | No tax, but still shown on the return |
| Not recoverable, in full or part | The lost part joins the cost, stock or asset value |
| Reverse charge | Output and input tax on the same purchase |
| Cash basis | Waits in a separate account and becomes due in step with payment |

Every tax line writes a `tax_entries` row with its base, amount, code and tax date.

### Return

1. Choose the tax period. The return collects every tax entry not yet on a return.
2. Compare it with the tax accounts. A difference must be explained before filing.
3. File. The entries are linked to the return, which then cannot change. The link is a new row; the entries stay as they were.
4. Settle. The net amount moves to tax payable or refundable, and is paid like any other debt.

A document dated in a filed period goes on the next return and is marked as late. The return layout is a report definition, so each country's form is setup.

### Withholding tax

- **Setup:** rate with dates, base before or after tax, minimum amount for one payment or for the year, and exemption certificates with an end date.
- **Timing:** at invoice or at payment, as the country requires.
- **Paying a supplier:** the invoice is settled in full. For an invoice of 100,000 plus tax of 10,000, with 5% withheld on 100,000, the supplier receives 105,000 and 5,000 is owed to the tax authority.
- **When a customer withholds from us:** the receipt settles the invoice in full, and the withheld part waits as an amount to recover until the certificate arrives.
- Certificates are numbered and listed for the monthly return.

## Invoices and credit notes

- A **credit note** points to its invoice and lines, uses their accounts, tax codes and dimensions, and cannot exceed what is left. One without an invoice needs permission.
- A posted invoice is never edited. **Correct** makes a full credit note and a new draft in one step.
- **Instalments:** payment terms split an invoice into due dates. Each instalment is its own open item, so ageing and reminders use the right date.
- **On hold:** a held or disputed document cannot be paid or reminded. The hold has a reason, an owner and a review date.
- **Repeating invoices** such as rent come from a contract with start, end and frequency, in a run with a preview.

## Payments and matching

### Matching

- A payment, credit note or advance can settle many documents, in part or in full. One invoice can be settled by many payments.
- **Unmatching** adds an opposite matching row. It also reverses any discount, tax or exchange difference that the match posted. The bank entry is untouched.
- Automatic matching uses the payment reference first, then the exact amount, then the oldest document. Finance sets which steps apply without review.

### Advances

Advances sit in their own account, not in receivables or payables. They move when matched to an invoice. A supplier advance can be tied to an order, which shows it as paid ahead.

### Differences

| Difference | Goes to |
| --- | --- |
| Early payment discount within its date | Discount account, with tax corrected where the law asks for it |
| Small difference within tolerance | Rounding account, automatically |
| Larger difference | Stays open, or is written off with approval |
| Bank fee taken from the amount | Bank charges |

### Paying suppliers

1. The system proposes documents by due date, discount date and available cash. Held documents are left out.
2. An approver releases the batch. They cannot be the person who prepared it.
3. A bank file is made. Its total and a fingerprint are stored, so a changed file is noticed.
4. The money sits in **payments in transit** until the bank statement confirms it.
5. A rejected payment reverses and reopens the invoices.

A changed supplier bank account is checked by a second person before it can be paid. The same document cannot be in two open batches.

### Cash, cheques and transfers

- A transfer between own accounts posts through cash in transit, so different dates or currencies are handled.
- A cheque has a number and a state: issued, cleared, stopped or returned. A returned customer cheque reopens the invoice and can add a fee.
- Petty cash is a cash account with a fixed float, a custodian and a count sheet. Topping it up posts the receipts.

## Bank matching

1. Import the statement as CSV, MT940 or CAMT.053. Mobile money accounts work the same way. A line already imported is skipped.
2. The opening balance must equal the last closing balance.
3. Rules score each line by reference, party account, amount and date. High scores match by themselves; others are suggested.
4. A line with no entry yet, such as a bank fee, creates one from a rule.
5. Finish when: **statement balance + deposits not yet shown − payments not yet shown = ledger balance**.

A match is a row that links statement lines and bank ledger lines, one to many in either direction. It never changes the ledger entry. A finished statement is locked, and reopening it is logged.

## Collections and bad debts

- **Credit check:** open invoices, less unmatched money, plus approved orders where used, against the limit. Overdue days can also stop a sale. The choices are ignore, warn or stop.
- **Reminders:** levels with waiting days, text, fee and interest. A run proposes them and a person approves. Fees and interest are posted as documents, not only printed.
- **Promise to pay:** date and amount, shown on the collector's list.
- **Provision:** a table of loss rates by age and customer group, applied to open receivables. The run posts only the change from the last provision. [IFRS 9 suggests this method](https://www.pwc.ch/en/publications/2020/IFRS%209%20-%20Impairment%20-%20Provision%20Matrix%20-%20Practical%20Guide.pdf) for trade receivables.
- **Write-off:** needs approval, uses the provision first, and can correct tax. The document closes but stays in the customer's history. Money received later posts as a recovery.

**Provision example:** 100,000 not due at 1%, 40,000 up to 60 days late at 5%, and 20,000 older at 25% need a provision of 8,000. If 6,500 is already held, the run posts 1,500.

## Currency

- Rates have a date, a type (spot, average, closing) and a source. A missing or old rate stops the posting; it is never guessed.
- Each open item carries its foreign amount and its value in company currency.
- **Payment:** the difference between the two values is a realised gain or loss. The last payment takes any rounding left.
- **Period end:** the run restates open receivables, payables and foreign bank accounts at the closing rate. The change is an unrealised gain or loss.
- **Later payment:** the unrealised part recorded earlier moves to realised, so nothing is counted twice. No reversal is needed at the start of the next period.
- **Not restated:** stock, assets and advances for goods. An advance [keeps the rate of the day it was paid](https://www.ifrs.org/content/dam/ifrs/publications/html-standards/english/2026/issued/ifric22.html), and the part of the purchase it covers uses that rate.

| Example: invoice of 1,000 in foreign currency | Rate | Receivable | Result |
| --- | --- | --- | --- |
| Invoice posted | 130 | 130,000 | |
| Month end | 132 | 132,000 | Unrealised gain 2,000 |
| Customer pays | 131 | 0 | Bank 131,000; unrealised gain −2,000; realised gain 1,000 |

The total gain is 1,000: received at 131, invoiced at 130.

## Intercompany

- Each pair of companies has receivable and payable accounts, a party record on each side, and matching rules for accounts and dimensions.
- One document creates both sides with a shared number. Setup decides whether the second side posts at once or waits for approval there.
- If the second company's period is closed, the first side waits too, unless finance allows a difference in timing.
- A report lists pairs that do not agree, by document. Consolidation uses the same shared number.
- Profit on stock still held inside the group is removed at consolidation.

## Stock and asset details

- **Landed cost:** freight, duty and insurance are shared over receipt lines by value, quantity, weight or by hand. An estimate can post at receipt, and the real invoice posts the difference.
- **Asset improvement:** adds cost, and life if it changes, from that date. A repair goes to cost for the period.
- **Revaluation:** is a choice for each category. A rise goes to a reserve in equity, unless it reverses an earlier loss. A fall uses that reserve first.
- **Part sale or split:** moves a share of cost and accumulated depreciation to a new asset, which is then sold or kept.

## Main tables

These add to the tables in the other two designs. Entry rows are only ever added; setup rows can change.

```sql
open_item_applications (tenant_id, company_id, id, debit_item, credit_item,
  txn_amount, debit_base, credit_base,      -- values removed from each side
  discount, withholding, realised_fx, unrealised_moved,
  gl_batch_id, reverses_id)                 -- unique: unmatched once
open_item_revaluations (tenant_id, company_id, item_id, run_id, rate, amount)

tax_codes, tax_rates (…, valid_from, rate), tax_rules
tax_entries (tenant_id, company_id, id, gl_batch_id, tax_code, kind,
  tax_date, base, amount, not_recoverable, application_id)
tax_returns (tenant_id, company_id, id, period_start, period_end, version)
tax_return_lines (tenant_id, return_id, tax_entry_id)   -- entry used once
withholding_entries (tenant_id, company_id, id, sub_account_id, code, base, amount,
  direction, certificate_no, application_id)

period_runs (tenant_id, company_id, id, kind, period_id, reverses_run_id)
period_run_lines (tenant_id, run_id, source_type, source_id, amount, gl_batch_id)
deferral_schedules (tenant_id, company_id, id, source_line, account_id,
  starts, ends, method, amount)
allocation_rules, allocation_targets

payment_batches, payment_batch_lines, payment_files (…, total, sha256)
bank_statements (…, opening, closing), bank_statement_lines (…, bank_ref)
bank_matches (tenant_id, id, statement_line_id, gl_batch_id, line_no,
  amount, reverses_id)

exchange_rates (tenant_id, rate_type, from_currency, to_currency, rate_date, rate, source)
intercompany_links (tenant_id, id, first_batch_id, second_batch_id)
area_locks (tenant_id, company_id, area, locked_to, changed_by, reason)
```

## Accepted when

| No. | Requirement | Test |
| --- | --- | --- |
| P1 | Open items equal their control accounts after any mix of payments, unmatching and revaluation | Random sequences on a real database |
| P2 | Gain and loss are not counted twice | Total equals money received less invoice value |
| P3 | A run repeated for a period posts nothing new | Run each one twice |
| P4 | A filed return never changes | Post a late document and rerun it |
| P5 | Each tax entry is on one return only | Two returns filed at the same time |
| P6 | Provision equals the table applied to aged receivables | Compare with the aged report |
| P7 | A statement line imported twice counts once | Import the same file again |
| P8 | A payment batch needs two people | Try to release your own batch |
| P9 | The opening clearing account ends at nil | Load a sample client |
| P10 | Both intercompany sides agree | Match by shared number |

## Left for later

| Process | Why it can wait |
| --- | --- |
| Cash forecast | Needs real open items, orders and payment history first |
| Staff advances and expense claims | Fits with an HR or payroll app; staff can be paid as suppliers until then |
| Asset maintenance and insurance | Operating records with little effect on the ledger |
| Electronic invoicing with a tax authority | Depends on the country, so it is an add-on that sends posted invoices |
| Leases, loans, bank guarantees | Build when a client needs them; recurring journals cover simple cases |

## Decisions to confirm

| Decision | Recommendation | Why |
| --- | --- | --- |
| Revaluation method | Restate the open item; no reversal next period | Each document always shows its current value |
| Deferrals | Post each month when due | Future periods stay closed |
| Cash-basis tax | Design now, build when a country needs it | It affects the matching tables |
| Intercompany | Tables now, documents after the first release | Most first clients have one company |

## Sources

Checked on 30 December 2026: Business Central in [microsoft/BCApps](https://github.com/microsoft/BCApps/tree/c550b847f72a7b0c5feba70d43eb2348adb85d90) and ERPNext in [frappe/erpnext, version 16](https://github.com/frappe/erpnext/tree/3eb2a9435466b6b12667f37d0ef8318ba4f0ca35). "Not found" means that we searched the code and found nothing; it may exist in an add-on. No code was copied from either product.

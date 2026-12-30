# Core modules design

How items, inventory, procurement, fixed assets, payables, receivables and budgets work, and how each one posts to finance. The ledger, periods and reports are in the [finance design](../finance/design.md).

**State:** designed, not built. The figures in the examples were checked by calculation. The stock value rules were also run through 2,000 random simulations; no database or screens exist for these modules yet.

## The one rule

Every module sends its document to the same posting service. In one database transaction the service writes the module's own detail and the ledger, or writes nothing. A module's detail can therefore always be compared with its control account.

```mermaid
flowchart LR
  items[Items] --> proc[Procurement] --> inv[Inventory]
  proc --> fa[Fixed assets]
  proc --> ap[Payables]
  items --> ar[Receivables]
  inv --> post
  fa --> post
  ap --> post
  ar --> post
  proc <-->|check and reserve| bud[Budgets]
  post[Posting service] --> gl[Ledger and period balances]
  bud -.->|budget against actual| rep[Reports]
  gl --> rep
```

| Module | Its own detail | Must always equal |
| --- | --- | --- |
| Inventory | Stock value entries | Inventory accounts |
| Procurement | Receipts not yet invoiced, by order line | Goods received not invoiced account |
| Fixed assets | Asset entries in the main book | Asset cost and accumulated depreciation accounts |
| Payables | Open supplier items | Payables accounts |
| Receivables | Open customer items | Receivables accounts |

A nightly check compares each pair, and a period cannot close while one differs. Control accounts refuse manual journals.

## What the two products do, and what we change

| Topic | Business Central | ERPNext version 16 | Our design |
| --- | --- | --- | --- |
| Accounts for stock | A [setup table](https://github.com/microsoft/BCApps/blob/c550b847f72a7b0c5feba70d43eb2348adb85d90/src/Layers/W1/BaseApp/Inventory/Item/InventoryPostingSetup.Table.al) by location and posting group | Defaults on company, warehouse and item | The same posting policies as every other document |
| Goods received before the invoice | Posted to interim accounts [if switched on](https://github.com/microsoft/BCApps/blob/c550b847f72a7b0c5feba70d43eb2348adb85d90/src/Layers/W1/BaseApp/Inventory/Setup/InventorySetup.Table.al#L274) | Posted to [stock received but not billed](https://github.com/frappe/erpnext/blob/3eb2a9435466b6b12667f37d0ef8318ba4f0ca35/erpnext/stock/doctype/purchase_receipt/purchase_receipt.py#L529) | Always posted for stock and assets |
| Cost that changes later | [New adjustment entries](https://github.com/microsoft/BCApps/blob/c550b847f72a7b0c5feba70d43eb2348adb85d90/src/Layers/W1/BaseApp/Inventory/Costing/InventoryAdjustment.Codeunit.al#L2027), dated in an open period if the original one is closed | [Rewrites stock entries](https://github.com/frappe/erpnext/blob/3eb2a9435466b6b12667f37d0ef8318ba4f0ca35/erpnext/stock/stock_ledger.py#L1731), then [deletes and re-creates ledger entries](https://github.com/frappe/erpnext/blob/3eb2a9435466b6b12667f37d0ef8318ba4f0ca35/erpnext/accounts/utils.py#L1839) | New entries only. Nothing posted is ever rewritten |
| Several depreciation books | Yes, and [each book chooses](https://github.com/microsoft/BCApps/blob/c550b847f72a7b0c5feba70d43eb2348adb85d90/src/Layers/W1/BaseApp/FixedAssets/Depreciation/DepreciationBook.Table.al#L36-L46) whether it posts | Yes, as finance books | One main book posts; other books, such as tax, are for reporting |
| Monthly depreciation | Through journals | [One journal for each asset](https://github.com/frappe/erpnext/blob/3eb2a9435466b6b12667f37d0ef8318ba4f0ca35/erpnext/assets/doctype/asset/depreciation.py#L46) | One run with a preview, detail for each asset, and one ledger batch |
| Budget control | We found no budget check in its purchasing code | [Ignore, warn or stop](https://github.com/frappe/erpnext/blob/3eb2a9435466b6b12667f37d0ef8318ba4f0ca35/erpnext/accounts/doctype/budget/budget.py) on requests, orders and actual costs, by cost centre or project | The same three choices, for any dimension at any level of its tree |

## Items

One item list serves buying, selling, stock and assets. The type decides what happens when it is received:

| Item type | On receipt |
| --- | --- |
| Stock | Enters a location and the stock value |
| Asset | Creates one asset card for each unit |
| Service | Goes to a cost account; nothing is stored |
| Consumable | Goes to a cost account; quantity is kept for information only |

- An item has a category, a base unit and other units with fixed conversions. Batch, serial number and expiry date are optional for each item.
- Accounts come from the item **category** through posting policies, never from the item itself.
- The type, base unit and costing method are locked after the first movement.
- Items are not dimensions, because there can be many thousands of them. The item **category** can be one.

## Inventory

### Movements

| Document | Debit | Credit |
| --- | --- | --- |
| Goods receipt | Inventory | Goods received not invoiced |
| Issue to a department | Cost account | Inventory |
| Sale | Cost of sales | Inventory |
| Transfer between locations | Inventory, new location | Inventory, old location |
| Count shows less | Stock loss | Inventory |
| Write-down to selling value | Stock write-down | Inventory |

A location belongs to a branch. A transfer between branches adds the clearing lines described in the finance design, so each branch still balances. Goods on the road sit in a transit location.

### Stock value

- **Method:** weighted average for each company, item and location. First in, first out follows as a second choice. Last in, first out is left out because [IAS 2 does not permit it](https://www.moore-global.com/wp-content/uploads/2025/07/IAS-2-Inventories.pdf).
- **No negative stock.** An issue larger than the quantity on hand is refused. This keeps cost exact and removes the need to recalculate history.
- **Late costs are split.** When an invoice or freight cost differs from the receipt, the part for units still on hand goes to inventory. The rest goes to a price difference account.
- **Two safeguards:** a late price cut never takes stock value below nil, and the last unit out takes all remaining value.
- **Backdating:** a movement dated before the item's latest movement needs a permission and an open period. It is refused if quantity would go negative on any later day. It uses the average at the time of entry, so earlier issues keep their cost.

### Example

| Step | Quantity on hand | Inventory | What posts |
| --- | --- | --- | --- |
| Receive 100 at 50 | 100 | 5,000 | Inventory 5,000; goods received not invoiced −5,000 |
| Issue 40 | 60 | 3,000 | Cost 2,000; inventory −2,000 |
| Invoice arrives at 55 each | 60 | 3,300 | Clears 5,000; inventory 300; price difference 200; supplier −5,500 |
| Freight invoice of 600 | 60 | 3,660 | Inventory 360; price difference 240; supplier −600 |

The 60 units left are worth 61 each: 55 plus 6 freight.

### Counting

A count freezes the expected quantity for the chosen items, is entered without showing that quantity, and posts only approved differences.

## Procurement

```mermaid
flowchart LR
  req[Request] --> quo[Quotations: optional] --> ord[Order] --> rec[Receipt] --> invc[Supplier invoice] --> pay[Payment]
```

| Step | Ledger effect | Budget effect |
| --- | --- | --- |
| Request approved | None | Reserved |
| Order approved | None | Reservation becomes a commitment |
| Goods or service received | Cost, inventory or asset against goods received not invoiced | Commitment becomes actual |
| Invoice matched | Clears goods received not invoiced; supplier is owed | Price difference only |

- **Matching:** the invoice is compared with the order price and the received quantity. Finance sets a tolerance in percent and amount. Outside it, the invoice waits for approval and cannot be paid.
- **Approvals:** limits by amount, category and dimension. The person who asks cannot approve, and the person who changes supplier bank details cannot release the payment.
- **Short cuts are setup:** small purchases may start at the invoice. The rule says which categories must have an order.
- **Returns:** a return reverses the receipt at its original cost and creates a supplier credit.
- **Duplicates:** the same supplier invoice number is refused.
- **Foreign currency:** stock keeps the rate of the receipt day, or of the payment day for a part paid in advance. A different rate on the invoice day goes to exchange gain or loss, not to inventory.
- **Services:** recording receipt is a choice for each category. Without it, the cost posts with the invoice and the commitment is released then.

## Fixed assets and depreciation

### Life of an asset

| Event | Debit | Credit |
| --- | --- | --- |
| Received, in use at once | Asset cost | Goods received not invoiced |
| Built or not yet ready | Assets under construction | Goods received not invoiced |
| Ready for use | Asset cost | Assets under construction |
| Monthly depreciation | Depreciation cost | Accumulated depreciation |
| Impairment | Impairment loss | Accumulated impairment |
| Sale or scrapping | Receivable, accumulated depreciation, any loss | Asset cost, any gain |

Moving an asset to another branch or department moves its cost and accumulated depreciation too. The asset keeps a history of location and responsible person.

### Depreciation rules

- **Methods:** straight line, reducing balance, units of use and manual.
- **Setup:** the category gives the method, life, residual value and accounts. An asset can differ, with a reason.
- **Start:** when the asset is [available for use](https://www.ifrs.org/content/dam/ifrs/publications/html-standards/english/2026/issued/ias16.html), not when it is bought. The category sets full-month or daily calculation.
- **Parts:** an asset can have component assets with their own lives, as IAS 16 requires for significant parts.
- **Changes:** a new life, residual value or method affects future months only. The system asks for a review of these every year.
- **Books:** each asset has a main book, which posts, and optional books for tax or other needs, which do not.

### The monthly run

1. Choose the company, period and categories.
2. Preview every asset, with a list of any that cannot be calculated.
3. Post. The run writes one entry for each asset and one ledger batch, summed by account and dimension set.
4. Running it again for the same period posts only what is missing. An asset is never depreciated twice for one period.
5. A wrong run is reversed as a whole.

**Example:** an asset costs 120,000, with residual value 12,000 and a life of 36 months. Depreciation is 3,000 a month. After 10 months its book value is 90,000. Sold for 95,000, it gives a gain of 5,000.

## Payables and receivables

Both use the open items in the finance design. They differ in direction, not in structure. Matching, advances, discounts, withholding, payment runs and bad debts are in the [finance processes design](../finance/processes.md).

| Part | Payables | Receivables |
| --- | --- | --- |
| Documents | Supplier invoice, credit, payment, advance | Customer invoice, credit, receipt, advance |
| Setup | Terms, bank details, withholding tax, posting group | Terms, credit limit, posting group |
| Work list | Payment proposal by due date, approval, bank file | Reminders, statements, receipt allocation |
| Reports | Aged payables, payments due, supplier statement | Aged receivables, customer statement, collection |

- A payment can settle many documents, in part or in full. Unmatched money stays as an advance.
- **Built so far:** customers, suppliers and bank accounts exist for each company as [sub-accounts](../../specs/features/account-types/plan.md) with a posting group. Item 9 adds the shared record of the person or business behind them, which this page calls a party.
- One party can be both supplier and customer. Setting one balance off against the other is a posted document.
- Withholding tax is calculated at payment or invoice, as the tax setup says.
- Customer invoices in the core cover items and services. Selling an item also posts its cost. Quotations, sales orders and price lists are not in the core yet.
- Industry apps create customer invoices through the same interface, for example school fees or rent.

## Budgets

- **Budget lines:** an account or account category, any mix of dimension values, a period and an amount. A value may be a group in the tree, such as a whole region.
- **Versions:** original, revised and forecast. A version is approved before use, and an approved version is changed only by a new one or by an approved transfer.
- **Entry:** typed, copied from last year with a percentage, or imported from Excel.
- **Control:** ignore, warn or stop, set for requests, orders and actual costs, against the period, the year to date or the full year. A named role may override a stop, with a reason.
- **Assets and stock:** a capital budget uses the asset accounts. Stock is usually budgeted when it is issued; a purchase budget on the inventory account is also possible.

**Available = budget − actual − commitments − reservations.** With a budget of 100,000, actual costs of 40,000, open orders of 35,000 and approved requests of 10,000, 15,000 is available. An order for 20,000 with no earlier request is stopped.

The check and the reservation happen together under a lock on the budget line. Two people cannot both spend the last amount.

## Setups

Everything below is changed on screen by finance staff. Each setup page has a check that lists what is missing before the module can be used.

| Area | Setup |
| --- | --- |
| Company | Currency, fiscal year, balancing dimension, rounding |
| Finance | Accounts, categories, dimensions and rules, posting policies, taxes, exchange rates |
| Numbering | Number series for each company and document |
| Items | Categories, units, item types, tracking |
| Inventory | Locations, costing method, count rules, who may backdate |
| Procurement | Approval limits, matching tolerance, when an order is needed |
| Fixed assets | Categories, depreciation books, methods, lives |
| Payables and receivables | Payment terms, party groups, credit limits, reminder levels, bank accounts |
| Budgets | Versions, control level, who may override |

## Closing a period

Each module can close before the ledger does. The close page shows this list with what is still open:

1. Receivables and payables: no unposted invoices or payments.
2. Inventory: counts and transfers finished.
3. Procurement: old receipts without an invoice reviewed.
4. Fixed assets: depreciation posted for every category.
5. Bank accounts matched.
6. Every module agrees with its control account.
7. Ledger period closed.

## Main tables

Every table has `tenant_id` and `company_id` in its key, except the shared item list and parties, which belong to the tenant. Entry tables are only ever added to.

```sql
items (tenant_id, id, code, name, item_type, category_id, base_unit, tracking)
item_units (tenant_id, item_id, unit, factor)
locations (tenant_id, company_id, id, code, branch_value_id, kind)
                              -- store | transit

stock_entries (tenant_id, company_id, id, item_id, location_id, posting_date,
  source_type, source_id, source_line, quantity, batch_no, serial_no, reverses_id)
stock_value_entries (tenant_id, company_id, id, stock_entry_id, posting_date,
  kind,                       -- receipt | issue | invoice difference | freight
                              -- | write-down | reversal
  amount, gl_batch_id)
stock_balances (tenant_id, company_id, item_id, location_id, quantity, value)

purchase_requests, purchase_orders, goods_receipts, supplier_invoices
                              -- each with lines that point to the earlier step
receipt_invoice_matches (tenant_id, company_id, receipt_line_id,
  invoice_line_id, quantity, amount)

assets (tenant_id, company_id, id, item_id, category_id, parent_asset_id,
  available_from, status)
asset_books (tenant_id, company_id, asset_id, book_id, method, life_months,
  residual_value, valid_from)
asset_entries (tenant_id, company_id, id, asset_id, book_id, period_id, kind,
  amount, run_id, gl_batch_id, reverses_id)

budget_versions (tenant_id, company_id, id, code, kind, status, approved_by)
budget_control_entries (tenant_id, company_id, id, budget_line_id, kind,
  amount, source_type, source_id, source_line)
                              -- reservation | commitment | release
```

`stock_balances` is a stored total, like period balances, and follows the same three conditions: only the posting service writes it, it can be rebuilt from the entries, and the nightly check compares it.

## Reports added to the common pack

| Module | Reports |
| --- | --- |
| Inventory | Stock on hand and value on any date, movements, slow items, items to reorder |
| Procurement | Open orders, received not invoiced by age, spending by supplier and category |
| Fixed assets | Asset register, cost and depreciation movement for the year, depreciation forecast |
| Budgets | Budget, actual, commitments and available amount |

## How industry apps use this

An app keeps its own records, such as members, policies or students, and sends documents to these modules. It adds no second item list, supplier list or asset register. A school app, for example, raises fee invoices through receivables and buys books through procurement.

## Left for later

Manufacturing, payroll, sales orders and price lists, warehouse bins, projects, standard cost, leases and consignment stock.

## Decisions to confirm

| Decision | Recommendation | Why |
| --- | --- | --- |
| Stock value method in the first release | Weighted average; first in, first out next | Fits most stores and is the simplest to explain |
| Negative stock | Never allowed | Exact cost and no recalculation |
| Average cost level | Each location | Each branch carries its own stock value |
| Sales orders and quotations | After the first release | Not in the requested scope; customer invoices cover receivables |

## Sources

Checked on 30 December 2026: Business Central in [microsoft/BCApps](https://github.com/microsoft/BCApps/tree/c550b847f72a7b0c5feba70d43eb2348adb85d90/src/Layers/W1/BaseApp) and ERPNext in [frappe/erpnext, version 16](https://github.com/frappe/erpnext/tree/3eb2a9435466b6b12667f37d0ef8318ba4f0ca35/erpnext). No code was copied from either. Accounting rules: [IAS 2, IFRS Foundation](https://www.ifrs.org/issued-standards/list-of-standards/ias-2-inventories/), [IAS 2 summary, Moore Global](https://www.moore-global.com/wp-content/uploads/2025/07/IAS-2-Inventories.pdf), [IAS 16](https://www.ifrs.org/content/dam/ifrs/publications/html-standards/english/2026/issued/ias16.html).

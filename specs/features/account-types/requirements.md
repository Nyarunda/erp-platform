# Account types on journal lines: requirements

Asked for by the owner on 30 December 2026: a journal line has a type, such as customer or bank account, and then an account of that type. Builds on [journals](../posting-and-journals/requirements.md), [Excel lines](../journal-files-and-checks/requirements.md), [approvals](../approvals/requirements.md) and the [ledger detail](../trial-balance-and-ledger/requirements.md).

## Why

What one customer owes cannot be seen while a journal can only use ledger accounts. Until now a journal could not touch customers and suppliers at all. The earlier system has six types on a line: ledger account, customer, supplier, bank account, and two that it added for its members, savings and credit (loans).

## What

### On a journal line

1. A line has a **Type** and then an account of that type. The core has **G/L account**, **Customer**, **Supplier** and **Bank account**. G/L account is the usual one, so journals work as before.
2. A line on a customer posts to the control account of that customer and keeps the customer on the posted line. The same goes for the other types. So the balance of all customers always equals their control account.
3. A ledger account that is kept for each customer, supplier or bank account takes no line without one. The refusal says which type to choose.
4. The currency, dimension rules and balancing of a line follow from the control account.
5. Drafts, batches, templates, copies, reversals, vouchers, approvals and lines from Excel all keep the type. In Excel, the column **Type** is optional, and an empty cell means G/L account.
6. A reversal still works after a customer was switched off.

### Customers, suppliers and bank accounts

7. Each has its own page with a code, a name, a group, a switch to stop new postings, and its balance. A press on the balance opens its lines in the ledger. Both need the permission **See the ledger**, and count only what the user may see.
8. Anyone who may see accounts may read the lists. A new permission, **Manage customers, suppliers and bank accounts**, is needed to change them. It can be limited to a company.
9. One that has postings cannot be removed, and cannot move to another group.

### Setup

10. In **Finance setup**, groups say which control account is used, such as *Shops* on 1100 Trade debtors. Customers need a receivable account, suppliers a payable account, and bank accounts a bank or cash account.
11. A group can take a ledger account only while that account has no lines of its own, and cannot change its account after postings. Otherwise the detail and the ledger would differ.
12. Changes to groups and to customers, suppliers and bank accounts are recorded.

### Other types later

13. An industry app adds a type, such as a member's savings account or loan, by naming it and saying which ledger accounts it may use. The posting service does not change. A test proves this with a savings type.

## Out of scope

- Addresses, tax numbers, bank details, payment terms and credit limits. They come with invoices and payments
- One record for someone who is both customer and supplier. Until invoices, they have two records
- Open items, ageing and matching (roadmap items 9 and 10), and bank matching (item 16)
- A balancing account on the same line
- Searching on the server. The lists are loaded whole, which fits some thousands of customers. The SACCO app needs a search for its members

## Open questions

| Question | Default if nobody answers |
| --- | --- |
| Should each customer have usual dimension values, such as its branch? | Not yet. The rules of the control account count. Item 9 looks at it again |

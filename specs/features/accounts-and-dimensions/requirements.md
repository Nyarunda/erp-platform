# Accounts, categories and dimensions: requirements

Roadmap item 3.

## Why

Posting needs accounts to post to and dimensions to analyse by. Finance staff must be able to set up both themselves. A manager of one branch must see that branch only, and that limit needs the branch tree.

## What

### Account categories

1. A category groups accounts for statements, so that a report does not change when the chart of accounts does. Categories form a tree and belong to the whole organisation, so all its companies report in the same way.
2. A category has a code, a name and a kind: asset, liability, equity, income or expense. The kind decides whether it belongs to the balance sheet or the income statement, and its normal sign. Everything inside a category has the same kind.
3. A category can carry a cash flow class (cash, operating, investing or financing). An income or expense category can also carry an IFRS 18 class (operating, investing, financing, income tax or discontinued).

### Accounts

4. Each company has its own accounts, with a code, a name and a category. They form a tree. A **group** only holds other accounts. Every other account can be posted to.
5. An account and the group above it have the same kind.
6. An account has a type: general, bank, cash, receivable, payable, inventory, goods received not invoiced, fixed asset, accumulated depreciation or tax. The type must fit the kind. Inventory, goods received not invoiced, fixed asset, accumulated depreciation, receivable and payable accounts are **control accounts**: a module keeps their detail, and item 5 refuses manual journals on them. Since [account types](../account-types/requirements.md), a journal line can use a receivable or payable account when it names a customer or supplier.
7. An account can have its own currency. Without one it uses the company's.
8. An account can be moved, switched off, or removed while nothing uses it. A group cannot be switched off.

### Dimensions

9. An organisation can add any number of dimensions, such as branch or product, without a code change. It chooses which companies use each one.
10. A dimension has values in a tree. A **group**, such as a region, only holds other values. Values can be moved, switched off, or removed while nothing uses them.
11. A combination of values is stored once as a **dimension set** and used again. A set holds at most one value of each dimension, never a group, and never changes.

### Access

12. A user's role can be limited to one value of a dimension, such as one branch or a whole region with everything in it. This is set where the role is given, next to the company. To allow two branches, give the role twice.
13. A limited user sees only the allowed values of that dimension. Other dimensions are not affected.
14. Nobody can give access outside their own limit, or widen their own limit by moving values in the tree.
15. All changes are recorded in the activity records.

## Permissions in this feature

| Permission | Allows | Can be limited to |
| --- | --- | --- |
| See accounts and dimensions | Read accounts, categories and dimensions | A company, a dimension value |
| Manage accounts | Add, change and remove accounts | A company |
| Manage categories and dimensions | Add, change and remove categories, dimensions and their values | Nothing: they belong to the whole organisation |

Each "manage" permission includes seeing.

## Out of scope

- Dimension rules (required, default, blocked, within) and the balancing dimension with its clearing account. Only posting uses them, so they come with item 5
- Locking an account's category, type and currency after the first posting: item 5
- Limits on ledger lines and reports by branch. Items 5 to 7 use the limit made here for their own records
- Loading accounts from a file, copying them between companies, and ready-made charts. A country's chart will be setup data, not code
- A different IFRS 18 class for one company. The category holds the usual class; the exception comes with the IFRS 18 layouts

## Open questions

| Question | Default if nobody answers |
| --- | --- |
| Can a role be limited by two dimensions at once, such as one branch and one product? | Not yet. One value for each role given |
| Should a new organisation start with a list of common categories? | No. It starts empty |

# Dimension order and combinations: requirements

Adds to roadmap items 3 and 5. The owner asked for more than two dimensions, checked against Business Central.

## Why

Most clients analyse by branch and activity, and many need more, such as fund, project or product. The ledger already takes any number of dimensions. Three things were missing: branch and activity could not be put first, a journal with many dimensions became very wide, and nobody could say that two values do not belong together.

## Compared with Business Central

| Topic | Business Central | Ours |
| --- | --- | --- |
| Number of dimensions | [Any number](https://learn.microsoft.com/en-us/dynamics365/business-central/finance-dimensions). Two are global, for filters on reports. Eight are shortcuts, which show as fields on lines | Any number, and all work the same way in filters, limits and rules. **Added here:** a column number says which ones show on lines, and in what order |
| Kinds of value | [Standard, heading, total, begin-total and end-total](https://learn.microsoft.com/en-us/dynamics365/business-central/application/base-application/table/microsoft.finance.dimension.dimension-value), kept in order by their codes | A value or a group, in a tree. A group holds and totals what is inside it, whatever the codes are |
| Stopping a value | Blocked | **Can be used** is cleared |
| Stopping a dimension | Blocked | Taken away from a company, which leaves posted lines as they are |
| Rules on accounts | [Default dimensions](https://learn.microsoft.com/en-us/dynamics365/business-central/finance-dimensions) with code mandatory, same code, no code or a list of allowed values | Required, within one value, blocked, within a group. Also a default, and a rule for a whole group of accounts |
| Same code | The value is filled in from the account | **Added here:** a Within rule for a single value fills it in |
| Defaults on customers, suppliers and items, with an order of priority | Yes | Comes with those records, items 9 and 11 |
| Combinations that are not allowed | Two dimensions, or two values | **Added here.** Also a value with a whole dimension, and a group with everything in it |
| Storage | Dimension sets | The same |
| Wrong dimension on a posted entry | A correction rewrites the entry | Reverse and post again. Posted rows never change |

## What

1. A dimension can have a column number. Lists, new journals and posted journals show the dimensions in that order, then the ones without a number by code. Two dimensions may have the same number, and then the code decides.
2. A new journal shows a column for each numbered dimension. The others appear when the user presses **More dimensions**, when a rule on a line needs them, when a line has a value for them, or when it is the balancing dimension. Hiding is only for reading: posting checks them all.
3. When there are no dimensions yet, one press adds **Branch** and **Activity** as columns 1 and 2. Both are ordinary dimensions that can be renamed or removed.
4. A **combination that is not allowed** names two different dimensions, and for each either one value or any value. A group stands for everything inside it. It counts for all companies of the organisation, because they share dimensions.
5. No line can be posted with such a combination, also when a default filled in one of the values. The answer names both values. This holds for every module that posts, not only for journals.
6. The journal page names the line before posting.
7. A reversal still works for a journal that was posted before the combination was added.
8. A value in a combination cannot be removed before the combination is.
9. When the user chooses an account with a Within rule for a single value, the journal page fills in that value.
10. A user sees only the combinations of dimensions and values that the user may see. Changing them needs **Manage categories and dimensions**. Changes are in the activity records.

## Out of scope

- Default dimensions on customers, suppliers and items: items 9 and 11
- Combinations for one company only
- Rules by type of document: item 8

## Open questions

| Question | Default if nobody answers |
| --- | --- |
| Does a combination need to differ between companies? | No. It counts for all of them |

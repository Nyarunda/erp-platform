# Report engine and common statements: requirements

Roadmap item 7. The rules come from the [finance design](../../../docs/finance/design.md#report-definitions), requirements R1 to R6, R8 to R11, R15 and R16, and the [working rules](../../../AGENTS.md#finance-rules). The screen follows the approved balance sheet design.

## Why

The ledger is right, but nobody can hand a balance sheet to a bank or a board. Finance staff also need to change a statement by themselves, and to know that no account was forgotten.

## What

### Statements

1. **Four statements work at once for every company**: balance sheet, income statement, cash flow (indirect) and changes in equity. They have a general layout that follows the account categories, so a new category appears by itself.
2. The user chooses a company, a period, what to compare with, one or more dimension values, and a dimension level to split by. The address holds the choice, so a view can be kept as a bookmark.
3. **Columns** can show this period, the previous period, the year to date, the same period last year, last year to date, the whole last year and 12 months up to the period. A column can also be calculated from others, such as this year less last year. A column is blank, not zero, when the company has no periods for its whole range.
4. **Split:** one part for each value of a dimension level, such as regions or branches, and a part “Not set”. The parts add up to the total.
5. **Limit:** several values at once. Values of one dimension add up, such as Coast or Central. Values of two dimensions must both fit.
6. **Every figure of accounts opens its ledger lines**, on the ledger page, and they add up to it. A total that is calculated from other rows has no lines of its own; the rows above it do.
7. A statement says whether it balances, whether an account is missing, and whether its period is still open.
8. **Excel and PDF:** the workbook has real numbers, and one sheet for each part of a split. PDF is made with the browser's print window. Both hold only what the user sees.
9. Whole numbers are shown without cents, unless an amount on the statement has cents. Negative amounts are in brackets.

### Setup

10. Finance staff **copy** a statement, change its name, rows and columns on screen, and put it into use. No code. The four standard ones cannot be changed, only copied.
11. A row is a heading, an amount of accounts, or a formula. A row of accounts takes chosen categories with everything in them, or every category of a kind or cash flow class. It has one of five amounts:

    | Amount | Holds |
    | --- | --- |
    | Movement | What was posted between the first and the last day of the column |
    | Balance at the end | Everything up to the last day |
    | Balance at the start | Everything before the first day |
    | This year, not closed | Everything since the fiscal year began, up to the last day |
    | Earlier years, not closed | Everything before the fiscal year began |

    Movement leaves out the batches that close a year. The others include them, so that both results become nil when the year is closed.
12. A row can turn the sign, show each category as its own line, be hidden, be left out while it is nil, or be a **memo row**, which does not count in the check of accounts. A statement has up to 300 rows and 12 columns, so that a mistake cannot make one that never finishes.
13. **Formulas** take row codes, numbers, + − × ÷ and brackets only. Dividing by zero gives a blank, and so does everything that uses a blank. A column is calculated after the rows.
14. **A statement cannot be put into use while an account is missing, counted twice, or does not belong.** The answer names the accounts. Every statement also has a **proof**: two formulas that must always be equal, such as total assets, and total liabilities and equity. The system tests it before use, so a total that leaves out a row is found.
15. A category or account that is added later can make a statement incomplete. It then names the accounts instead of showing figures that are wrong.
16. **Every change makes a new version.** An older one can still be opened and run. Nobody can change a version that was in use.

### Access

17. **See statements** can be limited to a company or to a dimension value, and then counts only those lines, in the split and in files too. Opening the lines also needs **See the ledger**.
18. **Manage statements** is for the whole organisation, because all companies share the definitions. Changes are recorded.

## Out of scope

- Budget columns: item 15
- Issued reports that never change, and the button **Issue report** of the design: item 20
- Statistics in formulas, scheduled reports, consolidation and IFRS 18 layouts
- A dimension value fixed in one column or row. Choose it when opening the statement

## Open questions

| Question | Default if nobody answers |
| --- | --- |
| Which accounting standard and country come first? | A general layout. Others are copies with other rows |
| What does an incomplete statement show? | The accounts that are missing, and no figures. A draft shows its figures too |
| Is a separate permission needed next to See the ledger? | Yes. A manager can then read a statement without every ledger line |
| Where do interest and gains go in the cash flow? | Under the result, in operating. When their category is investing or financing, the statement moves them there |
| What if only part of a comparison has data, such as 12 months in a company that is 6 months old? | The column is blank, because a part would look like the whole |

# Report cases

The cases that the prototype report engine passed. The engine in Go, built in roadmap item 7, passes the ones marked 7. Later changes must too. The design is in [Report definitions](design.md#report-definitions) and [Reporting requirements](design.md#reporting-requirements).

## Example with numbers

A company in KES, with fiscal year 2026 from January to December and no earlier year. The numbers are invented.

**Accounts**

| Account | Category | Kind | Cash flow class |
| --- | --- | --- | --- |
| 1000 Bank | Cash | Asset | Cash itself |
| 1200 Loans given | Loans | Asset | Operating |
| 2000 Deposits taken | Deposits | Liability | Operating |
| 3000 Share capital | Capital | Equity | Financing |
| 4000 Interest income | Interest income | Income | Operating |
| 4100 Fees | Fee income | Income | Operating |
| 5000 Interest expense | Interest expense | Expense | Operating |
| 5100 Staff cost | Staff | Expense | Operating |

**Journals.** Each moves the amount between the account and 1000 Bank, and both lines have the branch.

| Date | What | Amount | Branch |
| --- | --- | --- | --- |
| 15 January | Capital paid in | 100,000 | None |
| 15 January | Loan given | 40,000 | Mombasa, in region Coast |
| 15 January | Deposit taken | 30,000 | Nairobi, in region Central |
| 15 January | Interest received | 5,000 | Mombasa |
| 15 January | Interest paid | 800 | Nairobi |
| 15 January | Salaries paid | 1,500 | Mombasa |
| 10 February | Fees received | 700 | Nairobi |

**Right answers for the year to 31 December 2026**

| Income statement | Total | January | February | Coast | Central | Not set |
| --- | --- | --- | --- | --- | --- | --- |
| Interest income | 5,000 | 5,000 | 0 | 5,000 | 0 | 0 |
| Interest expense | −800 | −800 | 0 | 0 | −800 | 0 |
| Net interest | 4,200 | 4,200 | 0 | 5,000 | −800 | 0 |
| Fees | 700 | 0 | 700 | 0 | 700 | 0 |
| Staff cost | −1,500 | −1,500 | 0 | −1,500 | 0 | 0 |
| Surplus | 3,400 | 2,700 | 700 | 3,500 | −100 | 0 |

Staff cost as a share of net interest and fees is 1,500 ÷ 4,900, or 30.61%. For February it is 0%. Where net interest and fees are nil, it is blank.

| Balance sheet | Total | Coast | Central | Not set |
| --- | --- | --- | --- | --- |
| Bank | 93,400 | −36,500 | 29,900 | 100,000 |
| Loans given | 40,000 | 40,000 | 0 | 0 |
| **Assets** | 133,400 | 3,500 | 29,900 | 100,000 |
| Deposits taken | 30,000 | 0 | 30,000 | 0 |
| Share capital | 100,000 | 0 | 0 | 100,000 |
| Result not yet closed | 3,400 | 3,500 | −100 | 0 |
| **Liabilities and equity** | 133,400 | 3,500 | 29,900 | 100,000 |

| Cash flow, indirect | Total |
| --- | --- |
| Surplus | 3,400 |
| Loans given | −40,000 |
| Deposits taken | 30,000 |
| Operating | −6,600 |
| Financing: capital | 100,000 |
| Net flow | 93,400 |
| Cash at the start | 0 |
| Cash at the end | 93,400 |

| Changes in equity | Total |
| --- | --- |
| Opening | 0 |
| Capital paid in | 100,000 |
| Result | 3,400 |
| Closing | 103,400 |

A column for last year is blank, not zero, because there is no earlier year.

## Cases

| No. | Case | Item |
| --- | --- | --- |
| **Statements** | | |
| 1 | The example above gives the right answers | 7 |
| 2 | Assets equal liabilities, equity and the result not yet closed | 7 |
| 3 | Net cash flow equals the movement in cash accounts, in the first year and in the second | 7 |
| 4 | Opening equity, contributions and result make closing equity, and one year's closing is the next year's opening | 7 |
| 5 | The same report from the period balances and from the ledger lines is identical | 7 |
| 6 | The lines behind a figure add up to that figure | 7 |
| **Definitions** | | |
| 7 | An account that no row picks up is found, and the definition cannot be activated | 7 |
| 8 | An account that two rows count is found, except in memo rows | 7 |
| 9 | A formula takes row codes, numbers, + − × ÷ and brackets only. Anything else is refused, such as a function call | 7 |
| 10 | Division by zero is blank, and so is everything calculated from a blank | 7 |
| 11 | A change makes a new version, and an older one can still be opened and run | 7, not in the prototype |
| **Columns** | | |
| 12 | This period, previous period, year to date, same period last year, last year to date, full last year and rolling 12 months are right, for a year that starts in any month | 7 |
| 13 | A column without earlier data is blank | 7 |
| 14 | A column can be calculated from others, such as this year less last year | 7 |
| 15 | Actual, budget and variance stand in one report | 15 |
| **Dimensions** | | |
| 16 | Regions with a “not set” part add up to the total | 7 |
| 17 | A filter on a region includes its branches | 7 |
| 18 | With a balancing dimension, each branch has its own balance sheet that balances, and the clearing account is nil for the company | 7 |
| 19 | A user limited to a branch gets that branch only, in the report, in its split, behind a figure and in a file | 7, not in the prototype |
| **Year end and issued reports** | | |
| 20 | After the year is closed, its income statement still shows the year, and the balance sheet balances with nothing left to close | 20 |
| 21 | Closing last year changes no total in the new year's balance sheet | 20 |
| 22 | A late correction, after reopening, reaches the next year's opening equity | 20 |
| 23 | An issued report gives the same figures after a backdated entry, and leaves out a posting that was still in progress when it ran | 20 |

## What to know when building it

- **Read `gl_balances`, never `gl_entries`, for a statement.** Add up its `slot` rows. Lines are for the detail behind a figure.
- **Income statement and cash flow leave out the batch class `closing`.** The balance sheet includes it. No such batch can exist before item 20, because `post_batch` refuses that class.
- **Without a closed year, retained earnings lack the earlier results.** Item 7 therefore needs a row for results of earlier years that are not closed, next to the result of this year. Item 20 brings that row to nil.
- **Every account has a category**, and the category holds the kind, the cash flow class and the IFRS 18 class. The cash flow class can be empty. Say which accounts lack it before the cash flow statement can be used.
- **Cost that moves no cash**, such as impairment or depreciation, is added back in the cash flow, and taken out of the movement of its balance sheet row.
- **One query for each column** was enough. For 5 million lines, a year with last year took 89 ms in the prototype. Measure it again in Go against the limit of 2 seconds.

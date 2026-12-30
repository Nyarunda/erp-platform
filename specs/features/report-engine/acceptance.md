# Report engine and common statements: acceptance

The numbers in the second column are those of the report cases in `docs/finance/report-cases.md`.

| No. | Case | Given | When | Then | Checked by |
| --- | --- | --- | --- | --- | --- |
| 1 | 1, 2 | The example company | Each statement runs | Every figure is the one in the example | `TestReportExample` |
| 2 | 3, 4 | Postings in two years | Cash flow and changes in equity run for both | Net flow is the movement in cash, and one year's closing is the next year's opening | `TestStatementsOfTheSecondYear` |
| 3 | 5, 6 | All four statements, with and without a split | Every figure is opened | The ledger lines add up to it | `TestEveryFigureOpensItsLines`, user script 1 |
| 4 | 7, 8 | A copy with a missing, repeated or wrong account, or a total without a row | It is put into use | It is refused, and the accounts are named | `TestCheckFindsAccounts`, `TestIncompleteStatementIsRefused`, user script 2 |
| 5 | 9, 10 | Formulas | They are read and calculated | Only the allowed signs pass, and blanks stay blank | `TestFormulas`, `TestWrongFormulas` |
| 6 | 11 | A statement in use | It is changed and put into use again | The old version still runs with its old rows, and the database refuses to change it | `TestVersions`, user script 2 |
| 7 | 12, 13 | Years that start in any month and have any length | Column dates are found | They are right, and blank without earlier data | `TestColumnDates` |
| 8 | 14 | A calculated column | The statement runs | It holds the difference | `TestReportExample` |
| 9 | 16, 17 | Regions with branches | A statement is split and limited | Parts and “not set” add up, and a region includes its branches | `TestReportExample`, `TestSeveralValues` |
| 10 | 18 | A balancing dimension | The balance sheet is split by branch | Each part balances, and the clearing account is nil in total | `TestEachBranchBalances` |
| 11 | 19 | A role limited to a branch | It opens a statement, a split and a figure | It gets that branch only | `TestLimitedUserSeesOwnStatement`, user script 3 |
| 12 | | Two people change one draft | The second saves | It is refused | `TestVersions` |
| 13 | | Every new address | It is called without a session or permission | It is refused | `TestEveryAddressChecksAccess` |
| 14 | | An account category without a cash flow class | The cash flow is opened | It names the accounts and shows no figures | `TestIncompleteStatementIsRefused`, `statements.test.ts` |
| 15 | | A cost that moves no cash | A copy adds it back | The cash flow still proves | `TestCostWithoutCash` |
| 16 | | A statement | It is saved as Excel | The file has the same numbers, one sheet for each part | `statements.test.ts`, user script 1 |
| 17 | | 5 million ledger lines | A year-to-date statement runs | It takes less than 2 seconds at the 95th percentile | Measured, see [speed](plan.md#speed) |

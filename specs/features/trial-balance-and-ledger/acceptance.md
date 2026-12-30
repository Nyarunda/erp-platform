# Trial balance and ledger detail: acceptance

| No. | Given | When | Then | Checked by |
| --- | --- | --- | --- | --- |
| 1 | Journals in several periods | The trial balance is opened for a range | Opening, movement and closing are right for accounts and groups, and total debits equal total credits | `TestTrialBalance`, user script 1 |
| 2 | Any amount in the trial balance | Its ledger lines are read | They add up to that amount, for accounts and groups, with and without a dimension value | `TestEveryBalanceOpensItsLines`, user script 1 |
| 3 | An account with lines on several dates | The ledger is opened between two dates inside a period | The opening balance, running balances and closing balance are right | `TestLedgerBetweenAnyDates` |
| 4 | More lines than one page | The next ones are loaded | No line is missing or repeated, and the running balance goes on | `TestLedgerPages`, `ledger.test.ts` |
| 5 | A role limited to a branch | The user opens both pages | Only lines and balances of that branch are counted, and the page says so | `TestLimitedUserSeesOwnLedger`, user script 2 |
| 6 | A wrong date, a range that is not whole periods, an unknown account or value, or an account of another company | It is asked for | It is refused in plain words | `TestWrongLedgerRequestsAreRefused` |
| 7 | Two companies | One is opened | Nothing of the other is counted | `TestWrongLedgerRequestsAreRefused` |
| 8 | Every new address | It is called without a session or permission | It is refused | `TestEveryAddressChecksAccess` |
| 9 | The trial balance page | An amount is pressed | The ledger opens with the same account, dates and dimension value, and back returns to the same view | `ledger.test.ts`, user script 1 |
| 10 | A user who may not see journals | The ledger is opened | The document is shown without a link | `ledger.test.ts` |

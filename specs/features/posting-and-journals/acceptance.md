# Posting and journals: acceptance

| No. | Given | When | Then | Checked by |
| --- | --- | --- | --- | --- |
| 1 | An open period | A balanced journal is posted | Batch, entries and period balances are there, with exact amounts and the next number | `TestPost`, `TestAmountsAreExact`, `TestJournals`, user script 1 |
| 2 | Any case in the table of requirement 4 | It is posted | It is refused with the rule, line and account, and nothing is written | `TestInvalidPostingsAreRefused`, `TestRefusalsAreExplained` |
| 3 | A posted request | It is sent again, also many times at once | There is one batch, and every answer names it. Other content with the same key is refused | `TestRepeatedRequestPostsOnce` |
| 4 | A posted journal | It is reversed | The balances return to what they were, and the original is unchanged. A second reversal is refused, also at the same moment | `TestReverse`, `TestReverseOnce`, user script 2 |
| 5 | An account or value switched off since | The journal is reversed | It works | `TestReverse` |
| 6 | Rules on all accounts, a group and an account | A line is posted | The nearest rule counts, and a default is filled in | `TestDimensionRules`, `TestPostingRules`, user script 3 |
| 7 | A balancing dimension | A posting crosses branches | Clearing lines are added and each branch balances | `TestBalancingDimension`, user script 3 |
| 8 | The server's role or the owner role | It tries to write to the ledger directly | It is refused | `TestLedgerCannotBeChanged` |
| 9 | A posting in progress | Someone closes the period | Closing waits, and then the next posting is refused | `TestClosingWaitsForPosting` |
| 10 | Many users | They post to one account at once | No balance is lost, no posting fails, and the balance is spread over at most four rows | `TestManyUsersPostAtOnce` |
| 11 | A ledger with a wrong balance | `erp check-ledger` runs | It names the client and company, and fails | `TestCheckLedger` |
| 12 | Accounts, a company and a year with entries | Someone changes the type or currency, or removes the year | It is refused | `TestFirstPostingLocksSetup` |
| 13 | A draft | Two people change or post it | The second is told, and it is posted once | `TestDrafts` |
| 14 | An adjusting period | Someone without the permission posts | It is refused. With it, the journal is an adjustment | `TestAdjustingPeriod` |
| 15 | A role limited to a branch | The user posts, reverses or reads other branches | Posting is refused, also through a default. Other lines are not shown | `TestLimitedUserPostsOwnBranch` |
| 16 | A largest journal, and a user who posts very often | It is exceeded | It is refused | `TestInvalidPostingsAreRefused`, `TestPostingLimit` |
| 17 | Two organisations or two companies | One uses the other's accounts, values or journals | Nothing is seen or changed | `TestTenantsAreSeparate`, `TestJournalsOfAnotherCompany` |
| 18 | Every new address | It is called without a session or without the permission | It is refused | `TestEveryAddressChecksAccess` |
| 19 | The journal page | A user types lines | It shows the difference, the period and the clearing lines before posting | `journals.test.ts`, user script 1 |

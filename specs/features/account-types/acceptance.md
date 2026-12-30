# Account types on journal lines: acceptance

| No. | Given | When | Then | Checked by |
| --- | --- | --- | --- | --- |
| 1 | A customer in a group | A journal has a line on the customer | It posts to the control account and shows the customer. The customer's balance and the control account agree | `TestAccountTypes` |
| 2 | A control account, or a bank account in the ledger that has a group | A line uses it as a G/L account | It is refused, and the words say which type to choose | `TestSubAccountLines` |
| 3 | A customer that is switched off, unknown, or of another type or company | A line uses it | It is refused with the line number | `TestSubAccountLines`, `TestAccountTypes` |
| 4 | A posted journal on a customer who is then switched off | It is reversed | The customer's balance is nil | `TestSubAccountLines` |
| 5 | An account with its own lines | A group takes it | It is refused | `TestPostedSubAccountsStay` |
| 6 | A customer with postings | It is removed or moved, or its group gets another account | It is refused, also when a posting happens at the same moment | `TestPostedSubAccountsStay` |
| 7 | A draft with a customer that needs approval | It is sent, approved and posted | The approver sees the customer. Another customer on the draft ends the approval | `TestAccountTypes` |
| 8 | A new type for savings accounts, made by a test | A journal uses it | It posts with no change to the posting service | `TestAnotherType` |
| 9 | A workbook with the column Type | It is loaded | Each account is looked up in its own type, and mistakes name their row | `journalLines.test.ts` |
| 10 | A role limited to a branch | It reads balances and lines of a customer | Only those of the branch | `TestAccountTypes` |
| 11 | Another organisation | It reads or uses the new tables | Nothing is seen | `TestTenantsAreSeparate` |
| 12 | Bank account in dollars | A line uses it | The page asks for the amount in dollars | `journals.test.ts`, user script 2 |

# Account rules and tax codes: acceptance

| No. | Given | When | Then | Checked by |
| --- | --- | --- | --- | --- |
| 1 | A tax code at 16% | A journal posts 1,160 with it | The ledger has 1,000 and 160, and the tax record has the base, amount, rate and date | `TestTaxOnJournals`, user script 1 |
| 2 | That posted journal | A new rate starts | The journal stays the same. A journal dated on or after the start uses the new rate, and an earlier one the old rate | `TestNewRateChangesNothingPosted`, user script 1 |
| 3 | A rate or kind that a posted journal used | Someone changes or removes it | It is refused | `TestNewRateChangesNothingPosted` |
| 4 | Exempt, reverse charge, and tax that is recovered in part | Each is posted | The amounts are as in the requirements, and the journal balances | `TestSplitTax`, `TestTaxOnJournals` |
| 5 | Many lines with cents | Tax is rounded by line and by document | The parts add up to the typed amounts, and by document the tax is that of the total | `TestSplitTax` |
| 6 | A tax record that differs from its line, rate, or account | A program sends it to the posting service | It is refused | `TestTaxEntriesFitTheLedger` |
| 7 | A posted journal with tax | It is reversed, or copied | The reversal has the opposite tax. The copy has the amounts as they were typed | `TestTaxOnJournals`, `journals.test.ts` |
| 8 | Two rules that one document can fit equally | The second is saved | It is refused and names the first. With another priority it is saved | `TestTiesAreRefused`, user script 2 |
| 9 | Rules for two values of one dimension with the same priority | One value is moved to another place in the tree | There is still one winner | `TestTiesAreRefused` |
| 10 | Random rules without ties | Any document is tried | Exactly one rule wins, whatever the order of the rules | `TestOneWinner` |
| 11 | Rules for income, cost and tax | A document is tried | Each line shows its account and rule, and the lines post as they are | `TestTryTheRules`, user script 2 |
| 12 | No rule that fits | A document is tried | It is refused, and says which rule is missing | `TestTryTheRules` |
| 13 | A dimension rule for journals only | A journal and another document are posted | Only the journal follows it | `TestRulesByDocument` |
| 14 | An approved journal with tax | The rate changes before posting | It needs approval again | `TestTaxOnJournals` |
| 15 | Someone without the permission, or of another organisation | They change or read the setup | It is refused, and nothing is seen | `TestEveryAddressChecksAccess`, `TestTenantsAreSeparate`, `TestSharedListsNeedAllCompanies` |
| 16 | A role limited to a branch | It posts a line of its branch with tax | The tax line is in the branch too | `TestTaxOnJournals` |

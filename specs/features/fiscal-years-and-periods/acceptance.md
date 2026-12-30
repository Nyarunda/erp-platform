# Fiscal years and periods: acceptance

| No. | Given | When | Then | Checked by |
| --- | --- | --- | --- | --- |
| 1 | A company without years | Someone adds a year from any of the 12 months, also around a leap day | It has the right monthly periods, with no gap, and none is open yet | `TestYearFromAnyMonth`, user script 1 |
| 2 | A company with a year | Another year is added | It must start the day after the last one ends. A gap, an overlap or a wrong length is refused | `TestYearsFollowOn`, `TestWrongPeriodChangesAreRefused` |
| 3 | A year that is not open yet | A period is opened | It and all earlier ones are open, later ones are not | `TestPeriodsCloseInOrder`, `periods.test.ts`, user script 1 |
| 4 | Open periods | Someone closes one while an earlier one is not closed, also in the year before | It is refused | `TestPeriodsCloseInOrder`, user script 2 |
| 5 | Closed periods | Someone reopens one without a reason, or one that is not the latest | It is refused | `TestPeriodsCloseInOrder`, `TestWrongPeriodChangesAreRefused` |
| 6 | The latest closed period | It is reopened with a reason | It is Adjusting, and the reason is in the activity records | `TestYearsAndPeriods`, user script 2 |
| 7 | A last year with no closed period | It is removed | It is gone. An earlier year, or one with a closed period, cannot be removed | `TestYearsFollowOn`, `TestYearsAndPeriods` |
| 8 | A posting in progress in a period | Someone closes the period | Closing waits until the posting has ended | `TestClosingWaitsForPosting` |
| 9 | Two people | They add a year, or change a period, at the same moment | One succeeds and the other is refused | `TestChangesAtOnce` |
| 10 | The server's role | It tries to write to the tables directly | It is refused | `TestPeriodTablesAreProtected` |
| 11 | Roles for one company, for seeing only, or without reopening | The user goes beyond them | It is refused, and the page shows no button for it | `TestWhoMayChangePeriods`, `periods.test.ts` |
| 12 | Two organisations or two companies | One uses the other's years or periods | Nothing is seen or changed | `TestTenantsAreSeparate`, `TestPeriodsOfAnotherCompany` |
| 13 | Every new address | It is called without a session or without the permission | It is refused | `TestEveryAddressChecksAccess` |

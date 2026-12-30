# Accounts, categories and dimensions: acceptance

| No. | Given | When | Then | Checked by |
| --- | --- | --- | --- | --- |
| 1 | A company | A user with the right permission adds categories, groups and accounts, then moves an account to another group | The tree shows the new structure | `TestAccountsAndCategories`, `setup.test.ts`, user script 1 |
| 2 | Accounts and categories | Someone mixes kinds, puts an account under one that is not a group, makes a loop, repeats a code, or removes one that is in use | It is refused in plain words | `TestWrongAccountsAreRefused` |
| 3 | An organisation | A new dimension with a tree of values is added on screen | It works with no code change | `TestDimensions`, `setup.test.ts`, user script 2 |
| 4 | Dimension values | Someone makes a loop, uses a parent of another dimension, or removes one that is in use | It is refused in plain words | `TestWrongDimensionsAreRefused` |
| 5 | A combination of values | It is asked for again, in another order, or by many at once | The same dimension set is returned | `TestDimensionSets`, `TestDimensionSetsAtOnce` |
| 6 | A group, two values of one dimension, or an unknown value | A dimension set is asked for | It is refused | `TestDimensionSets` |
| 7 | A dimension set | The server's role tries to add, change or remove it directly | It is refused | `TestDimensionSets` |
| 8 | A role limited to a branch or region | The user signs in | They see that value and everything in it, and nothing else of that dimension | `TestRoleLimitedToABranch`, user script 3 |
| 9 | A role for one company | The user opens another company's accounts | It is refused | `TestRoleForOneCompany` |
| 10 | A user with limited access | They try to give more than they have, or to move values into their own limit | It is refused | `TestLimitsCannotBeWidened`, `TestLimitedManagerCannotMoveValues` |
| 11 | Two organisations | One reads, changes or refers to the other's accounts, categories, dimensions, values or sets | Nothing is seen or changed | `TestTenantsAreSeparate`, `TestSetupOfAnotherOrganisation`, `TestDimensionSets` |
| 12 | Every new address | It is called without a session or without the permission | It is refused | `TestEveryAddressChecksAccess` |
| 13 | A change to this setup | It is saved | It is in the activity records | `TestAccountsAndCategories`, `TestDimensions` |

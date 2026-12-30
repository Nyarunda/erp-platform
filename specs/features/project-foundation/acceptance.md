# Project foundation: acceptance

| No. | Given | When | Then | Checked by |
| --- | --- | --- | --- | --- |
| 1 | The program and a migrated database | The status page is opened | It shows that the server and database are working | `StatusPage.test.ts`, user script 1 |
| 2 | The server is running | The database stops | The page says so in plain words, with no technical detail | `TestHealthDatabaseDown`, `StatusPage.test.ts`, user script 2 |
| 3 | An empty database | Migrations run twice | Both runs succeed | `TestMigrateTwice` |
| 4 | A superuser, or a role that owns tables | The server starts with it | It refuses to start | `TestCheckRole` |
| 5 | Entries of two tenants | Each tenant reads the trial ledger | Each sees only its own rows, and no rows are seen without a tenant | `TestTenantsAreSeparate` |
| 6 | One shared connection | Tenants use it in turn, after success and after failure | The tenant never carries over | `TestTenantDoesNotCarryOver` |
| 7 | Many requests for different tenants at once | They share a few connections | Each sees only its own rows | `TestTenantsAtTheSameTime` |
| 8 | Amounts too long for floating point | They are posted, read, added up and sent as JSON | Every digit is kept, and JSON holds text | `TestAmountsAreExact` |
| 9 | An amount with more than four decimals | It is posted | It is refused, not rounded | `TestTooManyDecimalsRefused` |
| 10 | A posted entry | The application role inserts, updates or deletes directly, or the owner changes it | The database refuses | `TestLedgerCannotBeChanged` |
| 11 | Any table in the database | The catalogue is checked | It has `tenant_id` in its key and forced row security | `TestEveryTableHasTenantSecurity` |
| 12 | A pull request | It is opened or updated | All checks run | The pull request's checks |

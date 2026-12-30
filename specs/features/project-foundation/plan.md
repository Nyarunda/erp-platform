# Project foundation: plan

## Changes

| Part | Change |
| --- | --- |
| `cmd/erp` | The program: `erp serve` and `erp migrate` |
| `internal/config` | Settings from environment variables |
| `internal/database` | Connection pool, role check, tenant transaction, migration runner |
| `internal/server` | Health address, page serving, security headers, plain error messages |
| `internal/testdb` | Creates an empty, migrated database for each test and removes it afterwards |
| `internal/ledgertrial` | Removed in item 5. Trial ledger table, its sqlc queries and the tests that prove the libraries |
| `db` | SQL migrations and the script that creates the two database roles |
| `web` | Vue 3 with TypeScript, Vite, Vue Router, Pinia and Tailwind CSS |
| `.github/workflows` | Automatic checks |

## Slices

1. Migrations, database roles and the tenant transaction, with tests
2. Trial ledger table through sqlc, with tests
3. Server with the health address
4. Vue page, built into the program
5. Automatic checks and the running guide

## Risks

- A tenant setting could stay on a shared connection. The setting lasts for one transaction, and tests use one connection for several tenants, after success and after failure.
- A decimal could pass through floating point. sqlc maps every `numeric` column to a decimal type, and tests use amounts that floating point cannot hold.
- A new table could be added without row security. A test reads the database catalogue and fails for any such table.

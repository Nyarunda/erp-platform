# Own databases: plan

## Changes

| Part | Change |
| --- | --- |
| `db/directory` | Migrations of the directory: one table, `clients` |
| `db/migrations` | From now on, the tables of every client's database. `00003` allows one organisation in each |
| `internal/database/clients.go` | Finds, opens and checks each client's database, and limits connections |
| `internal/database/setup.go` | Creates a client's database and updates all of them, with the owner role |
| `internal/access` | Uses the directory. The rules for users and roles do not change |
| `cmd/erp` | `migrate` covers every database; `list-tenants` shows each client's database and state |

## How it works

- **Finding the database:** the directory gives a tenant number and a database name. The number is in the session cookie and the set-up link, as before. A changed number leads to a database where the secret does not exist.
- **Checks when opening:** the role is safe, the tables are up to date, and the database holds the expected tenant. The last check catches a backup restored under the wrong name.
- **Creating:** the directory entry starts as not ready. It becomes ready only after the database, tables and administrator exist. A lock keeps two commands from working at once.
- **Connections:** at most 30 transactions run at once over all clients, 8 for one client, and at most 50 connections are kept for later. The total stays under PostgreSQL's usual limit of 100.

## Slices

1. Directory, creation and updates, with tests
2. Sign-in through the directory, with tests
3. Commands, backup and restore steps, tried on a real server
4. Documents

## Risks

- **An update takes longer with many clients.** They are updated one by one. Run several at once when it matters.
- **Updates can fail for one client.** The command reports it, the server keeps that client out, and running the command again continues.
- **The directory is one point of failure.** It is small, must be backed up, and can be rebuilt, because each client's database holds its own number and code.
- **The owner role can now create databases.** Only commands on the server use it, never the running server.

# Trial balance and ledger detail: plan

## Changes

| Part | Change |
| --- | --- |
| `internal/finance` | `ledger.go`, and two queries at the end of `queries.sql` |
| `internal/access` | Permission `ledger.view` |
| `internal/server` | `ledger.go` with two addresses: `trial-balance` and `ledger` of a company |
| `web` | Pages **Trial balance** and **Ledger** |

There is no database change. The tables and the index on account and date are there since item 5.

## How it works

- **The trial balance reads only the period balances**, so its range is made of whole periods.
- **The ledger works for any date.** A balance at a date is the period balances of all earlier periods, plus the entries of the period that has the date.
- **One database statement gives a whole ledger answer**: the opening balance, the closing balance, the balance before the first line sent, and the lines. A posting at the same moment is in all of them or in none.
- **The next lines are asked for by the last line seen**, not by a page number, so that a new posting cannot repeat or skip a line.
- **The user's limit and the chosen value** both become a list of dimension sets, which the queries use for balances and for entries alike.
- **The server does every calculation**, also group totals and running balances. The browser only writes the amounts.

## Slices

1. Queries and `ledger.go`, then the addresses, with tests
2. Pages with tests, then a real browser
3. Speed on a large ledger
4. Guide, changelog and roadmap

## Speed

Measured on 5 million invented ledger lines, on one PostgreSQL 16 machine with the data in memory:

| View | Median |
| --- | --- |
| Trial balance of a year | 14 ms |
| Ledger of an account with 2.5 million lines | 12 to 47 ms |
| Ledger of a group with all 5 million lines | 73 to 141 ms |
| The same group for one dimension value, all years | 1.3 seconds |

The lines of a group are taken from each account's index and then merged. Sorting them all took up to 4 seconds.

## Risks

- **A group for one dimension value over all years** is the slowest view, because it searches lines for that value. It stays under 2 seconds here. Measure it again on the target server.
- **A backdated posting while someone reads further** changes the balances of later pages. Loading the page again shows it.

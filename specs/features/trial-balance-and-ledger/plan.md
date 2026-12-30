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

## Risks

- **A group with very many lines in the range** has to be sorted by date over several accounts. Measured in slice 3.
- **A backdated posting while someone reads further** changes the balances of later pages. Loading the page again shows it.

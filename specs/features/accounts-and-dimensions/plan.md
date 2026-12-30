# Accounts, categories and dimensions: plan

## Changes

| Part | Change |
| --- | --- |
| `db/migrations/00004_accounts.sql` | Tables for categories, accounts, dimensions, their companies and values, and dimension sets, all with row security. A dimension value on role assignments |
| `internal/finance` | New module with the rules for categories, accounts and dimensions. SQL through sqlc |
| `internal/access` | Permissions for one company, and limits by dimension value |
| `internal/server` | API addresses |
| `web` | Accounts, Categories and Dimensions pages; the limit on the Users page |

## How it works

- **The database keeps the trees correct.** A key between a row and the row above it includes the company or dimension, the kind, and that the row above is a group. A wrong parent is refused even if the program has a mistake. Loops are checked by the program, because a key cannot see them.
- **One change at a time.** Changes to setup and access in one tenant wait for each other, so two moves made together cannot form a loop, and a move cannot pass an access check that is out of date.
- **Trees are read, not stored twice.** Everything below a value is found with a recursive query. If reports need it faster, item 7 can add a stored list.
- **Dimension sets** are made only by the database function `get_dimension_set`. The server's role cannot write to the tables. The sorted list of values is unique, so two requests at once get the same set.
- **Limits.** A role that is given for a value counts only inside that value. A check for the whole company fails for a limited user, so a new feature that forgets about limits refuses the user and does not show too much. An address must say that part of the access is enough, and then limit what it returns.

## Slices

1. Tables and the dimension set function, with tests
2. Limits by company and dimension value in access, with tests
3. Rules and API for categories, accounts and dimensions, with tests
4. Pages, with tests, then the whole flow in a real browser
5. Guides, changelog and roadmap

## Risks

- **Moving a value changes who can see it.** The move is recorded. A user with a limit in that dimension cannot move its values.
- **A large tree is sent to the page in one answer.** Accepted, because dimensions are for limited lists. People and contracts are not dimensions.

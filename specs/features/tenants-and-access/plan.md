# Tenants and access: plan

## Changes

| Part | Change |
| --- | --- |
| `db/migrations/00002_access.sql` | Tables for tenants, companies, roles, users, role assignments, sessions and activity, all with row security |
| `internal/database` | Find a tenant by its code; open the owner connection for server commands |
| `internal/access` | All rules: passwords, codes, sessions, permissions, users, roles, companies, activity. SQL through sqlc |
| `internal/server` | API addresses, session cookie, limit for each network address, cross-site request check |
| `cmd/erp` | `erp new-key`, `erp create-tenant` and `erp reset-sign-in` |
| `web` | Sign-in, set-up, home, companies, users, roles and activity pages. System status moves to `/status` |

## How it works

- **Which tenant:** sign-in finds the tenant by its code. After that the session cookie and the one-time link carry the tenant number next to a random secret. The secret is looked up inside that tenant only, so a changed number finds nothing.
- **One request, one transaction:** the server sets the tenant, reads the session and permissions, checks, does the work and commits. Changes to access in one tenant wait for each other, so two administrators cannot remove each other at the same moment.
- **Wrong tries:** a try is counted before the password is checked, so many tries sent at once cannot get past the limit.
- **Stored secrets:** passwords are stored as Argon2id hashes. Sessions and links are stored as SHA-256 hashes. The authenticator secret is encrypted with `ERP_SECRET_KEY`, which is not in the database.
- **Second factor:** time-based codes (RFC 6238), which all common authenticator apps support.

## Slices

1. Tables, with isolation tests
2. Passwords, codes, sign-in, sessions and set-up links, with tests
3. Roles, users, companies and activity, with tests
4. API and commands, with tests
5. Pages, with tests, then the whole flow in a real browser
6. Guides, changelog and roadmap

## Risks

- **Someone who knows a user's organisation and email can block their sign-in for 15 minutes.** Accepted: the alternative is unlimited guessing. Blocks are recorded, and logged as warnings.
- **An administrator who makes a link could use it.** The activity record shows who made it, and the real user finds that their old password has stopped working.
- **Behind a proxy, all users share one network address.** The hosting feature must pass on the real address before go-live. Until then the limit counts wrong tries only.
- **Losing `ERP_SECRET_KEY`** makes every authenticator useless until sign-in is reset. The running guide says to back it up apart from the database.

# Project foundation: requirements

## Why

Every later feature depends on the same Go server, database access and screens. The libraries are still proposals. If one of them cannot handle tenant separation or exact money, we need to know before the ledger is built on it.

## What

1. One program serves both the API and the Vue pages. It is built as a single file.
2. The first page shows whether the server and the database are working, styled with Tailwind CSS.
3. Database changes are plain SQL migrations, run by the same program under a separate owner role.
4. The server refuses to start with a database role that could bypass row security.
5. Go code reaches tenant data only inside a transaction that sets the tenant for that transaction.
6. A trial ledger table proves row security, shared connections and exact decimal amounts from Go. It exists only in tests.
7. Tests, code checks, dependency checks and a secret scan run on every pull request.
8. A new developer can start everything from written steps.

## Out of scope

- Tenants, companies, users, sign-in and permissions: roadmap item 2
- The real ledger tables and posting service: item 5. The trial table is not their first version
- Rate limits, installers and hosting

## Open questions

| Question | Default if nobody answers |
| --- | --- |
| Which PostgreSQL version? | 18 for development and the automatic tests. Version 16, used by the prototype, must also work |
| Keep the trial ledger table after item 5? | No. Item 5 replaces it with tests of the real tables |

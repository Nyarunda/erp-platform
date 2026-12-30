# Own databases: requirements

## Why

On 30 December 2026 the owner decided that each client gets their own database. This replaces the shared tables of [tenants and access](../tenants-and-access/requirements.md). A client's data can then be backed up, restored, moved or handed over by itself, and a mistake in one client's database cannot touch another's.

## What

1. One running system serves many clients. Each organisation has its own PostgreSQL database.
2. A small **directory** database lists the organisation codes and the database of each. It holds no business data, names, users or passwords.
3. Sign-in uses the organisation code to find the database. After that, the session leads to the same database.
4. `erp create-tenant` creates the database, builds its tables and adds the first administrator. If it stops halfway, nobody can sign in to that organisation, and running it again starts it afresh.
5. `erp migrate` updates the directory and every client's database. If one fails, the others are still updated and the command names the one that failed.
6. The server does not open a client's database that is behind the program. Users of that client see that it is being updated. Other clients carry on.
7. A database that is missing, broken or belongs to another client affects that client only.
8. One client can be backed up and restored without stopping or changing the others.
9. The number of database connections has a fixed limit, however many clients there are.
10. The same program works for one client on their own server: a directory with one entry.
11. `tenant_id` and row security stay in every table as a second safeguard.

## Out of scope

- Clients on different database servers, and a different database password for each client: the hosting feature
- Scheduled backups: the hosting feature. This feature gives the tested steps
- Moving data out of the old shared tables: there is no live system
- Reports across clients
- Suspending or deleting an organisation

## Open questions

| Question | Default if nobody answers |
| --- | --- |
| Keep `tenant_id` and row security? | Yes. The cost is small, and if a request ever reached the wrong database it would find nothing |
| When does each client get a separate database password? | In the hosting feature, before real clients go live. Until then one server role reaches all client databases, so a break-in to the server itself could reach every client |

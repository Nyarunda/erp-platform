# Running the system

These steps are for development on your own computer. Installing on real servers gets its own feature, and the [roadmap](../specs/roadmap.md#before-the-first-real-client-goes-live) lists what it must bring.

Each organisation has its own database. A small **directory** database, `erp`, says which one belongs to whom.

You need Go 1.27.5 or newer, Node.js 22.12 or newer, and Docker.

## Start it

1. Start the database. Its passwords are public and only for development:

   ```
   docker compose up -d --wait
   ```

   If you tried a version from before own databases, first run `docker compose down -v`. It deletes the old trial data.

2. Build the pages, then the program:

   ```
   cd web
   npm ci
   npm run build
   cd ..
   go build -o bin/ ./cmd/erp
   ```

3. Make a secret key. Keep the same key for as long as you keep the database, because it protects the authenticator secrets:

   ```
   bin/erp new-key
   ```

4. Set the two addresses of the directory and the key. On Windows PowerShell, write `$env:NAME = "value"` instead of `export NAME=value`.

   ```
   export ERP_OWNER_DATABASE_URL=postgres://erp_owner:local-only@127.0.0.1:5432/erp
   export ERP_DATABASE_URL=postgres://erp_app:local-only@127.0.0.1:5432/erp
   export ERP_SECRET_KEY=<the key from step 3>
   ```

5. Update the databases, add an organisation and start the server:

   ```
   bin/erp migrate
   bin/erp create-tenant -code demo -name "Demo Traders" -admin-name "Your Name" -admin-email you@example.com
   bin/erp serve
   ```

6. Open the link that `create-tenant` printed, and set up your sign-in. Use Chrome, Edge or Firefox: Safari does not keep the sign-in without HTTPS.

http://localhost:8080/status shows whether the server and the database are working.

`bin/erp list-tenants` shows every organisation and its database. To back one up, see [backup.md](backup.md). After each new version, run `bin/erp migrate` before starting the server. It updates the database of every organisation.

The server sends reminders about late approvals every hour by itself. No other job is needed, and several servers can run at once.

`bin/erp check-ledger` compares the balances of every organisation with its ledger. It lists each difference, and fails when there is one. Run it every night.

If the only administrator cannot sign in, make a new link with `bin/erp reset-sign-in -code demo -email you@example.com`.

While changing pages, keep the server running and use `npm run dev` in `web`. It shows each change at once.

## Settings

| Name | Meaning |
| --- | --- |
| `ERP_DATABASE_URL` | Address of the directory, for the server. Organisations' databases are on the same PostgreSQL server and use the same role. It must be limited by row security, or the server refuses to start |
| `ERP_OWNER_DATABASE_URL` | Address of the directory with the owner role, for commands only. This role creates databases. Do not give it to the server |
| `ERP_SECRET_KEY` | Encrypts the authenticator secrets. Back it up apart from the database. If it is lost, every user needs a new set-up link |
| `ERP_PUBLIC_ADDRESS` | Where users open the pages, for the links that commands print. Default `http://localhost:8080` |
| `ERP_ADDRESS` | Where the server listens. Default `127.0.0.1:8080`, which only your own computer can reach |
| `ERP_TEST_DATABASE_URL` | PostgreSQL superuser address for the tests. Never point it at a server with real data |

Users can only sign in over HTTPS, except on `localhost`. Behind a proxy, the server sees one network address for everyone, so 50 wrong tries within five minutes would stop sign-in for all. The hosting feature must solve this before go-live.

## Run the tests

```
export ERP_TEST_DATABASE_URL=postgres://postgres:local-only@127.0.0.1:5432/postgres
go test ./...
cd web
npm run check
npm test
```

Each database test creates its own databases and removes them afterwards.

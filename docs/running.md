# Running the system

These steps are for development on your own computer. Installing on real servers gets its own feature.

You need Go 1.27.5 or newer, Node.js 22.12 or newer, and Docker.

## Start it

1. Start the database. Its passwords are public and only for development:

   ```
   docker compose up -d --wait
   ```

2. Build the pages, then the program:

   ```
   cd web
   npm ci
   npm run build
   cd ..
   go build -o bin/ ./cmd/erp
   ```

3. Set the two database addresses. On Windows PowerShell, write `$env:NAME = "value"` instead of `export NAME=value`.

   ```
   export ERP_OWNER_DATABASE_URL=postgres://erp_owner:local-only@127.0.0.1:5432/erp
   export ERP_DATABASE_URL=postgres://erp_app:local-only@127.0.0.1:5432/erp
   ```

4. Update the database and start the server:

   ```
   bin/erp migrate
   bin/erp serve
   ```

5. Open http://localhost:8080. The page shows **Working** for the server and the database.

While changing pages, keep the server running and use `npm run dev` in `web`. It shows each change at once.

## Settings

| Name | Meaning |
| --- | --- |
| `ERP_DATABASE_URL` | Database address for the server. Its role must be limited by row security, or the server refuses to start |
| `ERP_OWNER_DATABASE_URL` | Database address for `erp migrate` only. Do not give it to the server |
| `ERP_ADDRESS` | Where the server listens. Default `127.0.0.1:8080`, which only your own computer can reach |
| `ERP_TEST_DATABASE_URL` | PostgreSQL superuser address for the tests. Never point it at a server with real data |

## Run the tests

```
export ERP_TEST_DATABASE_URL=postgres://postgres:local-only@127.0.0.1:5432/postgres
go test ./...
cd web
npm run check
npm test
```

Each database test creates its own empty database and removes it afterwards.

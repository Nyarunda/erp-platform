# Back up and restore

Each organisation has its own database, so one can be restored without touching the others. Scheduled backups come with the hosting feature, and are needed [before the first real client goes live](../specs/roadmap.md#before-the-first-real-client-goes-live).

Use a PostgreSQL superuser, such as `postgres`. The program's own roles cannot make a backup, because row security also applies to them. `erp list-tenants` shows the database of each organisation. The examples use `erp_client_1`.

## Back up

```
pg_dump -Fc -f erp.backup erp
pg_dump -Fc -f erp_client_1.backup erp_client_1
```

The first line is the directory, which says which database belongs to whom. Back it up too, and also keep `ERP_SECRET_KEY`, in another place than the backups. A backup without the key can be restored, but every user then needs a new set-up link.

A backup holds everything about that client. Protect it like the system itself.

## Restore one organisation

The server can keep running. The organisation's users are cut off for a moment.

1. Restore into a new database:

   ```
   createdb -O erp_owner -T template0 erp_client_1_restored
   pg_restore --exit-on-error -d erp_client_1_restored erp_client_1.backup
   ```

2. Swap the two databases with `psql`, connected to the database `postgres`:

   ```sql
   ALTER DATABASE erp_client_1 ALLOW_CONNECTIONS false;
   SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = 'erp_client_1';
   ALTER DATABASE erp_client_1 RENAME TO erp_client_1_old;
   ALTER DATABASE erp_client_1_restored RENAME TO erp_client_1;
   ```

3. Run `erp migrate`, because the backup may be older than the program.
4. Sign in and check the data. Keep `erp_client_1_old` until the client agrees.

Everything after the backup is gone, including users who were added or switched off. Check the users first.

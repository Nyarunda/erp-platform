-- The directory: which database belongs to which organisation. It holds no business data.
-- The database roles erp_owner and erp_app must exist first. See docs/running.md.

-- +goose Up
CREATE TABLE clients (
  tenant_id     int         GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  code          text        NOT NULL UNIQUE CHECK (code ~ '^[a-z0-9][a-z0-9-]{1,29}$'),
  -- Until this is true the database may be missing or half built, and nobody can sign in.
  is_ready      boolean     NOT NULL DEFAULT false,
  database_name text        UNIQUE,
  created_at    timestamptz NOT NULL DEFAULT now(),
  CHECK (database_name IS NOT NULL OR NOT is_ready)
);
GRANT USAGE ON SCHEMA public TO erp_app;
GRANT SELECT ON clients TO erp_app;

-- +goose Down
DROP TABLE clients;

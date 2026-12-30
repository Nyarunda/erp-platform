-- The database roles erp_owner and erp_app must exist first. See docs/running.md.

-- +goose Up
GRANT USAGE ON SCHEMA public TO erp_app;

-- The tenant of the current transaction, or null. Every row security policy uses it.
-- +goose StatementBegin
CREATE FUNCTION current_tenant_id() RETURNS int LANGUAGE sql STABLE PARALLEL SAFE AS $$
  SELECT NULLIF(current_setting('app.tenant_id', true), '')::int
$$;
-- +goose StatementEnd

-- +goose Down
DROP FUNCTION current_tenant_id();
REVOKE USAGE ON SCHEMA public FROM erp_app;

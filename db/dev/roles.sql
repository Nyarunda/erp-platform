-- Database roles for development and tests only. The password is public.
-- Real servers create the same two roles with their own secret passwords.
DO $$
BEGIN
  IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'erp_owner') THEN
    CREATE ROLE erp_owner LOGIN PASSWORD 'local-only';
  END IF;
  IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'erp_app') THEN
    CREATE ROLE erp_app LOGIN PASSWORD 'local-only';
  END IF;
END
$$;
-- The owner role creates a database for each client.
ALTER ROLE erp_owner CREATEDB;

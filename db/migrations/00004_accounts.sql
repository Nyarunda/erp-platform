-- Account categories, accounts, dimensions, and roles limited to a dimension value.
-- See specs/features/accounts-and-dimensions.

-- +goose Up

-- In each tree, the key to the row above includes what both rows must share. A row above that
-- must be a group is named with a column that is always true.

CREATE TABLE account_categories (
  tenant_id       int      NOT NULL REFERENCES tenants,
  category_id     int      GENERATED ALWAYS AS IDENTITY,
  code            text     NOT NULL CHECK (code ~ '^[A-Z0-9][A-Z0-9.-]{0,19}$'),
  name            text     NOT NULL CHECK (name <> ''),
  parent_id       int,
  kind            text     NOT NULL CHECK (kind IN ('asset', 'liability', 'equity', 'income', 'expense')),
  statement       text     NOT NULL GENERATED ALWAYS AS (CASE WHEN kind IN ('income', 'expense') THEN 'PL' ELSE 'BS' END) STORED,
  normal_sign     smallint NOT NULL GENERATED ALWAYS AS (CASE WHEN kind IN ('asset', 'expense') THEN 1 ELSE -1 END) STORED,
  cash_flow_class text     CHECK (cash_flow_class IN ('cash', 'operating', 'investing', 'financing')),
  ifrs18_class    text     CHECK (ifrs18_class IN ('operating', 'investing', 'financing', 'income_tax', 'discontinued')),
  PRIMARY KEY (tenant_id, category_id),
  UNIQUE (tenant_id, code),
  UNIQUE (tenant_id, category_id, kind),
  CONSTRAINT account_categories_parent FOREIGN KEY (tenant_id, parent_id, kind)
    REFERENCES account_categories (tenant_id, category_id, kind),
  CONSTRAINT account_categories_ifrs18 CHECK (ifrs18_class IS NULL OR kind IN ('income', 'expense'))
);
CREATE INDEX account_categories_parent_id ON account_categories (tenant_id, parent_id);

CREATE TABLE accounts (
  tenant_id       int     NOT NULL,
  company_id      int     NOT NULL,
  account_id      int     GENERATED ALWAYS AS IDENTITY,
  code            text    NOT NULL CHECK (code ~ '^[A-Z0-9][A-Z0-9.-]{0,19}$'),
  name            text    NOT NULL CHECK (name <> ''),
  parent_id       int,
  is_group        boolean NOT NULL,
  category_id     int     NOT NULL,
  kind            text    NOT NULL, -- the kind of its category
  account_type    text    NOT NULL,
  currency        text    CHECK (currency ~ '^[A-Z]{3}$'), -- empty: the company's
  is_active       boolean NOT NULL DEFAULT true,
  -- A module keeps the detail of these accounts, so nobody may post to them by hand.
  is_control      boolean NOT NULL GENERATED ALWAYS AS (account_type IN ('receivable', 'payable', 'inventory',
                    'received_not_invoiced', 'fixed_asset', 'accumulated_depreciation')) STORED,
  parent_is_group boolean NOT NULL GENERATED ALWAYS AS (true) STORED,
  PRIMARY KEY (tenant_id, company_id, account_id),
  UNIQUE (tenant_id, company_id, code),
  UNIQUE (tenant_id, company_id, account_id, kind, is_group),
  FOREIGN KEY (tenant_id, company_id) REFERENCES companies,
  CONSTRAINT accounts_category FOREIGN KEY (tenant_id, category_id, kind)
    REFERENCES account_categories (tenant_id, category_id, kind),
  CONSTRAINT accounts_parent FOREIGN KEY (tenant_id, company_id, parent_id, kind, parent_is_group)
    REFERENCES accounts (tenant_id, company_id, account_id, kind, is_group),
  CONSTRAINT accounts_type CHECK (CASE account_type
    WHEN 'general' THEN true
    WHEN 'bank' THEN kind IN ('asset', 'liability') -- an overdraft is a liability
    WHEN 'cash' THEN kind = 'asset'
    WHEN 'receivable' THEN kind = 'asset'
    WHEN 'payable' THEN kind = 'liability'
    WHEN 'inventory' THEN kind = 'asset'
    WHEN 'received_not_invoiced' THEN kind = 'liability'
    WHEN 'fixed_asset' THEN kind = 'asset'
    WHEN 'accumulated_depreciation' THEN kind = 'asset'
    WHEN 'tax' THEN kind IN ('asset', 'liability')
    ELSE false END),
  CONSTRAINT accounts_group CHECK (NOT is_group OR (account_type = 'general' AND currency IS NULL AND is_active))
);
CREATE INDEX accounts_parent_id ON accounts (tenant_id, company_id, parent_id);
CREATE INDEX accounts_category_id ON accounts (tenant_id, category_id);

CREATE TABLE dimensions (
  tenant_id    int  NOT NULL REFERENCES tenants,
  dimension_id int  GENERATED ALWAYS AS IDENTITY,
  code         text NOT NULL CHECK (code ~ '^[A-Z0-9][A-Z0-9.-]{0,19}$'),
  name         text NOT NULL CHECK (name <> ''),
  PRIMARY KEY (tenant_id, dimension_id),
  UNIQUE (tenant_id, code)
);

-- Which companies use a dimension.
CREATE TABLE dimension_companies (
  tenant_id    int NOT NULL,
  dimension_id int NOT NULL,
  company_id   int NOT NULL,
  PRIMARY KEY (tenant_id, dimension_id, company_id),
  FOREIGN KEY (tenant_id, dimension_id) REFERENCES dimensions ON DELETE CASCADE,
  CONSTRAINT dimension_companies_company FOREIGN KEY (tenant_id, company_id) REFERENCES companies
);

CREATE TABLE dimension_values (
  tenant_id       int     NOT NULL,
  value_id        int     GENERATED ALWAYS AS IDENTITY,
  dimension_id    int     NOT NULL,
  code            text    NOT NULL CHECK (code ~ '^[A-Z0-9][A-Z0-9.-]{0,19}$'),
  name            text    NOT NULL CHECK (name <> ''),
  parent_id       int,
  is_group        boolean NOT NULL,
  is_active       boolean NOT NULL DEFAULT true,
  parent_is_group boolean NOT NULL GENERATED ALWAYS AS (true) STORED,
  PRIMARY KEY (tenant_id, value_id),
  UNIQUE (tenant_id, dimension_id, code),
  UNIQUE (tenant_id, dimension_id, value_id, is_group),
  CONSTRAINT dimension_values_dimension FOREIGN KEY (tenant_id, dimension_id) REFERENCES dimensions,
  CONSTRAINT dimension_values_parent FOREIGN KEY (tenant_id, dimension_id, parent_id, parent_is_group)
    REFERENCES dimension_values (tenant_id, dimension_id, value_id, is_group),
  CONSTRAINT dimension_values_group CHECK (is_active OR NOT is_group)
);
CREATE INDEX dimension_values_parent_id ON dimension_values (tenant_id, parent_id);

-- One row for each combination of values that is in use. Only get_dimension_set writes here.
CREATE TABLE dimension_sets (
  tenant_id        int    NOT NULL REFERENCES tenants,
  dimension_set_id bigint GENERATED ALWAYS AS IDENTITY,
  value_ids        int[]  NOT NULL, -- sorted
  PRIMARY KEY (tenant_id, dimension_set_id),
  UNIQUE (tenant_id, value_ids)
);

CREATE TABLE dimension_set_entries (
  tenant_id        int     NOT NULL,
  dimension_set_id bigint  NOT NULL,
  dimension_id     int     NOT NULL,
  value_id         int     NOT NULL,
  is_group         boolean NOT NULL GENERATED ALWAYS AS (false) STORED,
  PRIMARY KEY (tenant_id, dimension_set_id, dimension_id),
  FOREIGN KEY (tenant_id, dimension_set_id) REFERENCES dimension_sets,
  CONSTRAINT dimension_set_entries_value FOREIGN KEY (tenant_id, dimension_id, value_id, is_group)
    REFERENCES dimension_values (tenant_id, dimension_id, value_id, is_group)
);
CREATE INDEX dimension_set_entries_value_id ON dimension_set_entries (tenant_id, value_id);

-- Returns the set for a combination of values, and makes it when it is new. No values is a set too.
-- Whether a value is switched on is checked when posting, because a reversal may need an old one.
-- +goose StatementBegin
CREATE FUNCTION get_dimension_set(p_values int[]) RETURNS bigint
LANGUAGE plpgsql SECURITY DEFINER SET search_path = public, pg_temp AS $$
DECLARE
  v_tenant int := current_tenant_id();
  v_values int[];
  v_set    bigint;
BEGIN
  IF v_tenant IS NULL THEN
    RAISE EXCEPTION 'no tenant is set';
  END IF;
  SELECT coalesce(array_agg(DISTINCT v ORDER BY v), '{}') INTO v_values FROM unnest(p_values) v;
  SELECT dimension_set_id INTO v_set FROM dimension_sets WHERE tenant_id = v_tenant AND value_ids = v_values;
  IF FOUND THEN
    RETURN v_set;
  END IF;
  IF (SELECT count(*) FROM dimension_values WHERE tenant_id = v_tenant AND value_id = ANY (v_values) AND NOT is_group)
      <> cardinality(v_values) THEN
    RAISE EXCEPTION 'a dimension value is unknown or is a group';
  END IF;
  IF EXISTS (SELECT FROM dimension_values WHERE tenant_id = v_tenant AND value_id = ANY (v_values)
             GROUP BY dimension_id HAVING count(*) > 1) THEN
    RAISE EXCEPTION 'two values of one dimension';
  END IF;
  -- When another request makes the same set now, this waits for it and then finds it.
  INSERT INTO dimension_sets (tenant_id, value_ids) VALUES (v_tenant, v_values)
    ON CONFLICT DO NOTHING RETURNING dimension_set_id INTO v_set;
  IF NOT FOUND THEN
    SELECT dimension_set_id INTO STRICT v_set FROM dimension_sets WHERE tenant_id = v_tenant AND value_ids = v_values;
    RETURN v_set;
  END IF;
  INSERT INTO dimension_set_entries (tenant_id, dimension_set_id, dimension_id, value_id)
    SELECT v_tenant, v_set, dimension_id, value_id FROM dimension_values
    WHERE tenant_id = v_tenant AND value_id = ANY (v_values);
  RETURN v_set;
END
$$;
-- +goose StatementEnd
REVOKE EXECUTE ON FUNCTION get_dimension_set FROM PUBLIC;
GRANT EXECUTE ON FUNCTION get_dimension_set TO erp_app;

-- A role can be given for one dimension value and everything below it.
ALTER TABLE role_assignments
  ADD COLUMN value_id int,
  ADD CONSTRAINT role_assignments_value FOREIGN KEY (tenant_id, value_id) REFERENCES dimension_values,
  DROP CONSTRAINT role_assignments_tenant_id_user_id_role_id_company_id_key,
  ADD CONSTRAINT role_assignments_once UNIQUE NULLS NOT DISTINCT (tenant_id, user_id, role_id, company_id, value_id);

-- +goose StatementBegin
DO $$
DECLARE
  t text;
BEGIN
  FOREACH t IN ARRAY ARRAY['account_categories', 'accounts', 'dimensions', 'dimension_companies',
                           'dimension_values', 'dimension_sets', 'dimension_set_entries'] LOOP
    EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
    EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
    EXECUTE format('CREATE POLICY tenant ON %I USING (tenant_id = current_tenant_id())
                    WITH CHECK (tenant_id = current_tenant_id())', t);
  END LOOP;
END
$$;
-- +goose StatementEnd

GRANT SELECT, INSERT, UPDATE, DELETE ON account_categories, accounts, dimensions, dimension_values TO erp_app;
GRANT SELECT, INSERT, DELETE ON dimension_companies TO erp_app;
GRANT SELECT ON dimension_sets, dimension_set_entries TO erp_app;

-- +goose Down
-- A limited role would become an unlimited one, so it is taken away.
ALTER TABLE role_assignments NO FORCE ROW LEVEL SECURITY; -- or the owner would see no rows
DELETE FROM role_assignments WHERE value_id IS NOT NULL;
ALTER TABLE role_assignments FORCE ROW LEVEL SECURITY;
ALTER TABLE role_assignments
  DROP CONSTRAINT role_assignments_once,
  DROP COLUMN value_id,
  ADD CONSTRAINT role_assignments_tenant_id_user_id_role_id_company_id_key
    UNIQUE NULLS NOT DISTINCT (tenant_id, user_id, role_id, company_id);
DROP FUNCTION get_dimension_set;
DROP TABLE dimension_set_entries, dimension_sets, dimension_values, dimension_companies, dimensions, accounts, account_categories;

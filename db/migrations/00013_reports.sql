-- Definitions of statements, and the four standard ones. See specs/features/report-engine.

-- +goose Up

CREATE TABLE reports (
  tenant_id   int     NOT NULL REFERENCES tenants,
  report_id   int     GENERATED ALWAYS AS IDENTITY,
  name        text    NOT NULL CHECK (name <> ''),
  statement   text    NOT NULL CHECK (statement IN ('balance', 'income', 'cash', 'equity')),
  is_standard boolean NOT NULL DEFAULT false, -- can be copied, but not changed on screen
  PRIMARY KEY (tenant_id, report_id)
);
CREATE UNIQUE INDEX reports_name ON reports (tenant_id, lower(name));

-- The rows, columns and proof of a definition are one document. Once a version was in use, it stays as it is.
CREATE TABLE report_versions (
  tenant_id int         NOT NULL,
  report_id int         NOT NULL,
  version   int         NOT NULL CHECK (version > 0),
  status    text        NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'active', 'retired')),
  revision  int         NOT NULL DEFAULT 1, -- goes up with each change of a draft, to notice two people at work
  layout    jsonb       NOT NULL,
  saved_by  int, -- empty for a standard statement
  saved_at  timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, report_id, version),
  FOREIGN KEY (tenant_id, report_id) REFERENCES reports ON DELETE CASCADE,
  FOREIGN KEY (tenant_id, saved_by) REFERENCES users
);
CREATE UNIQUE INDEX report_versions_one_draft ON report_versions (tenant_id, report_id) WHERE status = 'draft';
CREATE UNIQUE INDEX report_versions_one_active ON report_versions (tenant_id, report_id) WHERE status = 'active';

-- The categories that a version names. The key keeps them from being removed.
CREATE TABLE report_categories (
  tenant_id   int NOT NULL,
  report_id   int NOT NULL,
  version     int NOT NULL,
  category_id int NOT NULL,
  PRIMARY KEY (tenant_id, report_id, version, category_id),
  FOREIGN KEY (tenant_id, report_id, version) REFERENCES report_versions ON DELETE CASCADE,
  CONSTRAINT report_categories_category FOREIGN KEY (tenant_id, category_id) REFERENCES account_categories
);
CREATE INDEX report_categories_category_id ON report_categories (tenant_id, category_id);

-- +goose StatementBegin
CREATE FUNCTION keep_used_version() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF OLD.status <> 'draft' AND (TG_OP = 'DELETE' OR NEW.status = 'draft'
      OR (OLD.tenant_id, OLD.report_id, OLD.version, OLD.revision, OLD.layout) IS DISTINCT FROM
         (NEW.tenant_id, NEW.report_id, NEW.version, NEW.revision, NEW.layout)) THEN
    RAISE EXCEPTION 'a version that was in use cannot be changed';
  END IF;
  RETURN CASE TG_OP WHEN 'DELETE' THEN OLD ELSE NEW END;
END
$$;
CREATE FUNCTION keep_used_categories() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
  v_row report_categories := CASE TG_OP WHEN 'DELETE' THEN OLD ELSE NEW END;
BEGIN
  IF TG_OP = 'UPDATE' OR EXISTS (SELECT FROM report_versions v WHERE v.tenant_id = v_row.tenant_id
      AND v.report_id = v_row.report_id AND v.version = v_row.version AND v.status <> 'draft') THEN
    RAISE EXCEPTION 'a version that was in use cannot be changed';
  END IF;
  RETURN v_row;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER keep_used BEFORE UPDATE OR DELETE ON report_versions FOR EACH ROW EXECUTE FUNCTION keep_used_version();
CREATE TRIGGER keep_used BEFORE INSERT OR UPDATE OR DELETE ON report_categories FOR EACH ROW EXECUTE FUNCTION keep_used_categories();

-- +goose StatementBegin
DO $$
DECLARE
  t text;
BEGIN
  FOREACH t IN ARRAY ARRAY['reports', 'report_versions', 'report_categories'] LOOP
    EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
    EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
    EXECUTE format('CREATE POLICY tenant ON %I USING (tenant_id = current_tenant_id())
                    WITH CHECK (tenant_id = current_tenant_id())', t);
  END LOOP;
END
$$;
-- +goose StatementEnd
GRANT SELECT, INSERT, UPDATE, DELETE ON reports, report_versions TO erp_app;
GRANT SELECT, INSERT, DELETE ON report_categories TO erp_app;

-- The standard statements choose accounts by kind and cash flow class, so they fit every chart of
-- accounts. Each new organisation gets them. To improve one later, add a version in a new migration.
-- +goose StatementBegin
CREATE FUNCTION add_standard_reports(p_tenant int) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path = public, pg_temp AS $$
DECLARE
  v_before text := current_setting('app.tenant_id', true);
BEGIN
  PERFORM set_config('app.tenant_id', p_tenant::text, true); -- row security also counts for the owner
  WITH standard (name, statement, layout) AS (VALUES
    ('Balance sheet', 'balance', '{"rows": [
      {"code": "H_ASSETS", "label": "Assets", "type": "heading"},
      {"code": "ASSETS", "label": "Assets", "type": "accounts", "measure": "closing", "kinds": ["asset"], "split": true},
      {"code": "TOTAL_ASSETS", "label": "Total assets", "type": "formula", "formula": "ASSETS", "style": "total"},
      {"code": "H_LIABILITIES", "label": "Liabilities", "type": "heading"},
      {"code": "LIABILITIES", "label": "Liabilities", "type": "accounts", "measure": "closing", "kinds": ["liability"], "split": true, "reverse": true},
      {"code": "TOTAL_LIABILITIES", "label": "Total liabilities", "type": "formula", "formula": "LIABILITIES", "style": "subtotal"},
      {"code": "H_EQUITY", "label": "Equity", "type": "heading"},
      {"code": "EQUITY", "label": "Equity", "type": "accounts", "measure": "closing", "kinds": ["equity"], "split": true, "reverse": true},
      {"code": "EARLIER", "label": "Result of earlier years, not closed", "type": "accounts", "measure": "earlier_years", "kinds": ["income", "expense"], "hideNil": true, "reverse": true},
      {"code": "THIS_YEAR", "label": "Result of this year, not closed", "type": "accounts", "measure": "this_year", "kinds": ["income", "expense"], "reverse": true},
      {"code": "TOTAL_EQUITY", "label": "Total equity", "type": "formula", "formula": "EQUITY + EARLIER + THIS_YEAR", "style": "subtotal"},
      {"code": "TOTAL_LIAB_EQUITY", "label": "Total liabilities and equity", "type": "formula", "formula": "TOTAL_LIABILITIES + TOTAL_EQUITY", "style": "total"}],
     "columns": [{"code": "NOW", "label": "", "period": "period"}, {"code": "BEFORE", "label": "", "period": "previous"}, {"code": "CHANGE", "label": "Change", "formula": "NOW - BEFORE"}],
     "proof": {"left": "TOTAL_ASSETS", "right": "TOTAL_LIAB_EQUITY"}}'),
    ('Income statement', 'income', '{"rows": [
      {"code": "H_INCOME", "label": "Income", "type": "heading"},
      {"code": "INCOME", "label": "Income", "type": "accounts", "measure": "movement", "kinds": ["income"], "split": true, "reverse": true},
      {"code": "TOTAL_INCOME", "label": "Total income", "type": "formula", "formula": "INCOME", "style": "subtotal"},
      {"code": "H_COSTS", "label": "Costs", "type": "heading"},
      {"code": "COSTS", "label": "Costs", "type": "accounts", "measure": "movement", "kinds": ["expense"], "split": true, "reverse": true},
      {"code": "TOTAL_COSTS", "label": "Total costs", "type": "formula", "formula": "COSTS", "style": "subtotal"},
      {"code": "RESULT", "label": "Result", "type": "formula", "formula": "TOTAL_INCOME + TOTAL_COSTS", "style": "total"},
      {"code": "ALL", "label": "Check: all income and costs", "type": "accounts", "measure": "movement", "kinds": ["income", "expense"], "memo": true, "hidden": true, "reverse": true}],
     "columns": [{"code": "NOW", "label": "", "period": "year_to_date"}, {"code": "BEFORE", "label": "", "period": "last_year_to_date"}, {"code": "CHANGE", "label": "Change", "formula": "NOW - BEFORE"}],
     "proof": {"left": "RESULT", "right": "ALL"}}'),
    ('Cash flow', 'cash', '{"rows": [
      {"code": "H_OPERATING", "label": "Operating", "type": "heading"},
      {"code": "RESULT", "label": "Result", "type": "accounts", "measure": "movement", "kinds": ["income", "expense"], "reverse": true},
      {"code": "MOVED", "label": "Income and costs shown below", "type": "accounts", "measure": "movement", "kinds": ["income", "expense"], "cashFlow": ["investing", "financing"], "memo": true, "hideNil": true},
      {"code": "OPERATING", "label": "Operating", "type": "accounts", "measure": "movement", "kinds": ["asset", "liability", "equity"], "cashFlow": ["operating"], "split": true, "reverse": true},
      {"code": "NET_OPERATING", "label": "Net cash from operating", "type": "formula", "formula": "RESULT + MOVED + OPERATING", "style": "subtotal"},
      {"code": "H_INVESTING", "label": "Investing", "type": "heading"},
      {"code": "INVESTING", "label": "Investing", "type": "accounts", "measure": "movement", "kinds": ["asset", "liability", "equity"], "cashFlow": ["investing"], "split": true, "reverse": true},
      {"code": "INVESTING_RESULT", "label": "Income and costs of investing", "type": "accounts", "measure": "movement", "kinds": ["income", "expense"], "cashFlow": ["investing"], "memo": true, "hideNil": true, "reverse": true},
      {"code": "NET_INVESTING", "label": "Net cash from investing", "type": "formula", "formula": "INVESTING + INVESTING_RESULT", "style": "subtotal"},
      {"code": "H_FINANCING", "label": "Financing", "type": "heading"},
      {"code": "FINANCING", "label": "Financing", "type": "accounts", "measure": "movement", "kinds": ["asset", "liability", "equity"], "cashFlow": ["financing"], "split": true, "reverse": true},
      {"code": "FINANCING_RESULT", "label": "Income and costs of financing", "type": "accounts", "measure": "movement", "kinds": ["income", "expense"], "cashFlow": ["financing"], "memo": true, "hideNil": true, "reverse": true},
      {"code": "NET_FINANCING", "label": "Net cash from financing", "type": "formula", "formula": "FINANCING + FINANCING_RESULT", "style": "subtotal"},
      {"code": "NET_FLOW", "label": "Net cash flow", "type": "formula", "formula": "NET_OPERATING + NET_INVESTING + NET_FINANCING", "style": "total"},
      {"code": "CASH_START", "label": "Cash at the start", "type": "accounts", "measure": "opening", "kinds": ["asset", "liability", "equity"], "cashFlow": ["cash"]},
      {"code": "CASH_END", "label": "Cash at the end", "type": "accounts", "measure": "closing", "kinds": ["asset", "liability", "equity"], "cashFlow": ["cash"], "style": "total"}],
     "columns": [{"code": "NOW", "label": "", "period": "year_to_date"}, {"code": "BEFORE", "label": "", "period": "last_year_to_date"}, {"code": "CHANGE", "label": "Change", "formula": "NOW - BEFORE"}],
     "proof": {"left": "CASH_START + NET_FLOW", "right": "CASH_END"}}'),
    ('Changes in equity', 'equity', '{"rows": [
      {"code": "OPENING", "label": "Equity at the start", "type": "accounts", "measure": "opening", "kinds": ["equity", "income", "expense"], "style": "subtotal", "reverse": true},
      {"code": "CHANGES", "label": "Changes", "type": "accounts", "measure": "movement", "kinds": ["equity"], "split": true, "reverse": true},
      {"code": "RESULT", "label": "Result", "type": "accounts", "measure": "movement", "kinds": ["income", "expense"], "reverse": true},
      {"code": "CLOSING", "label": "Equity at the end", "type": "accounts", "measure": "closing", "kinds": ["equity", "income", "expense"], "style": "total", "reverse": true}],
     "columns": [{"code": "NOW", "label": "", "period": "year_to_date"}, {"code": "BEFORE", "label": "", "period": "last_year"}],
     "proof": {"left": "OPENING + CHANGES + RESULT", "right": "CLOSING"}}')

  ), added AS (
    INSERT INTO reports (tenant_id, name, statement, is_standard)
    SELECT p_tenant, s.name, s.statement, true FROM standard s
    ORDER BY array_position(ARRAY['balance', 'income', 'cash', 'equity'], s.statement)
    RETURNING report_id, statement
  )
  INSERT INTO report_versions (tenant_id, report_id, version, status, layout)
    SELECT p_tenant, a.report_id, 1, 'active', s.layout::jsonb FROM added a JOIN standard s USING (statement);
  PERFORM set_config('app.tenant_id', coalesce(v_before, ''), true);
END
$$;
CREATE FUNCTION add_standard_reports_to_new() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = public, pg_temp AS $$
BEGIN
  PERFORM add_standard_reports(NEW.tenant_id);
  RETURN NULL;
END
$$;
-- +goose StatementEnd
REVOKE EXECUTE ON FUNCTION add_standard_reports, add_standard_reports_to_new, keep_used_version, keep_used_categories FROM PUBLIC;
CREATE TRIGGER standard_reports AFTER INSERT ON tenants FOR EACH ROW EXECUTE FUNCTION add_standard_reports_to_new();

ALTER TABLE tenants NO FORCE ROW LEVEL SECURITY; -- or the owner would see no rows
SELECT add_standard_reports(tenant_id) FROM tenants;
ALTER TABLE tenants FORCE ROW LEVEL SECURITY;

-- +goose Down
DROP TRIGGER standard_reports ON tenants;
DROP FUNCTION add_standard_reports_to_new, add_standard_reports;
DROP TABLE report_categories, report_versions, reports;
DROP FUNCTION keep_used_categories, keep_used_version;

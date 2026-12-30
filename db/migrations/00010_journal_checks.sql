-- +goose Up

-- A company that is listed here refuses postings after today. The time zone says what today is.
CREATE TABLE date_limits (
  tenant_id  int  NOT NULL,
  company_id int  NOT NULL,
  time_zone  text NOT NULL,
  PRIMARY KEY (tenant_id, company_id),
  FOREIGN KEY (tenant_id, company_id) REFERENCES companies
);
ALTER TABLE date_limits ENABLE ROW LEVEL SECURITY;
ALTER TABLE date_limits FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON date_limits USING (tenant_id = current_tenant_id()) WITH CHECK (tenant_id = current_tenant_id());
GRANT SELECT, INSERT, UPDATE, DELETE ON date_limits TO erp_app;

CREATE FUNCTION is_time_zone(p_name text) RETURNS boolean LANGUAGE sql STABLE AS $$
  SELECT EXISTS (SELECT FROM pg_timezone_names WHERE name = p_name)
$$;

-- On the table itself, so that no function that writes a batch can forget it.
-- +goose StatementBegin
CREATE FUNCTION refuse_future_date() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF NEW.posting_date > (SELECT (now() AT TIME ZONE time_zone)::date FROM date_limits
                         WHERE tenant_id = NEW.tenant_id AND company_id = NEW.company_id) THEN
    PERFORM refuse_posting('posting_date_future');
  END IF;
  RETURN NEW;
END
$$;
-- +goose StatementEnd
REVOKE EXECUTE ON FUNCTION refuse_future_date FROM PUBLIC;
CREATE TRIGGER no_future_date BEFORE INSERT ON gl_batches FOR EACH ROW EXECUTE FUNCTION refuse_future_date();

CREATE INDEX gl_batches_reference ON gl_batches (tenant_id, company_id, lower(reference)) WHERE reference <> '';

-- +goose Down
DROP INDEX gl_batches_reference;
DROP TRIGGER no_future_date ON gl_batches;
DROP FUNCTION refuse_future_date;
DROP FUNCTION is_time_zone;
DROP TABLE date_limits;

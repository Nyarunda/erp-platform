-- A trial of the chosen libraries, used only by tests. Roadmap item 5 builds the real ledger.

CREATE TABLE trial_ledger_entries (
  tenant_id    int            NOT NULL,
  company_id   int            NOT NULL,
  batch_id     bigint         NOT NULL,
  line_no      int            NOT NULL,
  posting_date date           NOT NULL,
  amount       numeric(20, 4) NOT NULL CHECK (amount <> 0),
  PRIMARY KEY (tenant_id, company_id, batch_id, line_no)
);
ALTER TABLE trial_ledger_entries ENABLE ROW LEVEL SECURITY;
ALTER TABLE trial_ledger_entries FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON trial_ledger_entries
  USING (tenant_id = current_tenant_id()) WITH CHECK (tenant_id = current_tenant_id());
GRANT SELECT ON trial_ledger_entries TO erp_app;

CREATE FUNCTION trial_no_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION 'posted ledger rows cannot be changed';
END
$$;
CREATE TRIGGER no_change BEFORE UPDATE OR DELETE OR TRUNCATE ON trial_ledger_entries
  FOR EACH STATEMENT EXECUTE FUNCTION trial_no_change();

-- Amounts arrive as JSON text, so that no step on the way can turn them into floating point.
CREATE FUNCTION trial_post(p_company int, p_batch bigint, p_date date, p_amounts jsonb) RETURNS int
LANGUAGE plpgsql SECURITY DEFINER SET search_path = public, pg_temp AS $$
DECLARE
  v_amounts numeric[];
BEGIN
  IF current_tenant_id() IS NULL THEN
    RAISE EXCEPTION 'no tenant is set';
  END IF;
  SELECT array_agg(value::numeric ORDER BY n) INTO v_amounts
    FROM jsonb_array_elements_text(p_amounts) WITH ORDINALITY AS a (value, n);
  -- numeric(20, 4) would round these silently
  IF EXISTS (SELECT FROM unnest(v_amounts) AS a WHERE scale(trim_scale(a)) > 4) THEN
    RAISE EXCEPTION 'an amount has more than four decimals';
  END IF;
  IF coalesce(cardinality(v_amounts), 0) < 2 OR (SELECT sum(a) FROM unnest(v_amounts) AS a) <> 0 THEN
    RAISE EXCEPTION 'the batch does not balance';
  END IF;
  INSERT INTO trial_ledger_entries
    SELECT current_tenant_id(), p_company, p_batch, n, p_date, a
    FROM unnest(v_amounts) WITH ORDINALITY AS x (a, n);
  RETURN cardinality(v_amounts);
END
$$;
REVOKE EXECUTE ON FUNCTION trial_post FROM PUBLIC;
GRANT EXECUTE ON FUNCTION trial_post TO erp_app;

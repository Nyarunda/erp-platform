-- Fiscal years and their periods. See specs/features/fiscal-years-and-periods.

-- +goose Up

CREATE TABLE fiscal_years (
  tenant_id  int  NOT NULL,
  company_id int  NOT NULL,
  year_id    int  GENERATED ALWAYS AS IDENTITY,
  starts     date NOT NULL CHECK (extract(day FROM starts) = 1),
  ends       date NOT NULL CHECK (ends > starts),
  PRIMARY KEY (tenant_id, company_id, year_id),
  UNIQUE (tenant_id, company_id, starts),
  FOREIGN KEY (tenant_id, company_id) REFERENCES companies
);

CREATE TABLE periods (
  tenant_id  int  NOT NULL,
  company_id int  NOT NULL,
  period_id  int  GENERATED ALWAYS AS IDENTITY,
  year_id    int  NOT NULL,
  period_no  int  NOT NULL CHECK (period_no BETWEEN 1 AND 18),
  starts     date NOT NULL CHECK (extract(day FROM starts) = 1),
  ends       date NOT NULL CHECK (ends > starts),
  -- Posting: open takes everything, adjusting takes adjustment and closing batches, the others nothing.
  status     text NOT NULL DEFAULT 'future' CHECK (status IN ('future', 'open', 'adjusting', 'closed')),
  PRIMARY KEY (tenant_id, company_id, period_id),
  UNIQUE (tenant_id, company_id, starts),
  UNIQUE (tenant_id, company_id, year_id, period_no),
  FOREIGN KEY (tenant_id, company_id, year_id) REFERENCES fiscal_years
);

-- The functions below are the only writers. When they refuse, they name the rule as a constraint,
-- so that the server can explain it like any other broken rule.

-- +goose StatementBegin
CREATE FUNCTION refuse_period(p_rule text) RETURNS void LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION 'refused by the rule %', p_rule USING ERRCODE = 'check_violation', CONSTRAINT = p_rule;
END
$$;
-- +goose StatementEnd

-- Changes to the years and periods of one company wait for each other. Postings do not wait,
-- because they only refer to the company.
-- +goose StatementBegin
CREATE FUNCTION lock_periods(p_company int) RETURNS void LANGUAGE plpgsql AS $$
BEGIN
  PERFORM FROM companies WHERE tenant_id = current_tenant_id() AND company_id = p_company FOR NO KEY UPDATE;
  IF NOT FOUND THEN
    PERFORM refuse_period('periods_company');
  END IF;
END
$$;
-- +goose StatementEnd

-- Adds a year with monthly periods. The first year of a company starts in any month, and every
-- later one on the day after the last one ends.
-- +goose StatementBegin
CREATE FUNCTION add_fiscal_year(p_company int, p_starts date, p_months int) RETURNS int
LANGUAGE plpgsql SECURITY DEFINER SET search_path = public, pg_temp AS $$
DECLARE
  v_tenant int := current_tenant_id();
  v_ends   date;
  v_year   int;
BEGIN
  PERFORM lock_periods(p_company);
  IF p_starts IS NULL OR extract(day FROM p_starts) <> 1 THEN
    PERFORM refuse_period('fiscal_years_first_day');
  END IF;
  IF p_months IS NULL OR p_months NOT BETWEEN 1 AND 18 THEN
    PERFORM refuse_period('fiscal_years_length');
  END IF;
  SELECT max(ends) INTO v_ends FROM fiscal_years WHERE tenant_id = v_tenant AND company_id = p_company;
  IF p_starts <> v_ends + 1 THEN
    PERFORM refuse_period('fiscal_years_follow_on');
  END IF;
  INSERT INTO fiscal_years (tenant_id, company_id, starts, ends)
    VALUES (v_tenant, p_company, p_starts, (p_starts + make_interval(months => p_months))::date - 1)
    RETURNING year_id INTO v_year;
  INSERT INTO periods (tenant_id, company_id, year_id, period_no, starts, ends)
    SELECT v_tenant, p_company, v_year, n, (p_starts + make_interval(months => n - 1))::date,
           (p_starts + make_interval(months => n))::date - 1
    FROM generate_series(1, p_months) n ORDER BY n;
  RETURN v_year;
END
$$;
-- +goose StatementEnd

-- Removes the last year of a company. Once something is posted in it, the key from the ledger to
-- the period stops this.
-- +goose StatementBegin
CREATE FUNCTION remove_fiscal_year(p_company int, p_year int) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path = public, pg_temp AS $$
DECLARE
  v_tenant int := current_tenant_id();
  v_starts date;
BEGIN
  PERFORM lock_periods(p_company);
  SELECT starts INTO v_starts FROM fiscal_years
    WHERE tenant_id = v_tenant AND company_id = p_company AND year_id = p_year;
  IF NOT FOUND THEN
    PERFORM refuse_period('fiscal_years_unknown');
  END IF;
  IF EXISTS (SELECT FROM fiscal_years WHERE tenant_id = v_tenant AND company_id = p_company AND starts > v_starts) THEN
    PERFORM refuse_period('fiscal_years_last');
  END IF;
  IF EXISTS (SELECT FROM periods WHERE tenant_id = v_tenant AND company_id = p_company AND year_id = p_year
             AND status = 'closed') THEN
    PERFORM refuse_period('fiscal_years_closed');
  END IF;
  DELETE FROM periods WHERE tenant_id = v_tenant AND company_id = p_company AND year_id = p_year;
  DELETE FROM fiscal_years WHERE tenant_id = v_tenant AND company_id = p_company AND year_id = p_year;
END
$$;
-- +goose StatementEnd

-- Moves a period to another status. Opening one also opens every earlier one that is not open yet.
-- The update waits for each posting that has locked the period for sharing.
-- +goose StatementBegin
CREATE FUNCTION set_period_status(p_company int, p_period int, p_status text, p_reason text) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path = public, pg_temp AS $$
DECLARE
  v_tenant int := current_tenant_id();
  v_starts date;
  v_status text;
BEGIN
  PERFORM lock_periods(p_company);
  SELECT starts, status INTO v_starts, v_status FROM periods
    WHERE tenant_id = v_tenant AND company_id = p_company AND period_id = p_period;
  IF NOT FOUND THEN
    PERFORM refuse_period('periods_unknown');
  END IF;
  IF (v_status, p_status) NOT IN (('future', 'open'), ('open', 'adjusting'), ('open', 'closed'),
                                  ('adjusting', 'open'), ('adjusting', 'closed'), ('closed', 'adjusting'))
     OR p_status IS NULL THEN
    PERFORM refuse_period('periods_move');
  END IF;

  IF v_status = 'future' THEN
    UPDATE periods SET status = 'open'
      WHERE tenant_id = v_tenant AND company_id = p_company AND starts <= v_starts AND status = 'future';
    RETURN;
  END IF;
  IF p_status = 'closed' AND EXISTS (SELECT FROM periods
      WHERE tenant_id = v_tenant AND company_id = p_company AND starts < v_starts AND status <> 'closed') THEN
    PERFORM refuse_period('periods_close_in_order');
  END IF;
  IF v_status = 'closed' THEN
    IF coalesce(trim(p_reason), '') = '' THEN
      PERFORM refuse_period('periods_reason');
    END IF;
    IF EXISTS (SELECT FROM periods
        WHERE tenant_id = v_tenant AND company_id = p_company AND starts > v_starts AND status = 'closed') THEN
      PERFORM refuse_period('periods_reopen_in_order');
    END IF;
  END IF;
  UPDATE periods SET status = p_status
    WHERE tenant_id = v_tenant AND company_id = p_company AND period_id = p_period;
END
$$;
-- +goose StatementEnd

REVOKE EXECUTE ON FUNCTION refuse_period, lock_periods, add_fiscal_year, remove_fiscal_year, set_period_status FROM PUBLIC;
GRANT EXECUTE ON FUNCTION add_fiscal_year, remove_fiscal_year, set_period_status TO erp_app;

-- +goose StatementBegin
DO $$
DECLARE
  t text;
BEGIN
  FOREACH t IN ARRAY ARRAY['fiscal_years', 'periods'] LOOP
    EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
    EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
    EXECUTE format('CREATE POLICY tenant ON %I USING (tenant_id = current_tenant_id())
                    WITH CHECK (tenant_id = current_tenant_id())', t);
  END LOOP;
END
$$;
-- +goose StatementEnd

GRANT SELECT ON fiscal_years, periods TO erp_app;

-- +goose Down
DROP FUNCTION set_period_status, remove_fiscal_year, add_fiscal_year, lock_periods, refuse_period;
DROP TABLE periods, fiscal_years;

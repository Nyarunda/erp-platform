-- Customers, suppliers, bank accounts and later types on journal lines. See specs/features/account-types.

-- +goose Up

ALTER TABLE accounts ADD CONSTRAINT accounts_account_type_key UNIQUE (tenant_id, company_id, account_id, account_type);

-- Says which ledger account a group of customers, suppliers or bank accounts uses. The program knows the types.
CREATE TABLE posting_groups (
  tenant_id    int  NOT NULL,
  company_id   int  NOT NULL,
  group_id     int  GENERATED ALWAYS AS IDENTITY,
  sub_type     text NOT NULL CHECK (sub_type <> ''), -- such as customer
  name         text NOT NULL CHECK (name <> ''),
  account_id   int  NOT NULL,
  account_type text NOT NULL CHECK (account_type <> 'general'), -- also keeps out groups of accounts
  PRIMARY KEY (tenant_id, company_id, group_id),
  UNIQUE (tenant_id, company_id, group_id, sub_type),
  CONSTRAINT posting_groups_name UNIQUE (tenant_id, company_id, sub_type, name),
  CONSTRAINT posting_groups_account FOREIGN KEY (tenant_id, company_id, account_id, account_type)
    REFERENCES accounts (tenant_id, company_id, account_id, account_type)
);
CREATE INDEX posting_groups_account_id ON posting_groups (tenant_id, company_id, account_id);

-- One customer, supplier, bank account, or whatever a type stands for.
CREATE TABLE sub_accounts (
  tenant_id      int     NOT NULL,
  company_id     int     NOT NULL,
  sub_account_id int     GENERATED ALWAYS AS IDENTITY,
  sub_type       text    NOT NULL,
  group_id       int     NOT NULL,
  code           text    NOT NULL CHECK (code ~ '^[A-Z0-9][A-Z0-9.-]{0,19}$'),
  name           text    NOT NULL CHECK (name <> ''),
  is_active      boolean NOT NULL DEFAULT true,
  PRIMARY KEY (tenant_id, company_id, sub_account_id),
  CONSTRAINT sub_accounts_code UNIQUE (tenant_id, company_id, sub_type, code),
  CONSTRAINT sub_accounts_group FOREIGN KEY (tenant_id, company_id, group_id, sub_type)
    REFERENCES posting_groups (tenant_id, company_id, group_id, sub_type)
);
CREATE INDEX sub_accounts_group_id ON sub_accounts (tenant_id, company_id, group_id);

-- The posted line is the detail, so it can never differ from the ledger.
ALTER TABLE gl_entries ADD COLUMN sub_account_id int,
  ADD CONSTRAINT gl_entries_sub_account FOREIGN KEY (tenant_id, company_id, sub_account_id) REFERENCES sub_accounts;
CREATE INDEX gl_entries_sub_account_date ON gl_entries (tenant_id, company_id, sub_account_id, posting_date, batch_id, line_no)
  WHERE sub_account_id IS NOT NULL;
-- +goose StatementBegin
DO $$ BEGIN ALTER TYPE posting_line ADD ATTRIBUTE sub_account_id int; END $$; -- in a block, because sqlc does not know this command
-- +goose StatementEnd

-- The account of a group has only lines with a sub-account, so that both always agree. A posting
-- locks the account, so this waits for it and then sees its lines.
-- +goose StatementBegin
CREATE FUNCTION check_posting_group() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF TG_OP = 'UPDATE' AND EXISTS (SELECT FROM sub_accounts s JOIN gl_entries e USING (tenant_id, company_id, sub_account_id)
      WHERE s.tenant_id = NEW.tenant_id AND s.company_id = NEW.company_id AND s.group_id = NEW.group_id) THEN
    RAISE EXCEPTION 'the group has entries' USING ERRCODE = 'check_violation', CONSTRAINT = 'posting_groups_posted';
  END IF;
  PERFORM FROM accounts WHERE tenant_id = NEW.tenant_id AND company_id = NEW.company_id AND account_id = NEW.account_id FOR NO KEY UPDATE;
  IF EXISTS (SELECT FROM gl_entries WHERE tenant_id = NEW.tenant_id AND company_id = NEW.company_id
             AND account_id = NEW.account_id AND sub_account_id IS NULL) THEN
    RAISE EXCEPTION 'the account has entries of its own' USING ERRCODE = 'check_violation', CONSTRAINT = 'posting_groups_account_used';
  END IF;
  RETURN NULL;
END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION keep_posted_sub_account() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF EXISTS (SELECT FROM gl_entries WHERE tenant_id = NEW.tenant_id AND company_id = NEW.company_id AND sub_account_id = NEW.sub_account_id) THEN
    RAISE EXCEPTION 'the sub-account has entries' USING ERRCODE = 'check_violation', CONSTRAINT = 'sub_accounts_posted';
  END IF;
  RETURN NULL;
END
$$;
-- +goose StatementEnd
REVOKE EXECUTE ON FUNCTION check_posting_group, keep_posted_sub_account FROM PUBLIC;
CREATE TRIGGER check_new AFTER INSERT ON posting_groups FOR EACH ROW EXECUTE FUNCTION check_posting_group();
CREATE TRIGGER check_change AFTER UPDATE ON posting_groups FOR EACH ROW
  WHEN (OLD.account_id <> NEW.account_id) EXECUTE FUNCTION check_posting_group();
CREATE TRIGGER keep_posted AFTER UPDATE ON sub_accounts FOR EACH ROW
  WHEN ((OLD.group_id, OLD.sub_type) IS DISTINCT FROM (NEW.group_id, NEW.sub_type)) EXECUTE FUNCTION keep_posted_sub_account();

-- +goose StatementBegin
DO $$
DECLARE
  t text;
BEGIN
  FOREACH t IN ARRAY ARRAY['posting_groups', 'sub_accounts'] LOOP
    EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
    EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
    EXECUTE format('CREATE POLICY tenant ON %I USING (tenant_id = current_tenant_id())
                    WITH CHECK (tenant_id = current_tenant_id())', t);
  END LOOP;
END
$$;
-- +goose StatementEnd
GRANT SELECT, INSERT, UPDATE, DELETE ON posting_groups, sub_accounts TO erp_app;

-- As before, with the sub-account of each line.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION write_batch(p_company int, p_user int, p_key text, p_hash bytea, p_date date, p_class text,
                            p_source_type text, p_source_id text, p_reference text, p_description text,
                            p_reverses bigint, p_lines posting_line[]) RETURNS bigint
LANGUAGE plpgsql AS $$
DECLARE
  v_tenant int := current_tenant_id();
  v_period periods;
  v_batch  bigint;
BEGIN
  IF (SELECT count(*) < 2 OR sum(amount) <> 0 FROM unnest(p_lines)) THEN
    RAISE EXCEPTION 'the batch does not balance';
  END IF;
  -- Closing a period waits for this lock, and a posting that waits here sees the closed period.
  SELECT * INTO v_period FROM periods
    WHERE tenant_id = v_tenant AND company_id = p_company AND p_date BETWEEN starts AND ends FOR SHARE;
  IF NOT FOUND THEN
    PERFORM refuse_posting('posting_no_period');
  END IF;
  IF v_period.status IN ('future', 'closed') OR (v_period.status = 'adjusting' AND p_class = 'normal') THEN
    PERFORM refuse_posting('posting_period_' || v_period.status);
  END IF;
  IF p_source_id IS NULL THEN
    INSERT INTO document_numbers AS n VALUES (v_tenant, p_company, p_source_type, 1)
      ON CONFLICT (tenant_id, company_id, source_type) DO UPDATE SET last_number = n.last_number + 1
      RETURNING last_number::text INTO p_source_id;
  END IF;
  INSERT INTO gl_batches (tenant_id, company_id, period_id, posting_date, batch_class, source_type, source_id, reference,
                          description, currency, idempotency_key, request_hash, reverses_batch_id, posted_by)
    SELECT v_tenant, p_company, v_period.period_id, p_date, p_class, p_source_type, p_source_id, coalesce(p_reference, ''),
           coalesce(p_description, ''), c.currency, p_key, p_hash, p_reverses, p_user
    FROM companies c WHERE c.tenant_id = v_tenant AND c.company_id = p_company
    RETURNING batch_id INTO v_batch;
  INSERT INTO gl_entries (tenant_id, company_id, batch_id, line_no, account_id, posting_date, period_id, dimension_set_id,
                          note, amount, txn_currency, txn_amount, account_amount, is_automatic, sub_account_id)
    SELECT v_tenant, p_company, v_batch, l.line_no, l.account_id, p_date, v_period.period_id, l.set_id,
           coalesce(l.note, ''), l.amount, l.txn_currency, l.txn_amount, l.account_amount, l.is_automatic, l.sub_account_id
    FROM unnest(p_lines) l;
  -- Always in the same order, so that two postings cannot each wait for the other.
  INSERT INTO gl_balances AS b (tenant_id, company_id, period_id, account_id, dimension_set_id, batch_class, slot, debit, credit)
    SELECT v_tenant, p_company, v_period.period_id, l.account_id, l.set_id, p_class, pg_backend_pid() % 4,
           sum(greatest(l.amount, 0)), sum(greatest(-l.amount, 0))
    FROM unnest(p_lines) l GROUP BY l.account_id, l.set_id ORDER BY l.account_id, l.set_id
    ON CONFLICT (tenant_id, company_id, period_id, account_id, dimension_set_id, batch_class, slot)
    DO UPDATE SET debit = b.debit + excluded.debit, credit = b.credit + excluded.credit;
  RETURN v_batch;
END
$$;
-- +goose StatementEnd

-- A line is {account or subAccount, amount, values, note, currency, currencyAmount, accountAmount}.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION post_batch(p_company int, p_user int, p_key text, p_date date, p_class text, p_source_type text,
                           p_source_id text, p_reference text, p_description text, p_lines jsonb) RETURNS bigint
LANGUAGE plpgsql SECURITY DEFINER SET search_path = public, pg_temp AS $$
DECLARE
  v_tenant    int := current_tenant_id();
  v_hash      bytea := sha256(convert_to(jsonb_build_array(p_date, p_source_type, p_source_id, p_reference, p_description, p_lines)::text, 'UTF8'));
  v_batch     bigint;
  v_currency  text;
  v_lines     posting_line[];
  v_balancing balancing_dimensions;
  v_clearing  accounts;
  bad         record;
BEGIN
  SELECT currency INTO v_currency FROM companies WHERE tenant_id = v_tenant AND company_id = p_company;
  IF NOT FOUND THEN
    PERFORM refuse_posting('posting_company');
  END IF;
  v_batch := find_posted(p_company, p_key, v_hash);
  IF v_batch IS NOT NULL THEN
    RETURN v_batch;
  END IF;
  -- Closing a year has its own function.
  IF p_class IS NULL OR p_class NOT IN ('normal', 'adjustment') THEN
    PERFORM refuse_posting('posting_class');
  END IF;

  -- A sub-account stands for the account of its group. The locks keep them as they are until this
  -- posting is saved, and are taken in the same order as by a change of them.
  PERFORM FROM sub_accounts WHERE tenant_id = v_tenant AND company_id = p_company
    AND sub_account_id IN (SELECT (j->>'subAccount')::int FROM jsonb_array_elements(CASE jsonb_typeof(p_lines) WHEN 'array' THEN p_lines END) j)
    ORDER BY sub_account_id FOR SHARE;
  PERFORM FROM posting_groups WHERE tenant_id = v_tenant AND company_id = p_company
    AND group_id IN (SELECT s.group_id FROM jsonb_array_elements(CASE jsonb_typeof(p_lines) WHEN 'array' THEN p_lines END) j
      JOIN sub_accounts s ON s.tenant_id = v_tenant AND s.company_id = p_company AND s.sub_account_id = (j->>'subAccount')::int)
    ORDER BY group_id FOR SHARE;
  SELECT array_agg(ROW(n, CASE WHEN j->>'subAccount' IS NULL THEN (j->>'account')::int ELSE g.account_id END, (j->>'amount')::numeric,
      ARRAY(SELECT DISTINCT v::int FROM jsonb_array_elements_text(coalesce(j->'values', '[]')) v),
      NULL, j->>'note', coalesce(j->>'currency', v_currency), (j->>'currencyAmount')::numeric,
      (j->>'accountAmount')::numeric, false, (j->>'subAccount')::int)::posting_line ORDER BY n)
    INTO v_lines FROM jsonb_array_elements(CASE jsonb_typeof(p_lines) WHEN 'array' THEN p_lines END) WITH ORDINALITY AS x (j, n)
    LEFT JOIN sub_accounts s ON s.tenant_id = v_tenant AND s.company_id = p_company AND s.sub_account_id = (j->>'subAccount')::int
    LEFT JOIN posting_groups g ON g.tenant_id = v_tenant AND g.company_id = p_company AND g.group_id = s.group_id;
  IF coalesce(cardinality(v_lines), 0) < 2 THEN
    PERFORM refuse_posting('posting_two_lines');
  END IF;

  SELECT l.line_no, s.code || ' ' || s.name AS name, CASE WHEN s.sub_account_id IS NULL THEN 'posting_sub_account_unknown' ELSE 'posting_sub_account_off' END AS rule
    INTO bad FROM unnest(v_lines) l
    LEFT JOIN sub_accounts s ON s.tenant_id = v_tenant AND s.company_id = p_company AND s.sub_account_id = l.sub_account_id
    WHERE l.sub_account_id IS NOT NULL AND s.is_active IS NOT TRUE ORDER BY l.line_no LIMIT 1;
  IF FOUND THEN
    PERFORM refuse_posting(bad.rule, bad.line_no, p_subject => bad.name);
  END IF;

  -- Accounts. The lock keeps their type and currency as they are until this posting is saved.
  PERFORM FROM accounts WHERE tenant_id = v_tenant AND company_id = p_company
    AND account_id IN (SELECT account_id FROM unnest(v_lines)) ORDER BY account_id FOR SHARE;
  SELECT l.line_no, a.account_id, k.sub_type, CASE WHEN a.account_id IS NULL THEN 'posting_account_unknown'
      WHEN a.is_group THEN 'posting_account_group' WHEN NOT a.is_active THEN 'posting_account_off'
      WHEN k.sub_type IS NOT NULL THEN 'posting_account_detail' ELSE 'posting_account_control' END AS rule
    INTO bad FROM unnest(v_lines) l
    LEFT JOIN accounts a ON a.tenant_id = v_tenant AND a.company_id = p_company AND a.account_id = l.account_id
    -- An account with a group is kept for each customer, or whatever the group is for, so a line must name one.
    LEFT JOIN LATERAL (SELECT g.sub_type FROM posting_groups g WHERE g.tenant_id = v_tenant AND g.company_id = p_company
      AND g.account_id = l.account_id AND l.sub_account_id IS NULL LIMIT 1) k ON true
    WHERE a.account_id IS NULL OR a.is_group OR NOT a.is_active OR k.sub_type IS NOT NULL
      OR (a.is_control AND p_source_type = 'journal' AND l.sub_account_id IS NULL)
    ORDER BY l.line_no LIMIT 1;
  IF FOUND THEN
    PERFORM refuse_posting(bad.rule, bad.line_no, bad.account_id, p_subject => bad.sub_type);
  END IF;

  -- Amounts. numeric(20, 4) would round more than four decimals without a word.
  SELECT l.line_no, CASE WHEN coalesce(l.amount, 0) = 0 THEN 'posting_amount_zero'
      WHEN abs(m.most) >= 1e16 OR m.most = 'NaN' THEN 'posting_amount_large' ELSE 'posting_amount_decimals' END AS rule
    INTO bad FROM unnest(v_lines) l
    CROSS JOIN LATERAL (SELECT max(abs(a)) AS most, max(scale(trim_scale(a))) AS decimals
                        FROM unnest(ARRAY[l.amount, l.txn_amount, l.account_amount]) a) m
    WHERE coalesce(l.amount, 0) = 0 OR m.most >= 1e16 OR m.decimals > 4
    ORDER BY l.line_no LIMIT 1;
  IF FOUND THEN
    PERFORM refuse_posting(bad.rule, bad.line_no);
  END IF;
  -- An amount follows from another one when their currencies are the same. Otherwise it must be given.
  SELECT array_agg(ROW(l.line_no, l.account_id, l.amount, l.value_ids, NULL, l.note, l.txn_currency, t.amount,
      coalesce(l.account_amount, CASE coalesce(a.currency, v_currency) WHEN v_currency THEN l.amount WHEN l.txn_currency THEN t.amount END),
      false, l.sub_account_id)::posting_line ORDER BY l.line_no)
    INTO v_lines FROM unnest(v_lines) l
    JOIN accounts a ON a.tenant_id = v_tenant AND a.company_id = p_company AND a.account_id = l.account_id
    CROSS JOIN LATERAL (SELECT coalesce(l.txn_amount, CASE l.txn_currency WHEN v_currency THEN l.amount END) AS amount) t;
  SELECT l.line_no, l.account_id, c.of_account,
      CASE WHEN l.txn_amount IS NULL OR l.account_amount IS NULL THEN 'posting_currency_missing' ELSE 'posting_currency_differs' END AS rule
    INTO bad FROM unnest(v_lines) l
    JOIN accounts a ON a.tenant_id = v_tenant AND a.company_id = p_company AND a.account_id = l.account_id
    CROSS JOIN LATERAL (SELECT coalesce(a.currency, v_currency) AS of_account) c
    WHERE l.txn_amount IS NULL OR l.account_amount IS NULL OR l.txn_currency !~ '^[A-Z]{3}$'
      OR l.txn_amount * l.amount < 0 OR l.account_amount * l.amount < 0
      OR (l.txn_currency = v_currency AND l.txn_amount <> l.amount)
      OR (c.of_account = v_currency AND l.account_amount <> l.amount)
      OR (c.of_account = l.txn_currency AND l.account_amount <> l.txn_amount)
    ORDER BY l.line_no LIMIT 1;
  IF FOUND THEN
    PERFORM refuse_posting(bad.rule, bad.line_no, bad.account_id, NULL, bad.of_account);
  END IF;
  IF (SELECT sum(amount) FROM unnest(v_lines)) <> 0 THEN
    PERFORM refuse_posting('posting_balance');
  END IF;
  IF p_source_type = 'journal' AND (SELECT sum(amount) FILTER (WHERE amount > 0) FROM unnest(v_lines))
      > (SELECT amount FROM journal_limits WHERE tenant_id = v_tenant AND company_id = p_company) THEN
    PERFORM refuse_posting('posting_journal_limit');
  END IF;

  -- Dimension values, after filling in the defaults.
  SELECT array_agg(ROW(l.line_no, l.account_id, l.amount, l.value_ids || ARRAY(
      SELECT r.value_id FROM rules_of_accounts(p_company, ARRAY[l.account_id]) r
      WHERE r.rule = 'default' AND NOT EXISTS (SELECT FROM dimension_values v
        WHERE v.tenant_id = v_tenant AND v.value_id = ANY (l.value_ids) AND v.dimension_id = r.dimension_id)),
      NULL, l.note, l.txn_currency, l.txn_amount, l.account_amount, false, l.sub_account_id)::posting_line ORDER BY l.line_no)
    INTO v_lines FROM unnest(v_lines) l;
  SELECT l.line_no, v.dimension_id, v.name, CASE WHEN v.value_id IS NULL THEN 'posting_value_unknown'
      WHEN v.is_group THEN 'posting_value_group' WHEN NOT v.is_active THEN 'posting_value_off'
      WHEN u.company_id IS NULL THEN 'posting_value_company' ELSE 'posting_value_twice' END AS rule
    INTO bad FROM unnest(v_lines) l CROSS JOIN LATERAL unnest(l.value_ids) given
    LEFT JOIN dimension_values v ON v.tenant_id = v_tenant AND v.value_id = given
    LEFT JOIN dimension_companies u ON u.tenant_id = v_tenant AND u.dimension_id = v.dimension_id AND u.company_id = p_company
    WHERE v.value_id IS NULL OR v.is_group OR NOT v.is_active OR u.company_id IS NULL
      OR EXISTS (SELECT FROM dimension_values o WHERE o.tenant_id = v_tenant AND o.value_id = ANY (l.value_ids)
                 AND o.dimension_id = v.dimension_id AND o.value_id <> v.value_id)
    ORDER BY l.line_no LIMIT 1;
  IF FOUND THEN
    PERFORM refuse_posting(bad.rule, bad.line_no, NULL, bad.dimension_id, bad.name);
  END IF;
  SELECT l.line_no, l.account_id, r.dimension_id, top.name, CASE WHEN r.rule = 'blocked' THEN 'posting_value_blocked'
      WHEN v.value_id IS NULL THEN 'posting_value_required' ELSE 'posting_value_within' END AS rule
    INTO bad FROM unnest(v_lines) l CROSS JOIN LATERAL rules_of_accounts(p_company, ARRAY[l.account_id]) r
    LEFT JOIN dimension_values v ON v.tenant_id = v_tenant AND v.value_id = ANY (l.value_ids) AND v.dimension_id = r.dimension_id
    LEFT JOIN dimension_values top ON top.tenant_id = v_tenant AND top.value_id = r.value_id
    WHERE (r.rule = 'blocked' AND v.value_id IS NOT NULL) OR (r.rule IN ('required', 'within') AND v.value_id IS NULL)
      OR (r.rule = 'within' AND NOT is_value_within(v.value_id, r.value_id))
    ORDER BY l.line_no LIMIT 1;
  IF FOUND THEN
    PERFORM refuse_posting(bad.rule, bad.line_no, bad.account_id, bad.dimension_id, bad.name);
  END IF;

  -- Each value of the balancing dimension balances, with a clearing line where it does not yet.
  SELECT * INTO v_balancing FROM balancing_dimensions WHERE tenant_id = v_tenant AND company_id = p_company;
  IF FOUND THEN
    SELECT l.line_no, l.account_id INTO bad FROM unnest(v_lines) l
      WHERE NOT EXISTS (SELECT FROM dimension_values v WHERE v.tenant_id = v_tenant AND v.value_id = ANY (l.value_ids)
                        AND v.dimension_id = v_balancing.dimension_id)
      ORDER BY l.line_no LIMIT 1;
    IF FOUND THEN
      PERFORM refuse_posting('posting_value_required', bad.line_no, bad.account_id, v_balancing.dimension_id);
    END IF;
    SELECT * INTO v_clearing FROM accounts
      WHERE tenant_id = v_tenant AND company_id = p_company AND account_id = v_balancing.clearing_account_id FOR SHARE;
    WITH unbalanced AS (
      SELECT v.value_id, -sum(l.amount) AS amount, row_number() OVER (ORDER BY v.code) AS n
      FROM unnest(v_lines) l JOIN dimension_values v ON v.tenant_id = v_tenant AND v.value_id = ANY (l.value_ids)
        AND v.dimension_id = v_balancing.dimension_id
      GROUP BY v.value_id, v.code HAVING sum(l.amount) <> 0
    )
    SELECT v_lines || coalesce(array_agg(ROW(cardinality(v_lines) + n, v_clearing.account_id, amount, ARRAY[value_id],
        NULL, '', v_currency, amount, amount, true, NULL)::posting_line ORDER BY n), '{}')
      INTO v_lines FROM unbalanced;
    IF (v_lines[cardinality(v_lines)]).is_automatic
        AND (NOT v_clearing.is_active OR v_clearing.is_control OR coalesce(v_clearing.currency, v_currency) <> v_currency
          OR EXISTS (SELECT FROM posting_groups g WHERE g.tenant_id = v_tenant AND g.company_id = p_company AND g.account_id = v_clearing.account_id)) THEN
      PERFORM refuse_posting('posting_clearing_account', NULL, v_clearing.account_id);
    END IF;
  END IF;

  SELECT array_agg(ROW(l.line_no, l.account_id, l.amount, l.value_ids, get_dimension_set(l.value_ids), l.note, l.txn_currency,
      l.txn_amount, l.account_amount, l.is_automatic, l.sub_account_id)::posting_line ORDER BY l.line_no)
    INTO v_lines FROM unnest(v_lines) l;
  RETURN write_batch(p_company, p_user, p_key, v_hash, p_date, p_class, p_source_type, p_source_id, p_reference, p_description, NULL, v_lines);
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION reverse_batch(p_company int, p_user int, p_key text, p_batch bigint, p_date date, p_class text,
                              p_source_id text, p_description text) RETURNS bigint
LANGUAGE plpgsql SECURITY DEFINER SET search_path = public, pg_temp AS $$
DECLARE
  v_tenant int := current_tenant_id();
  v_hash   bytea := sha256(convert_to(jsonb_build_array('reverse', p_batch, p_date, p_source_id, p_description)::text, 'UTF8'));
  v_old    gl_batches;
  v_batch  bigint;
  v_lines  posting_line[];
BEGIN
  v_batch := find_posted(p_company, p_key, v_hash);
  IF v_batch IS NOT NULL THEN
    RETURN v_batch;
  END IF;
  -- Two reversals of one batch wait for each other here.
  SELECT * INTO v_old FROM gl_batches WHERE tenant_id = v_tenant AND company_id = p_company AND batch_id = p_batch FOR NO KEY UPDATE;
  IF NOT FOUND THEN
    PERFORM refuse_posting('posting_batch_unknown');
  END IF;
  IF EXISTS (SELECT FROM gl_batches WHERE tenant_id = v_tenant AND company_id = p_company AND reverses_batch_id = p_batch) THEN
    PERFORM refuse_posting('posting_reversed_already');
  END IF;
  IF v_old.reverses_batch_id IS NOT NULL THEN
    PERFORM refuse_posting('posting_reversal_itself');
  END IF;
  IF v_old.batch_class = 'closing' OR p_class IS NULL OR p_class NOT IN ('normal', 'adjustment') THEN
    PERFORM refuse_posting('posting_class');
  END IF;
  IF p_date < v_old.posting_date THEN
    PERFORM refuse_posting('posting_reversal_early');
  END IF;
  SELECT array_agg(ROW(line_no, account_id, -amount, NULL, dimension_set_id, note, txn_currency, -txn_amount,
      -account_amount, is_automatic, sub_account_id)::posting_line ORDER BY line_no)
    INTO v_lines FROM gl_entries WHERE tenant_id = v_tenant AND company_id = p_company AND batch_id = p_batch;
  RETURN write_batch(p_company, p_user, p_key, v_hash, p_date, p_class, v_old.source_type, p_source_id, v_old.reference,
                     p_description, p_batch, v_lines);
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION ledger_differences() RETURNS TABLE (company_id int, what text, difference numeric) LANGUAGE sql STABLE AS $$
  SELECT company_id, format('balance of period %s, account %s, dimension set %s, %s', period_id, account_id, dimension_set_id, batch_class),
         greatest(abs(sum(debit)), abs(sum(credit)))
  FROM (
    SELECT company_id, period_id, account_id, dimension_set_id, batch_class, debit, credit FROM gl_balances
    UNION ALL
    SELECT e.company_id, e.period_id, e.account_id, e.dimension_set_id, b.batch_class, -e.debit, -e.credit
    FROM gl_entries e JOIN gl_batches b USING (tenant_id, company_id, batch_id)
  ) x
  GROUP BY company_id, period_id, account_id, dimension_set_id, batch_class HAVING sum(debit) <> 0 OR sum(credit) <> 0
  UNION ALL
  SELECT company_id, format('batch %s', batch_id), sum(amount) FROM gl_entries GROUP BY company_id, batch_id HAVING sum(amount) <> 0
  UNION ALL
  SELECT e.company_id, format('lines of account %s without a sub-account', e.account_id), sum(abs(e.amount)) FROM gl_entries e
    WHERE e.sub_account_id IS NULL AND EXISTS (SELECT FROM posting_groups g
      WHERE g.tenant_id = e.tenant_id AND g.company_id = e.company_id AND g.account_id = e.account_id)
    GROUP BY e.company_id, e.account_id
$$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION write_batch(p_company int, p_user int, p_key text, p_hash bytea, p_date date, p_class text,
                            p_source_type text, p_source_id text, p_reference text, p_description text,
                            p_reverses bigint, p_lines posting_line[]) RETURNS bigint
LANGUAGE plpgsql AS $$
DECLARE
  v_tenant int := current_tenant_id();
  v_period periods;
  v_batch  bigint;
BEGIN
  IF (SELECT count(*) < 2 OR sum(amount) <> 0 FROM unnest(p_lines)) THEN
    RAISE EXCEPTION 'the batch does not balance';
  END IF;
  -- Closing a period waits for this lock, and a posting that waits here sees the closed period.
  SELECT * INTO v_period FROM periods
    WHERE tenant_id = v_tenant AND company_id = p_company AND p_date BETWEEN starts AND ends FOR SHARE;
  IF NOT FOUND THEN
    PERFORM refuse_posting('posting_no_period');
  END IF;
  IF v_period.status IN ('future', 'closed') OR (v_period.status = 'adjusting' AND p_class = 'normal') THEN
    PERFORM refuse_posting('posting_period_' || v_period.status);
  END IF;
  IF p_source_id IS NULL THEN
    INSERT INTO document_numbers AS n VALUES (v_tenant, p_company, p_source_type, 1)
      ON CONFLICT (tenant_id, company_id, source_type) DO UPDATE SET last_number = n.last_number + 1
      RETURNING last_number::text INTO p_source_id;
  END IF;
  INSERT INTO gl_batches (tenant_id, company_id, period_id, posting_date, batch_class, source_type, source_id, reference,
                          description, currency, idempotency_key, request_hash, reverses_batch_id, posted_by)
    SELECT v_tenant, p_company, v_period.period_id, p_date, p_class, p_source_type, p_source_id, coalesce(p_reference, ''),
           coalesce(p_description, ''), c.currency, p_key, p_hash, p_reverses, p_user
    FROM companies c WHERE c.tenant_id = v_tenant AND c.company_id = p_company
    RETURNING batch_id INTO v_batch;
  INSERT INTO gl_entries (tenant_id, company_id, batch_id, line_no, account_id, posting_date, period_id, dimension_set_id,
                          note, amount, txn_currency, txn_amount, account_amount, is_automatic)
    SELECT v_tenant, p_company, v_batch, l.line_no, l.account_id, p_date, v_period.period_id, l.set_id,
           coalesce(l.note, ''), l.amount, l.txn_currency, l.txn_amount, l.account_amount, l.is_automatic
    FROM unnest(p_lines) l;
  -- Always in the same order, so that two postings cannot each wait for the other.
  INSERT INTO gl_balances AS b (tenant_id, company_id, period_id, account_id, dimension_set_id, batch_class, slot, debit, credit)
    SELECT v_tenant, p_company, v_period.period_id, l.account_id, l.set_id, p_class, pg_backend_pid() % 4,
           sum(greatest(l.amount, 0)), sum(greatest(-l.amount, 0))
    FROM unnest(p_lines) l GROUP BY l.account_id, l.set_id ORDER BY l.account_id, l.set_id
    ON CONFLICT (tenant_id, company_id, period_id, account_id, dimension_set_id, batch_class, slot)
    DO UPDATE SET debit = b.debit + excluded.debit, credit = b.credit + excluded.credit;
  RETURN v_batch;
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION post_batch(p_company int, p_user int, p_key text, p_date date, p_class text, p_source_type text,
                           p_source_id text, p_reference text, p_description text, p_lines jsonb) RETURNS bigint
LANGUAGE plpgsql SECURITY DEFINER SET search_path = public, pg_temp AS $$
DECLARE
  v_tenant    int := current_tenant_id();
  v_hash      bytea := sha256(convert_to(jsonb_build_array(p_date, p_source_type, p_source_id, p_reference, p_description, p_lines)::text, 'UTF8'));
  v_batch     bigint;
  v_currency  text;
  v_lines     posting_line[];
  v_balancing balancing_dimensions;
  v_clearing  accounts;
  bad         record;
BEGIN
  SELECT currency INTO v_currency FROM companies WHERE tenant_id = v_tenant AND company_id = p_company;
  IF NOT FOUND THEN
    PERFORM refuse_posting('posting_company');
  END IF;
  v_batch := find_posted(p_company, p_key, v_hash);
  IF v_batch IS NOT NULL THEN
    RETURN v_batch;
  END IF;
  -- Closing a year has its own function.
  IF p_class IS NULL OR p_class NOT IN ('normal', 'adjustment') THEN
    PERFORM refuse_posting('posting_class');
  END IF;

  SELECT array_agg(ROW(n, (j->>'account')::int, (j->>'amount')::numeric,
      ARRAY(SELECT DISTINCT v::int FROM jsonb_array_elements_text(coalesce(j->'values', '[]')) v),
      NULL, j->>'note', coalesce(j->>'currency', v_currency), (j->>'currencyAmount')::numeric,
      (j->>'accountAmount')::numeric, false)::posting_line ORDER BY n)
    INTO v_lines FROM jsonb_array_elements(CASE jsonb_typeof(p_lines) WHEN 'array' THEN p_lines END) WITH ORDINALITY AS x (j, n);
  IF coalesce(cardinality(v_lines), 0) < 2 THEN
    PERFORM refuse_posting('posting_two_lines');
  END IF;

  -- Accounts. The lock keeps their type and currency as they are until this posting is saved.
  PERFORM FROM accounts WHERE tenant_id = v_tenant AND company_id = p_company
    AND account_id IN (SELECT account_id FROM unnest(v_lines)) ORDER BY account_id FOR SHARE;
  SELECT l.line_no, a.account_id, CASE WHEN a.account_id IS NULL THEN 'posting_account_unknown'
      WHEN a.is_group THEN 'posting_account_group' WHEN NOT a.is_active THEN 'posting_account_off'
      ELSE 'posting_account_control' END AS rule
    INTO bad FROM unnest(v_lines) l
    LEFT JOIN accounts a ON a.tenant_id = v_tenant AND a.company_id = p_company AND a.account_id = l.account_id
    WHERE a.account_id IS NULL OR a.is_group OR NOT a.is_active OR (a.is_control AND p_source_type = 'journal')
    ORDER BY l.line_no LIMIT 1;
  IF FOUND THEN
    PERFORM refuse_posting(bad.rule, bad.line_no, bad.account_id);
  END IF;

  -- Amounts. numeric(20, 4) would round more than four decimals without a word.
  SELECT l.line_no, CASE WHEN coalesce(l.amount, 0) = 0 THEN 'posting_amount_zero'
      WHEN abs(m.most) >= 1e16 OR m.most = 'NaN' THEN 'posting_amount_large' ELSE 'posting_amount_decimals' END AS rule
    INTO bad FROM unnest(v_lines) l
    CROSS JOIN LATERAL (SELECT max(abs(a)) AS most, max(scale(trim_scale(a))) AS decimals
                        FROM unnest(ARRAY[l.amount, l.txn_amount, l.account_amount]) a) m
    WHERE coalesce(l.amount, 0) = 0 OR m.most >= 1e16 OR m.decimals > 4
    ORDER BY l.line_no LIMIT 1;
  IF FOUND THEN
    PERFORM refuse_posting(bad.rule, bad.line_no);
  END IF;
  -- An amount follows from another one when their currencies are the same. Otherwise it must be given.
  SELECT array_agg(ROW(l.line_no, l.account_id, l.amount, l.value_ids, NULL, l.note, l.txn_currency, t.amount,
      coalesce(l.account_amount, CASE coalesce(a.currency, v_currency) WHEN v_currency THEN l.amount WHEN l.txn_currency THEN t.amount END),
      false)::posting_line ORDER BY l.line_no)
    INTO v_lines FROM unnest(v_lines) l
    JOIN accounts a ON a.tenant_id = v_tenant AND a.company_id = p_company AND a.account_id = l.account_id
    CROSS JOIN LATERAL (SELECT coalesce(l.txn_amount, CASE l.txn_currency WHEN v_currency THEN l.amount END) AS amount) t;
  SELECT l.line_no, l.account_id, c.of_account,
      CASE WHEN l.txn_amount IS NULL OR l.account_amount IS NULL THEN 'posting_currency_missing' ELSE 'posting_currency_differs' END AS rule
    INTO bad FROM unnest(v_lines) l
    JOIN accounts a ON a.tenant_id = v_tenant AND a.company_id = p_company AND a.account_id = l.account_id
    CROSS JOIN LATERAL (SELECT coalesce(a.currency, v_currency) AS of_account) c
    WHERE l.txn_amount IS NULL OR l.account_amount IS NULL OR l.txn_currency !~ '^[A-Z]{3}$'
      OR l.txn_amount * l.amount < 0 OR l.account_amount * l.amount < 0
      OR (l.txn_currency = v_currency AND l.txn_amount <> l.amount)
      OR (c.of_account = v_currency AND l.account_amount <> l.amount)
      OR (c.of_account = l.txn_currency AND l.account_amount <> l.txn_amount)
    ORDER BY l.line_no LIMIT 1;
  IF FOUND THEN
    PERFORM refuse_posting(bad.rule, bad.line_no, bad.account_id, NULL, bad.of_account);
  END IF;
  IF (SELECT sum(amount) FROM unnest(v_lines)) <> 0 THEN
    PERFORM refuse_posting('posting_balance');
  END IF;
  IF p_source_type = 'journal' AND (SELECT sum(amount) FILTER (WHERE amount > 0) FROM unnest(v_lines))
      > (SELECT amount FROM journal_limits WHERE tenant_id = v_tenant AND company_id = p_company) THEN
    PERFORM refuse_posting('posting_journal_limit');
  END IF;

  -- Dimension values, after filling in the defaults.
  SELECT array_agg(ROW(l.line_no, l.account_id, l.amount, l.value_ids || ARRAY(
      SELECT r.value_id FROM rules_of_accounts(p_company, ARRAY[l.account_id]) r
      WHERE r.rule = 'default' AND NOT EXISTS (SELECT FROM dimension_values v
        WHERE v.tenant_id = v_tenant AND v.value_id = ANY (l.value_ids) AND v.dimension_id = r.dimension_id)),
      NULL, l.note, l.txn_currency, l.txn_amount, l.account_amount, false)::posting_line ORDER BY l.line_no)
    INTO v_lines FROM unnest(v_lines) l;
  SELECT l.line_no, v.dimension_id, v.name, CASE WHEN v.value_id IS NULL THEN 'posting_value_unknown'
      WHEN v.is_group THEN 'posting_value_group' WHEN NOT v.is_active THEN 'posting_value_off'
      WHEN u.company_id IS NULL THEN 'posting_value_company' ELSE 'posting_value_twice' END AS rule
    INTO bad FROM unnest(v_lines) l CROSS JOIN LATERAL unnest(l.value_ids) given
    LEFT JOIN dimension_values v ON v.tenant_id = v_tenant AND v.value_id = given
    LEFT JOIN dimension_companies u ON u.tenant_id = v_tenant AND u.dimension_id = v.dimension_id AND u.company_id = p_company
    WHERE v.value_id IS NULL OR v.is_group OR NOT v.is_active OR u.company_id IS NULL
      OR EXISTS (SELECT FROM dimension_values o WHERE o.tenant_id = v_tenant AND o.value_id = ANY (l.value_ids)
                 AND o.dimension_id = v.dimension_id AND o.value_id <> v.value_id)
    ORDER BY l.line_no LIMIT 1;
  IF FOUND THEN
    PERFORM refuse_posting(bad.rule, bad.line_no, NULL, bad.dimension_id, bad.name);
  END IF;
  SELECT l.line_no, l.account_id, r.dimension_id, top.name, CASE WHEN r.rule = 'blocked' THEN 'posting_value_blocked'
      WHEN v.value_id IS NULL THEN 'posting_value_required' ELSE 'posting_value_within' END AS rule
    INTO bad FROM unnest(v_lines) l CROSS JOIN LATERAL rules_of_accounts(p_company, ARRAY[l.account_id]) r
    LEFT JOIN dimension_values v ON v.tenant_id = v_tenant AND v.value_id = ANY (l.value_ids) AND v.dimension_id = r.dimension_id
    LEFT JOIN dimension_values top ON top.tenant_id = v_tenant AND top.value_id = r.value_id
    WHERE (r.rule = 'blocked' AND v.value_id IS NOT NULL) OR (r.rule IN ('required', 'within') AND v.value_id IS NULL)
      OR (r.rule = 'within' AND NOT is_value_within(v.value_id, r.value_id))
    ORDER BY l.line_no LIMIT 1;
  IF FOUND THEN
    PERFORM refuse_posting(bad.rule, bad.line_no, bad.account_id, bad.dimension_id, bad.name);
  END IF;

  -- Each value of the balancing dimension balances, with a clearing line where it does not yet.
  SELECT * INTO v_balancing FROM balancing_dimensions WHERE tenant_id = v_tenant AND company_id = p_company;
  IF FOUND THEN
    SELECT l.line_no, l.account_id INTO bad FROM unnest(v_lines) l
      WHERE NOT EXISTS (SELECT FROM dimension_values v WHERE v.tenant_id = v_tenant AND v.value_id = ANY (l.value_ids)
                        AND v.dimension_id = v_balancing.dimension_id)
      ORDER BY l.line_no LIMIT 1;
    IF FOUND THEN
      PERFORM refuse_posting('posting_value_required', bad.line_no, bad.account_id, v_balancing.dimension_id);
    END IF;
    SELECT * INTO v_clearing FROM accounts
      WHERE tenant_id = v_tenant AND company_id = p_company AND account_id = v_balancing.clearing_account_id FOR SHARE;
    WITH unbalanced AS (
      SELECT v.value_id, -sum(l.amount) AS amount, row_number() OVER (ORDER BY v.code) AS n
      FROM unnest(v_lines) l JOIN dimension_values v ON v.tenant_id = v_tenant AND v.value_id = ANY (l.value_ids)
        AND v.dimension_id = v_balancing.dimension_id
      GROUP BY v.value_id, v.code HAVING sum(l.amount) <> 0
    )
    SELECT v_lines || coalesce(array_agg(ROW(cardinality(v_lines) + n, v_clearing.account_id, amount, ARRAY[value_id],
        NULL, '', v_currency, amount, amount, true)::posting_line ORDER BY n), '{}')
      INTO v_lines FROM unbalanced;
    IF (v_lines[cardinality(v_lines)]).is_automatic
        AND (NOT v_clearing.is_active OR v_clearing.is_control OR coalesce(v_clearing.currency, v_currency) <> v_currency) THEN
      PERFORM refuse_posting('posting_clearing_account', NULL, v_clearing.account_id);
    END IF;
  END IF;

  SELECT array_agg(ROW(l.line_no, l.account_id, l.amount, l.value_ids, get_dimension_set(l.value_ids), l.note, l.txn_currency,
      l.txn_amount, l.account_amount, l.is_automatic)::posting_line ORDER BY l.line_no)
    INTO v_lines FROM unnest(v_lines) l;
  RETURN write_batch(p_company, p_user, p_key, v_hash, p_date, p_class, p_source_type, p_source_id, p_reference, p_description, NULL, v_lines);
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION reverse_batch(p_company int, p_user int, p_key text, p_batch bigint, p_date date, p_class text,
                              p_source_id text, p_description text) RETURNS bigint
LANGUAGE plpgsql SECURITY DEFINER SET search_path = public, pg_temp AS $$
DECLARE
  v_tenant int := current_tenant_id();
  v_hash   bytea := sha256(convert_to(jsonb_build_array('reverse', p_batch, p_date, p_source_id, p_description)::text, 'UTF8'));
  v_old    gl_batches;
  v_batch  bigint;
  v_lines  posting_line[];
BEGIN
  v_batch := find_posted(p_company, p_key, v_hash);
  IF v_batch IS NOT NULL THEN
    RETURN v_batch;
  END IF;
  -- Two reversals of one batch wait for each other here.
  SELECT * INTO v_old FROM gl_batches WHERE tenant_id = v_tenant AND company_id = p_company AND batch_id = p_batch FOR NO KEY UPDATE;
  IF NOT FOUND THEN
    PERFORM refuse_posting('posting_batch_unknown');
  END IF;
  IF EXISTS (SELECT FROM gl_batches WHERE tenant_id = v_tenant AND company_id = p_company AND reverses_batch_id = p_batch) THEN
    PERFORM refuse_posting('posting_reversed_already');
  END IF;
  IF v_old.reverses_batch_id IS NOT NULL THEN
    PERFORM refuse_posting('posting_reversal_itself');
  END IF;
  IF v_old.batch_class = 'closing' OR p_class IS NULL OR p_class NOT IN ('normal', 'adjustment') THEN
    PERFORM refuse_posting('posting_class');
  END IF;
  IF p_date < v_old.posting_date THEN
    PERFORM refuse_posting('posting_reversal_early');
  END IF;
  SELECT array_agg(ROW(line_no, account_id, -amount, NULL, dimension_set_id, note, txn_currency, -txn_amount,
      -account_amount, is_automatic)::posting_line ORDER BY line_no)
    INTO v_lines FROM gl_entries WHERE tenant_id = v_tenant AND company_id = p_company AND batch_id = p_batch;
  RETURN write_batch(p_company, p_user, p_key, v_hash, p_date, p_class, v_old.source_type, p_source_id, v_old.reference,
                     p_description, p_batch, v_lines);
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION ledger_differences() RETURNS TABLE (company_id int, what text, difference numeric) LANGUAGE sql STABLE AS $$
  SELECT company_id, format('balance of period %s, account %s, dimension set %s, %s', period_id, account_id, dimension_set_id, batch_class),
         greatest(abs(sum(debit)), abs(sum(credit)))
  FROM (
    SELECT company_id, period_id, account_id, dimension_set_id, batch_class, debit, credit FROM gl_balances
    UNION ALL
    SELECT e.company_id, e.period_id, e.account_id, e.dimension_set_id, b.batch_class, -e.debit, -e.credit
    FROM gl_entries e JOIN gl_batches b USING (tenant_id, company_id, batch_id)
  ) x
  GROUP BY company_id, period_id, account_id, dimension_set_id, batch_class HAVING sum(debit) <> 0 OR sum(credit) <> 0
  UNION ALL
  SELECT company_id, format('batch %s', batch_id), sum(amount) FROM gl_entries GROUP BY company_id, batch_id HAVING sum(amount) <> 0
$$;
-- +goose StatementEnd

-- +goose StatementBegin
DO $$ BEGIN ALTER TYPE posting_line DROP ATTRIBUTE sub_account_id; END $$; -- in a block, because sqlc does not know this command
-- +goose StatementEnd
DROP INDEX gl_entries_sub_account_date;
ALTER TABLE gl_entries DROP COLUMN sub_account_id;
DROP TABLE sub_accounts, posting_groups;
DROP FUNCTION check_posting_group, keep_posted_sub_account;
ALTER TABLE accounts DROP CONSTRAINT accounts_account_type_key;

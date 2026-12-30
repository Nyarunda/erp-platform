-- The ledger, its posting service, dimension rules and journals. See specs/features/posting-and-journals.

-- +goose Up

-- What the keys below refer to.
ALTER TABLE companies ADD CONSTRAINT companies_currency_key UNIQUE (tenant_id, company_id, currency);
ALTER TABLE accounts ADD CONSTRAINT accounts_is_group_key UNIQUE (tenant_id, company_id, account_id, is_group);
ALTER TABLE dimension_values ADD CONSTRAINT dimension_values_value_key UNIQUE (tenant_id, dimension_id, value_id);

-- One row for each posting. A reversal is a new batch that names the old one.
CREATE TABLE gl_batches (
  tenant_id         int         NOT NULL,
  company_id        int         NOT NULL,
  batch_id          bigint      GENERATED ALWAYS AS IDENTITY,
  period_id         int         NOT NULL,
  posting_date      date        NOT NULL,
  batch_class       text        NOT NULL CHECK (batch_class IN ('normal', 'adjustment', 'closing')),
  source_type       text        NOT NULL CHECK (source_type <> ''), -- the kind of document, such as journal
  source_id         text        NOT NULL CHECK (source_id <> ''),   -- its number
  reference         text        NOT NULL,
  description       text        NOT NULL,
  currency          text        NOT NULL, -- the company's, which the key then keeps as it is
  idempotency_key   text        NOT NULL,
  request_hash      bytea       NOT NULL,
  reverses_batch_id bigint,
  posted_at         timestamptz NOT NULL DEFAULT clock_timestamp(),
  posted_by         int, -- empty when done by a command on the server
  posted_xid        xid8        NOT NULL DEFAULT pg_current_xact_id(), -- what a report at a moment could see
  PRIMARY KEY (tenant_id, company_id, batch_id),
  CONSTRAINT gl_batches_key UNIQUE (tenant_id, company_id, idempotency_key),
  CONSTRAINT gl_batches_reversed_once UNIQUE (tenant_id, company_id, reverses_batch_id),
  FOREIGN KEY (tenant_id, company_id, period_id) REFERENCES periods,
  CONSTRAINT gl_batches_currency FOREIGN KEY (tenant_id, company_id, currency)
    REFERENCES companies (tenant_id, company_id, currency),
  FOREIGN KEY (tenant_id, company_id, reverses_batch_id) REFERENCES gl_batches,
  FOREIGN KEY (tenant_id, posted_by) REFERENCES users
);
CREATE INDEX gl_batches_source ON gl_batches (tenant_id, company_id, source_type, batch_id);
CREATE INDEX gl_batches_period ON gl_batches (tenant_id, company_id, period_id);

CREATE TABLE gl_entries (
  tenant_id        int            NOT NULL,
  company_id       int            NOT NULL,
  batch_id         bigint         NOT NULL,
  line_no          int            NOT NULL,
  account_id       int            NOT NULL,
  posting_date     date           NOT NULL,
  period_id        int            NOT NULL,
  dimension_set_id bigint         NOT NULL,
  note             text           NOT NULL,
  amount           numeric(20, 4) NOT NULL CHECK (amount <> 0), -- in the company's currency; a debit is positive
  debit            numeric(20, 4) NOT NULL GENERATED ALWAYS AS (greatest(amount, 0)) STORED,
  credit           numeric(20, 4) NOT NULL GENERATED ALWAYS AS (greatest(-amount, 0)) STORED,
  txn_currency     text           NOT NULL,
  txn_amount       numeric(20, 4) NOT NULL,
  account_amount   numeric(20, 4) NOT NULL, -- in the currency of the account
  is_automatic     boolean        NOT NULL, -- added by the posting service to balance a branch
  account_is_group boolean        NOT NULL GENERATED ALWAYS AS (false) STORED,
  PRIMARY KEY (tenant_id, company_id, batch_id, line_no),
  FOREIGN KEY (tenant_id, company_id, batch_id) REFERENCES gl_batches,
  CONSTRAINT gl_entries_account FOREIGN KEY (tenant_id, company_id, account_id, account_is_group)
    REFERENCES accounts (tenant_id, company_id, account_id, is_group),
  FOREIGN KEY (tenant_id, dimension_set_id) REFERENCES dimension_sets
);
CREATE INDEX gl_entries_account_date ON gl_entries (tenant_id, company_id, account_id, posting_date);

-- The totals of the entries. A busy one is spread over up to four rows, so add them up.
CREATE TABLE gl_balances (
  tenant_id        int            NOT NULL,
  company_id       int            NOT NULL,
  period_id        int            NOT NULL,
  account_id       int            NOT NULL,
  dimension_set_id bigint         NOT NULL,
  batch_class      text           NOT NULL,
  slot             smallint       NOT NULL CHECK (slot BETWEEN 0 AND 3),
  debit            numeric(28, 4) NOT NULL,
  credit           numeric(28, 4) NOT NULL,
  PRIMARY KEY (tenant_id, company_id, period_id, account_id, dimension_set_id, batch_class, slot),
  FOREIGN KEY (tenant_id, company_id, period_id) REFERENCES periods,
  FOREIGN KEY (tenant_id, company_id, account_id) REFERENCES accounts,
  FOREIGN KEY (tenant_id, dimension_set_id) REFERENCES dimension_sets
);

-- The last number given to each kind of document that has no number of its own.
CREATE TABLE document_numbers (
  tenant_id   int    NOT NULL,
  company_id  int    NOT NULL,
  source_type text   NOT NULL,
  last_number bigint NOT NULL,
  PRIMARY KEY (tenant_id, company_id, source_type),
  FOREIGN KEY (tenant_id, company_id) REFERENCES companies
);

-- What a line on an account needs for a dimension. A rule on a group counts for the accounts in it,
-- and one without an account for the whole company. The nearest rule wins.
CREATE TABLE dimension_rules (
  tenant_id      int     NOT NULL,
  rule_id        int     GENERATED ALWAYS AS IDENTITY,
  company_id     int     NOT NULL,
  account_id     int,
  dimension_id   int     NOT NULL,
  rule           text    NOT NULL CHECK (rule IN ('required', 'default', 'blocked', 'within', 'optional')),
  value_id       int,
  value_is_group boolean GENERATED ALWAYS AS (CASE WHEN rule = 'default' THEN false END) STORED,
  PRIMARY KEY (tenant_id, rule_id),
  CONSTRAINT dimension_rules_once UNIQUE NULLS NOT DISTINCT (tenant_id, company_id, account_id, dimension_id),
  CONSTRAINT dimension_rules_value CHECK ((rule IN ('default', 'within')) = (value_id IS NOT NULL)),
  FOREIGN KEY (tenant_id, company_id) REFERENCES companies,
  CONSTRAINT dimension_rules_account FOREIGN KEY (tenant_id, company_id, account_id) REFERENCES accounts,
  CONSTRAINT dimension_rules_dimension FOREIGN KEY (tenant_id, dimension_id, company_id) REFERENCES dimension_companies,
  CONSTRAINT dimension_rules_own_value FOREIGN KEY (tenant_id, dimension_id, value_id)
    REFERENCES dimension_values (tenant_id, dimension_id, value_id),
  CONSTRAINT dimension_rules_default FOREIGN KEY (tenant_id, dimension_id, value_id, value_is_group)
    REFERENCES dimension_values (tenant_id, dimension_id, value_id, is_group)
);

-- Every value of this dimension balances by itself. Differences go to the clearing account.
CREATE TABLE balancing_dimensions (
  tenant_id           int     NOT NULL,
  company_id          int     NOT NULL,
  dimension_id        int     NOT NULL,
  clearing_account_id int     NOT NULL,
  account_is_group    boolean NOT NULL GENERATED ALWAYS AS (false) STORED,
  PRIMARY KEY (tenant_id, company_id),
  CONSTRAINT balancing_dimensions_dimension FOREIGN KEY (tenant_id, dimension_id, company_id) REFERENCES dimension_companies,
  CONSTRAINT balancing_dimensions_account FOREIGN KEY (tenant_id, company_id, clearing_account_id, account_is_group)
    REFERENCES accounts (tenant_id, company_id, account_id, is_group)
);

-- The largest total that a journal of the company may have.
CREATE TABLE journal_limits (
  tenant_id  int            NOT NULL,
  company_id int            NOT NULL,
  amount     numeric(20, 4) NOT NULL CHECK (amount > 0),
  PRIMARY KEY (tenant_id, company_id),
  FOREIGN KEY (tenant_id, company_id) REFERENCES companies
);

-- Unfinished journals, as the user typed them. They are not part of the ledger.
CREATE TABLE journal_drafts (
  tenant_id  int         NOT NULL,
  company_id int         NOT NULL,
  draft_id   int         GENERATED ALWAYS AS IDENTITY,
  version    int         NOT NULL DEFAULT 1, -- goes up with each change, to notice two people at work
  content    jsonb       NOT NULL,
  created_by int         NOT NULL,
  saved_by   int         NOT NULL,
  saved_at   timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, company_id, draft_id),
  FOREIGN KEY (tenant_id, company_id) REFERENCES companies,
  FOREIGN KEY (tenant_id, created_by) REFERENCES users,
  FOREIGN KEY (tenant_id, saved_by) REFERENCES users
);

-- Nobody changes a posted row, not even the owner.
-- +goose StatementBegin
CREATE FUNCTION refuse_ledger_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION 'posted ledger rows cannot be changed';
END
$$;
-- +goose StatementEnd
CREATE TRIGGER no_change BEFORE UPDATE OR DELETE OR TRUNCATE ON gl_batches
  FOR EACH STATEMENT EXECUTE FUNCTION refuse_ledger_change();
CREATE TRIGGER no_change BEFORE UPDATE OR DELETE OR TRUNCATE ON gl_entries
  FOR EACH STATEMENT EXECUTE FUNCTION refuse_ledger_change();

-- What an account is stays the same once something is posted to it. A posting locks the account
-- for sharing, so this update waits for it and then sees its entries.
-- +goose StatementBegin
CREATE FUNCTION keep_posted_account() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF EXISTS (SELECT FROM gl_entries WHERE tenant_id = NEW.tenant_id AND company_id = NEW.company_id AND account_id = NEW.account_id) THEN
    RAISE EXCEPTION 'the account has entries' USING ERRCODE = 'check_violation', CONSTRAINT = 'accounts_posted';
  END IF;
  RETURN NULL;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER keep_posted AFTER UPDATE ON accounts FOR EACH ROW
  WHEN ((OLD.category_id, OLD.account_type, OLD.currency, OLD.is_group)
    IS DISTINCT FROM (NEW.category_id, NEW.account_type, NEW.currency, NEW.is_group))
  EXECUTE FUNCTION keep_posted_account();

-- Names the broken rule as a constraint, as refuse_period does, and what broke it in the detail.
-- +goose StatementBegin
CREATE FUNCTION refuse_posting(p_rule text, p_line int DEFAULT NULL, p_account int DEFAULT NULL,
                               p_dimension int DEFAULT NULL, p_subject text DEFAULT NULL) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION 'refused by the rule %', p_rule USING ERRCODE = 'check_violation', CONSTRAINT = p_rule,
    DETAIL = jsonb_strip_nulls(jsonb_build_object(
      'line', p_line::text,
      'account', (SELECT code || ' ' || name FROM accounts WHERE tenant_id = current_tenant_id() AND account_id = p_account),
      'dimension', (SELECT name FROM dimensions WHERE tenant_id = current_tenant_id() AND dimension_id = p_dimension),
      'subject', p_subject))::text;
END
$$;
-- +goose StatementEnd

-- The rule for each dimension on each account: its own, or that of the nearest group above it.
-- +goose StatementBegin
CREATE FUNCTION rules_of_accounts(p_company int, p_accounts int[])
RETURNS TABLE (for_account int, dimension_id int, rule text, value_id int) LANGUAGE sql STABLE AS $$
  WITH RECURSIVE up AS (
    SELECT DISTINCT a AS leaf, a AS place, 0 AS steps FROM unnest(p_accounts) a
    UNION ALL
    -- The last step has no place, which is where the rules for the whole company are.
    SELECT up.leaf, a.parent_id, up.steps + 1 FROM up JOIN accounts a
      ON a.tenant_id = current_tenant_id() AND a.company_id = p_company AND a.account_id = up.place
  )
  SELECT DISTINCT ON (up.leaf, r.dimension_id) up.leaf, r.dimension_id, r.rule, r.value_id
  FROM up JOIN dimension_rules r
    ON r.tenant_id = current_tenant_id() AND r.company_id = p_company AND r.account_id IS NOT DISTINCT FROM up.place
  ORDER BY up.leaf, r.dimension_id, up.steps
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION is_value_within(p_value int, p_top int) RETURNS boolean LANGUAGE sql STABLE AS $$
  WITH RECURSIVE up AS (
    SELECT value_id, parent_id FROM dimension_values WHERE tenant_id = current_tenant_id() AND value_id = p_value
    UNION ALL
    SELECT v.value_id, v.parent_id FROM up JOIN dimension_values v ON v.tenant_id = current_tenant_id() AND v.value_id = up.parent_id
  )
  SELECT EXISTS (SELECT FROM up WHERE value_id = p_top)
$$;
-- +goose StatementEnd

CREATE TYPE posting_line AS (
  line_no        int,
  account_id     int,
  amount         numeric,
  value_ids      int[],
  set_id         bigint,
  note           text,
  txn_currency   text,
  txn_amount     numeric,
  account_amount numeric,
  is_automatic   boolean
);

-- Returns the batch that this request has posted before, or null. Two equal requests at the same
-- moment wait for each other here.
-- +goose StatementBegin
CREATE FUNCTION find_posted(p_company int, p_key text, p_hash bytea) RETURNS bigint LANGUAGE plpgsql AS $$
DECLARE
  v_batch bigint;
  v_hash  bytea;
BEGIN
  IF p_key IS NULL OR length(p_key) NOT BETWEEN 1 AND 200 THEN
    RAISE EXCEPTION 'a posting needs a key of up to 200 characters';
  END IF;
  PERFORM pg_advisory_xact_lock(hashtextextended(format('posting %s %s %s', current_tenant_id(), p_company, p_key), 0));
  SELECT batch_id, request_hash INTO v_batch, v_hash FROM gl_batches
    WHERE tenant_id = current_tenant_id() AND company_id = p_company AND idempotency_key = p_key;
  IF v_hash <> p_hash THEN
    PERFORM refuse_posting('posting_key_used');
  END IF;
  RETURN v_batch;
END
$$;
-- +goose StatementEnd

-- Writes a checked batch, its entries and the period balances. Nothing else writes to them.
-- +goose StatementBegin
CREATE FUNCTION write_batch(p_company int, p_user int, p_key text, p_hash bytea, p_date date, p_class text,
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

-- Posts one balanced batch and returns it. A repeated request returns the batch it made before.
-- Each line is {account, amount, values, note, currency, currencyAmount, accountAmount}. Amounts
-- are text, so that no step on the way can turn them into floating point, and a debit is positive.
-- Without a document number, the next one of that kind of document is given.
-- +goose StatementBegin
CREATE FUNCTION post_batch(p_company int, p_user int, p_key text, p_date date, p_class text, p_source_type text,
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

-- Posts the opposite of a batch and returns the new one. It takes the lines as they were posted, so
-- it also works when an account, a value or a rule has changed since.
-- +goose StatementBegin
CREATE FUNCTION reverse_batch(p_company int, p_user int, p_key text, p_batch bigint, p_date date, p_class text,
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

-- Where the balances differ from the entries, and batches that do not balance. It must return nothing.
-- +goose StatementBegin
CREATE FUNCTION ledger_differences() RETURNS TABLE (company_id int, what text, difference numeric) LANGUAGE sql STABLE AS $$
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

REVOKE EXECUTE ON FUNCTION refuse_ledger_change, keep_posted_account, refuse_posting, rules_of_accounts, is_value_within,
  find_posted, write_batch, post_batch, reverse_batch, ledger_differences FROM PUBLIC;
GRANT EXECUTE ON FUNCTION post_batch, reverse_batch TO erp_app;

-- +goose StatementBegin
DO $$
DECLARE
  t text;
BEGIN
  FOREACH t IN ARRAY ARRAY['gl_batches', 'gl_entries', 'gl_balances', 'document_numbers', 'dimension_rules',
                           'balancing_dimensions', 'journal_limits', 'journal_drafts'] LOOP
    EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
    EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
    EXECUTE format('CREATE POLICY tenant ON %I USING (tenant_id = current_tenant_id())
                    WITH CHECK (tenant_id = current_tenant_id())', t);
  END LOOP;
END
$$;
-- +goose StatementEnd

GRANT SELECT ON gl_batches, gl_entries, gl_balances TO erp_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON dimension_rules, balancing_dimensions, journal_limits, journal_drafts TO erp_app;

-- +goose Down
DROP FUNCTION ledger_differences, reverse_batch, post_batch, write_batch, find_posted, is_value_within, rules_of_accounts, refuse_posting;
DROP TYPE posting_line;
DROP TRIGGER keep_posted ON accounts;
DROP TABLE journal_drafts, journal_limits, balancing_dimensions, dimension_rules, document_numbers, gl_balances, gl_entries, gl_batches;
DROP FUNCTION keep_posted_account, refuse_ledger_change;
ALTER TABLE dimension_values DROP CONSTRAINT dimension_values_value_key;
ALTER TABLE accounts DROP CONSTRAINT accounts_is_group_key;
ALTER TABLE companies DROP CONSTRAINT companies_currency_key;

-- Tax codes, and the rules that choose the accounts and tax of a document. See specs/features/posting-policies.

-- +goose Up

CREATE TABLE tax_codes (
  tenant_id         int     NOT NULL,
  company_id        int     NOT NULL,
  tax_code_id       int     GENERATED ALWAYS AS IDENTITY,
  code              text    NOT NULL CHECK (code ~ '^[A-Z0-9][A-Z0-9.-]{0,19}$'),
  name              text    NOT NULL CHECK (name <> ''),
  kind              text    NOT NULL CHECK (kind IN ('taxed', 'exempt', 'reverse')), -- 0% is taxed too
  output_account_id int, -- tax on sales, and the tax that is owed under reverse charge
  input_account_id  int, -- tax on purchases
  is_active         boolean NOT NULL DEFAULT true,
  account_type      text    NOT NULL GENERATED ALWAYS AS ('tax') STORED,
  PRIMARY KEY (tenant_id, company_id, tax_code_id),
  UNIQUE (tenant_id, company_id, tax_code_id, kind),
  CONSTRAINT tax_codes_code UNIQUE (tenant_id, company_id, code),
  FOREIGN KEY (tenant_id, company_id) REFERENCES companies,
  CONSTRAINT tax_codes_output_account FOREIGN KEY (tenant_id, company_id, output_account_id, account_type)
    REFERENCES accounts (tenant_id, company_id, account_id, account_type),
  CONSTRAINT tax_codes_input_account FOREIGN KEY (tenant_id, company_id, input_account_id, account_type)
    REFERENCES accounts (tenant_id, company_id, account_id, account_type),
  CONSTRAINT tax_codes_accounts CHECK (CASE kind
    WHEN 'exempt' THEN output_account_id IS NULL AND input_account_id IS NULL
    WHEN 'reverse' THEN output_account_id IS NOT NULL AND input_account_id IS NOT NULL
    ELSE output_account_id IS NOT NULL OR input_account_id IS NOT NULL END)
);

-- A rate counts until the next one starts. An exempt code has none.
CREATE TABLE tax_rates (
  tenant_id   int           NOT NULL,
  company_id  int           NOT NULL,
  tax_code_id int           NOT NULL,
  valid_from  date          NOT NULL,
  rate        numeric(7, 4) NOT NULL CHECK (rate BETWEEN 0 AND 100),
  recoverable numeric(7, 4) NOT NULL CHECK (recoverable BETWEEN 0 AND 100), -- how much of the tax on purchases comes back
  PRIMARY KEY (tenant_id, company_id, tax_code_id, valid_from),
  UNIQUE (tenant_id, company_id, tax_code_id, valid_from, rate, recoverable),
  FOREIGN KEY (tenant_id, company_id, tax_code_id) REFERENCES tax_codes ON DELETE CASCADE
);

-- Without a row, tax is rounded on each line.
CREATE TABLE tax_settings (
  tenant_id  int  NOT NULL,
  company_id int  NOT NULL,
  rounding   text NOT NULL CHECK (rounding IN ('line', 'document')),
  PRIMARY KEY (tenant_id, company_id),
  FOREIGN KEY (tenant_id, company_id) REFERENCES companies
);

-- What customers and suppliers, or goods and services, have in common for tax. All companies share them.
CREATE TABLE tax_groups (
  tenant_id    int  NOT NULL REFERENCES tenants,
  tax_group_id int  GENERATED ALWAYS AS IDENTITY,
  kind         text NOT NULL CHECK (kind IN ('party', 'item')),
  code         text NOT NULL CHECK (code ~ '^[A-Z0-9][A-Z0-9.-]{0,19}$'),
  name         text NOT NULL CHECK (name <> ''),
  PRIMARY KEY (tenant_id, tax_group_id),
  UNIQUE (tenant_id, tax_group_id, kind),
  CONSTRAINT tax_groups_code UNIQUE (tenant_id, kind, code)
);
ALTER TABLE sub_accounts
  ADD COLUMN tax_group_id int,
  ADD COLUMN tax_group_kind text NOT NULL GENERATED ALWAYS AS ('party') STORED,
  ADD CONSTRAINT sub_accounts_tax_group FOREIGN KEY (tenant_id, tax_group_id, tax_group_kind)
    REFERENCES tax_groups (tenant_id, tax_group_id, kind);

-- Categories of goods and services. Accounts follow from them through the rules below.
CREATE TABLE item_categories (
  tenant_id        int  NOT NULL REFERENCES tenants,
  item_category_id int  GENERATED ALWAYS AS IDENTITY,
  code             text NOT NULL CHECK (code ~ '^[A-Z0-9][A-Z0-9.-]{0,19}$'),
  name             text NOT NULL CHECK (name <> ''),
  tax_group_id     int,
  tax_group_kind   text NOT NULL GENERATED ALWAYS AS ('item') STORED,
  PRIMARY KEY (tenant_id, item_category_id),
  CONSTRAINT item_categories_code UNIQUE (tenant_id, code),
  CONSTRAINT item_categories_tax_group FOREIGN KEY (tenant_id, tax_group_id, tax_group_kind)
    REFERENCES tax_groups (tenant_id, tax_group_id, kind)
);

-- Which tax code counts. An empty group fits all, and an empty code means no tax.
CREATE TABLE tax_rules (
  tenant_id      int      NOT NULL,
  company_id     int      NOT NULL,
  rule_id        int      GENERATED ALWAYS AS IDENTITY,
  side           text     NOT NULL CHECK (side IN ('sales', 'purchases')),
  party_group_id int,
  item_group_id  int,
  priority       smallint NOT NULL DEFAULT 0 CHECK (priority BETWEEN 0 AND 99),
  tax_code_id    int,
  party_kind     text     NOT NULL GENERATED ALWAYS AS ('party') STORED,
  item_kind      text     NOT NULL GENERATED ALWAYS AS ('item') STORED,
  PRIMARY KEY (tenant_id, company_id, rule_id),
  CONSTRAINT tax_rules_once UNIQUE NULLS NOT DISTINCT (tenant_id, company_id, side, party_group_id, item_group_id, priority),
  FOREIGN KEY (tenant_id, company_id) REFERENCES companies,
  CONSTRAINT tax_rules_party_group FOREIGN KEY (tenant_id, party_group_id, party_kind) REFERENCES tax_groups (tenant_id, tax_group_id, kind),
  CONSTRAINT tax_rules_item_group FOREIGN KEY (tenant_id, item_group_id, item_kind) REFERENCES tax_groups (tenant_id, tax_group_id, kind),
  CONSTRAINT tax_rules_code FOREIGN KEY (tenant_id, company_id, tax_code_id) REFERENCES tax_codes
);

-- Which account a line of a document posts to. The program knows the roles and documents.
CREATE TABLE account_rules (
  tenant_id        int      NOT NULL,
  company_id       int      NOT NULL,
  rule_id          int      GENERATED ALWAYS AS IDENTITY,
  role             text     NOT NULL CHECK (role <> ''), -- such as income
  document         text     CHECK (document <> ''),      -- such as sales_invoice
  group_id         int,
  item_category_id int,
  value_id         int, -- with everything inside it
  priority         smallint NOT NULL DEFAULT 0 CHECK (priority BETWEEN 0 AND 99),
  account_id       int      NOT NULL,
  account_is_group boolean  NOT NULL GENERATED ALWAYS AS (false) STORED,
  PRIMARY KEY (tenant_id, company_id, rule_id),
  CONSTRAINT account_rules_once UNIQUE NULLS NOT DISTINCT (tenant_id, company_id, role, document, group_id, item_category_id, value_id, priority),
  FOREIGN KEY (tenant_id, company_id) REFERENCES companies,
  CONSTRAINT account_rules_group FOREIGN KEY (tenant_id, company_id, group_id) REFERENCES posting_groups,
  CONSTRAINT account_rules_category FOREIGN KEY (tenant_id, item_category_id) REFERENCES item_categories,
  CONSTRAINT account_rules_value FOREIGN KEY (tenant_id, value_id) REFERENCES dimension_values,
  CONSTRAINT account_rules_account FOREIGN KEY (tenant_id, company_id, account_id, account_is_group)
    REFERENCES accounts (tenant_id, company_id, account_id, is_group)
);

-- A rule can count for one kind of document only.
ALTER TABLE dimension_rules
  ADD COLUMN document text CHECK (document <> ''),
  DROP CONSTRAINT dimension_rules_once,
  ADD CONSTRAINT dimension_rules_once UNIQUE NULLS NOT DISTINCT (tenant_id, company_id, account_id, dimension_id, document);

-- The tax of posted lines, for the return. Only the posting service writes it. Amounts have the sign of
-- the ledger. The keys to the code and rate include what must stay as it was when it was posted.
CREATE TABLE tax_entries (
  tenant_id       int            NOT NULL,
  company_id      int            NOT NULL,
  batch_id        bigint         NOT NULL,
  entry_no        int            NOT NULL,
  line_no         int            NOT NULL, -- the line that is taxed
  tax_line_no     int,                     -- the line that holds the amount; empty when that is nil
  tax_code_id     int            NOT NULL,
  kind            text           NOT NULL,
  direction       text           NOT NULL CHECK (direction IN ('output', 'input')),
  tax_date        date           NOT NULL,
  valid_from      date,
  rate            numeric(7, 4),
  recoverable     numeric(7, 4),
  base            numeric(20, 4) NOT NULL,
  amount          numeric(20, 4) NOT NULL, -- on the tax account
  not_recoverable numeric(20, 4) NOT NULL, -- part of the taxed line itself
  PRIMARY KEY (tenant_id, company_id, batch_id, entry_no),
  CHECK ((kind = 'exempt') = (valid_from IS NULL) AND (valid_from IS NULL) = (rate IS NULL) AND (rate IS NULL) = (recoverable IS NULL)),
  CHECK ((amount = 0) = (tax_line_no IS NULL)),
  FOREIGN KEY (tenant_id, company_id, batch_id, line_no) REFERENCES gl_entries,
  FOREIGN KEY (tenant_id, company_id, batch_id, tax_line_no) REFERENCES gl_entries,
  CONSTRAINT tax_entries_code FOREIGN KEY (tenant_id, company_id, tax_code_id, kind)
    REFERENCES tax_codes (tenant_id, company_id, tax_code_id, kind),
  CONSTRAINT tax_entries_rate FOREIGN KEY (tenant_id, company_id, tax_code_id, valid_from, rate, recoverable)
    REFERENCES tax_rates (tenant_id, company_id, tax_code_id, valid_from, rate, recoverable)
);
CREATE INDEX tax_entries_code_date ON tax_entries (tenant_id, company_id, tax_code_id, tax_date);
CREATE UNIQUE INDEX tax_entries_tax_line ON tax_entries (tenant_id, company_id, batch_id, tax_line_no);
CREATE TRIGGER no_change BEFORE UPDATE OR DELETE OR TRUNCATE ON tax_entries
  FOR EACH STATEMENT EXECUTE FUNCTION refuse_ledger_change();

-- +goose StatementBegin
DO $$
DECLARE
  t text;
BEGIN
  FOREACH t IN ARRAY ARRAY['tax_codes', 'tax_rates', 'tax_settings', 'tax_groups', 'item_categories', 'tax_rules', 'account_rules', 'tax_entries'] LOOP
    EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
    EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
    EXECUTE format('CREATE POLICY tenant ON %I USING (tenant_id = current_tenant_id())
                    WITH CHECK (tenant_id = current_tenant_id())', t);
  END LOOP;
END
$$;
-- +goose StatementEnd
GRANT SELECT, INSERT, UPDATE, DELETE ON tax_codes, tax_rates, tax_settings, tax_groups, item_categories, tax_rules, account_rules TO erp_app;
GRANT SELECT ON tax_entries TO erp_app;

-- Records the tax of a batch, and refuses it when it does not follow from the setup or differs from the ledger.
-- +goose StatementBegin
CREATE FUNCTION write_taxes(p_company int, p_batch bigint, p_date date, p_lines jsonb) RETURNS void
LANGUAGE plpgsql AS $$
DECLARE
  v_tenant int := current_tenant_id();
  bad      record;
BEGIN
  WITH given AS (
    SELECT n::int AS line_no, row_number() OVER (ORDER BY n, m)::int AS entry_no, (t->>'line')::int AS tax_line_no,
      (t->>'code')::int AS code, t->>'direction' AS direction, coalesce((t->>'taxDate')::date, p_date) AS tax_date,
      (t->>'validFrom')::date AS valid_from, (t->>'base')::numeric AS base, (t->>'amount')::numeric AS amount,
      (t->>'notRecoverable')::numeric AS lost
    FROM jsonb_array_elements(p_lines) WITH ORDINALITY AS x (j, n)
    CROSS JOIN jsonb_array_elements(coalesce(j->'taxes', '[]')) WITH ORDINALITY AS y (t, m)
  ), checked AS (
    SELECT g.*, c.kind, r.rate, r.recoverable, c.tax_code_id IS NOT NULL AND c.is_active
      -- The rate is the last one that started by the tax date.
      AND g.valid_from IS NOT DISTINCT FROM r.valid_from AND (c.kind = 'exempt') = (r.valid_from IS NULL)
      AND coalesce(e.amount, 0) = g.amount
      -- The taxed line holds the base and the lost part. Under reverse charge that is the side of the purchase.
      AND (s.amount = g.base + g.lost OR (c.kind = 'reverse' AND g.direction = 'output' AND g.lost = 0))
      AND (g.tax_line_no IS NULL OR (e.sub_account_id IS NULL AND NOT e.is_automatic
        AND e.account_id = CASE g.direction WHEN 'output' THEN c.output_account_id ELSE c.input_account_id END))
      -- Rounding can move an amount a little, but it cannot be another rate.
      AND abs(g.amount + g.lost - g.base * coalesce(r.rate, 0) / 100) <= 1
      AND abs(g.lost - CASE g.direction WHEN 'input' THEN (g.amount + g.lost) * (100 - coalesce(r.recoverable, 100)) / 100 ELSE 0 END) <= 1
      AS fits
    FROM given g
    LEFT JOIN tax_codes c ON c.tenant_id = v_tenant AND c.company_id = p_company AND c.tax_code_id = g.code
    LEFT JOIN LATERAL (SELECT * FROM tax_rates o WHERE o.tenant_id = v_tenant AND o.company_id = p_company
      AND o.tax_code_id = c.tax_code_id AND o.valid_from <= g.tax_date ORDER BY o.valid_from DESC LIMIT 1) r ON c.kind <> 'exempt'
    LEFT JOIN gl_entries e ON e.tenant_id = v_tenant AND e.company_id = p_company AND e.batch_id = p_batch AND e.line_no = g.tax_line_no
    JOIN gl_entries s ON s.tenant_id = v_tenant AND s.company_id = p_company AND s.batch_id = p_batch AND s.line_no = g.line_no
  ), written AS (
    INSERT INTO tax_entries (tenant_id, company_id, batch_id, entry_no, line_no, tax_line_no, tax_code_id, kind, direction,
                             tax_date, valid_from, rate, recoverable, base, amount, not_recoverable)
      SELECT v_tenant, p_company, p_batch, entry_no, line_no, tax_line_no, code, kind, direction,
             tax_date, valid_from, rate, recoverable, base, amount, lost FROM checked WHERE fits
  )
  SELECT line_no INTO bad FROM checked WHERE fits IS NOT TRUE ORDER BY line_no LIMIT 1;
  IF FOUND THEN
    PERFORM refuse_posting('posting_tax', bad.line_no);
  END IF;
END
$$;
-- +goose StatementEnd

-- The rule for each dimension on each account: its own, or that of the nearest group above it. In the
-- same place, a rule for this kind of document wins over one for all documents.
DROP FUNCTION rules_of_accounts(int, int[]);
-- +goose StatementBegin
CREATE FUNCTION rules_of_accounts(p_company int, p_accounts int[], p_document text)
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
    AND (r.document IS NULL OR r.document = p_document)
  ORDER BY up.leaf, r.dimension_id, up.steps, r.document NULLS LAST
$$;
-- +goose StatementEnd

-- As before, with the taxes of each line. A line can also have taxes: [{code, direction, line, taxDate, validFrom, base,
-- amount, notRecoverable}], where line is the line that holds the amount.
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
  v_taxes     int[]; -- the lines that hold tax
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

  -- Dimension values, after filling in the defaults. A tax line comes with those of the line it is for,
  -- and leaves out what its own account does not take.
  SELECT array_agg((t->>'line')::int) INTO v_taxes
    FROM jsonb_array_elements(p_lines) j CROSS JOIN jsonb_array_elements(coalesce(j->'taxes', '[]')) t WHERE t->>'line' IS NOT NULL;
  SELECT array_agg(ROW(l.line_no, l.account_id, l.amount, CASE WHEN l.line_no = ANY (v_taxes) THEN ARRAY(
      SELECT v FROM unnest(l.value_ids) v WHERE NOT EXISTS (SELECT FROM dimension_values d
        JOIN rules_of_accounts(p_company, ARRAY[l.account_id], p_source_type) r USING (dimension_id)
        WHERE d.tenant_id = v_tenant AND d.value_id = v AND r.rule = 'blocked')) ELSE l.value_ids END,
      NULL, l.note, l.txn_currency, l.txn_amount, l.account_amount, false, l.sub_account_id)::posting_line ORDER BY l.line_no)
    INTO v_lines FROM unnest(v_lines) l;
  SELECT array_agg(ROW(l.line_no, l.account_id, l.amount, l.value_ids || ARRAY(
      SELECT r.value_id FROM rules_of_accounts(p_company, ARRAY[l.account_id], p_source_type) r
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
    INTO bad FROM unnest(v_lines) l CROSS JOIN LATERAL rules_of_accounts(p_company, ARRAY[l.account_id], p_source_type) r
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
  v_batch := write_batch(p_company, p_user, p_key, v_hash, p_date, p_class, p_source_type, p_source_id, p_reference, p_description, NULL, v_lines);
  PERFORM write_taxes(p_company, v_batch, p_date, p_lines);
  RETURN v_batch;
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
  v_batch := write_batch(p_company, p_user, p_key, v_hash, p_date, p_class, v_old.source_type, p_source_id, v_old.reference,
                         p_description, p_batch, v_lines);
  -- The opposite tax belongs to the tax period of the reversal, because the first one may be on a filed return.
  INSERT INTO tax_entries (tenant_id, company_id, batch_id, entry_no, line_no, tax_line_no, tax_code_id, kind, direction,
                           tax_date, valid_from, rate, recoverable, base, amount, not_recoverable)
    SELECT tenant_id, company_id, v_batch, entry_no, line_no, tax_line_no, tax_code_id, kind, direction,
           p_date, valid_from, rate, recoverable, -base, -amount, -not_recoverable
    FROM tax_entries WHERE tenant_id = v_tenant AND company_id = p_company AND batch_id = p_batch;
  RETURN v_batch;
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
  UNION ALL
  SELECT t.company_id, format('tax of batch %s, line %s', t.batch_id, t.line_no), t.amount - coalesce(e.amount, 0)
    FROM tax_entries t LEFT JOIN gl_entries e ON e.tenant_id = t.tenant_id AND e.company_id = t.company_id
      AND e.batch_id = t.batch_id AND e.line_no = t.tax_line_no
    WHERE t.amount <> coalesce(e.amount, 0)
$$;
-- +goose StatementEnd
REVOKE EXECUTE ON FUNCTION rules_of_accounts, write_taxes FROM PUBLIC;

-- +goose Down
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
DROP FUNCTION rules_of_accounts(int, int[], text);
-- A rule for one kind of document would become a rule for all, so it is taken away.
ALTER TABLE dimension_rules NO FORCE ROW LEVEL SECURITY; -- or the owner would see no rows
DELETE FROM dimension_rules WHERE document IS NOT NULL;
ALTER TABLE dimension_rules FORCE ROW LEVEL SECURITY;
ALTER TABLE dimension_rules
  DROP CONSTRAINT dimension_rules_once,
  DROP COLUMN document,
  ADD CONSTRAINT dimension_rules_once UNIQUE NULLS NOT DISTINCT (tenant_id, company_id, account_id, dimension_id);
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
REVOKE EXECUTE ON FUNCTION rules_of_accounts FROM PUBLIC;
DROP TABLE tax_entries;
DROP FUNCTION write_taxes;
ALTER TABLE sub_accounts DROP COLUMN tax_group_id, DROP COLUMN tax_group_kind;
DROP TABLE account_rules, tax_rules, item_categories, tax_groups, tax_settings, tax_rates, tax_codes;

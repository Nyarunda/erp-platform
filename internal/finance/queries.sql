-- Row security limits every query to the tenant of the transaction.

-- name: ListCategories :many
SELECT category_id, code, name, parent_id, kind, cash_flow_class, ifrs18_class FROM account_categories ORDER BY code;

-- name: AddCategory :exec
INSERT INTO account_categories (tenant_id, code, name, parent_id, kind, cash_flow_class, ifrs18_class)
VALUES (current_tenant_id(), @code, @name, @parent_id, @kind, @cash_flow_class, @ifrs18_class);

-- name: UpdateCategory :execrows
UPDATE account_categories SET code = @code, name = @name, parent_id = @parent_id, kind = @kind,
  cash_flow_class = @cash_flow_class, ifrs18_class = @ifrs18_class
WHERE category_id = @category_id;

-- name: DeleteCategory :one
DELETE FROM account_categories WHERE category_id = @category_id RETURNING code, name;

-- name: ListAccounts :many
SELECT account_id, code, name, parent_id, is_group, category_id, account_type, currency, is_active, is_control,
  coalesce((SELECT g.sub_type FROM posting_groups g WHERE g.tenant_id = a.tenant_id AND g.company_id = a.company_id
            AND g.account_id = a.account_id LIMIT 1), '')::text AS kept_for
FROM accounts a WHERE a.company_id = @company_id ORDER BY a.code;

-- name: AddAccount :execrows
-- Adds nothing when the category does not exist.
INSERT INTO accounts (tenant_id, company_id, code, name, parent_id, is_group, category_id, kind, account_type, currency, is_active)
SELECT c.tenant_id, @company_id, @code, @name, sqlc.narg(parent_id), @is_group, c.category_id, c.kind, @account_type, sqlc.narg(currency), @is_active
FROM account_categories c WHERE c.category_id = @category_id;

-- name: UpdateAccount :execrows
UPDATE accounts a SET code = @code, name = @name, parent_id = @parent_id, is_group = @is_group,
  category_id = c.category_id, kind = c.kind, account_type = @account_type, currency = @currency, is_active = @is_active
FROM account_categories c
WHERE a.company_id = @company_id AND a.account_id = @account_id
  AND c.tenant_id = a.tenant_id AND c.category_id = @category_id;

-- name: DeleteAccount :one
DELETE FROM accounts WHERE company_id = @company_id AND account_id = @account_id RETURNING code, name;

-- name: GetCompanyCode :one
SELECT code FROM companies WHERE company_id = @company_id;

-- name: ListDimensions :many
SELECT d.dimension_id, d.code, d.name, d.column_no,
  ARRAY(SELECT c.company_id FROM dimension_companies c
        WHERE c.tenant_id = d.tenant_id AND c.dimension_id = d.dimension_id ORDER BY 1)::int[] AS company_ids
FROM dimensions d ORDER BY d.column_no, d.code;

-- name: AddDimension :one
INSERT INTO dimensions (tenant_id, code, name, column_no) VALUES (current_tenant_id(), @code, @name, @column_no) RETURNING dimension_id;

-- name: UpdateDimension :execrows
UPDATE dimensions SET code = @code, name = @name, column_no = @column_no WHERE dimension_id = @dimension_id;

-- name: DeleteDimension :one
DELETE FROM dimensions WHERE dimension_id = @dimension_id RETURNING code, name;

-- name: DeleteDimensionCompanies :exec
DELETE FROM dimension_companies WHERE dimension_id = @dimension_id AND company_id <> ALL (@keep::int[]);

-- name: AddDimensionCompanies :exec
INSERT INTO dimension_companies (tenant_id, dimension_id, company_id)
SELECT DISTINCT current_tenant_id(), @dimension_id::int, unnest(@company_ids::int[]) ON CONFLICT DO NOTHING;

-- name: ListCompanyCodes :many
SELECT code FROM companies WHERE company_id = ANY (@company_ids::int[]) ORDER BY code;

-- name: ListValues :many
SELECT value_id, dimension_id, code, name, parent_id, is_group, is_active FROM dimension_values ORDER BY code;

-- name: AddValue :exec
INSERT INTO dimension_values (tenant_id, dimension_id, code, name, parent_id, is_group, is_active)
VALUES (current_tenant_id(), @dimension_id, @code, @name, @parent_id, @is_group, @is_active);

-- name: UpdateValue :exec
UPDATE dimension_values SET code = @code, name = @name, parent_id = @parent_id, is_group = @is_group, is_active = @is_active
WHERE value_id = @value_id;

-- name: DeleteValue :one
DELETE FROM dimension_values WHERE value_id = @value_id RETURNING code, name;

-- name: ListCombinations :many
SELECT combination_id, first_dimension_id, first_value_id, second_dimension_id, second_value_id FROM dimension_combinations ORDER BY combination_id;

-- name: AddCombination :exec
INSERT INTO dimension_combinations (tenant_id, first_dimension_id, first_value_id, second_dimension_id, second_value_id)
VALUES (current_tenant_id(), @first_dimension_id, @first_value_id, @second_dimension_id, @second_value_id);

-- name: DeleteCombination :one
DELETE FROM dimension_combinations WHERE combination_id = @combination_id
RETURNING first_dimension_id, first_value_id, second_dimension_id, second_value_id;

-- name: ListYears :many
SELECT year_id, to_char(starts, 'YYYY-MM-DD') AS starts, to_char(ends, 'YYYY-MM-DD') AS ends
FROM fiscal_years WHERE company_id = @company_id ORDER BY fiscal_years.starts;

-- name: ListPeriods :many
SELECT period_id, year_id, period_no, to_char(starts, 'YYYY-MM-DD') AS starts, to_char(ends, 'YYYY-MM-DD') AS ends, status
FROM periods WHERE company_id = @company_id ORDER BY periods.starts;

-- name: AddYear :exec
SELECT add_fiscal_year(@company_id, to_date(@starts::text, 'YYYY-MM-DD'), @months);

-- name: RemoveYear :exec
SELECT remove_fiscal_year(@company_id, @year_id);

-- name: SetPeriodStatus :exec
SELECT set_period_status(@company_id, @period_id, @status, @reason);

-- name: LimitPosting :exec
-- A posting that hangs would hold up the closing of its period.
SELECT set_config('lock_timeout', '10s', true), set_config('statement_timeout', '20s', true),
  set_config('idle_in_transaction_session_timeout', '20s', true);

-- name: FindPeriod :one
SELECT status FROM periods
WHERE company_id = @company_id AND to_date(@day::text, 'YYYY-MM-DD') BETWEEN periods.starts AND periods.ends;

-- name: PostJournal :one
SELECT post_batch(@company_id, @user_id, @key, to_date(@day::text, 'YYYY-MM-DD'), @class, 'journal', NULL, @reference, @description, @lines)::bigint;

-- name: ReverseJournal :one
SELECT reverse_batch(@company_id, @user_id, @key, @batch_id, to_date(@day::text, 'YYYY-MM-DD'), @class, NULL, @description)::bigint;

-- name: ListJournals :many
-- Shows a journal when at least one line is within the user's reach, and adds up only those lines.
-- Lines that were added automatically are left out of the total, so that it is what the user typed.
SELECT b.batch_id, b.source_id, to_char(b.posting_date, 'YYYY-MM-DD') AS day, b.batch_class, b.reference, b.description,
  b.posted_at, u.name AS posted_by, old.batch_id AS reverses_id, old.source_id AS reverses_number,
  new.batch_id AS reversed_by_id, new.source_id AS reversed_by_number, lines.total::numeric AS total, lines.every_line::boolean AS every_line
FROM gl_batches b
CROSS JOIN LATERAL (
  SELECT coalesce(sum(e.debit) FILTER (WHERE r.within_reach AND NOT e.is_automatic), 0) AS total, bool_and(r.within_reach) AS every_line, bool_or(r.within_reach) AS any_line
  FROM gl_entries e CROSS JOIN LATERAL (SELECT @everything::boolean OR EXISTS (SELECT FROM dimension_set_entries s
    WHERE s.tenant_id = e.tenant_id AND s.dimension_set_id = e.dimension_set_id AND s.value_id = ANY (@reach::int[])) AS within_reach) r
  WHERE e.tenant_id = b.tenant_id AND e.company_id = b.company_id AND e.batch_id = b.batch_id
) lines
LEFT JOIN users u ON u.tenant_id = b.tenant_id AND u.user_id = b.posted_by
LEFT JOIN gl_batches old ON old.tenant_id = b.tenant_id AND old.company_id = b.company_id AND old.batch_id = b.reverses_batch_id
LEFT JOIN gl_batches new ON new.tenant_id = b.tenant_id AND new.company_id = b.company_id AND new.reverses_batch_id = b.batch_id
WHERE b.company_id = @company_id AND b.source_type = 'journal' AND lines.any_line
  AND (sqlc.narg(only)::bigint IS NULL OR b.batch_id = sqlc.narg(only))
  AND (sqlc.narg(before)::bigint IS NULL OR b.batch_id < sqlc.narg(before))
ORDER BY b.batch_id DESC LIMIT @max_rows;

-- name: ListEntries :many
SELECT e.line_no, e.account_id, a.code, a.name, e.note, e.debit, e.credit, e.txn_currency, e.txn_amount, e.account_amount, e.is_automatic,
  e.sub_account_id, coalesce(u.sub_type, '')::text AS sub_type, coalesce(u.code, '')::text AS sub_code, coalesce(u.name, '')::text AS sub_name,
  ARRAY(SELECT s.value_id FROM dimension_set_entries s
        WHERE s.tenant_id = e.tenant_id AND s.dimension_set_id = e.dimension_set_id ORDER BY s.dimension_id)::int[] AS value_ids
FROM gl_entries e JOIN accounts a USING (tenant_id, company_id, account_id)
LEFT JOIN sub_accounts u USING (tenant_id, company_id, sub_account_id)
WHERE e.company_id = @company_id AND e.batch_id = @batch_id ORDER BY e.line_no;

-- name: ListValuesByID :many
SELECT v.value_id, d.name AS dimension, d.column_no, v.code, v.name FROM dimension_values v JOIN dimensions d USING (tenant_id, dimension_id)
WHERE v.value_id = ANY (@value_ids::int[]) ORDER BY d.column_no, d.code;

-- name: ListDrafts :many
SELECT d.draft_id, d.version, d.journal_batch_id, d.content, d.saved_at, u.name AS saved_by, d.created_by AS created_by_id, d.saved_by AS saved_by_id
FROM journal_drafts d JOIN users u ON u.tenant_id = d.tenant_id AND u.user_id = d.saved_by
WHERE d.company_id = @company_id AND (@everything::boolean OR d.created_by = @user_id)
  AND (sqlc.narg(only)::int IS NULL OR d.draft_id = sqlc.narg(only))
ORDER BY d.draft_id DESC;

-- name: AddDraft :one
INSERT INTO journal_drafts (tenant_id, company_id, journal_batch_id, content, created_by, saved_by)
VALUES (current_tenant_id(), @company_id, @journal_batch_id, @content, @user_id, @user_id) RETURNING draft_id, version;

-- name: UpdateDraft :execrows
UPDATE journal_drafts SET journal_batch_id = @journal_batch_id, content = @content, saved_by = @user_id, saved_at = now(), version = version + 1
WHERE company_id = @company_id AND draft_id = @draft_id AND version = @version AND (@everything::boolean OR created_by = @user_id);

-- name: DeleteDraft :execrows
DELETE FROM journal_drafts
WHERE company_id = @company_id AND draft_id = @draft_id AND (@everything::boolean OR created_by = @user_id)
  AND (sqlc.narg(version)::int IS NULL OR version = sqlc.narg(version));

-- name: LockJournalBatch :one
-- Keeps the batch as it is until this change is saved, so that the count of its drafts is right.
SELECT journal_batch_id FROM journal_batches WHERE company_id = @company_id AND journal_batch_id = @journal_batch_id FOR UPDATE;

-- name: CountDraftsInBatch :one
SELECT count(*) FROM journal_drafts WHERE company_id = @company_id AND journal_batch_id = @journal_batch_id;

-- name: ListJournalBatches :many
SELECT journal_batch_id, name FROM journal_batches WHERE company_id = @company_id ORDER BY lower(name);

-- name: AddJournalBatch :one
INSERT INTO journal_batches (tenant_id, company_id, name, created_by)
VALUES (current_tenant_id(), @company_id, @name, @user_id) RETURNING journal_batch_id;

-- name: UpdateJournalBatch :execrows
UPDATE journal_batches SET name = @name WHERE company_id = @company_id AND journal_batch_id = @journal_batch_id;

-- name: DeleteJournalBatch :one
DELETE FROM journal_batches WHERE company_id = @company_id AND journal_batch_id = @journal_batch_id RETURNING name;

-- name: ListJournalTemplates :many
SELECT template_id, name, content FROM journal_templates WHERE company_id = @company_id ORDER BY lower(name);

-- name: AddJournalTemplate :one
INSERT INTO journal_templates (tenant_id, company_id, name, content)
VALUES (current_tenant_id(), @company_id, @name, @content) RETURNING template_id;

-- name: UpdateJournalTemplate :execrows
UPDATE journal_templates SET name = @name, content = @content WHERE company_id = @company_id AND template_id = @template_id;

-- name: DeleteJournalTemplate :one
DELETE FROM journal_templates WHERE company_id = @company_id AND template_id = @template_id RETURNING name;

-- name: FindOwnPosting :one
-- What an earlier request of this user with this key has posted.
SELECT batch_id, source_id FROM gl_batches WHERE company_id = @company_id AND idempotency_key = @key AND posted_by = @user_id::int;

-- name: HasPostings :one
SELECT EXISTS (SELECT FROM gl_batches WHERE company_id = @company_id)::boolean;

-- name: IsPostedNow :one
-- Whether this transaction has made the batch, and not an earlier request.
SELECT (posted_xid = pg_current_xact_id())::boolean FROM gl_batches WHERE company_id = @company_id AND batch_id = @batch_id;

-- name: ListDimensionRules :many
SELECT rule_id, account_id, dimension_id, rule, value_id, document FROM dimension_rules WHERE company_id = @company_id ORDER BY rule_id;

-- name: AddDimensionRule :exec
INSERT INTO dimension_rules (tenant_id, company_id, account_id, dimension_id, rule, value_id, document)
VALUES (current_tenant_id(), @company_id, @account_id, @dimension_id, @rule, @value_id, @document);

-- name: UpdateDimensionRule :execrows
UPDATE dimension_rules SET account_id = @account_id, dimension_id = @dimension_id, rule = @rule, value_id = @value_id, document = @document
WHERE company_id = @company_id AND rule_id = @rule_id;

-- name: DeleteDimensionRule :one
DELETE FROM dimension_rules WHERE company_id = @company_id AND rule_id = @rule_id RETURNING account_id, dimension_id;

-- name: GetBalancing :one
SELECT dimension_id, clearing_account_id FROM balancing_dimensions WHERE company_id = @company_id;

-- name: SetBalancing :exec
INSERT INTO balancing_dimensions (tenant_id, company_id, dimension_id, clearing_account_id)
VALUES (current_tenant_id(), @company_id, @dimension_id, @clearing_account_id)
ON CONFLICT (tenant_id, company_id) DO UPDATE SET dimension_id = excluded.dimension_id, clearing_account_id = excluded.clearing_account_id;

-- name: DeleteBalancing :exec
DELETE FROM balancing_dimensions WHERE company_id = @company_id;

-- name: GetJournalLimit :one
SELECT amount FROM journal_limits WHERE company_id = @company_id;

-- name: SetJournalLimit :exec
INSERT INTO journal_limits (tenant_id, company_id, amount) VALUES (current_tenant_id(), @company_id, @amount)
ON CONFLICT (tenant_id, company_id) DO UPDATE SET amount = excluded.amount;

-- name: DeleteJournalLimit :exec
DELETE FROM journal_limits WHERE company_id = @company_id;

-- name: GetTimeZone :one
SELECT time_zone FROM date_limits WHERE company_id = @company_id;

-- name: IsTimeZone :one
SELECT is_time_zone(@name);

-- name: SetTimeZone :exec
INSERT INTO date_limits (tenant_id, company_id, time_zone) VALUES (current_tenant_id(), @company_id, @time_zone)
ON CONFLICT (tenant_id, company_id) DO UPDATE SET time_zone = excluded.time_zone;

-- name: DeleteTimeZone :exec
DELETE FROM date_limits WHERE company_id = @company_id;

-- name: FindReference :one
-- The latest journal with this reference that still counts, if a line of it is within the user's reach.
SELECT b.batch_id, b.source_id, to_char(b.posting_date, 'YYYY-MM-DD') AS day FROM gl_batches b
WHERE b.company_id = @company_id AND b.source_type = 'journal' AND b.reference <> '' AND lower(b.reference) = lower(@reference)
  AND b.reverses_batch_id IS NULL
  AND NOT EXISTS (SELECT FROM gl_batches r WHERE r.tenant_id = b.tenant_id AND r.company_id = b.company_id AND r.reverses_batch_id = b.batch_id)
  AND (@everything::boolean OR EXISTS (SELECT FROM gl_entries e JOIN dimension_set_entries s USING (tenant_id, dimension_set_id)
    WHERE e.tenant_id = b.tenant_id AND e.company_id = b.company_id AND e.batch_id = b.batch_id AND s.value_id = ANY (@reach::int[])))
ORDER BY b.batch_id DESC LIMIT 1;

-- name: GetJournalNumber :one
SELECT source_id FROM gl_batches WHERE company_id = @company_id AND batch_id = @batch_id;

-- name: ListLedgerDifferences :many
-- For the owner role only.
SELECT c.code, d.what::text AS what, d.difference::numeric AS difference
FROM ledger_differences() d JOIN companies c USING (company_id) ORDER BY c.code, d.what LIMIT 100;

-- name: ListTrialBalance :many
-- Adds up whole periods. reach is what the user may see. chosen has values of a number of dimensions,
-- and a set must have one of each. without is a dimension that a set must not have. every_set says that
-- nothing limits it, and then the list of sets is not needed.
WITH sets AS MATERIALIZED (
  SELECT d.dimension_set_id FROM dimension_sets d
  WHERE (@everything::boolean OR EXISTS (SELECT FROM dimension_set_entries s
          WHERE s.tenant_id = d.tenant_id AND s.dimension_set_id = d.dimension_set_id AND s.value_id = ANY (@reach::int[])))
    AND (@dimensions::int = 0 OR @dimensions::int = (SELECT count(*) FROM dimension_set_entries s
          WHERE s.tenant_id = d.tenant_id AND s.dimension_set_id = d.dimension_set_id AND s.value_id = ANY (@chosen::int[])))
    AND (@without::int = 0 OR NOT EXISTS (SELECT FROM dimension_set_entries s
          WHERE s.tenant_id = d.tenant_id AND s.dimension_set_id = d.dimension_set_id AND s.dimension_id = @without::int))
)
SELECT b.account_id,
  coalesce(sum(b.debit - b.credit) FILTER (WHERE p.ends < @from_day::date), 0)::numeric AS opening,
  coalesce(sum(b.debit) FILTER (WHERE p.ends >= @from_day::date), 0)::numeric AS debit,
  coalesce(sum(b.credit) FILTER (WHERE p.ends >= @from_day::date), 0)::numeric AS credit
FROM gl_balances b JOIN periods p USING (tenant_id, company_id, period_id)
WHERE b.company_id = @company_id AND p.ends <= @to_day::date AND (@every_set::boolean OR b.dimension_set_id IN (SELECT dimension_set_id FROM sets))
GROUP BY b.account_id;

-- name: ReadLedger :many
-- The lines after a given one, with the sums before the range, before those lines and up to the end.
-- One statement sees one state of the ledger, so the lines always lead from one balance to the next.
-- Without lines there is one row, which has only the sums.
WITH sets AS MATERIALIZED (
  SELECT d.dimension_set_id FROM dimension_sets d
  WHERE (@everything::boolean OR EXISTS (SELECT FROM dimension_set_entries s
          WHERE s.tenant_id = d.tenant_id AND s.dimension_set_id = d.dimension_set_id AND s.value_id = ANY (@reach::int[])))
    AND (@dimensions::int = 0 OR @dimensions::int = (SELECT count(*) FROM dimension_set_entries s
          WHERE s.tenant_id = d.tenant_id AND s.dimension_set_id = d.dimension_set_id AND s.value_id = ANY (@chosen::int[])))
    AND (@without::int = 0 OR NOT EXISTS (SELECT FROM dimension_set_entries s
          WHERE s.tenant_id = d.tenant_id AND s.dimension_set_id = d.dimension_set_id AND s.dimension_id = @without::int))
), points AS MATERIALIZED (
  -- Each sum takes what comes before its point. starts is the first day of the period that has the point.
  SELECT x.*, (SELECT p.starts FROM periods p WHERE p.company_id = @company_id AND x.day BETWEEN p.starts AND p.ends) AS starts
  FROM (SELECT 'opening' AS point, @from_day::date AS day, 0::bigint AS batch_id, 0::int AS line_no
        UNION ALL SELECT 'page', @after_day::date, @after_batch::bigint, @after_line::int
        UNION ALL SELECT 'closing', @to_day::date + 1, 0, 0) x
), parts AS (
  -- Whole periods come from the balances, and the period of the point itself from the entries. A sum
  -- for each point makes the database read only the entries of that one period.
  SELECT t.point, whole.debit + own.debit AS debit, whole.credit + own.credit AS credit
  FROM points t CROSS JOIN LATERAL (
    SELECT coalesce(sum(b.debit), 0) AS debit, coalesce(sum(b.credit), 0) AS credit
    FROM gl_balances b JOIN periods p USING (tenant_id, company_id, period_id)
    WHERE b.company_id = @company_id AND p.ends < t.day AND b.account_id = ANY (@account_ids::int[])
      AND (@every_set::boolean OR b.dimension_set_id IN (SELECT dimension_set_id FROM sets))
  ) whole CROSS JOIN LATERAL (
    SELECT coalesce(sum(e.debit), 0) AS debit, coalesce(sum(e.credit), 0) AS credit
    FROM gl_entries e
    WHERE e.company_id = @company_id AND e.account_id = ANY (@account_ids::int[]) AND e.posting_date BETWEEN t.starts AND t.day
      AND (e.posting_date, e.batch_id, e.line_no) <= (t.day, t.batch_id, t.line_no)
      AND (@every_set::boolean OR e.dimension_set_id IN (SELECT dimension_set_id FROM sets))
  ) own
), sums AS (
  SELECT sum(debit) FILTER (WHERE point = 'opening') AS opening_debit, sum(credit) FILTER (WHERE point = 'opening') AS opening_credit,
    sum(debit) FILTER (WHERE point = 'page') AS page_debit, sum(credit) FILTER (WHERE point = 'page') AS page_credit,
    sum(debit) FILTER (WHERE point = 'closing') AS closing_debit, sum(credit) FILTER (WHERE point = 'closing') AS closing_credit
  FROM parts
), page AS (
  -- The first lines of each account come in order from the index, so nothing has to sort them all.
  SELECT l.* FROM unnest(@account_ids::int[]) a (id) CROSS JOIN LATERAL (
    SELECT e.* FROM gl_entries e
    WHERE e.company_id = @company_id AND e.account_id = a.id AND e.posting_date BETWEEN @after_day::date AND @to_day::date
      AND (e.posting_date, e.batch_id, e.line_no) > (@after_day::date, @after_batch::bigint, @after_line::int)
      AND (@every_set::boolean OR e.dimension_set_id IN (SELECT dimension_set_id FROM sets))
    ORDER BY e.posting_date, e.batch_id, e.line_no LIMIT @max_rows
  ) l
  ORDER BY l.posting_date, l.batch_id, l.line_no LIMIT @max_rows
)
SELECT s.opening_debit::numeric AS opening_debit, s.opening_credit::numeric AS opening_credit, s.page_debit::numeric AS page_debit,
  s.page_credit::numeric AS page_credit, s.closing_debit::numeric AS closing_debit, s.closing_credit::numeric AS closing_credit,
  coalesce(e.batch_id, 0)::bigint AS batch_id, coalesce(e.line_no, 0)::int AS line_no, coalesce(to_char(e.posting_date, 'YYYY-MM-DD'), '')::text AS day,
  coalesce(e.account_id, 0)::int AS account_id, coalesce(e.note, '')::text AS note, coalesce(e.debit, 0)::numeric AS debit, coalesce(e.credit, 0)::numeric AS credit,
  coalesce(e.txn_currency, '')::text AS currency, coalesce(e.txn_amount, 0)::numeric AS currency_amount,
  coalesce(b.source_type, '')::text AS source_type, coalesce(b.source_id, '')::text AS source_id, coalesce(b.reference, '')::text AS reference,
  coalesce(b.description, '')::text AS description,
  ARRAY(SELECT v.value_id FROM dimension_set_entries v
        WHERE v.tenant_id = e.tenant_id AND v.dimension_set_id = e.dimension_set_id ORDER BY v.dimension_id)::int[] AS value_ids,
  coalesce(u.code || ' ' || u.name, '')::text AS sub_account
FROM sums s LEFT JOIN page e ON true
LEFT JOIN gl_batches b ON b.tenant_id = e.tenant_id AND b.company_id = e.company_id AND b.batch_id = e.batch_id
LEFT JOIN sub_accounts u ON u.tenant_id = e.tenant_id AND u.company_id = e.company_id AND u.sub_account_id = e.sub_account_id
ORDER BY e.posting_date, e.batch_id, e.line_no;

-- name: ListPostingGroups :many
SELECT group_id, sub_type, name, account_id FROM posting_groups WHERE company_id = @company_id ORDER BY sub_type, name;

-- name: AddPostingGroup :execrows
-- Adds nothing when the account does not exist.
INSERT INTO posting_groups (tenant_id, company_id, sub_type, name, account_id, account_type)
SELECT a.tenant_id, a.company_id, @sub_type, @name, a.account_id, a.account_type FROM accounts a
WHERE a.company_id = @company_id AND a.account_id = @account_id;

-- name: UpdatePostingGroup :execrows
UPDATE posting_groups g SET name = @name, account_id = a.account_id, account_type = a.account_type
FROM accounts a WHERE g.company_id = @company_id AND g.group_id = @group_id AND g.sub_type = @sub_type
  AND a.tenant_id = g.tenant_id AND a.company_id = g.company_id AND a.account_id = @account_id;

-- name: DeletePostingGroup :one
DELETE FROM posting_groups WHERE company_id = @company_id AND group_id = @group_id RETURNING sub_type, name;

-- name: ListSubAccounts :many
SELECT sub_account_id, sub_type, group_id, code, name, is_active, tax_group_id FROM sub_accounts WHERE company_id = @company_id ORDER BY sub_type, code;

-- name: FindSubAccounts :many
-- With the currency of the account that each posts to.
SELECT s.sub_account_id, s.sub_type, a.currency FROM sub_accounts s
JOIN posting_groups g USING (tenant_id, company_id, group_id)
JOIN accounts a ON a.tenant_id = g.tenant_id AND a.company_id = g.company_id AND a.account_id = g.account_id
WHERE s.company_id = @company_id AND s.sub_account_id = ANY (@sub_account_ids::int[]);

-- name: GetSubAccount :one
SELECT s.sub_type, s.code, s.name, g.account_id FROM sub_accounts s JOIN posting_groups g USING (tenant_id, company_id, group_id)
WHERE s.company_id = @company_id AND s.sub_account_id = @sub_account_id;

-- name: AddSubAccount :exec
INSERT INTO sub_accounts (tenant_id, company_id, sub_type, group_id, code, name, is_active, tax_group_id)
VALUES (current_tenant_id(), @company_id, @sub_type, @group_id, @code, @name, @is_active, @tax_group_id);

-- name: UpdateSubAccount :execrows
UPDATE sub_accounts SET group_id = @group_id, code = @code, name = @name, is_active = @is_active, tax_group_id = @tax_group_id
WHERE company_id = @company_id AND sub_account_id = @sub_account_id AND sub_type = @sub_type;

-- name: DeleteSubAccount :one
DELETE FROM sub_accounts WHERE company_id = @company_id AND sub_account_id = @sub_account_id RETURNING sub_type, code, name;

-- name: ListSubBalances :many
-- Counts only lines within the user's reach.
SELECT e.sub_account_id::int AS sub_account_id, sum(e.amount)::numeric AS balance FROM gl_entries e
WHERE e.company_id = @company_id AND e.sub_account_id IS NOT NULL
  AND (@everything::boolean OR EXISTS (SELECT FROM dimension_set_entries s
    WHERE s.tenant_id = e.tenant_id AND s.dimension_set_id = e.dimension_set_id AND s.value_id = ANY (@reach::int[])))
GROUP BY e.sub_account_id;

-- name: ReadSubLedger :many
-- ReadLedger for one sub-account. It has the same columns. Its sums come from the lines, as no totals are stored.
WITH sets AS MATERIALIZED (
  SELECT d.dimension_set_id FROM dimension_sets d
  WHERE (@everything::boolean OR EXISTS (SELECT FROM dimension_set_entries s
          WHERE s.tenant_id = d.tenant_id AND s.dimension_set_id = d.dimension_set_id AND s.value_id = ANY (@reach::int[])))
    AND (@dimensions::int = 0 OR @dimensions::int = (SELECT count(*) FROM dimension_set_entries s
          WHERE s.tenant_id = d.tenant_id AND s.dimension_set_id = d.dimension_set_id AND s.value_id = ANY (@chosen::int[])))
    AND (@without::int = 0 OR NOT EXISTS (SELECT FROM dimension_set_entries s
          WHERE s.tenant_id = d.tenant_id AND s.dimension_set_id = d.dimension_set_id AND s.dimension_id = @without::int))
), lines AS (
  SELECT e.* FROM gl_entries e
  WHERE e.company_id = @company_id AND e.sub_account_id = @sub_account_id::int AND e.posting_date <= @to_day::date
    AND e.dimension_set_id IN (SELECT dimension_set_id FROM sets)
), sums AS (
  SELECT coalesce(sum(debit) FILTER (WHERE posting_date < @from_day::date), 0) AS opening_debit,
    coalesce(sum(credit) FILTER (WHERE posting_date < @from_day::date), 0) AS opening_credit,
    coalesce(sum(debit) FILTER (WHERE (posting_date, batch_id, line_no) <= (@after_day::date, @after_batch::bigint, @after_line::int)), 0) AS page_debit,
    coalesce(sum(credit) FILTER (WHERE (posting_date, batch_id, line_no) <= (@after_day::date, @after_batch::bigint, @after_line::int)), 0) AS page_credit,
    coalesce(sum(debit), 0) AS closing_debit, coalesce(sum(credit), 0) AS closing_credit
  FROM lines
), page AS (
  SELECT * FROM lines WHERE (posting_date, batch_id, line_no) > (@after_day::date, @after_batch::bigint, @after_line::int)
  ORDER BY posting_date, batch_id, line_no LIMIT @max_rows
)
SELECT s.opening_debit::numeric AS opening_debit, s.opening_credit::numeric AS opening_credit, s.page_debit::numeric AS page_debit,
  s.page_credit::numeric AS page_credit, s.closing_debit::numeric AS closing_debit, s.closing_credit::numeric AS closing_credit,
  coalesce(e.batch_id, 0)::bigint AS batch_id, coalesce(e.line_no, 0)::int AS line_no, coalesce(to_char(e.posting_date, 'YYYY-MM-DD'), '')::text AS day,
  coalesce(e.account_id, 0)::int AS account_id, coalesce(e.note, '')::text AS note, coalesce(e.debit, 0)::numeric AS debit, coalesce(e.credit, 0)::numeric AS credit,
  coalesce(e.txn_currency, '')::text AS currency, coalesce(e.txn_amount, 0)::numeric AS currency_amount,
  coalesce(b.source_type, '')::text AS source_type, coalesce(b.source_id, '')::text AS source_id, coalesce(b.reference, '')::text AS reference,
  coalesce(b.description, '')::text AS description,
  ARRAY(SELECT v.value_id FROM dimension_set_entries v
        WHERE v.tenant_id = e.tenant_id AND v.dimension_set_id = e.dimension_set_id ORDER BY v.dimension_id)::int[] AS value_ids,
  ''::text AS sub_account
FROM sums s LEFT JOIN page e ON true
LEFT JOIN gl_batches b ON b.tenant_id = e.tenant_id AND b.company_id = e.company_id AND b.batch_id = e.batch_id
ORDER BY e.posting_date, e.batch_id, e.line_no;

-- name: ListReports :many
SELECT report_id, name, statement, is_standard FROM reports ORDER BY report_id;

-- name: ListReportVersions :many
SELECT v.report_id, v.version, v.status, v.saved_at, coalesce(u.name, '')::text AS saved_by FROM report_versions v
LEFT JOIN users u ON u.tenant_id = v.tenant_id AND u.user_id = v.saved_by ORDER BY v.report_id, v.version DESC;

-- name: GetReport :one
SELECT name, statement, is_standard FROM reports WHERE report_id = @report_id;

-- name: LockReport :one
-- Changes to one definition wait for each other.
SELECT name, statement, is_standard FROM reports WHERE report_id = @report_id FOR UPDATE;

-- name: GetReportVersion :one
-- Without a version it is the one in use.
SELECT version, status, revision, layout FROM report_versions
WHERE report_id = @report_id AND (version = sqlc.narg(version)::int OR (sqlc.narg(version)::int IS NULL AND status = 'active'));

-- name: AddReport :one
INSERT INTO reports (tenant_id, name, statement) VALUES (current_tenant_id(), @name, @statement) RETURNING report_id;

-- name: RenameReport :exec
UPDATE reports SET name = @name WHERE report_id = @report_id;

-- name: AddReportDraft :one
INSERT INTO report_versions (tenant_id, report_id, version, layout, saved_by)
SELECT current_tenant_id(), @report_id::int, coalesce(max(version), 0) + 1, @layout, @user_id::int FROM report_versions WHERE report_id = @report_id::int
RETURNING version;

-- name: UpdateReportDraft :one
UPDATE report_versions SET layout = @layout, revision = revision + 1, saved_by = @user_id::int, saved_at = now()
WHERE report_id = @report_id AND version = @version AND status = 'draft' AND revision = @revision RETURNING revision;

-- name: DeleteReportDraft :execrows
DELETE FROM report_versions WHERE report_id = @report_id AND status = 'draft';

-- name: DeleteReportWithoutVersions :exec
DELETE FROM reports r WHERE r.report_id = @report_id AND NOT EXISTS (SELECT FROM report_versions v WHERE v.tenant_id = r.tenant_id AND v.report_id = r.report_id);

-- name: RetireReport :execrows
UPDATE report_versions SET status = 'retired' WHERE report_id = @report_id AND status = 'active';

-- name: ActivateReport :execrows
UPDATE report_versions SET status = 'active' WHERE report_id = @report_id AND version = @version AND status = 'draft';

-- name: DeleteReportCategories :exec
DELETE FROM report_categories WHERE report_id = @report_id AND version = @version;

-- name: AddReportCategories :exec
INSERT INTO report_categories (tenant_id, report_id, version, category_id)
SELECT DISTINCT current_tenant_id(), @report_id::int, @version::int, unnest(@category_ids::int[]);

-- name: ListAllAccounts :many
-- The accounts of every company that can have lines.
SELECT c.code AS company, a.account_id, a.company_id, a.code, a.name, a.category_id, a.kind FROM accounts a JOIN companies c USING (tenant_id, company_id)
WHERE NOT a.is_group AND (sqlc.narg(company_id)::int IS NULL OR a.company_id = sqlc.narg(company_id)) ORDER BY c.code, a.code;

-- name: TuneForStatement :exec
-- Settings for the rest of this transaction. ReadStatement turns a million balances into a few thousand sums.
-- The database expects far more sums than there are, and would first sort every balance, on disk. One plan for
-- every question would be a hundred times slower, because the choices of the user decide what is fast.
SELECT set_config('enable_sort', 'off', true), set_config('work_mem', '32MB', true), set_config('jit', 'off', true),
  set_config('plan_cache_mode', 'force_custom_plan', true);

-- name: ReadStatement :many
-- Adds up whole periods for several columns at once, so that all of them see one state of the ledger.
-- Each dimension set belongs to one part: that of its value in split_values, or 0. every_set says that
-- nothing limits or splits it. only_movement leaves out earlier periods when no row needs them.
WITH needed AS MATERIALIZED (
  -- The periods of all columns. Those between the same two dates count alike everywhere, and make one stretch.
  SELECT p.period_id, p.starts, p.ends, width_bucket(p.starts, ARRAY(SELECT DISTINCT day FROM unnest(@from_days::date[] || @year_days::date[]
    || ARRAY(SELECT t + 1 FROM unnest(@to_days::date[]) t)) day ORDER BY day)) AS stretch
  FROM periods p
  WHERE p.company_id = @company_id AND EXISTS (SELECT FROM generate_subscripts(@from_days::date[], 1) i
    WHERE p.ends <= (@to_days::date[])[i] AND (p.starts >= (@from_days::date[])[i] OR NOT @only_movement::boolean))
), amounts AS MATERIALIZED (
  -- Reads each balance once, whatever the number of columns. OFFSET 0 and coalesce keep the sets
  -- apart, so that the database looks up the few sets for each balance and not the other way round.
  SELECT b.account_id, n.stretch, coalesce(s.part, 0) AS part, b.batch_class = 'closing' AS closes, sum(b.debit - b.credit) AS amount
  FROM gl_balances b JOIN needed n USING (period_id) LEFT JOIN (
    SELECT d.dimension_set_id, coalesce((SELECT (@split_parts::int[])[array_position(@split_values::int[], s.value_id)] FROM dimension_set_entries s
            WHERE s.tenant_id = d.tenant_id AND s.dimension_set_id = d.dimension_set_id AND s.value_id = ANY (@split_values::int[])), 0)::int AS part
    FROM dimension_sets d
    WHERE NOT @every_set::boolean
      AND (@everything::boolean OR EXISTS (SELECT FROM dimension_set_entries s
            WHERE s.tenant_id = d.tenant_id AND s.dimension_set_id = d.dimension_set_id AND s.value_id = ANY (@reach::int[])))
      AND (@dimensions::int = 0 OR @dimensions::int = (SELECT count(*) FROM dimension_set_entries s
            WHERE s.tenant_id = d.tenant_id AND s.dimension_set_id = d.dimension_set_id AND s.value_id = ANY (@chosen::int[])))
      AND (@without::int = 0 OR NOT EXISTS (SELECT FROM dimension_set_entries s
            WHERE s.tenant_id = d.tenant_id AND s.dimension_set_id = d.dimension_set_id AND s.dimension_id = @without::int))
    OFFSET 0
  ) s USING (dimension_set_id)
  WHERE b.company_id = @company_id AND b.account_id = ANY (@account_ids::int[]) AND b.period_id = ANY (ARRAY(SELECT period_id FROM needed))
    AND (@every_set::boolean OR coalesce(s.part, -1) >= 0)
  GROUP BY 1, 2, 3, 4
)
SELECT c.col::int AS col, a.account_id, a.part::int AS part,
  coalesce(sum(a.amount) FILTER (WHERE t.starts < (@from_days::date[])[c.col]), 0)::numeric AS opening,
  coalesce(sum(a.amount) FILTER (WHERE t.starts >= (@from_days::date[])[c.col] AND NOT a.closes), 0)::numeric AS movement,
  coalesce(sum(a.amount) FILTER (WHERE t.starts >= (@year_days::date[])[c.col]), 0)::numeric AS this_year,
  sum(a.amount)::numeric AS closing
FROM generate_subscripts(@from_days::date[], 1) AS c (col)
JOIN (SELECT stretch, min(starts) AS starts, max(ends) AS ends FROM needed GROUP BY stretch) t
  ON t.ends <= (@to_days::date[])[c.col] AND (t.starts >= (@from_days::date[])[c.col] OR NOT @only_movement::boolean)
JOIN amounts a USING (stretch)
GROUP BY 1, 2, 3;

-- name: ListTaxCodes :many
SELECT tax_code_id, code, name, kind, output_account_id, input_account_id, is_active FROM tax_codes WHERE company_id = @company_id ORDER BY code;

-- name: ListTaxRates :many
SELECT tax_code_id, to_char(valid_from, 'YYYY-MM-DD') AS valid_from, rate, recoverable FROM tax_rates
WHERE company_id = @company_id ORDER BY tax_code_id, tax_rates.valid_from;

-- name: AddTaxCode :one
INSERT INTO tax_codes (tenant_id, company_id, code, name, kind, output_account_id, input_account_id, is_active)
VALUES (current_tenant_id(), @company_id, @code, @name, @kind, @output_account_id, @input_account_id, @is_active) RETURNING tax_code_id;

-- name: UpdateTaxCode :execrows
UPDATE tax_codes SET code = @code, name = @name, kind = @kind, output_account_id = @output_account_id, input_account_id = @input_account_id, is_active = @is_active
WHERE company_id = @company_id AND tax_code_id = @tax_code_id;

-- name: DeleteTaxCode :one
DELETE FROM tax_codes WHERE company_id = @company_id AND tax_code_id = @tax_code_id RETURNING code, name;

-- name: DeleteOtherTaxRates :exec
DELETE FROM tax_rates WHERE company_id = @company_id AND tax_code_id = @tax_code_id AND NOT to_char(valid_from, 'YYYY-MM-DD') = ANY (@keep::text[]);

-- name: SetTaxRate :exec
-- Leaves a rate that stays the same alone, because a posted document may refer to it.
INSERT INTO tax_rates AS r (tenant_id, company_id, tax_code_id, valid_from, rate, recoverable)
VALUES (current_tenant_id(), @company_id, @tax_code_id, to_date(@valid_from::text, 'YYYY-MM-DD'), @rate, @recoverable)
ON CONFLICT (tenant_id, company_id, tax_code_id, valid_from) DO UPDATE SET rate = excluded.rate, recoverable = excluded.recoverable
WHERE (r.rate, r.recoverable) <> (excluded.rate, excluded.recoverable);

-- name: GetTaxRounding :one
SELECT coalesce((SELECT rounding FROM tax_settings WHERE company_id = @company_id), 'line')::text;

-- name: SetTaxRounding :exec
INSERT INTO tax_settings (tenant_id, company_id, rounding) VALUES (current_tenant_id(), @company_id, @rounding)
ON CONFLICT (tenant_id, company_id) DO UPDATE SET rounding = excluded.rounding;

-- name: ListTaxGroups :many
SELECT tax_group_id, kind, code, name FROM tax_groups ORDER BY kind DESC, code;

-- name: AddTaxGroup :exec
INSERT INTO tax_groups (tenant_id, kind, code, name) VALUES (current_tenant_id(), @kind, @code, @name);

-- name: UpdateTaxGroup :execrows
UPDATE tax_groups SET code = @code, name = @name WHERE tax_group_id = @tax_group_id AND kind = @kind;

-- name: DeleteTaxGroup :one
DELETE FROM tax_groups WHERE tax_group_id = @tax_group_id RETURNING code, name;

-- name: ListItemCategories :many
SELECT item_category_id, code, name, tax_group_id FROM item_categories ORDER BY code;

-- name: AddItemCategory :exec
INSERT INTO item_categories (tenant_id, code, name, tax_group_id) VALUES (current_tenant_id(), @code, @name, @tax_group_id);

-- name: UpdateItemCategory :execrows
UPDATE item_categories SET code = @code, name = @name, tax_group_id = @tax_group_id WHERE item_category_id = @item_category_id;

-- name: DeleteItemCategory :one
DELETE FROM item_categories WHERE item_category_id = @item_category_id RETURNING code, name;

-- name: ListTaxRules :many
SELECT rule_id, side, party_group_id, item_group_id, priority, tax_code_id FROM tax_rules WHERE company_id = @company_id ORDER BY rule_id;

-- name: AddTaxRule :one
INSERT INTO tax_rules (tenant_id, company_id, side, party_group_id, item_group_id, priority, tax_code_id)
VALUES (current_tenant_id(), @company_id, @side, @party_group_id, @item_group_id, @priority, @tax_code_id) RETURNING rule_id;

-- name: UpdateTaxRule :execrows
UPDATE tax_rules SET side = @side, party_group_id = @party_group_id, item_group_id = @item_group_id, priority = @priority, tax_code_id = @tax_code_id
WHERE company_id = @company_id AND rule_id = @rule_id;

-- name: DeleteTaxRule :one
DELETE FROM tax_rules WHERE company_id = @company_id AND rule_id = @rule_id
RETURNING side, party_group_id, item_group_id, priority, tax_code_id;

-- name: ListAccountRules :many
-- Of every company when none is given.
SELECT company_id, rule_id, role, document, group_id, item_category_id, value_id, priority, account_id FROM account_rules
WHERE sqlc.narg(company_id)::int IS NULL OR company_id = sqlc.narg(company_id) ORDER BY company_id, rule_id;

-- name: AddAccountRule :one
INSERT INTO account_rules (tenant_id, company_id, role, document, group_id, item_category_id, value_id, priority, account_id)
VALUES (current_tenant_id(), @company_id, @role, @document, @group_id, @item_category_id, @value_id, @priority, @account_id) RETURNING rule_id;

-- name: UpdateAccountRule :execrows
UPDATE account_rules SET role = @role, document = @document, group_id = @group_id, item_category_id = @item_category_id, value_id = @value_id,
  priority = @priority, account_id = @account_id
WHERE company_id = @company_id AND rule_id = @rule_id;

-- name: DeleteAccountRule :one
DELETE FROM account_rules WHERE company_id = @company_id AND rule_id = @rule_id
RETURNING role, document, group_id, item_category_id, value_id, priority, account_id;

-- name: ListTaxOfBatch :many
SELECT t.line_no, t.tax_line_no, t.tax_code_id, c.code, c.name, t.kind, t.direction, t.rate, t.base, t.amount
FROM tax_entries t JOIN tax_codes c USING (tenant_id, company_id, tax_code_id)
WHERE t.company_id = @company_id AND t.batch_id = @batch_id ORDER BY t.entry_no;

-- name: Post :one
SELECT trial_post(@company_id, @batch_id, @posting_date, @amounts)::int AS lines;

-- name: Entries :many
SELECT * FROM trial_ledger_entries ORDER BY tenant_id, company_id, batch_id, line_no;

-- name: DebitTotal :one
SELECT coalesce(sum(amount) FILTER (WHERE amount > 0), 0)::numeric AS total FROM trial_ledger_entries;

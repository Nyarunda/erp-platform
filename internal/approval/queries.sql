-- Row security limits every query to the tenant of the transaction.

-- People

-- name: ListPeople :many
SELECT u.user_id, u.name, u.is_active, m.manager_id
FROM users u LEFT JOIN user_managers m USING (tenant_id, user_id) ORDER BY lower(u.name), u.user_id;

-- name: ListHoldings :many
SELECT user_id, role_id, company_id, value_id FROM role_assignments;

-- name: ListRoleNames :many
SELECT role_id, name FROM roles ORDER BY lower(name);

-- name: ListParents :many
SELECT value_id, parent_id FROM dimension_values;

-- name: ListAwayNow :many
SELECT user_id, substitute_id FROM substitutes WHERE starts_at <= now() AND ends_at > now() ORDER BY absence_id;

-- Setup

-- name: ListFlows :many
SELECT * FROM approval_flows WHERE sqlc.narg(kind)::text IS NULL OR kind = sqlc.narg(kind) ORDER BY kind, place, flow_id;

-- name: ListSteps :many
SELECT * FROM approval_steps ORDER BY flow_id, step_no;

-- name: ListStepApprovers :many
SELECT * FROM approval_step_approvers ORDER BY approver_id;

-- name: AddFlow :one
INSERT INTO approval_flows (tenant_id, kind, name, place, is_active, allow_own, company_id, amount_from, amount_below, value_id, sender_role_id)
SELECT current_tenant_id(), @kind, @name, coalesce(max(place), 0) + 1, @is_active, @allow_own,
  sqlc.narg(company_id), sqlc.narg(amount_from), sqlc.narg(amount_below), sqlc.narg(value_id), sqlc.narg(sender_role_id)
FROM approval_flows WHERE kind = @kind
RETURNING flow_id;

-- name: UpdateFlow :execrows
UPDATE approval_flows SET name = @name, is_active = @is_active, allow_own = @allow_own, company_id = @company_id,
  amount_from = @amount_from, amount_below = @amount_below, value_id = @value_id, sender_role_id = @sender_role_id
WHERE flow_id = @flow_id AND kind = @kind;

-- name: PlaceFlows :execrows
UPDATE approval_flows f SET place = n.place
FROM unnest(@flow_ids::int[]) WITH ORDINALITY AS n (flow_id, place)
WHERE f.flow_id = n.flow_id AND f.kind = @kind;

-- name: DeleteFlow :one
DELETE FROM approval_flows WHERE flow_id = @flow_id RETURNING kind, name;

-- name: DeleteSteps :exec
DELETE FROM approval_steps WHERE flow_id = @flow_id;

-- name: AddStep :exec
INSERT INTO approval_steps (tenant_id, flow_id, step_no, name, needed, remind_days, amount_from, amount_below, value_id, sender_role_id)
VALUES (current_tenant_id(), @flow_id, @step_no, @name, @needed, @remind_days, @amount_from, @amount_below, @value_id, @sender_role_id);

-- name: AddStepApprover :exec
INSERT INTO approval_step_approvers (tenant_id, flow_id, step_no, user_id, role_id, after_days)
VALUES (current_tenant_id(), @flow_id, @step_no, @user_id, @role_id, @after_days);

-- name: SetManager :exec
INSERT INTO user_managers (tenant_id, user_id, manager_id) VALUES (current_tenant_id(), @user_id, @manager_id)
ON CONFLICT (tenant_id, user_id) DO UPDATE SET manager_id = excluded.manager_id;

-- name: DeleteManager :exec
DELETE FROM user_managers WHERE user_id = @user_id;

-- Substitutes

-- name: ListAbsences :many
SELECT a.absence_id, a.user_id, u.name AS user_name, a.substitute_id, s.name AS substitute_name, a.starts_at, a.ends_at
FROM substitutes a JOIN users u USING (tenant_id, user_id)
  JOIN users s ON s.tenant_id = a.tenant_id AND s.user_id = a.substitute_id
WHERE a.ends_at > now() AND (sqlc.narg(user_id)::int IS NULL OR sqlc.narg(user_id) IN (a.user_id, a.substitute_id))
ORDER BY a.starts_at, a.absence_id;

-- name: AddAbsence :exec
INSERT INTO substitutes (tenant_id, user_id, substitute_id, starts_at, ends_at)
VALUES (current_tenant_id(), @user_id, @substitute_id, @starts_at, @ends_at);

-- name: DeleteAbsence :one
DELETE FROM substitutes WHERE absence_id = @absence_id AND (sqlc.narg(user_id)::int IS NULL OR user_id = sqlc.narg(user_id))
RETURNING user_id, substitute_id;

-- Requests

-- name: GetCompany :one
SELECT code, currency FROM companies WHERE company_id = @company_id;

-- name: LockLive :one
-- The live request of a document, held until the transaction ends.
SELECT request_id, status, content_hash FROM approval_requests
WHERE kind = @kind AND company_id = @company_id AND document_id = @document_id AND status IN ('waiting', 'approved')
FOR UPDATE;

-- name: ListLatest :many
-- The newest request of each document.
SELECT DISTINCT ON (document_id) document_id, request_id, status FROM approval_requests
WHERE kind = @kind AND company_id = @company_id AND document_id = ANY (@document_ids::text[])
ORDER BY document_id, request_id DESC;

-- name: AddRequest :one
INSERT INTO approval_requests (tenant_id, kind, company_id, document_id, title, amount, currency, places, picture, content_hash,
  note, flow_name, allow_own, sender_id, prepared_by)
VALUES (current_tenant_id(), @kind, @company_id, @document_id, @title, @amount, @currency, @places, @picture, @content_hash,
  @note, @flow_name, @allow_own, @sender_id, @prepared_by)
RETURNING request_id;

-- name: AddRequestStep :exec
INSERT INTO approval_request_steps (tenant_id, request_id, step_no, name, needed, remind_days)
VALUES (current_tenant_id(), @request_id, @step_no, @name, @needed, @remind_days);

-- name: AddRequestApprover :exec
INSERT INTO approval_request_approvers (tenant_id, request_id, step_no, user_id, role_id, role_name, after_days)
VALUES (current_tenant_id(), @request_id, @step_no, @user_id, @role_id, @role_name, @after_days);

-- name: LockRequest :one
SELECT request_id FROM approval_requests WHERE request_id = @request_id FOR UPDATE;

-- name: LockDue :many
-- Waiting requests with a reminder to send, or with an approver who joins now. One that another
-- server, or an answer, is handling at this moment is left for the next time.
SELECT r.request_id, (coalesce(r.reminded_at, r.step_since) + s.remind_days * interval '1 day' <= now() AND s.remind_days IS NOT NULL)::boolean AS is_late
FROM approval_requests r JOIN approval_request_steps s USING (tenant_id, request_id, step_no)
WHERE r.status = 'waiting' AND (
  coalesce(r.reminded_at, r.step_since) + s.remind_days * interval '1 day' <= now()
  OR EXISTS (SELECT FROM approval_request_approvers a WHERE a.tenant_id = r.tenant_id AND a.request_id = r.request_id
    AND a.step_no = r.step_no AND a.notified_at IS NULL AND r.step_since + a.after_days * interval '1 day' <= now()))
ORDER BY r.request_id FOR UPDATE OF r SKIP LOCKED;

-- name: ListRequests :many
-- Newest first, or the waiting ones with the oldest first.
SELECT r.request_id, r.kind, r.company_id, c.code AS company, r.document_id, r.title, r.amount, r.currency, r.places, r.note,
  r.flow_name, r.allow_own, r.sender_id, u.name AS sender, r.prepared_by, r.sent_at, r.status, r.step_no, r.step_since, r.ended_at, r.result
FROM approval_requests r JOIN companies c USING (tenant_id, company_id)
  JOIN users u ON u.tenant_id = r.tenant_id AND u.user_id = r.sender_id
WHERE (NOT @only_waiting::boolean OR r.status = 'waiting')
  AND (sqlc.narg(request_ids)::int[] IS NULL OR r.request_id = ANY (sqlc.narg(request_ids)::int[]))
  AND (sqlc.narg(company_ids)::int[] IS NULL OR r.company_id = ANY (sqlc.narg(company_ids)::int[]))
  AND (sqlc.narg(sent_by)::int IS NULL OR r.sender_id = sqlc.narg(sent_by) OR sqlc.narg(sent_by) = ANY (r.prepared_by))
  AND (sqlc.narg(answered_by)::int IS NULL OR EXISTS (SELECT FROM approval_answers a
    WHERE a.tenant_id = r.tenant_id AND a.request_id = r.request_id AND a.user_id = sqlc.narg(answered_by)))
  AND (sqlc.narg(before)::int IS NULL OR r.request_id < sqlc.narg(before))
ORDER BY CASE WHEN @only_waiting::boolean THEN r.request_id ELSE -r.request_id END
LIMIT sqlc.narg(max_rows)::int;

-- name: GetPicture :one
SELECT picture FROM approval_requests WHERE request_id = @request_id;

-- name: ListRequestSteps :many
SELECT request_id, step_no, name, needed, remind_days FROM approval_request_steps
WHERE request_id = ANY (@request_ids::int[]) ORDER BY request_id, step_no;

-- name: ListRequestApprovers :many
-- An approver has joined when the step waits and has waited long enough.
SELECT a.request_id, a.step_no, a.user_id, a.role_id, a.role_name, a.after_days, (a.notified_at IS NOT NULL)::boolean AS is_notified,
  (a.step_no = r.step_no AND r.step_since + a.after_days * interval '1 day' <= now())::boolean AS has_joined
FROM approval_request_approvers a JOIN approval_requests r USING (tenant_id, request_id)
WHERE a.request_id = ANY (@request_ids::int[]) ORDER BY a.approver_id;

-- name: ListAnswers :many
SELECT request_id, step_no, user_id, for_user_id, is_approval, comment, answered_at FROM approval_answers
WHERE request_id = ANY (@request_ids::int[]) ORDER BY answered_at, step_no;

-- name: ListPasses :many
SELECT request_id, step_no, user_id, to_user_id, reason, passed_at FROM approval_passes
WHERE request_id = ANY (@request_ids::int[]) ORDER BY passed_at;

-- name: AddPass :exec
INSERT INTO approval_passes (tenant_id, request_id, step_no, user_id, to_user_id, reason)
VALUES (current_tenant_id(), @request_id, @step_no, @user_id, @to_user_id, @reason);

-- name: AddAnswer :exec
INSERT INTO approval_answers (tenant_id, request_id, step_no, user_id, for_user_id, is_approval, comment)
VALUES (current_tenant_id(), @request_id, @step_no, @user_id, @for_user_id, @is_approval, @comment);

-- name: NextStep :exec
UPDATE approval_requests SET step_no = step_no + 1, step_since = now(), reminded_at = NULL WHERE request_id = @request_id;

-- name: EndRequest :exec
UPDATE approval_requests SET status = @status, ended_at = now(), result = @result WHERE request_id = @request_id;

-- name: SetReminded :exec
UPDATE approval_requests SET reminded_at = now() WHERE request_id = @request_id;

-- name: SetNotified :exec
UPDATE approval_request_approvers a SET notified_at = now()
FROM approval_requests r
WHERE a.request_id = @request_id AND r.tenant_id = a.tenant_id AND r.request_id = a.request_id AND a.step_no = r.step_no
  AND a.notified_at IS NULL AND r.step_since + a.after_days * interval '1 day' <= now();

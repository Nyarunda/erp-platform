-- Row security limits every query to the tenant of the transaction.

-- name: LockSetup :exec
-- Changes to access and setup in one tenant wait for each other until the transaction ends.
SELECT pg_advisory_xact_lock(7302, current_tenant_id());

-- name: GetTenant :one
SELECT * FROM tenants WHERE tenant_id = current_tenant_id();

-- name: AddTenant :exec
INSERT INTO tenants (tenant_id, code, name) VALUES (current_tenant_id(), @code, @name);

-- name: CountAttempt :one
-- Counts the try before anything is checked, so that tries sent together cannot pass the limit.
-- Returns no row when the user cannot sign in now.
UPDATE users SET last_attempt_at = now(), failed_attempts =
    CASE WHEN last_attempt_at > now() - @pause::interval THEN failed_attempts + 1 ELSE 1 END
WHERE email = @email AND is_active AND password_hash IS NOT NULL
  AND (failed_attempts < @max_attempts::int OR last_attempt_at <= now() - @pause::interval)
RETURNING *;

-- name: AcceptSignIn :execrows
-- Changes nothing when the code was used already, or when sign-in was reset meanwhile.
UPDATE users SET failed_attempts = 0, totp_last_step = @step
WHERE user_id = @user_id AND totp_last_step < @step AND is_active AND password_hash = @password_hash;

-- name: AddSession :exec
INSERT INTO sessions (tenant_id, token_hash, user_id) VALUES (current_tenant_id(), @token_hash, @user_id);

-- name: GetSession :one
SELECT u.user_id, u.name, u.email, (s.last_used_at < now() - interval '1 minute')::boolean AS is_stale
FROM sessions s JOIN users u USING (tenant_id, user_id)
WHERE s.token_hash = @token_hash AND u.is_active
  AND s.last_used_at > now() - @idle::interval AND s.created_at > now() - @longest::interval;

-- name: TouchSession :exec
UPDATE sessions SET last_used_at = now() WHERE token_hash = @token_hash;

-- name: DeleteSession :execrows
DELETE FROM sessions WHERE token_hash = @token_hash;

-- name: DeleteUserSessions :exec
DELETE FROM sessions WHERE user_id = @user_id;

-- name: DeleteOldSessions :exec
DELETE FROM sessions WHERE last_used_at <= now() - @idle::interval OR created_at <= now() - @longest::interval;

-- name: UserBySetupToken :one
SELECT * FROM users WHERE setup_token_hash = @token_hash AND setup_expires_at > now() AND is_active
FOR UPDATE;

-- name: SetTotpSecret :exec
UPDATE users SET totp_secret = @totp_secret WHERE user_id = @user_id;

-- name: FinishSetup :exec
UPDATE users SET password_hash = @password_hash, totp_last_step = @step, failed_attempts = 0,
  setup_token_hash = NULL, setup_expires_at = NULL
WHERE user_id = @user_id;

-- name: IssueSetupToken :exec
-- The old password and authenticator stop working at once.
UPDATE users SET password_hash = NULL, totp_secret = NULL, failed_attempts = 0,
  setup_token_hash = @token_hash, setup_expires_at = now() + @valid::interval
WHERE user_id = @user_id;

-- name: ListUsers :many
SELECT user_id, email, name, is_active, (password_hash IS NOT NULL)::boolean AS is_set_up FROM users ORDER BY lower(name), user_id;

-- name: GetUser :one
SELECT * FROM users WHERE user_id = @user_id;

-- name: GetUserByEmail :one
SELECT * FROM users WHERE email = @email;

-- name: AddUser :one
INSERT INTO users (tenant_id, email, name) VALUES (current_tenant_id(), @email, @name) RETURNING user_id;

-- name: UpdateUser :exec
UPDATE users SET name = @name, is_active = @is_active WHERE user_id = @user_id;

-- name: ListAssignments :many
SELECT a.user_id, a.role_id, a.company_id, a.value_id, v.dimension_id
FROM role_assignments a JOIN roles r USING (tenant_id, role_id) LEFT JOIN companies c USING (tenant_id, company_id)
  LEFT JOIN dimension_values v USING (tenant_id, value_id)
WHERE sqlc.narg(user_id)::int IS NULL OR a.user_id = sqlc.narg(user_id)
ORDER BY lower(r.name), c.code NULLS FIRST, v.code NULLS FIRST;

-- name: ListValuesWithin :many
-- Each of the values, with everything below it in the tree.
WITH RECURSIVE within AS (
  SELECT value_id AS top_id, value_id FROM dimension_values WHERE value_id = ANY (@value_ids::int[])
  UNION ALL
  SELECT w.top_id, v.value_id FROM within w JOIN dimension_values v ON v.parent_id = w.value_id
)
SELECT top_id, value_id FROM within;

-- name: ListValueNames :many
SELECT v.value_id, d.name AS dimension_name, v.name FROM dimension_values v JOIN dimensions d USING (tenant_id, dimension_id);

-- name: DeleteAssignments :exec
DELETE FROM role_assignments WHERE user_id = @user_id;

-- name: AddAssignment :exec
INSERT INTO role_assignments (tenant_id, user_id, role_id, company_id, value_id)
VALUES (current_tenant_id(), @user_id, @role_id, @company_id, @value_id);

-- name: RoleLimits :one
-- Whether the role is given to anyone for one company only, or for one dimension value only.
SELECT coalesce(bool_or(company_id IS NOT NULL), false)::boolean AS by_company,
  coalesce(bool_or(value_id IS NOT NULL), false)::boolean AS by_value
FROM role_assignments WHERE role_id = @role_id;

-- name: ListRoles :many
SELECT r.role_id, r.name, r.is_administrator,
  coalesce(array_agg(p.permission ORDER BY p.permission) FILTER (WHERE p.permission IS NOT NULL), '{}')::text[] AS permissions
FROM roles r LEFT JOIN role_permissions p USING (tenant_id, role_id)
GROUP BY r.tenant_id, r.role_id, r.name, r.is_administrator
ORDER BY r.is_administrator DESC, lower(r.name);

-- name: AddRole :one
INSERT INTO roles (tenant_id, name, is_administrator) VALUES (current_tenant_id(), @name, @is_administrator) RETURNING role_id;

-- name: RenameRole :exec
UPDATE roles SET name = @name WHERE role_id = @role_id;

-- name: DeleteRole :exec
DELETE FROM roles WHERE role_id = @role_id;

-- name: DeleteRolePermissions :exec
DELETE FROM role_permissions WHERE role_id = @role_id;

-- name: AddRolePermissions :exec
INSERT INTO role_permissions (tenant_id, role_id, permission)
SELECT current_tenant_id(), @role_id, unnest(@permissions::text[]);

-- name: ListCompanies :many
SELECT company_id, code, name, currency FROM companies ORDER BY code;

-- name: AddCompany :one
INSERT INTO companies (tenant_id, code, name, currency)
VALUES (current_tenant_id(), @code, @name, @currency) RETURNING company_id;

-- name: UpdateCompany :execrows
UPDATE companies SET code = @code, name = @name, currency = @currency WHERE company_id = @company_id;

-- name: AddActivity :exec
INSERT INTO activity (tenant_id, user_id, action, detail) VALUES (current_tenant_id(), @user_id, @action, @detail);

-- name: ListActivity :many
SELECT a.activity_id, a.happened_at, u.name AS user_name, a.action, a.detail
FROM activity a LEFT JOIN users u USING (tenant_id, user_id)
WHERE sqlc.narg(before)::bigint IS NULL OR a.activity_id < sqlc.narg(before)
ORDER BY a.activity_id DESC LIMIT @max_rows;

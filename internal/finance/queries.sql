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
SELECT account_id, code, name, parent_id, is_group, category_id, account_type, currency, is_active, is_control
FROM accounts WHERE company_id = @company_id ORDER BY code;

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
SELECT d.dimension_id, d.code, d.name,
  ARRAY(SELECT c.company_id FROM dimension_companies c
        WHERE c.tenant_id = d.tenant_id AND c.dimension_id = d.dimension_id ORDER BY 1)::int[] AS company_ids
FROM dimensions d ORDER BY d.code;

-- name: AddDimension :one
INSERT INTO dimensions (tenant_id, code, name) VALUES (current_tenant_id(), @code, @name) RETURNING dimension_id;

-- name: UpdateDimension :execrows
UPDATE dimensions SET code = @code, name = @name WHERE dimension_id = @dimension_id;

-- name: DeleteDimension :one
DELETE FROM dimensions WHERE dimension_id = @dimension_id RETURNING code, name;

-- name: DeleteDimensionCompanies :exec
DELETE FROM dimension_companies WHERE dimension_id = @dimension_id;

-- name: AddDimensionCompanies :exec
INSERT INTO dimension_companies (tenant_id, dimension_id, company_id)
SELECT DISTINCT current_tenant_id(), @dimension_id::int, unnest(@company_ids::int[]);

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

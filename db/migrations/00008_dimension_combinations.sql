-- The order of dimensions, and values that may not be used together. See specs/features/dimension-combinations.

-- +goose Up

-- Where it shows on lines. Empty: only when it is needed.
ALTER TABLE dimensions ADD COLUMN column_no int CHECK (column_no > 0);
ALTER TABLE dimensions NO FORCE ROW LEVEL SECURITY; -- or the owner would see no rows
UPDATE dimensions d SET column_no = o.n
  FROM (SELECT tenant_id, dimension_id, row_number() OVER (PARTITION BY tenant_id ORDER BY code) AS n FROM dimensions) o
  WHERE o.tenant_id = d.tenant_id AND o.dimension_id = d.dimension_id;
ALTER TABLE dimensions FORCE ROW LEVEL SECURITY;

-- Two values that may not be on one line. A group stands for everything in it, and no value for any value.
CREATE TABLE dimension_combinations (
  tenant_id           int NOT NULL,
  combination_id      int GENERATED ALWAYS AS IDENTITY,
  first_dimension_id  int NOT NULL,
  first_value_id      int,
  second_dimension_id int NOT NULL,
  second_value_id     int,
  PRIMARY KEY (tenant_id, combination_id),
  CONSTRAINT dimension_combinations_once UNIQUE NULLS NOT DISTINCT
    (tenant_id, first_dimension_id, first_value_id, second_dimension_id, second_value_id),
  CONSTRAINT dimension_combinations_order CHECK (first_dimension_id < second_dimension_id),
  CONSTRAINT dimension_combinations_first FOREIGN KEY (tenant_id, first_dimension_id) REFERENCES dimensions,
  CONSTRAINT dimension_combinations_second FOREIGN KEY (tenant_id, second_dimension_id) REFERENCES dimensions,
  CONSTRAINT dimension_combinations_first_value FOREIGN KEY (tenant_id, first_dimension_id, first_value_id)
    REFERENCES dimension_values (tenant_id, dimension_id, value_id),
  CONSTRAINT dimension_combinations_second_value FOREIGN KEY (tenant_id, second_dimension_id, second_value_id)
    REFERENCES dimension_values (tenant_id, dimension_id, value_id)
);
ALTER TABLE dimension_combinations ENABLE ROW LEVEL SECURITY;
ALTER TABLE dimension_combinations FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON dimension_combinations USING (tenant_id = current_tenant_id()) WITH CHECK (tenant_id = current_tenant_id());
GRANT SELECT, INSERT, DELETE ON dimension_combinations TO erp_app;

-- Refuses values that may not be used together, and names them.
-- +goose StatementBegin
CREATE FUNCTION check_combinations(p_values int[]) RETURNS void LANGUAGE plpgsql AS $$
DECLARE
  v_names text;
BEGIN
  WITH RECURSIVE up AS (
    SELECT value_id AS leaf, dimension_id, value_id, parent_id FROM dimension_values
      WHERE tenant_id = current_tenant_id() AND value_id = ANY (p_values)
    UNION ALL
    SELECT up.leaf, v.dimension_id, v.value_id, v.parent_id FROM up JOIN dimension_values v
      ON v.tenant_id = current_tenant_id() AND v.value_id = up.parent_id
  ), found AS (
    SELECT a.leaf AS one, b.leaf AS other FROM dimension_combinations c
    JOIN up a ON a.dimension_id = c.first_dimension_id AND a.value_id = coalesce(c.first_value_id, a.leaf)
    JOIN up b ON b.dimension_id = c.second_dimension_id AND b.value_id = coalesce(c.second_value_id, b.leaf)
    WHERE c.tenant_id = current_tenant_id() ORDER BY c.combination_id LIMIT 1
  )
  SELECT string_agg(format('%s (%s)', v.name, d.name), ' and ' ORDER BY d.column_no, d.code) INTO v_names
    FROM found JOIN dimension_values v ON v.tenant_id = current_tenant_id() AND v.value_id IN (found.one, found.other)
    JOIN dimensions d ON d.tenant_id = v.tenant_id AND d.dimension_id = v.dimension_id;
  IF v_names IS NOT NULL THEN
    PERFORM refuse_posting('posting_combination', p_subject => v_names);
  END IF;
END
$$;
-- +goose StatementEnd
REVOKE EXECUTE ON FUNCTION check_combinations FROM PUBLIC;

-- As before, and it checks the combinations. A reversal does not come here, so it works whatever is set.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION get_dimension_set(p_values int[]) RETURNS bigint
LANGUAGE plpgsql SECURITY DEFINER SET search_path = public, pg_temp AS $$
DECLARE
  v_tenant int := current_tenant_id();
  v_values int[];
  v_set    bigint;
BEGIN
  IF v_tenant IS NULL THEN
    RAISE EXCEPTION 'no tenant is set';
  END IF;
  SELECT coalesce(array_agg(DISTINCT v ORDER BY v), '{}') INTO v_values FROM unnest(p_values) v;
  IF cardinality(v_values) > 1 THEN
    PERFORM check_combinations(v_values);
  END IF;
  SELECT dimension_set_id INTO v_set FROM dimension_sets WHERE tenant_id = v_tenant AND value_ids = v_values;
  IF FOUND THEN
    RETURN v_set;
  END IF;
  IF (SELECT count(*) FROM dimension_values WHERE tenant_id = v_tenant AND value_id = ANY (v_values) AND NOT is_group)
      <> cardinality(v_values) THEN
    RAISE EXCEPTION 'a dimension value is unknown or is a group';
  END IF;
  IF EXISTS (SELECT FROM dimension_values WHERE tenant_id = v_tenant AND value_id = ANY (v_values)
             GROUP BY dimension_id HAVING count(*) > 1) THEN
    RAISE EXCEPTION 'two values of one dimension';
  END IF;
  -- When another request makes the same set now, this waits for it and then finds it.
  INSERT INTO dimension_sets (tenant_id, value_ids) VALUES (v_tenant, v_values)
    ON CONFLICT DO NOTHING RETURNING dimension_set_id INTO v_set;
  IF NOT FOUND THEN
    SELECT dimension_set_id INTO STRICT v_set FROM dimension_sets WHERE tenant_id = v_tenant AND value_ids = v_values;
    RETURN v_set;
  END IF;
  INSERT INTO dimension_set_entries (tenant_id, dimension_set_id, dimension_id, value_id)
    SELECT v_tenant, v_set, dimension_id, value_id FROM dimension_values
    WHERE tenant_id = v_tenant AND value_id = ANY (v_values);
  RETURN v_set;
END
$$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION get_dimension_set(p_values int[]) RETURNS bigint
LANGUAGE plpgsql SECURITY DEFINER SET search_path = public, pg_temp AS $$
DECLARE
  v_tenant int := current_tenant_id();
  v_values int[];
  v_set    bigint;
BEGIN
  IF v_tenant IS NULL THEN
    RAISE EXCEPTION 'no tenant is set';
  END IF;
  SELECT coalesce(array_agg(DISTINCT v ORDER BY v), '{}') INTO v_values FROM unnest(p_values) v;
  SELECT dimension_set_id INTO v_set FROM dimension_sets WHERE tenant_id = v_tenant AND value_ids = v_values;
  IF FOUND THEN
    RETURN v_set;
  END IF;
  IF (SELECT count(*) FROM dimension_values WHERE tenant_id = v_tenant AND value_id = ANY (v_values) AND NOT is_group)
      <> cardinality(v_values) THEN
    RAISE EXCEPTION 'a dimension value is unknown or is a group';
  END IF;
  IF EXISTS (SELECT FROM dimension_values WHERE tenant_id = v_tenant AND value_id = ANY (v_values)
             GROUP BY dimension_id HAVING count(*) > 1) THEN
    RAISE EXCEPTION 'two values of one dimension';
  END IF;
  -- When another request makes the same set now, this waits for it and then finds it.
  INSERT INTO dimension_sets (tenant_id, value_ids) VALUES (v_tenant, v_values)
    ON CONFLICT DO NOTHING RETURNING dimension_set_id INTO v_set;
  IF NOT FOUND THEN
    SELECT dimension_set_id INTO STRICT v_set FROM dimension_sets WHERE tenant_id = v_tenant AND value_ids = v_values;
    RETURN v_set;
  END IF;
  INSERT INTO dimension_set_entries (tenant_id, dimension_set_id, dimension_id, value_id)
    SELECT v_tenant, v_set, dimension_id, value_id FROM dimension_values
    WHERE tenant_id = v_tenant AND value_id = ANY (v_values);
  RETURN v_set;
END
$$;
-- +goose StatementEnd
DROP FUNCTION check_combinations;
DROP TABLE dimension_combinations;
ALTER TABLE dimensions DROP COLUMN column_no;

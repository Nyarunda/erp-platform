-- Two postings at once with the same new combinations of values no longer block each other.

-- +goose Up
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
  -- One posting at a time makes new sets, until it is saved. Without this, two postings that make the
  -- same two sets in opposite order would each wait for the other. Finding a set needs no lock.
  PERFORM pg_advisory_xact_lock(hashtextextended(format('dimension sets %s', v_tenant), 0));
  -- When another request has made the same set meanwhile, this finds it.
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

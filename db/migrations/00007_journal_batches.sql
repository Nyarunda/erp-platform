-- +goose Up

-- A named list of drafts that are posted together, each as its own journal.
CREATE TABLE journal_batches (
  tenant_id        int         NOT NULL,
  company_id       int         NOT NULL,
  journal_batch_id int         GENERATED ALWAYS AS IDENTITY,
  name             text        NOT NULL,
  created_by       int         NOT NULL,
  created_at       timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, company_id, journal_batch_id),
  FOREIGN KEY (tenant_id, company_id) REFERENCES companies,
  FOREIGN KEY (tenant_id, created_by) REFERENCES users
);
CREATE UNIQUE INDEX journal_batches_name ON journal_batches (tenant_id, company_id, lower(name));

ALTER TABLE journal_drafts
  ADD COLUMN journal_batch_id int,
  ADD CONSTRAINT journal_drafts_batch FOREIGN KEY (tenant_id, company_id, journal_batch_id) REFERENCES journal_batches;
CREATE INDEX journal_drafts_in_batch ON journal_drafts (tenant_id, company_id, journal_batch_id);

-- A journal to start from, in the same form as a draft.
CREATE TABLE journal_templates (
  tenant_id   int   NOT NULL,
  company_id  int   NOT NULL,
  template_id int   GENERATED ALWAYS AS IDENTITY,
  name        text  NOT NULL,
  content     jsonb NOT NULL,
  PRIMARY KEY (tenant_id, company_id, template_id),
  FOREIGN KEY (tenant_id, company_id) REFERENCES companies
);
CREATE UNIQUE INDEX journal_templates_name ON journal_templates (tenant_id, company_id, lower(name));

-- +goose StatementBegin
DO $$
DECLARE
  t text;
BEGIN
  FOREACH t IN ARRAY ARRAY['journal_batches', 'journal_templates'] LOOP
    EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
    EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
    EXECUTE format('CREATE POLICY tenant ON %I USING (tenant_id = current_tenant_id())
                    WITH CHECK (tenant_id = current_tenant_id())', t);
    EXECUTE format('GRANT SELECT, INSERT, UPDATE, DELETE ON %I TO erp_app', t);
  END LOOP;
END
$$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE journal_templates;
ALTER TABLE journal_drafts DROP COLUMN journal_batch_id;
DROP TABLE journal_batches;

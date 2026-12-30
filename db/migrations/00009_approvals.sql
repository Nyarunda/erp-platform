-- Approval flows, requests, substitutes and notifications. See specs/features/approvals.

-- +goose Up

-- A flow says how documents of one type are approved. The first active one that fits counts.
-- An empty condition always fits.
CREATE TABLE approval_flows (
  tenant_id      int     NOT NULL REFERENCES tenants,
  flow_id        int     GENERATED ALWAYS AS IDENTITY,
  kind           text    NOT NULL CHECK (kind <> ''),
  name           text    NOT NULL CHECK (name <> ''),
  place          int     NOT NULL, -- the order in which flows are tried
  is_active      boolean NOT NULL,
  allow_own      boolean NOT NULL, -- the sender may approve too
  company_id     int,
  amount_from    numeric(20, 4) CHECK (amount_from >= 0),
  amount_below   numeric(20, 4) CHECK (amount_below > 0),
  value_id       int,
  sender_role_id int,
  PRIMARY KEY (tenant_id, flow_id),
  CONSTRAINT approval_flows_company FOREIGN KEY (tenant_id, company_id) REFERENCES companies,
  CONSTRAINT approval_flows_value FOREIGN KEY (tenant_id, value_id) REFERENCES dimension_values,
  CONSTRAINT approval_flows_role FOREIGN KEY (tenant_id, sender_role_id) REFERENCES roles,
  CONSTRAINT approval_flows_amounts CHECK (amount_from < amount_below)
);
CREATE UNIQUE INDEX approval_flows_name ON approval_flows (tenant_id, kind, lower(name));

CREATE TABLE approval_steps (
  tenant_id      int  NOT NULL,
  flow_id        int  NOT NULL,
  step_no        int  NOT NULL CHECK (step_no BETWEEN 1 AND 10),
  name           text NOT NULL CHECK (name <> ''),
  needed         int  NOT NULL CHECK (needed BETWEEN 1 AND 20), -- different people
  remind_days    int  CHECK (remind_days BETWEEN 1 AND 90),
  amount_from    numeric(20, 4) CHECK (amount_from >= 0),
  amount_below   numeric(20, 4) CHECK (amount_below > 0),
  value_id       int,
  sender_role_id int,
  PRIMARY KEY (tenant_id, flow_id, step_no),
  FOREIGN KEY (tenant_id, flow_id) REFERENCES approval_flows ON DELETE CASCADE,
  CONSTRAINT approval_steps_value FOREIGN KEY (tenant_id, value_id) REFERENCES dimension_values,
  CONSTRAINT approval_steps_role FOREIGN KEY (tenant_id, sender_role_id) REFERENCES roles,
  CONSTRAINT approval_steps_amounts CHECK (amount_from < amount_below)
);

-- An approver is a user, a role, or the manager of the sender when both are empty.
CREATE TABLE approval_step_approvers (
  tenant_id   int NOT NULL,
  approver_id int GENERATED ALWAYS AS IDENTITY,
  flow_id     int NOT NULL,
  step_no     int NOT NULL,
  user_id     int,
  role_id     int,
  after_days  int NOT NULL CHECK (after_days BETWEEN 0 AND 90), -- joins when the step has waited this long
  PRIMARY KEY (tenant_id, approver_id),
  FOREIGN KEY (tenant_id, flow_id, step_no) REFERENCES approval_steps ON DELETE CASCADE,
  CONSTRAINT approval_step_approvers_user FOREIGN KEY (tenant_id, user_id) REFERENCES users,
  CONSTRAINT approval_step_approvers_role FOREIGN KEY (tenant_id, role_id) REFERENCES roles,
  CONSTRAINT approval_step_approvers_once UNIQUE NULLS NOT DISTINCT (tenant_id, flow_id, step_no, user_id, role_id),
  CHECK (user_id IS NULL OR role_id IS NULL)
);

CREATE TABLE user_managers (
  tenant_id  int NOT NULL,
  user_id    int NOT NULL,
  manager_id int NOT NULL,
  PRIMARY KEY (tenant_id, user_id),
  FOREIGN KEY (tenant_id, user_id) REFERENCES users,
  CONSTRAINT user_managers_manager FOREIGN KEY (tenant_id, manager_id) REFERENCES users,
  CONSTRAINT user_managers_other CHECK (manager_id <> user_id)
);

-- While someone is away, the substitute may answer for them. Nothing is reassigned.
CREATE TABLE substitutes (
  tenant_id     int         NOT NULL,
  absence_id    int         GENERATED ALWAYS AS IDENTITY,
  user_id       int         NOT NULL,
  substitute_id int         NOT NULL,
  starts_at     timestamptz NOT NULL,
  ends_at       timestamptz NOT NULL,
  PRIMARY KEY (tenant_id, absence_id),
  FOREIGN KEY (tenant_id, user_id) REFERENCES users,
  CONSTRAINT substitutes_user FOREIGN KEY (tenant_id, substitute_id) REFERENCES users,
  CONSTRAINT substitutes_other CHECK (substitute_id <> user_id),
  CONSTRAINT substitutes_order CHECK (ends_at > starts_at)
);
CREATE INDEX substitutes_ends_at ON substitutes (tenant_id, ends_at);

-- A request keeps what was sent and its own copy of the steps, so that a change of a flow does
-- not touch it.
CREATE TABLE approval_requests (
  tenant_id    int         NOT NULL,
  request_id   int         GENERATED ALWAYS AS IDENTITY,
  kind         text        NOT NULL,
  company_id   int         NOT NULL,
  document_id  text        NOT NULL CHECK (document_id <> ''), -- the module's own number
  title        text        NOT NULL,
  amount       numeric(20, 4) NOT NULL,
  currency     text        NOT NULL,
  places       jsonb       NOT NULL, -- the dimension values of each line: [[1, 2], [3]]
  picture      jsonb       NOT NULL, -- what the approvers see
  content_hash bytea       NOT NULL,
  note         text        NOT NULL,
  flow_name    text        NOT NULL,
  allow_own    boolean     NOT NULL,
  sender_id    int         NOT NULL,
  prepared_by  int[]       NOT NULL, -- others who worked on it, and so cannot approve it
  sent_at      timestamptz NOT NULL DEFAULT now(),
  status       text        NOT NULL DEFAULT 'waiting'
    CHECK (status IN ('waiting', 'approved', 'rejected', 'withdrawn', 'outdated', 'finished')),
  step_no      int         NOT NULL DEFAULT 1, -- the step that waits, or the last one
  step_since   timestamptz NOT NULL DEFAULT now(),
  reminded_at  timestamptz,
  ended_at     timestamptz,
  result       text        NOT NULL DEFAULT '', -- the number of the completed document
  PRIMARY KEY (tenant_id, request_id),
  FOREIGN KEY (tenant_id, company_id) REFERENCES companies,
  FOREIGN KEY (tenant_id, sender_id) REFERENCES users
);
-- One live request for a document.
CREATE UNIQUE INDEX approval_requests_live ON approval_requests (tenant_id, kind, company_id, document_id)
  WHERE status IN ('waiting', 'approved');
CREATE INDEX approval_requests_waiting ON approval_requests (tenant_id, request_id) WHERE status = 'waiting';
CREATE INDEX approval_requests_sender ON approval_requests (tenant_id, sender_id, request_id);

CREATE TABLE approval_request_steps (
  tenant_id   int  NOT NULL,
  request_id  int  NOT NULL,
  step_no     int  NOT NULL,
  name        text NOT NULL,
  needed      int  NOT NULL,
  remind_days int,
  PRIMARY KEY (tenant_id, request_id, step_no),
  FOREIGN KEY (tenant_id, request_id) REFERENCES approval_requests
);

CREATE TABLE approval_request_approvers (
  tenant_id   int NOT NULL,
  approver_id int GENERATED ALWAYS AS IDENTITY,
  request_id  int NOT NULL,
  step_no     int NOT NULL,
  user_id     int,
  role_id     int,
  role_name   text, -- stays readable when the role is removed
  after_days  int NOT NULL,
  notified_at timestamptz,
  PRIMARY KEY (tenant_id, approver_id),
  FOREIGN KEY (tenant_id, request_id, step_no) REFERENCES approval_request_steps,
  FOREIGN KEY (tenant_id, user_id) REFERENCES users,
  CHECK (num_nonnulls(user_id, role_name) = 1)
);
CREATE INDEX approval_request_approvers_request ON approval_request_approvers (tenant_id, request_id, step_no);

-- One answer for each person in a step. Answers are only ever added.
CREATE TABLE approval_answers (
  tenant_id   int         NOT NULL,
  request_id  int         NOT NULL,
  step_no     int         NOT NULL,
  user_id     int         NOT NULL,
  for_user_id int, -- the absent user
  is_approval boolean     NOT NULL,
  comment     text        NOT NULL,
  answered_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, request_id, step_no, user_id),
  FOREIGN KEY (tenant_id, request_id, step_no) REFERENCES approval_request_steps,
  FOREIGN KEY (tenant_id, user_id) REFERENCES users,
  FOREIGN KEY (tenant_id, for_user_id) REFERENCES users,
  CHECK (is_approval OR comment <> ''),
  CHECK (for_user_id <> user_id)
);
CREATE INDEX approval_answers_user ON approval_answers (tenant_id, user_id, request_id);

-- An approver passes one step of one request to a colleague, who then answers for them.
CREATE TABLE approval_passes (
  tenant_id  int         NOT NULL,
  request_id int         NOT NULL,
  step_no    int         NOT NULL,
  user_id    int         NOT NULL, -- the approver
  to_user_id int         NOT NULL,
  reason     text        NOT NULL CHECK (reason <> ''),
  passed_at  timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, request_id, step_no, user_id, to_user_id),
  FOREIGN KEY (tenant_id, request_id, step_no) REFERENCES approval_request_steps,
  FOREIGN KEY (tenant_id, user_id) REFERENCES users,
  FOREIGN KEY (tenant_id, to_user_id) REFERENCES users,
  CHECK (to_user_id <> user_id)
);

CREATE TABLE notifications (
  tenant_id       int         NOT NULL,
  notification_id bigint      GENERATED ALWAYS AS IDENTITY,
  user_id         int         NOT NULL,
  created_at      timestamptz NOT NULL DEFAULT now(),
  subject         text        NOT NULL, -- what it is about, such as approval:12
  title           text        NOT NULL CHECK (title <> ''),
  detail          text        NOT NULL,
  link            text        NOT NULL CHECK (link ~ '^/[^/]'), -- a page of this system
  read_at         timestamptz,
  PRIMARY KEY (tenant_id, notification_id),
  FOREIGN KEY (tenant_id, user_id) REFERENCES users
);
CREATE INDEX notifications_user ON notifications (tenant_id, user_id, notification_id);
CREATE INDEX notifications_unread ON notifications (tenant_id, user_id) WHERE read_at IS NULL;
CREATE INDEX notifications_subject ON notifications (tenant_id, subject) WHERE read_at IS NULL;

-- +goose StatementBegin
DO $$
DECLARE
  t text;
BEGIN
  FOREACH t IN ARRAY ARRAY['approval_flows', 'approval_steps', 'approval_step_approvers', 'user_managers', 'substitutes',
                           'approval_requests', 'approval_request_steps', 'approval_request_approvers', 'approval_answers',
                           'approval_passes', 'notifications'] LOOP
    EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
    EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
    EXECUTE format('CREATE POLICY tenant ON %I USING (tenant_id = current_tenant_id())
                    WITH CHECK (tenant_id = current_tenant_id())', t);
  END LOOP;
END
$$;
-- +goose StatementEnd

GRANT SELECT, INSERT, UPDATE, DELETE ON approval_flows, user_managers TO erp_app;
GRANT SELECT, INSERT, DELETE ON approval_steps, approval_step_approvers, substitutes, notifications TO erp_app;
GRANT UPDATE (read_at) ON notifications TO erp_app;
-- What was sent and what was answered never changes.
GRANT SELECT, INSERT ON approval_requests, approval_request_steps, approval_request_approvers, approval_answers, approval_passes TO erp_app;
GRANT UPDATE (status, step_no, step_since, reminded_at, ended_at, result) ON approval_requests TO erp_app;
GRANT UPDATE (notified_at) ON approval_request_approvers TO erp_app;

-- +goose Down
DROP TABLE notifications, approval_passes, approval_answers, approval_request_approvers, approval_request_steps, approval_requests,
  substitutes, user_managers, approval_step_approvers, approval_steps, approval_flows;

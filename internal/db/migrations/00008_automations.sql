-- +goose Up
-- Automations: workflows drawn in the visual editor. A graph of nodes
-- (trigger, conditions, actions) runs on ticket events; an approval node
-- pauses the run until the approver answers.
CREATE TABLE automations (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id  uuid NOT NULL REFERENCES tenants(id),
    name       text NOT NULL CHECK (length(name) BETWEEN 1 AND 80),
    enabled    boolean NOT NULL DEFAULT false,
    graph      jsonb NOT NULL DEFAULT '{"nodes": [], "edges": []}',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, name)
);

CREATE TABLE automation_runs (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id     uuid NOT NULL REFERENCES tenants(id),
    automation_id uuid NOT NULL REFERENCES automations(id) ON DELETE CASCADE,
    ticket_id     uuid NOT NULL REFERENCES tickets(id) ON DELETE CASCADE,
    status        text NOT NULL CHECK (status IN ('running', 'waiting', 'done', 'failed')),
    node          text NOT NULL DEFAULT '',
    log           jsonb NOT NULL DEFAULT '[]',
    started_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX automation_runs_ticket ON automation_runs (ticket_id, started_at);
CREATE INDEX automation_runs_automation ON automation_runs (automation_id, started_at DESC);

-- An approval asked by a run. The approver answers from a link that
-- carries a secret token; only its hash is stored.
CREATE TABLE approvals (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id      uuid NOT NULL REFERENCES tenants(id),
    run_id         uuid NOT NULL REFERENCES automation_runs(id) ON DELETE CASCADE,
    ticket_id      uuid NOT NULL REFERENCES tickets(id) ON DELETE CASCADE,
    node           text NOT NULL,
    approver_name  text NOT NULL DEFAULT '',
    approver_email text NOT NULL,
    message        text NOT NULL DEFAULT '',
    token_hash     text NOT NULL UNIQUE,
    status         text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected')),
    comment        text NOT NULL DEFAULT '',
    decided_by     text NOT NULL DEFAULT '',
    created_at     timestamptz NOT NULL DEFAULT now(),
    decided_at     timestamptz
);
CREATE INDEX approvals_ticket ON approvals (ticket_id);
CREATE INDEX approvals_approver ON approvals (tenant_id, lower(approver_email), status);

-- In-app notifications, addressed by email so that people who are not
-- yet users (an approver from the directory) receive them when they sign in.
CREATE TABLE notifications (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id  uuid NOT NULL REFERENCES tenants(id),
    recipient  text NOT NULL,
    title      text NOT NULL,
    body       text NOT NULL DEFAULT '',
    link       text NOT NULL DEFAULT '',
    read_at    timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX notifications_recipient ON notifications (tenant_id, lower(recipient), created_at DESC);

-- Every email the platform sends. Without an SMTP server the message stays
-- here with status 'stored' and is readable from the admin console.
CREATE TABLE outbound_emails (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id  uuid NOT NULL REFERENCES tenants(id),
    ticket_id  uuid REFERENCES tickets(id) ON DELETE SET NULL,
    recipient  text NOT NULL,
    subject    text NOT NULL,
    body       text NOT NULL,
    status     text NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'sent', 'stored', 'failed')),
    error      text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    sent_at    timestamptz
);
CREATE INDEX outbound_emails_created ON outbound_emails (tenant_id, created_at DESC);

-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['automations', 'automation_runs', 'approvals', 'notifications', 'outbound_emails'] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format($p$CREATE POLICY tenant_isolation ON %I
            USING (tenant_id = current_setting('app.tenant_id', true)::uuid)
            WITH CHECK (tenant_id = current_setting('app.tenant_id', true)::uuid)$p$, t);
        EXECUTE format('GRANT SELECT, INSERT, UPDATE, DELETE ON %I TO itsm_app', t);
    END LOOP;
END
$$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE outbound_emails;
DROP TABLE notifications;
DROP TABLE approvals;
DROP TABLE automation_runs;
DROP TABLE automations;

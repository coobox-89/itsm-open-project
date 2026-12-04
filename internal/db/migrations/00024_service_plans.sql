-- +goose Up
-- Contracts and reports: SLA plans with their own calendar for customer
-- companies, fields of the tenant's own on tickets, views shared with the
-- team, and alarms from monitoring systems that open and close tickets.

-- An SLA plan is the service level of a contract: hours, holidays and
-- resolution targets. A company with a plan has its tickets measured on it.
CREATE TABLE sla_plans (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id    uuid NOT NULL REFERENCES tenants(id),
    name         text NOT NULL CHECK (length(name) BETWEEN 1 AND 80),
    contract     text NOT NULL DEFAULT '' CHECK (length(contract) <= 120),
    hours        jsonb NOT NULL,
    targets      jsonb NOT NULL,
    closed_dates text[] NOT NULL DEFAULT '{}',
    valid_until  date,
    updated_at   timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, name)
);
ALTER TABLE organizations ADD COLUMN sla_plan_id uuid REFERENCES sla_plans(id) ON DELETE SET NULL;

-- Fields of the tenant's own, shown in the ticket forms next to the ITIL
-- ones; values live in tickets.fields under keys starting with x_.
CREATE TABLE custom_fields (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id    uuid NOT NULL REFERENCES tenants(id),
    key          text NOT NULL CHECK (key ~ '^x_[a-z0-9_]{1,40}$'),
    label        text NOT NULL CHECK (length(label) BETWEEN 1 AND 80),
    kind         text NOT NULL CHECK (kind IN ('text', 'textarea', 'select', 'bool', 'number', 'date')),
    help         text NOT NULL DEFAULT '' CHECK (length(help) <= 200),
    options      jsonb NOT NULL DEFAULT '[]',
    ticket_types text[] NOT NULL DEFAULT '{}',
    position     int NOT NULL DEFAULT 0,
    active       boolean NOT NULL DEFAULT true,
    updated_at   timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, key)
);

-- A view can be shared with the whole service desk.
ALTER TABLE saved_views ADD COLUMN shared boolean NOT NULL DEFAULT false;

-- The ticket an alarm opened, so repeats add to it and the recovery
-- resolves it.
CREATE TABLE alarm_tickets (
    tenant_id  uuid NOT NULL REFERENCES tenants(id),
    alarm_key  text NOT NULL CHECK (length(alarm_key) BETWEEN 1 AND 300),
    ticket_id  uuid NOT NULL REFERENCES tickets(id) ON DELETE CASCADE,
    state      text NOT NULL,
    repeats    int NOT NULL DEFAULT 0,
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, alarm_key)
);

-- Tickets and notes opened by a monitoring alarm keep where they came from.
ALTER TABLE tickets DROP CONSTRAINT tickets_channel_check;
ALTER TABLE tickets ADD CONSTRAINT tickets_channel_check CHECK (channel IN ('web', 'email', 'event'));
ALTER TABLE ticket_comments DROP CONSTRAINT ticket_comments_channel_check;
ALTER TABLE ticket_comments ADD CONSTRAINT ticket_comments_channel_check CHECK (channel IN ('web', 'email', 'event'));

-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['sla_plans', 'custom_fields', 'alarm_tickets'] LOOP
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
DROP TABLE alarm_tickets;
UPDATE ticket_comments SET channel = 'web' WHERE channel = 'event';
UPDATE tickets SET channel = 'web' WHERE channel = 'event';
ALTER TABLE ticket_comments DROP CONSTRAINT ticket_comments_channel_check;
ALTER TABLE ticket_comments ADD CONSTRAINT ticket_comments_channel_check CHECK (channel IN ('web', 'email'));
ALTER TABLE tickets DROP CONSTRAINT tickets_channel_check;
ALTER TABLE tickets ADD CONSTRAINT tickets_channel_check CHECK (channel IN ('web', 'email'));
ALTER TABLE saved_views DROP COLUMN shared;
DROP TABLE custom_fields;
ALTER TABLE organizations DROP COLUMN sla_plan_id;
DROP TABLE sla_plans;

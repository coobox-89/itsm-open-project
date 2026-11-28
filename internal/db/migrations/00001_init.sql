-- +goose Up
-- +goose StatementBegin
DO $$
BEGIN
    IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'itsm_app') THEN
        CREATE ROLE itsm_app NOLOGIN;
    END IF;
END
$$;
-- +goose StatementEnd

-- The application switches to itsm_app inside every tenant transaction, so
-- Row-Level Security applies even when the connection user owns the tables.
GRANT itsm_app TO CURRENT_USER;

CREATE TABLE tenants (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name       text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE tickets (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id    uuid NOT NULL REFERENCES tenants(id),
    number       bigint GENERATED ALWAYS AS IDENTITY,
    type         text NOT NULL CHECK (type IN ('incident', 'request')),
    title        text NOT NULL CHECK (length(title) BETWEEN 1 AND 300),
    description  text NOT NULL DEFAULT '',
    requester    text NOT NULL DEFAULT '',
    category     text NOT NULL DEFAULT 'Altro',
    priority     smallint NOT NULL DEFAULT 3 CHECK (priority BETWEEN 1 AND 4),
    status       text NOT NULL DEFAULT 'new'
                 CHECK (status IN ('new', 'in_progress', 'pending', 'resolved', 'closed')),
    reopened     integer NOT NULL DEFAULT 0,
    sentiment    real,
    sla_breached_at timestamptz,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    resolved_at  timestamptz
);
CREATE INDEX tickets_tenant_status ON tickets (tenant_id, status, created_at DESC);

-- Status history drives SLA pauses ("pending" stops the clock).
CREATE TABLE ticket_status_events (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    tenant_id  uuid NOT NULL REFERENCES tenants(id),
    ticket_id  uuid NOT NULL REFERENCES tickets(id) ON DELETE CASCADE,
    status     text NOT NULL,
    at         timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ticket_status_events_ticket ON ticket_status_events (ticket_id, at);

CREATE TABLE xla_responses (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id  uuid NOT NULL REFERENCES tenants(id),
    ticket_id  uuid NOT NULL UNIQUE REFERENCES tickets(id) ON DELETE CASCADE,
    csat       smallint CHECK (csat BETWEEN 1 AND 5),
    ces        smallint CHECK (ces BETWEEN 1 AND 7),
    comment    text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now()
);

-- AI decision log: what was asked, what came back, what the person decided.
CREATE TABLE ai_interactions (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id      uuid NOT NULL REFERENCES tenants(id),
    ticket_id      uuid REFERENCES tickets(id) ON DELETE SET NULL,
    feature        text NOT NULL,
    provider       text NOT NULL,
    model          text NOT NULL,
    prompt_version text NOT NULL,
    redacted_input text NOT NULL DEFAULT '',
    redactions     integer NOT NULL DEFAULT 0,
    output         jsonb NOT NULL,
    fallback       boolean NOT NULL DEFAULT false,
    latency_ms     integer NOT NULL DEFAULT 0,
    decision       text CHECK (decision IN ('accepted', 'edited', 'discarded')),
    decided_at     timestamptz,
    created_at     timestamptz NOT NULL DEFAULT now()
);

-- Append-only, hash-chained audit log (tamper-evident).
CREATE TABLE audit_events (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    tenant_id  uuid NOT NULL REFERENCES tenants(id),
    actor      text NOT NULL,
    action     text NOT NULL,
    entity     text NOT NULL,
    entity_id  text NOT NULL,
    data       jsonb NOT NULL DEFAULT '{}',
    at         timestamptz NOT NULL DEFAULT now(),
    prev_hash  text NOT NULL,
    hash       text NOT NULL
);
CREATE INDEX audit_events_tenant ON audit_events (tenant_id, id);

-- Row-Level Security on every tenant table.
-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['tickets', 'ticket_status_events', 'xla_responses', 'ai_interactions', 'audit_events'] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format($p$CREATE POLICY tenant_isolation ON %I
            USING (tenant_id = current_setting('app.tenant_id', true)::uuid)
            WITH CHECK (tenant_id = current_setting('app.tenant_id', true)::uuid)$p$, t);
    END LOOP;
END
$$;
-- +goose StatementEnd

-- Tenants are managed by the platform (the table owner), which is not
-- subject to RLS here; inside a tenant transaction itsm_app sees only itself.
ALTER TABLE tenants ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_self ON tenants TO itsm_app
    USING (id = current_setting('app.tenant_id', true)::uuid);

GRANT SELECT ON tenants TO itsm_app;
GRANT SELECT, INSERT, UPDATE ON tickets, ticket_status_events, xla_responses, ai_interactions TO itsm_app;
GRANT SELECT, INSERT ON audit_events TO itsm_app;
-- Audit events can never be changed or removed by the application.
REVOKE UPDATE, DELETE ON audit_events FROM itsm_app;

-- +goose Down
DROP TABLE audit_events, ai_interactions, xla_responses, ticket_status_events, tickets, tenants;

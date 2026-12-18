-- +goose Up
-- Running the desk: time worked on tickets, rules that fire after a time
-- without activity, retention and the right to be forgotten, webhooks and
-- API tokens for integrations, and two-step sign-in.

-- Time worked on a ticket, for billing customer companies and for reports.
CREATE TABLE time_entries (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id  uuid NOT NULL REFERENCES tenants(id),
    ticket_id  uuid NOT NULL REFERENCES tickets(id) ON DELETE CASCADE,
    person     text NOT NULL,
    minutes    int NOT NULL CHECK (minutes BETWEEN 1 AND 1440),
    billable   boolean NOT NULL DEFAULT true,
    work_date  date NOT NULL,
    note       text NOT NULL DEFAULT '' CHECK (length(note) <= 500),
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX time_entries_ticket ON time_entries (ticket_id);
CREATE INDEX time_entries_date ON time_entries (tenant_id, work_date);

-- Webhooks: every ticket event of the chosen kinds is posted, signed, to
-- an address of the customer's.
CREATE TABLE webhooks (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   uuid NOT NULL REFERENCES tenants(id),
    name        text NOT NULL CHECK (length(name) BETWEEN 1 AND 80),
    url         text NOT NULL CHECK (url ~ '^https?://'),
    secret_enc  text NOT NULL,
    events      text[] NOT NULL DEFAULT '{}',
    active      boolean NOT NULL DEFAULT true,
    last_status int NOT NULL DEFAULT 0,
    last_error  text NOT NULL DEFAULT '',
    last_at     timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE webhook_deliveries (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   uuid NOT NULL REFERENCES tenants(id),
    webhook_id  uuid NOT NULL REFERENCES webhooks(id) ON DELETE CASCADE,
    event       text NOT NULL,
    ticket_key  text NOT NULL DEFAULT '',
    status      int NOT NULL DEFAULT 0,
    error       text NOT NULL DEFAULT '',
    duration_ms int NOT NULL DEFAULT 0,
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX webhook_deliveries_hook ON webhook_deliveries (webhook_id, created_at DESC);

-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['time_entries', 'webhooks', 'webhook_deliveries'] LOOP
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

-- API tokens act in one workspace with a role. Only the hash of the token
-- is kept; like the accounts, they are reached by the auth package only.
CREATE TABLE api_tokens (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id    uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    name         text NOT NULL CHECK (length(name) BETWEEN 1 AND 80),
    prefix       text NOT NULL,
    token_hash   text NOT NULL UNIQUE,
    role         text NOT NULL CHECK (role IN ('admin', 'agent')),
    created_by   text NOT NULL DEFAULT '',
    created_at   timestamptz NOT NULL DEFAULT now(),
    expires_at   timestamptz,
    last_used_at timestamptz,
    revoked_at   timestamptz
);
CREATE INDEX api_tokens_tenant ON api_tokens (tenant_id);
REVOKE ALL ON api_tokens FROM itsm_app;

-- Two-step sign-in with an authenticator app (TOTP). The secret is
-- encrypted; recovery codes are kept as hashes and used once.
ALTER TABLE users ADD COLUMN totp_secret text;
ALTER TABLE users ADD COLUMN totp_enabled_at timestamptz;
ALTER TABLE users ADD COLUMN recovery_codes text[] NOT NULL DEFAULT '{}';
-- The last time step accepted, so that a code works once.
ALTER TABLE users ADD COLUMN totp_last_step bigint NOT NULL DEFAULT 0;

-- Retention deletes old closed tickets; forgetting a person rewrites their
-- name in the records that keep it.
GRANT DELETE ON tickets TO itsm_app;
GRANT DELETE ON inbound_emails TO itsm_app;

-- +goose Down
REVOKE DELETE ON inbound_emails FROM itsm_app;
REVOKE DELETE ON tickets FROM itsm_app;
ALTER TABLE users DROP COLUMN totp_last_step, DROP COLUMN recovery_codes, DROP COLUMN totp_enabled_at, DROP COLUMN totp_secret;
DROP TABLE api_tokens;
DROP TABLE webhook_deliveries, webhooks, time_entries;

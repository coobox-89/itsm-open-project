-- +goose Up
-- AI providers connected by each tenant with its own API key. The key is
-- stored only encrypted (api_key_enc); api_key_hint keeps the last 4 characters.
CREATE TABLE ai_connections (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id     uuid NOT NULL REFERENCES tenants(id),
    provider      text NOT NULL CHECK (length(provider) BETWEEN 1 AND 40),
    label         text NOT NULL CHECK (length(label) BETWEEN 1 AND 80),
    api_key_enc   text,
    api_key_hint  text NOT NULL DEFAULT '',
    base_url      text NOT NULL DEFAULT '',
    model         text NOT NULL CHECK (length(model) BETWEEN 1 AND 200),
    active        boolean NOT NULL DEFAULT false,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    last_test_at  timestamptz,
    last_test_ok  boolean,
    last_test_msg text NOT NULL DEFAULT ''
);
-- At most one connection in use per tenant.
CREATE UNIQUE INDEX ai_connections_one_active ON ai_connections (tenant_id) WHERE active;

ALTER TABLE ai_connections ENABLE ROW LEVEL SECURITY;
ALTER TABLE ai_connections FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON ai_connections
    USING (tenant_id = current_setting('app.tenant_id', true)::uuid)
    WITH CHECK (tenant_id = current_setting('app.tenant_id', true)::uuid);
GRANT SELECT, INSERT, UPDATE, DELETE ON ai_connections TO itsm_app;

-- +goose Down
DROP TABLE ai_connections;

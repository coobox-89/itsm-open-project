-- +goose Up
-- Working together on a ticket: who follows it, who is looking at it right
-- now, and checklists with reusable templates.

-- People who asked to hear about a ticket, or were mentioned in it.
CREATE TABLE ticket_followers (
    tenant_id  uuid NOT NULL REFERENCES tenants(id),
    ticket_id  uuid NOT NULL REFERENCES tickets(id) ON DELETE CASCADE,
    person     text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (ticket_id, person)
);

-- Who has the ticket open, and whether they are writing: a heartbeat
-- every few seconds, so two agents do not answer the same requester.
CREATE TABLE ticket_presence (
    tenant_id uuid NOT NULL REFERENCES tenants(id),
    ticket_id uuid NOT NULL REFERENCES tickets(id) ON DELETE CASCADE,
    person    text NOT NULL,
    editing   boolean NOT NULL DEFAULT false,
    seen_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (ticket_id, person)
);

-- A list of steps used again and again; with auto on, it is added to every
-- new ticket of its type and category.
CREATE TABLE checklist_templates (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   uuid NOT NULL REFERENCES tenants(id),
    name        text NOT NULL CHECK (length(name) BETWEEN 1 AND 120),
    ticket_type text NOT NULL DEFAULT '',
    category    text NOT NULL DEFAULT '',
    items       text[] NOT NULL,
    auto        boolean NOT NULL DEFAULT false,
    updated_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, name)
);

CREATE TABLE ticket_checklist (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id  uuid NOT NULL REFERENCES tenants(id),
    ticket_id  uuid NOT NULL REFERENCES tickets(id) ON DELETE CASCADE,
    position   int NOT NULL,
    text       text NOT NULL CHECK (length(text) BETWEEN 1 AND 300),
    done       boolean NOT NULL DEFAULT false,
    done_by    text NOT NULL DEFAULT '',
    done_at    timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ticket_checklist_ticket ON ticket_checklist (ticket_id, position);

-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['ticket_followers', 'ticket_presence', 'checklist_templates', 'ticket_checklist'] LOOP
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
DROP TABLE ticket_checklist;
DROP TABLE checklist_templates;
DROP TABLE ticket_presence;
DROP TABLE ticket_followers;

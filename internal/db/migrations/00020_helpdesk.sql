-- +goose Up
-- The everyday work of a help desk: customer companies, attachments, tags,
-- links between tickets and merging, canned responses, macros, signatures
-- and email that opens and answers tickets.

-- Customer companies served by the desk (an MSP serves many). People and
-- tickets name their company, as they name their category and assignee.
CREATE TABLE organizations (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id  uuid NOT NULL REFERENCES tenants(id),
    name       text NOT NULL CHECK (length(name) BETWEEN 1 AND 120),
    -- Email domains of the company: a message from one of them is filed
    -- under the company.
    domains    text[] NOT NULL DEFAULT '{}',
    vat        text NOT NULL DEFAULT '',
    phone      text NOT NULL DEFAULT '',
    notes      text NOT NULL DEFAULT '',
    active     boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, name)
);

ALTER TABLE people ADD COLUMN organization text NOT NULL DEFAULT '';
ALTER TABLE tickets ADD COLUMN organization text NOT NULL DEFAULT '';
ALTER TABLE tickets ADD COLUMN tags text[] NOT NULL DEFAULT '{}';
-- A duplicate merged into another ticket names it by code (INC-12).
ALTER TABLE tickets ADD COLUMN merged_into text NOT NULL DEFAULT '';
CREATE INDEX tickets_tags ON tickets USING gin (tags);
CREATE INDEX tickets_organization ON tickets (tenant_id, organization);

-- The company is searchable like the requester.
ALTER TABLE tickets DROP COLUMN search_text;
ALTER TABLE tickets ADD COLUMN search_text text GENERATED ALWAYS AS (
    translate(lower(
        CASE type WHEN 'request' THEN 'REQ-' WHEN 'problem' THEN 'PRB-' WHEN 'change' THEN 'CHG-' ELSE 'INC-' END ||
        number::text || ' ' || title || ' ' || requester || ' ' || assignee || ' ' || category || ' ' ||
        organization || ' ' || description),
        'àáâäèéêëìíîïòóôöùúûü', 'aaaaeeeeiiiioooouuuu')
) STORED;

-- Links between tickets. "related" goes both ways; "parent" reads
-- "a is the parent of b".
CREATE TABLE ticket_links (
    tenant_id  uuid NOT NULL REFERENCES tenants(id),
    a          uuid NOT NULL REFERENCES tickets(id) ON DELETE CASCADE,
    b          uuid NOT NULL REFERENCES tickets(id) ON DELETE CASCADE,
    kind       text NOT NULL CHECK (kind IN ('related', 'parent')),
    created_by text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (a, b),
    CHECK (a <> b)
);
CREATE INDEX ticket_links_b ON ticket_links (b);

-- Files on a ticket, on one of its messages or waiting for the message
-- they will be sent with (comment_id still empty).
CREATE TABLE attachments (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id    uuid NOT NULL REFERENCES tenants(id),
    ticket_id    uuid NOT NULL REFERENCES tickets(id) ON DELETE CASCADE,
    comment_id   uuid REFERENCES ticket_comments(id) ON DELETE CASCADE,
    name         text NOT NULL CHECK (length(name) BETWEEN 1 AND 255),
    content_type text NOT NULL,
    size         integer NOT NULL CHECK (size >= 0),
    sha256       text NOT NULL,
    data         bytea NOT NULL,
    -- inline marks the images an email showed in its text.
    inline       boolean NOT NULL DEFAULT false,
    -- pending files wait in the editor for the message they go with:
    -- only their author sees them until it is sent.
    pending      boolean NOT NULL DEFAULT false,
    uploaded_by  text NOT NULL DEFAULT '',
    created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX attachments_ticket ON attachments (ticket_id, created_at);

-- Comments remember where they came from: the app or an email.
ALTER TABLE ticket_comments ADD COLUMN channel text NOT NULL DEFAULT 'web' CHECK (channel IN ('web', 'email'));
ALTER TABLE tickets ADD COLUMN channel text NOT NULL DEFAULT 'web' CHECK (channel IN ('web', 'email'));

-- Canned responses: texts agents call up while writing, by keyword.
CREATE TABLE canned_responses (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id  uuid NOT NULL REFERENCES tenants(id),
    name       text NOT NULL CHECK (length(name) BETWEEN 1 AND 80),
    keyword    text NOT NULL DEFAULT '' CHECK (keyword ~ '^[a-z0-9_-]{0,30}$'),
    body       text NOT NULL CHECK (length(body) BETWEEN 1 AND 20000),
    active     boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, name)
);

-- Macros change several things of a ticket in one click.
CREATE TABLE macros (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id  uuid NOT NULL REFERENCES tenants(id),
    name       text NOT NULL CHECK (length(name) BETWEEN 1 AND 80),
    actions    jsonb NOT NULL DEFAULT '{}',
    active     boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, name)
);

-- Signatures closing the replies of a team ('' is everyone else).
CREATE TABLE signatures (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id  uuid NOT NULL REFERENCES tenants(id),
    team       text NOT NULL DEFAULT '',
    body       text NOT NULL CHECK (length(body) BETWEEN 1 AND 2000),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, team)
);

-- Mailboxes read by the worker: each new message opens a ticket, a reply
-- (the ticket code in the subject) is added to its ticket.
CREATE TABLE mailboxes (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id     uuid NOT NULL REFERENCES tenants(id),
    name          text NOT NULL CHECK (length(name) BETWEEN 1 AND 80),
    kind          text NOT NULL CHECK (kind IN ('imap', 'microsoft')),
    -- IMAP: host, port, TLS, user and folder. Microsoft 365: the Entra
    -- tenant and app, the mailbox address in username.
    host          text NOT NULL DEFAULT '',
    port          integer NOT NULL DEFAULT 993,
    tls           boolean NOT NULL DEFAULT true,
    username      text NOT NULL DEFAULT '',
    secret_enc    text,
    folder        text NOT NULL DEFAULT 'INBOX',
    ms_tenant     text NOT NULL DEFAULT '',
    ms_client_id  text NOT NULL DEFAULT '',
    -- What new tickets get.
    ticket_type   text NOT NULL DEFAULT 'incident' CHECK (ticket_type IN ('incident', 'request')),
    category      text NOT NULL DEFAULT '',
    -- Unknown senders join the directory as requesters.
    add_senders   boolean NOT NULL DEFAULT true,
    active        boolean NOT NULL DEFAULT true,
    last_check_at timestamptz,
    last_error    text NOT NULL DEFAULT '',
    imported      integer NOT NULL DEFAULT 0,
    created_at    timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, name)
);

-- Every message read, so a message is never imported twice.
CREATE TABLE inbound_emails (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   uuid NOT NULL REFERENCES tenants(id),
    mailbox_id  uuid REFERENCES mailboxes(id) ON DELETE SET NULL,
    message_id  text NOT NULL,
    sender      text NOT NULL DEFAULT '',
    subject     text NOT NULL DEFAULT '',
    ticket_id   uuid REFERENCES tickets(id) ON DELETE SET NULL,
    outcome     text NOT NULL CHECK (outcome IN ('created', 'appended', 'ignored', 'failed')),
    note        text NOT NULL DEFAULT '',
    received_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, message_id)
);
CREATE INDEX inbound_emails_received ON inbound_emails (tenant_id, received_at DESC);

-- Filters applied to incoming messages before they become tickets.
CREATE TABLE mail_filters (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id  uuid NOT NULL REFERENCES tenants(id),
    name       text NOT NULL CHECK (length(name) BETWEEN 1 AND 80),
    position   integer NOT NULL DEFAULT 0,
    field      text NOT NULL CHECK (field IN ('from', 'to', 'subject', 'body')),
    op         text NOT NULL CHECK (op IN ('contains', 'not_contains', 'equals', 'ends_with')),
    value      text NOT NULL CHECK (length(value) BETWEEN 1 AND 200),
    -- Actions: ignore the message, or set what the ticket gets.
    ignore     boolean NOT NULL DEFAULT false,
    set_type     text NOT NULL DEFAULT '' CHECK (set_type IN ('', 'incident', 'request')),
    set_category text NOT NULL DEFAULT '',
    set_priority smallint NOT NULL DEFAULT 0 CHECK (set_priority BETWEEN 0 AND 4),
    set_assignee text NOT NULL DEFAULT '',
    set_organization text NOT NULL DEFAULT '',
    add_tags   text[] NOT NULL DEFAULT '{}',
    active     boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, name)
);

-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['organizations', 'ticket_links', 'attachments', 'canned_responses', 'macros',
                             'signatures', 'mailboxes', 'inbound_emails', 'mail_filters'] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format($p$CREATE POLICY tenant_isolation ON %I
            USING (tenant_id = current_setting('app.tenant_id', true)::uuid)
            WITH CHECK (tenant_id = current_setting('app.tenant_id', true)::uuid)$p$, t);
    END LOOP;
END
$$;
-- +goose StatementEnd

GRANT SELECT, INSERT, UPDATE, DELETE ON organizations, ticket_links, attachments, canned_responses, macros,
    signatures, mailboxes, mail_filters TO itsm_app;
GRANT SELECT, INSERT, UPDATE ON inbound_emails TO itsm_app;
-- Merging moves the messages of the duplicate to the ticket kept.
GRANT UPDATE ON ticket_comments TO itsm_app;

-- +goose Down
REVOKE UPDATE ON ticket_comments FROM itsm_app;
DROP TABLE mail_filters, inbound_emails, mailboxes, signatures, macros, canned_responses, attachments, ticket_links, organizations;
ALTER TABLE ticket_comments DROP COLUMN channel;
ALTER TABLE tickets DROP COLUMN search_text;
ALTER TABLE tickets ADD COLUMN search_text text GENERATED ALWAYS AS (
    translate(lower(
        CASE type WHEN 'request' THEN 'REQ-' WHEN 'problem' THEN 'PRB-' WHEN 'change' THEN 'CHG-' ELSE 'INC-' END ||
        number::text || ' ' || title || ' ' || requester || ' ' || assignee || ' ' || category || ' ' || description),
        'àáâäèéêëìíîïòóôöùúûü', 'aaaaeeeeiiiioooouuuu')
) STORED;
ALTER TABLE tickets DROP COLUMN channel, DROP COLUMN merged_into, DROP COLUMN tags, DROP COLUMN organization;
ALTER TABLE people DROP COLUMN organization;

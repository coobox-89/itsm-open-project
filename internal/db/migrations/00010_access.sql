-- +goose Up
-- Access follows the directory: every active person of a workspace may sign
-- in to it with their role. Links to set a password serve invites and
-- forgotten passwords; only the hash of their secret is stored.
CREATE TABLE password_links (
    token_hash text PRIMARY KEY,
    user_id    uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    purpose    text NOT NULL CHECK (purpose IN ('invite', 'reset')),
    expires_at timestamptz NOT NULL,
    used_at    timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX password_links_user ON password_links (user_id);
REVOKE ALL ON password_links FROM itsm_app;

-- The manager of a person approves their requests.
ALTER TABLE people ADD COLUMN manager text NOT NULL DEFAULT '';

-- Emails that could not be delivered are tried again a few times.
ALTER TABLE outbound_emails ADD COLUMN attempts int NOT NULL DEFAULT 0;

-- A workflow that meets an approval the process already asked follows that
-- answer instead of asking the approver a second time.
ALTER TABLE approvals ADD COLUMN follows uuid REFERENCES approvals(id) ON DELETE CASCADE;

-- SLA warnings are sent once per ticket.
ALTER TABLE tickets ADD COLUMN sla_warned_at timestamptz;

-- People added to a directory before access followed it get their access
-- now, once, for the accounts that already exist.
ALTER TABLE people NO FORCE ROW LEVEL SECURITY;
INSERT INTO memberships (tenant_id, user_id, role)
SELECT p.tenant_id, u.id, p.role FROM people p JOIN users u ON u.email = lower(p.email)
WHERE p.active
ON CONFLICT (tenant_id, user_id) DO NOTHING;
ALTER TABLE people FORCE ROW LEVEL SECURITY;

-- +goose Down
ALTER TABLE approvals DROP COLUMN follows;
ALTER TABLE tickets DROP COLUMN sla_warned_at;
ALTER TABLE outbound_emails DROP COLUMN attempts;
ALTER TABLE people DROP COLUMN manager;
DROP TABLE password_links;

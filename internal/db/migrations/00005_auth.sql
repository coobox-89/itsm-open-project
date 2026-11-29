-- +goose Up
-- Accounts and workspace memberships. Users are platform-wide (one person can
-- belong to several tenants), so these tables sit outside Row-Level Security
-- and are reached only by the auth package, never by tenant code.
CREATE TABLE users (
    id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    email              text NOT NULL CHECK (email = lower(email) AND email ~ '^[^@\s]+@[^@\s]+$'),
    name               text NOT NULL CHECK (length(name) BETWEEN 1 AND 120),
    password_hash      text,
    email_verified     boolean NOT NULL DEFAULT false,
    tokens_valid_after timestamptz NOT NULL DEFAULT '1970-01-01T00:00:00Z',
    created_at         timestamptz NOT NULL DEFAULT now(),
    last_login_at      timestamptz
);
CREATE UNIQUE INDEX users_email ON users (email);

-- Sign-in identities from Google, GitHub and Microsoft.
CREATE TABLE user_identities (
    provider   text NOT NULL CHECK (provider IN ('google', 'github', 'microsoft')),
    subject    text NOT NULL,
    user_id    uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    email      text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (provider, subject)
);
CREATE INDEX user_identities_user ON user_identities (user_id);

CREATE TABLE memberships (
    tenant_id  uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    user_id    uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role       text NOT NULL CHECK (role IN ('admin', 'agent', 'requester')),
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, user_id)
);
CREATE INDEX memberships_user ON memberships (user_id);

REVOKE ALL ON users, user_identities, memberships FROM itsm_app;

-- +goose Down
DROP TABLE memberships, user_identities, users;

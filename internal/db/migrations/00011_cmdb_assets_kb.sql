-- +goose Up
-- CMDB: configuration items and the relations between them.
CREATE TABLE configuration_items (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id     uuid NOT NULL REFERENCES tenants(id),
    name          text NOT NULL CHECK (length(name) BETWEEN 1 AND 120),
    type          text NOT NULL CHECK (type IN ('service', 'application', 'server', 'database', 'network', 'storage', 'workstation', 'printer', 'cloud', 'other')),
    status        text NOT NULL DEFAULT 'active' CHECK (status IN ('planned', 'active', 'maintenance', 'retired')),
    environment   text NOT NULL DEFAULT 'production' CHECK (environment IN ('production', 'staging', 'test', 'development')),
    criticality   smallint NOT NULL DEFAULT 3 CHECK (criticality BETWEEN 1 AND 4),
    owner         text NOT NULL DEFAULT '',
    support_group text NOT NULL DEFAULT '',
    location      text NOT NULL DEFAULT '',
    description   text NOT NULL DEFAULT '',
    attributes    jsonb NOT NULL DEFAULT '{}',
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX configuration_items_name ON configuration_items (tenant_id, lower(name));
CREATE INDEX configuration_items_type ON configuration_items (tenant_id, type, status);

-- "source <kind> target": the source relies on the target, so a fault of the
-- target impacts the source and everything that relies on it.
CREATE TABLE ci_relations (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id  uuid NOT NULL REFERENCES tenants(id),
    source_id  uuid NOT NULL REFERENCES configuration_items(id) ON DELETE CASCADE,
    target_id  uuid NOT NULL REFERENCES configuration_items(id) ON DELETE CASCADE,
    kind       text NOT NULL CHECK (kind IN ('depends_on', 'runs_on', 'hosted_on', 'uses', 'connects_to')),
    created_at timestamptz NOT NULL DEFAULT now(),
    CHECK (source_id <> target_id),
    UNIQUE (source_id, target_id, kind)
);
CREATE INDEX ci_relations_target ON ci_relations (target_id);

-- Asset management: the physical and virtual things the organisation owns.
CREATE TABLE assets (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id     uuid NOT NULL REFERENCES tenants(id),
    number        bigint GENERATED ALWAYS AS IDENTITY,
    tag           text NOT NULL CHECK (length(tag) BETWEEN 1 AND 60),
    name          text NOT NULL CHECK (length(name) BETWEEN 1 AND 160),
    category      text NOT NULL CHECK (category IN ('laptop', 'desktop', 'monitor', 'phone', 'tablet', 'server', 'network', 'printer', 'peripheral', 'vehicle', 'furniture', 'other')),
    status        text NOT NULL DEFAULT 'in_stock' CHECK (status IN ('ordered', 'in_stock', 'in_use', 'in_repair', 'retired', 'disposed')),
    manufacturer  text NOT NULL DEFAULT '',
    model         text NOT NULL DEFAULT '',
    serial        text NOT NULL DEFAULT '',
    assigned_to   text NOT NULL DEFAULT '',
    location      text NOT NULL DEFAULT '',
    supplier      text NOT NULL DEFAULT '',
    purchase_date date,
    cost          numeric(12, 2) CHECK (cost IS NULL OR cost >= 0),
    warranty_end  date,
    ci_id         uuid REFERENCES configuration_items(id) ON DELETE SET NULL,
    notes         text NOT NULL DEFAULT '',
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX assets_tag ON assets (tenant_id, lower(tag));
CREATE INDEX assets_assigned ON assets (tenant_id, lower(assigned_to));
CREATE UNIQUE INDEX assets_serial ON assets (tenant_id, lower(serial)) WHERE serial <> '';

-- The life of an asset: purchase, assignments, repairs, disposal.
CREATE TABLE asset_events (
    id        bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    tenant_id uuid NOT NULL REFERENCES tenants(id),
    asset_id  uuid NOT NULL REFERENCES assets(id) ON DELETE CASCADE,
    actor     text NOT NULL,
    action    text NOT NULL,
    detail    text NOT NULL DEFAULT '',
    at        timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX asset_events_asset ON asset_events (asset_id, at DESC);

-- Knowledge base articles, searched in Italian.
CREATE TABLE kb_articles (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id    uuid NOT NULL REFERENCES tenants(id),
    number       bigint GENERATED ALWAYS AS IDENTITY,
    title        text NOT NULL CHECK (length(title) BETWEEN 1 AND 200),
    summary      text NOT NULL DEFAULT '',
    body         text NOT NULL DEFAULT '',
    category     text NOT NULL DEFAULT '',
    tags         text[] NOT NULL DEFAULT '{}',
    status       text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'published', 'archived')),
    audience     text NOT NULL DEFAULT 'internal' CHECK (audience IN ('internal', 'public')),
    author       text NOT NULL DEFAULT '',
    version      integer NOT NULL DEFAULT 1,
    views        integer NOT NULL DEFAULT 0,
    helpful      integer NOT NULL DEFAULT 0,
    not_helpful  integer NOT NULL DEFAULT 0,
    review_at    date,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    published_at timestamptz,
    search       tsvector GENERATED ALWAYS AS (
        setweight(to_tsvector('italian', title), 'A') ||
        setweight(to_tsvector('italian', summary), 'B') ||
        setweight(to_tsvector('italian', body), 'C')
    ) STORED
);
CREATE INDEX kb_articles_search ON kb_articles USING gin (search);
CREATE INDEX kb_articles_status ON kb_articles (tenant_id, status, updated_at DESC);

-- Every saved version of an article, for review and rollback.
CREATE TABLE kb_article_versions (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    tenant_id  uuid NOT NULL REFERENCES tenants(id),
    article_id uuid NOT NULL REFERENCES kb_articles(id) ON DELETE CASCADE,
    version    integer NOT NULL,
    title      text NOT NULL,
    summary    text NOT NULL,
    body       text NOT NULL,
    author     text NOT NULL,
    at         timestamptz NOT NULL DEFAULT now(),
    UNIQUE (article_id, version)
);

-- One vote per person and article: "was this useful?".
CREATE TABLE kb_votes (
    tenant_id  uuid NOT NULL REFERENCES tenants(id),
    article_id uuid NOT NULL REFERENCES kb_articles(id) ON DELETE CASCADE,
    voter      text NOT NULL,
    helpful    boolean NOT NULL,
    at         timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (article_id, voter)
);

-- Links from tickets to configuration items, assets and articles.
CREATE TABLE ticket_cis (
    tenant_id  uuid NOT NULL REFERENCES tenants(id),
    ticket_id  uuid NOT NULL REFERENCES tickets(id) ON DELETE CASCADE,
    ci_id      uuid NOT NULL REFERENCES configuration_items(id) ON DELETE CASCADE,
    linked_by  text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (ticket_id, ci_id)
);
CREATE INDEX ticket_cis_ci ON ticket_cis (ci_id);
CREATE TABLE ticket_assets (
    tenant_id  uuid NOT NULL REFERENCES tenants(id),
    ticket_id  uuid NOT NULL REFERENCES tickets(id) ON DELETE CASCADE,
    asset_id   uuid NOT NULL REFERENCES assets(id) ON DELETE CASCADE,
    linked_by  text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (ticket_id, asset_id)
);
CREATE INDEX ticket_assets_asset ON ticket_assets (asset_id);
CREATE TABLE ticket_articles (
    tenant_id  uuid NOT NULL REFERENCES tenants(id),
    ticket_id  uuid NOT NULL REFERENCES tickets(id) ON DELETE CASCADE,
    article_id uuid NOT NULL REFERENCES kb_articles(id) ON DELETE CASCADE,
    linked_by  text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (ticket_id, article_id)
);
CREATE INDEX ticket_articles_article ON ticket_articles (article_id);

-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['configuration_items', 'ci_relations', 'assets', 'asset_events', 'kb_articles',
                             'kb_article_versions', 'kb_votes', 'ticket_cis', 'ticket_assets', 'ticket_articles'] LOOP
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
-- History is append-only.
REVOKE UPDATE, DELETE ON asset_events, kb_article_versions FROM itsm_app;

-- +goose Down
DROP TABLE ticket_articles, ticket_assets, ticket_cis, kb_votes, kb_article_versions, kb_articles,
    asset_events, assets, ci_relations, configuration_items;

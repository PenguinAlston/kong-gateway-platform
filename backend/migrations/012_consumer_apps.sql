-- Consumer Apps and API subscriptions. Additive and idempotent.
-- Existing credentials attach to a per-tenant default App that keeps the
-- previous Kong consumer username {tenant}--consumer--default.

CREATE TABLE IF NOT EXISTS consumer_apps (
    id                VARCHAR(36) PRIMARY KEY,
    tenant_id         VARCHAR(36)  NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    name              VARCHAR(128) NOT NULL,
    slug              VARCHAR(64)  NOT NULL,
    description       VARCHAR(512) NOT NULL DEFAULT '',
    status            VARCHAR(32)  NOT NULL DEFAULT 'active',
    is_default        BOOLEAN      NOT NULL DEFAULT FALSE,
    kong_consumer_id  VARCHAR(128) NOT NULL DEFAULT '',
    kong_username     VARCHAR(255) NOT NULL DEFAULT '',
    created_at        TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT consumer_apps_status_check CHECK (status IN ('active', 'disabled')),
    CONSTRAINT consumer_apps_tenant_slug_key UNIQUE (tenant_id, slug),
    CONSTRAINT consumer_apps_id_tenant_key UNIQUE (id, tenant_id)
);

CREATE INDEX IF NOT EXISTS idx_consumer_apps_tenant ON consumer_apps(tenant_id);
CREATE UNIQUE INDEX IF NOT EXISTS consumer_apps_tenant_default_key
    ON consumer_apps (tenant_id) WHERE is_default;

INSERT INTO consumer_apps (id, tenant_id, name, slug, description, status, is_default, kong_username)
SELECT gen_random_uuid()::text,
       t.id,
       'Default App',
       'default',
       'Migrated tenant default consumer',
       'active',
       TRUE,
       t.id || '--consumer--default'
FROM tenants t
WHERE NOT EXISTS (
    SELECT 1 FROM consumer_apps a WHERE a.tenant_id = t.id AND a.is_default
);

ALTER TABLE credentials ADD COLUMN IF NOT EXISTS app_id VARCHAR(36);

UPDATE credentials c
SET app_id = a.id
FROM consumer_apps a
WHERE (c.app_id IS NULL OR c.app_id = '')
  AND a.tenant_id = c.tenant_id
  AND a.is_default;

DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = 'public' AND table_name = 'credentials' AND column_name = 'app_id'
    ) AND NOT EXISTS (SELECT 1 FROM credentials WHERE app_id IS NULL OR app_id = '') THEN
        ALTER TABLE credentials ALTER COLUMN app_id SET NOT NULL;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'credentials_app_tenant_fkey') THEN
        ALTER TABLE credentials
            ADD CONSTRAINT credentials_app_tenant_fkey
            FOREIGN KEY (app_id, tenant_id) REFERENCES consumer_apps(id, tenant_id);
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_credentials_app ON credentials(app_id);

CREATE TABLE IF NOT EXISTS api_subscriptions (
    id           VARCHAR(36) PRIMARY KEY,
    tenant_id    VARCHAR(36)  NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    app_id       VARCHAR(36)  NOT NULL,
    catalog_id   VARCHAR(36)  NOT NULL,
    status       VARCHAR(32)  NOT NULL DEFAULT 'active',
    created_by   VARCHAR(36)  NOT NULL DEFAULT '',
    created_at   TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at   TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT api_subscriptions_status_check CHECK (status IN ('active', 'revoked')),
    CONSTRAINT api_subscriptions_app_catalog_key UNIQUE (app_id, catalog_id),
    CONSTRAINT api_subscriptions_id_tenant_key UNIQUE (id, tenant_id)
);

CREATE INDEX IF NOT EXISTS idx_api_subscriptions_tenant ON api_subscriptions(tenant_id);
CREATE INDEX IF NOT EXISTS idx_api_subscriptions_app ON api_subscriptions(app_id);
CREATE INDEX IF NOT EXISTS idx_api_subscriptions_catalog ON api_subscriptions(catalog_id);

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'api_subscriptions_app_tenant_fkey') THEN
        ALTER TABLE api_subscriptions
            ADD CONSTRAINT api_subscriptions_app_tenant_fkey
            FOREIGN KEY (app_id, tenant_id) REFERENCES consumer_apps(id, tenant_id) ON DELETE CASCADE;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'api_subscriptions_catalog_tenant_fkey') THEN
        ALTER TABLE api_subscriptions
            ADD CONSTRAINT api_subscriptions_catalog_tenant_fkey
            FOREIGN KEY (catalog_id, tenant_id) REFERENCES api_catalog(id, tenant_id) ON DELETE CASCADE;
    END IF;
END $$;

CREATE TABLE IF NOT EXISTS api_subscription_routes (
    subscription_id VARCHAR(36) NOT NULL,
    tenant_id       VARCHAR(36) NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    route_id        VARCHAR(36) NOT NULL REFERENCES routes(id) ON DELETE CASCADE,
    PRIMARY KEY (subscription_id, route_id)
);

CREATE INDEX IF NOT EXISTS idx_api_subscription_routes_route ON api_subscription_routes(route_id);

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'api_subscription_routes_subscription_fkey') THEN
        ALTER TABLE api_subscription_routes
            ADD CONSTRAINT api_subscription_routes_subscription_fkey
            FOREIGN KEY (subscription_id, tenant_id) REFERENCES api_subscriptions(id, tenant_id) ON DELETE CASCADE;
    END IF;
END $$;

DROP TRIGGER IF EXISTS trg_consumer_apps_updated_at ON consumer_apps;
CREATE TRIGGER trg_consumer_apps_updated_at BEFORE UPDATE ON consumer_apps
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

DROP TRIGGER IF EXISTS trg_api_subscriptions_updated_at ON api_subscriptions;
CREATE TRIGGER trg_api_subscriptions_updated_at BEFORE UPDATE ON api_subscriptions
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

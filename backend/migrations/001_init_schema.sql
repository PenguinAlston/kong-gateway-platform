-- Remaining product tables plus upgrades for databases created from an older 001_init.sql.
-- Seven platform tables: tenants, users, credentials, audit_logs (001_init.sql),
-- kong_clusters, config_versions, usage_stats (this file).
-- schema_migrations records the full filename. Keep this 001_init_schema.sql name
-- even though 001_init.sql shares the prefix; renaming would re-run migrations.

ALTER TABLE tenants ADD COLUMN IF NOT EXISTS settings JSONB NOT NULL DEFAULT '{}';
ALTER TABLE tenants ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW();

ALTER TABLE users ADD COLUMN IF NOT EXISTS email VARCHAR(255) NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN IF NOT EXISTS display_name VARCHAR(128) NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN IF NOT EXISTS last_login_at TIMESTAMPTZ;
ALTER TABLE users ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW();

ALTER TABLE services ADD COLUMN IF NOT EXISTS kong_id VARCHAR(64) NOT NULL DEFAULT '';
ALTER TABLE services ADD COLUMN IF NOT EXISTS environment VARCHAR(16) NOT NULL DEFAULT 'dev';
ALTER TABLE services ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW();

ALTER TABLE routes ADD COLUMN IF NOT EXISTS kong_id VARCHAR(64) NOT NULL DEFAULT '';
ALTER TABLE routes ADD COLUMN IF NOT EXISTS environment VARCHAR(16) NOT NULL DEFAULT 'dev';
ALTER TABLE routes ADD COLUMN IF NOT EXISTS strip_path BOOLEAN NOT NULL DEFAULT TRUE;
ALTER TABLE routes ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW();

ALTER TABLE credentials ADD COLUMN IF NOT EXISTS key_prefix VARCHAR(32) NOT NULL DEFAULT '';
ALTER TABLE credentials ADD COLUMN IF NOT EXISTS kong_credential_id VARCHAR(64) NOT NULL DEFAULT '';
ALTER TABLE credentials ADD COLUMN IF NOT EXISTS secret_hint VARCHAR(64) NOT NULL DEFAULT '';
ALTER TABLE credentials ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW();

ALTER TABLE audit_logs ADD COLUMN IF NOT EXISTS username VARCHAR(64) NOT NULL DEFAULT '';
ALTER TABLE audit_logs ADD COLUMN IF NOT EXISTS resource_type VARCHAR(64) NOT NULL DEFAULT '';
ALTER TABLE audit_logs ADD COLUMN IF NOT EXISTS resource_id VARCHAR(128) NOT NULL DEFAULT '';
ALTER TABLE audit_logs ADD COLUMN IF NOT EXISTS before_data JSONB NOT NULL DEFAULT '{}';
ALTER TABLE audit_logs ADD COLUMN IF NOT EXISTS after_data JSONB NOT NULL DEFAULT '{}';
ALTER TABLE audit_logs ADD COLUMN IF NOT EXISTS user_agent VARCHAR(512) NOT NULL DEFAULT '';

-- Generated slug cannot be added with ADD COLUMN IF NOT EXISTS on every engine path.
-- Fresh installs get slug from 001_init.sql. Skip when the column already exists.
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_name = 'tenants' AND column_name = 'slug'
    ) THEN
        ALTER TABLE tenants ADD COLUMN slug VARCHAR(64) GENERATED ALWAYS AS (code) STORED;
        ALTER TABLE tenants ADD CONSTRAINT tenants_slug_key UNIQUE (slug);
    END IF;
END $$;

ALTER TABLE services DROP CONSTRAINT IF EXISTS services_tenant_id_name_key;
ALTER TABLE routes DROP CONSTRAINT IF EXISTS routes_tenant_id_name_key;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'services_tenant_env_name_key') THEN
        ALTER TABLE services ADD CONSTRAINT services_tenant_env_name_key UNIQUE (tenant_id, environment, name);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'routes_tenant_env_name_key') THEN
        ALTER TABLE routes ADD CONSTRAINT routes_tenant_env_name_key UNIQUE (tenant_id, environment, name);
    END IF;
END $$;

CREATE TABLE IF NOT EXISTS kong_clusters (
    id             VARCHAR(36) PRIMARY KEY,
    tenant_id      VARCHAR(36) REFERENCES tenants(id) ON DELETE CASCADE,
    name           VARCHAR(128) NOT NULL,
    admin_url      VARCHAR(512) NOT NULL,
    environment    VARCHAR(16)  NOT NULL DEFAULT 'dev',
    status         VARCHAR(16)  NOT NULL DEFAULT 'active',
    last_health_at TIMESTAMPTZ,
    created_at     TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT kong_clusters_name_key UNIQUE (name)
);

CREATE TABLE IF NOT EXISTS config_versions (
    id              VARCHAR(36) PRIMARY KEY,
    tenant_id       VARCHAR(36) NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    cluster_id      VARCHAR(36) REFERENCES kong_clusters(id) ON DELETE SET NULL,
    environment     VARCHAR(16) NOT NULL DEFAULT 'dev',
    version_number  INT         NOT NULL,
    status          VARCHAR(16) NOT NULL DEFAULT 'draft',
    config_snapshot JSONB       NOT NULL,
    change_summary  TEXT        NOT NULL DEFAULT '',
    rollback_from   VARCHAR(36),
    created_by      VARCHAR(36),
    published_at    TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT config_versions_tenant_env_version_key UNIQUE (tenant_id, environment, version_number)
);

CREATE TABLE IF NOT EXISTS usage_stats (
    id               BIGSERIAL PRIMARY KEY,
    tenant_id        VARCHAR(36) NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    credential_id    VARCHAR(36) NOT NULL DEFAULT '',
    route_id         VARCHAR(36) NOT NULL DEFAULT '',
    stat_date        DATE        NOT NULL,
    request_count    BIGINT      NOT NULL DEFAULT 0,
    error_count      BIGINT      NOT NULL DEFAULT 0,
    total_latency_ms BIGINT      NOT NULL DEFAULT 0,
    CONSTRAINT usage_stats_tenant_route_date_key UNIQUE (tenant_id, route_id, stat_date)
);

CREATE INDEX IF NOT EXISTS idx_kong_clusters_tenant ON kong_clusters(tenant_id);
CREATE INDEX IF NOT EXISTS idx_config_versions_tenant ON config_versions(tenant_id, environment, version_number DESC);
CREATE INDEX IF NOT EXISTS idx_usage_stats_tenant_date ON usage_stats(tenant_id, stat_date DESC);
CREATE INDEX IF NOT EXISTS idx_audit_action ON audit_logs(action);

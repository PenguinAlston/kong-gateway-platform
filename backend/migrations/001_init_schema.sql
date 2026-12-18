-- Kong Gateway Platform - Initial Database Schema
-- Version: 1.0
-- Date: 2026-12-19

-- Enable UUID extension
CREATE EXTENSION IF NOT EXISTS "uuid-ossp";

-- ==================== Tenants (Multi-tenancy) ====================
CREATE TABLE tenants (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    name            VARCHAR(128) NOT NULL,
    slug            VARCHAR(64) NOT NULL UNIQUE,  -- URL-friendly identifier
    status          VARCHAR(16) NOT NULL DEFAULT 'active',  -- active / suspended / trial
    plan            VARCHAR(32) NOT NULL DEFAULT 'free',    -- free / pro / enterprise
    quota_routes    INT NOT NULL DEFAULT 10,               -- max routes allowed
    quota_qps       INT NOT NULL DEFAULT 100,              -- max QPS allowed
    settings        JSONB DEFAULT '{}',                     -- tenant-level config
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at      TIMESTAMPTZ                            -- soft delete
);

CREATE INDEX idx_tenants_slug ON tenants(slug);
CREATE INDEX idx_tenants_status ON tenants(status);

-- ==================== Users ====================
CREATE TABLE users (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    tenant_id       UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    username        VARCHAR(64) NOT NULL,
    email           VARCHAR(255) NOT NULL,
    password_hash   VARCHAR(255) NOT NULL,
    display_name    VARCHAR(128),
    role            VARCHAR(32) NOT NULL DEFAULT 'user',  -- platform_admin / tenant_admin / user
    status          VARCHAR(16) NOT NULL DEFAULT 'active', -- active / disabled
    last_login_at   TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at      TIMESTAMPTZ,
    UNIQUE(tenant_id, username),
    UNIQUE(tenant_id, email)
);

CREATE INDEX idx_users_tenant ON users(tenant_id);
CREATE INDEX idx_users_email ON users(email);
CREATE INDEX idx_users_role ON users(role);

-- ==================== API Keys (Credentials) ====================
CREATE TABLE api_keys (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    tenant_id       UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    user_id         UUID REFERENCES users(id) ON DELETE SET NULL,
    name            VARCHAR(128) NOT NULL,          -- human-readable label
    key_prefix      VARCHAR(16) NOT NULL,           -- first 8 chars for display
    key_hash        VARCHAR(255) NOT NULL,          -- bcrypt/argon2 hash of full key
    scopes          JSONB DEFAULT '[]',             -- permission scopes
    rate_limit      INT,                            -- per-key QPS override
    expires_at      TIMESTAMPTZ,                    -- NULL = never expires
    last_used_at    TIMESTAMPTZ,
    status          VARCHAR(16) NOT NULL DEFAULT 'active', -- active / revoked
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    revoked_at      TIMESTAMPTZ
);

CREATE INDEX idx_api_keys_tenant ON api_keys(tenant_id);
CREATE INDEX idx_api_keys_prefix ON api_keys(key_prefix);
CREATE INDEX idx_api_keys_status ON api_keys(status);

-- ==================== Kong Cluster Registry ====================
CREATE TABLE kong_clusters (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    tenant_id       UUID REFERENCES tenants(id) ON DELETE CASCADE,  -- NULL = platform-level
    name            VARCHAR(128) NOT NULL,
    admin_url       VARCHAR(512) NOT NULL,          -- Kong Admin API URL
    admin_token     VARCHAR(512),                   -- optional admin token (encrypted at app level)
    status          VARCHAR(16) NOT NULL DEFAULT 'active',
    last_health_at  TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_kong_clusters_tenant ON kong_clusters(tenant_id);

-- ==================== Config Versions (Draft / Publish / Rollback) ====================
CREATE TABLE config_versions (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    tenant_id       UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    cluster_id      UUID NOT NULL REFERENCES kong_clusters(id) ON DELETE CASCADE,
    version_number  INT NOT NULL,
    status          VARCHAR(16) NOT NULL DEFAULT 'draft', -- draft / published / rolled_back
    config_snapshot JSONB NOT NULL,                 -- full config snapshot
    change_summary  TEXT,                           -- what changed
    published_by    UUID REFERENCES users(id),
    published_at    TIMESTAMPTZ,
    created_by      UUID NOT NULL REFERENCES users(id),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(cluster_id, version_number)
);

CREATE INDEX idx_config_versions_tenant ON config_versions(tenant_id);
CREATE INDEX idx_config_versions_cluster ON config_versions(cluster_id, version_number DESC);
CREATE INDEX idx_config_versions_status ON config_versions(status);

-- ==================== Audit Logs ====================
CREATE TABLE audit_logs (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    tenant_id       UUID REFERENCES tenants(id) ON DELETE SET NULL,
    user_id         UUID REFERENCES users(id) ON DELETE SET NULL,
    action          VARCHAR(64) NOT NULL,           -- e.g. route.create, key.revoke
    resource_type   VARCHAR(64) NOT NULL,           -- e.g. route, api_key, tenant
    resource_id     VARCHAR(128),
    detail          JSONB DEFAULT '{}',             -- before/after snapshot
    ip_address      VARCHAR(45),
    user_agent      VARCHAR(512),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_audit_logs_tenant ON audit_logs(tenant_id);
CREATE INDEX idx_audit_logs_user ON audit_logs(user_id);
CREATE INDEX idx_audit_logs_action ON audit_logs(action);
CREATE INDEX idx_audit_logs_created ON audit_logs(created_at DESC);

-- ==================== Usage Stats (for metering) ====================
CREATE TABLE usage_stats (
    id              BIGSERIAL PRIMARY KEY,
    tenant_id       UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    api_key_id      UUID REFERENCES api_keys(id) ON DELETE SET NULL,
    route_id        VARCHAR(128),                   -- Kong route ID
    date            DATE NOT NULL,
    request_count   BIGINT NOT NULL DEFAULT 0,
    error_count     BIGINT NOT NULL DEFAULT 0,
    total_latency_ms BIGINT NOT NULL DEFAULT 0,
    UNIQUE(tenant_id, api_key_id, route_id, date)
);

CREATE INDEX idx_usage_stats_tenant_date ON usage_stats(tenant_id, date DESC);
CREATE INDEX idx_usage_stats_date ON usage_stats(date);

-- ==================== Updated-at trigger ====================
CREATE OR REPLACE FUNCTION update_updated_at_column()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_tenants_updated_at BEFORE UPDATE ON tenants
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();
CREATE TRIGGER trg_users_updated_at BEFORE UPDATE ON users
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();
CREATE TRIGGER trg_kong_clusters_updated_at BEFORE UPDATE ON kong_clusters
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();
-- Core platform tables. Idempotent: safe on an empty database.
-- tenants, users, credentials, and audit_logs are four of the seven product tables.
-- kong_clusters, config_versions, and usage_stats are created in 001_init_schema.sql.
-- schema_migrations records the full filename, so this file and 001_init_schema.sql
-- share the 001_ prefix without colliding. Do not rename either file: existing
-- databases already store these names as applied versions.

CREATE EXTENSION IF NOT EXISTS "uuid-ossp";

CREATE TABLE IF NOT EXISTS tenants (
    id            VARCHAR(36) PRIMARY KEY,
    name          VARCHAR(128) NOT NULL,
    code          VARCHAR(64)  NOT NULL,
    slug          VARCHAR(64)  GENERATED ALWAYS AS (code) STORED,
    status        VARCHAR(32)  NOT NULL DEFAULT 'active',
    plan          VARCHAR(32)  NOT NULL DEFAULT 'free',
    quota_routes  INT          NOT NULL DEFAULT 50,
    quota_qps     INT          NOT NULL DEFAULT 100,
    settings      JSONB        NOT NULL DEFAULT '{}',
    created_at    TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT tenants_code_key UNIQUE (code),
    CONSTRAINT tenants_slug_key UNIQUE (slug)
);

CREATE TABLE IF NOT EXISTS users (
    id             VARCHAR(36) PRIMARY KEY,
    username       VARCHAR(64)  NOT NULL,
    email          VARCHAR(255) NOT NULL DEFAULT '',
    password_hash  VARCHAR(255) NOT NULL,
    display_name   VARCHAR(128) NOT NULL DEFAULT '',
    role           VARCHAR(32)  NOT NULL DEFAULT 'tenant_user',
    tenant_id      VARCHAR(36)  REFERENCES tenants(id) ON DELETE CASCADE,
    status         VARCHAR(32)  NOT NULL DEFAULT 'active',
    last_login_at  TIMESTAMPTZ,
    created_at     TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT users_username_key UNIQUE (username)
);

CREATE TABLE IF NOT EXISTS services (
    id          VARCHAR(36) PRIMARY KEY,
    tenant_id   VARCHAR(36)  NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    name        VARCHAR(128) NOT NULL,
    protocol    VARCHAR(16)  NOT NULL DEFAULT 'http',
    host        VARCHAR(255) NOT NULL,
    port        INT          NOT NULL DEFAULT 80,
    path        VARCHAR(255) NOT NULL DEFAULT '/',
    status      VARCHAR(32)  NOT NULL DEFAULT 'active',
    kong_id     VARCHAR(64)  NOT NULL DEFAULT '',
    environment VARCHAR(16)  NOT NULL DEFAULT 'dev',
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT services_tenant_env_name_key UNIQUE (tenant_id, environment, name)
);

CREATE TABLE IF NOT EXISTS routes (
    id          VARCHAR(36) PRIMARY KEY,
    tenant_id   VARCHAR(36)  NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    service_id  VARCHAR(36)  NOT NULL REFERENCES services(id) ON DELETE CASCADE,
    name        VARCHAR(128) NOT NULL,
    paths       TEXT         NOT NULL,
    methods     TEXT         NOT NULL DEFAULT '',
    status      VARCHAR(32)  NOT NULL DEFAULT 'active',
    kong_id     VARCHAR(64)  NOT NULL DEFAULT '',
    environment VARCHAR(16)  NOT NULL DEFAULT 'dev',
    strip_path  BOOLEAN      NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT routes_tenant_env_name_key UNIQUE (tenant_id, environment, name)
);

CREATE TABLE IF NOT EXISTS credentials (
    id                 VARCHAR(36) PRIMARY KEY,
    tenant_id          VARCHAR(36)  NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    type               VARCHAR(32)  NOT NULL DEFAULT 'api_key',
    name               VARCHAR(128) NOT NULL,
    key_hash           VARCHAR(255) NOT NULL,
    key_prefix         VARCHAR(32)  NOT NULL DEFAULT '',
    consumer_id        VARCHAR(128) NOT NULL,
    kong_credential_id VARCHAR(64)  NOT NULL DEFAULT '',
    secret_hint        VARCHAR(64)  NOT NULL DEFAULT '',
    scopes             TEXT         NOT NULL DEFAULT '',
    expires_at         TIMESTAMPTZ,
    status             VARCHAR(32)  NOT NULL DEFAULT 'active',
    created_by         VARCHAR(36)  NOT NULL,
    created_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    last_used_at       TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS audit_logs (
    id            VARCHAR(36) PRIMARY KEY,
    tenant_id     VARCHAR(36),
    user_id       VARCHAR(36),
    username      VARCHAR(64)  NOT NULL DEFAULT '',
    action        VARCHAR(64)  NOT NULL,
    resource      VARCHAR(128) NOT NULL DEFAULT '',
    resource_type VARCHAR(64)  NOT NULL DEFAULT '',
    resource_id   VARCHAR(128) NOT NULL DEFAULT '',
    detail        TEXT         NOT NULL DEFAULT '',
    before_data   JSONB        NOT NULL DEFAULT '{}',
    after_data    JSONB        NOT NULL DEFAULT '{}',
    ip            VARCHAR(64)  NOT NULL DEFAULT '',
    user_agent    VARCHAR(512) NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_users_tenant ON users(tenant_id);
CREATE INDEX IF NOT EXISTS idx_services_tenant ON services(tenant_id);
CREATE INDEX IF NOT EXISTS idx_routes_tenant ON routes(tenant_id);
CREATE INDEX IF NOT EXISTS idx_routes_service ON routes(service_id);
CREATE INDEX IF NOT EXISTS idx_credentials_tenant ON credentials(tenant_id);
CREATE INDEX IF NOT EXISTS idx_audit_tenant ON audit_logs(tenant_id);
CREATE INDEX IF NOT EXISTS idx_audit_created ON audit_logs(created_at DESC);

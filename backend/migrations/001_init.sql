CREATE TABLE IF NOT EXISTS tenants (
    id            VARCHAR(36) PRIMARY KEY,
    name          VARCHAR(128) NOT NULL,
    code          VARCHAR(64)  NOT NULL UNIQUE,
    status        VARCHAR(32)  NOT NULL DEFAULT 'active',
    plan          VARCHAR(32)  NOT NULL DEFAULT 'free',
    quota_routes  INT          NOT NULL DEFAULT 50,
    quota_qps     INT          NOT NULL DEFAULT 100,
    created_at    TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS users (
    id             VARCHAR(36) PRIMARY KEY,
    username       VARCHAR(64)  NOT NULL UNIQUE,
    password_hash  VARCHAR(255) NOT NULL,
    role           VARCHAR(32)  NOT NULL DEFAULT 'tenant_user',
    tenant_id      VARCHAR(36)  REFERENCES tenants(id),
    status         VARCHAR(32)  NOT NULL DEFAULT 'active',
    created_at     TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS services (
    id         VARCHAR(36) PRIMARY KEY,
    tenant_id  VARCHAR(36) NOT NULL REFERENCES tenants(id),
    name       VARCHAR(128) NOT NULL,
    protocol   VARCHAR(16)  NOT NULL DEFAULT 'http',
    host       VARCHAR(255) NOT NULL,
    port       INT          NOT NULL DEFAULT 80,
    path       VARCHAR(255) NOT NULL DEFAULT '/',
    status     VARCHAR(32)  NOT NULL DEFAULT 'active',
    created_at TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, name)
);

CREATE TABLE IF NOT EXISTS routes (
    id          VARCHAR(36) PRIMARY KEY,
    tenant_id   VARCHAR(36) NOT NULL REFERENCES tenants(id),
    service_id  VARCHAR(36) NOT NULL REFERENCES services(id),
    name        VARCHAR(128) NOT NULL,
    paths       TEXT        NOT NULL,
    methods     TEXT,
    status      VARCHAR(32) NOT NULL DEFAULT 'active',
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, name)
);

CREATE TABLE IF NOT EXISTS credentials (
    id           VARCHAR(36) PRIMARY KEY,
    tenant_id    VARCHAR(36) NOT NULL REFERENCES tenants(id),
    type         VARCHAR(32)  NOT NULL DEFAULT 'api_key',
    name         VARCHAR(128) NOT NULL,
    key_hash     VARCHAR(255) NOT NULL,
    consumer_id  VARCHAR(128) NOT NULL,
    scopes       TEXT,
    expires_at   TIMESTAMPTZ,
    status       VARCHAR(32)  NOT NULL DEFAULT 'active',
    created_by   VARCHAR(36)  NOT NULL,
    created_at   TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    last_used_at TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS audit_logs (
    id          VARCHAR(36) PRIMARY KEY,
    tenant_id   VARCHAR(36),
    user_id     VARCHAR(36),
    action      VARCHAR(64)  NOT NULL,
    resource    VARCHAR(128),
    detail      TEXT,
    ip          VARCHAR(64),
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_services_tenant ON services(tenant_id);
CREATE INDEX IF NOT EXISTS idx_routes_tenant ON routes(tenant_id);
CREATE INDEX IF NOT EXISTS idx_credentials_tenant ON credentials(tenant_id);
CREATE INDEX IF NOT EXISTS idx_audit_tenant ON audit_logs(tenant_id);

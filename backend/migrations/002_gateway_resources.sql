-- Services and routes are created in 001_init.sql.
-- This migration adds plugins, environments, alert rules, rate limits, and updated_at triggers.

CREATE TABLE IF NOT EXISTS plugins (
    id          VARCHAR(36) PRIMARY KEY,
    tenant_id   VARCHAR(36)  NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    name        VARCHAR(128) NOT NULL,
    plugin_name VARCHAR(64)  NOT NULL,
    service_id  VARCHAR(36)  REFERENCES services(id) ON DELETE CASCADE,
    route_id    VARCHAR(36)  REFERENCES routes(id) ON DELETE CASCADE,
    config      JSONB        NOT NULL DEFAULT '{}',
    enabled     BOOLEAN      NOT NULL DEFAULT TRUE,
    source      VARCHAR(16)  NOT NULL DEFAULT 'user',
    kong_id     VARCHAR(64)  NOT NULL DEFAULT '',
    environment VARCHAR(16)  NOT NULL DEFAULT 'dev',
    status      VARCHAR(32)  NOT NULL DEFAULT 'active',
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS environments (
    name        VARCHAR(16) PRIMARY KEY,
    description VARCHAR(255) NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS alert_rules (
    id              VARCHAR(36) PRIMARY KEY,
    tenant_id       VARCHAR(36)  NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    name            VARCHAR(128) NOT NULL,
    metric          VARCHAR(32)  NOT NULL,
    threshold       DOUBLE PRECISION NOT NULL,
    window_minutes  INT          NOT NULL DEFAULT 5,
    webhook_url     VARCHAR(512) NOT NULL,
    enabled         BOOLEAN      NOT NULL DEFAULT TRUE,
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS rate_limits (
    id             VARCHAR(36) PRIMARY KEY,
    tenant_id      VARCHAR(36) NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    route_id       VARCHAR(36) NOT NULL REFERENCES routes(id) ON DELETE CASCADE,
    second_limit   INT         NOT NULL DEFAULT 0,
    minute_limit   INT         NOT NULL DEFAULT 0,
    policy         VARCHAR(32) NOT NULL DEFAULT 'local',
    kong_plugin_id VARCHAR(64) NOT NULL DEFAULT '',
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT rate_limits_route_key UNIQUE (route_id)
);

CREATE INDEX IF NOT EXISTS idx_plugins_tenant ON plugins(tenant_id);
CREATE INDEX IF NOT EXISTS idx_plugins_service ON plugins(service_id);
CREATE INDEX IF NOT EXISTS idx_plugins_route ON plugins(route_id);
CREATE INDEX IF NOT EXISTS idx_alert_rules_tenant ON alert_rules(tenant_id);

INSERT INTO environments (name, description) VALUES
    ('dev', 'Development'),
    ('staging', 'Staging'),
    ('prod', 'Production')
ON CONFLICT (name) DO NOTHING;

CREATE OR REPLACE FUNCTION update_updated_at_column()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_tenants_updated_at ON tenants;
CREATE TRIGGER trg_tenants_updated_at BEFORE UPDATE ON tenants
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

DROP TRIGGER IF EXISTS trg_users_updated_at ON users;
CREATE TRIGGER trg_users_updated_at BEFORE UPDATE ON users
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

DROP TRIGGER IF EXISTS trg_services_updated_at ON services;
CREATE TRIGGER trg_services_updated_at BEFORE UPDATE ON services
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

DROP TRIGGER IF EXISTS trg_routes_updated_at ON routes;
CREATE TRIGGER trg_routes_updated_at BEFORE UPDATE ON routes
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

DROP TRIGGER IF EXISTS trg_credentials_updated_at ON credentials;
CREATE TRIGGER trg_credentials_updated_at BEFORE UPDATE ON credentials
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

DROP TRIGGER IF EXISTS trg_plugins_updated_at ON plugins;
CREATE TRIGGER trg_plugins_updated_at BEFORE UPDATE ON plugins
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

DROP TRIGGER IF EXISTS trg_kong_clusters_updated_at ON kong_clusters;
CREATE TRIGGER trg_kong_clusters_updated_at BEFORE UPDATE ON kong_clusters
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

DROP TRIGGER IF EXISTS trg_alert_rules_updated_at ON alert_rules;
CREATE TRIGGER trg_alert_rules_updated_at BEFORE UPDATE ON alert_rules
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

DROP TRIGGER IF EXISTS trg_rate_limits_updated_at ON rate_limits;
CREATE TRIGGER trg_rate_limits_updated_at BEFORE UPDATE ON rate_limits
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

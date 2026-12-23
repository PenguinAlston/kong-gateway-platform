-- Kong Upstream / Target load balancing. Additive and idempotent.
-- Certificate / SNI objects are not included in this slice.

CREATE TABLE IF NOT EXISTS gateway_upstreams (
    id          VARCHAR(36) PRIMARY KEY,
    tenant_id   VARCHAR(36)  NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    name        VARCHAR(128) NOT NULL,
    algorithm   VARCHAR(32)  NOT NULL DEFAULT 'round-robin',
    slots       INT          NOT NULL DEFAULT 10000,
    hash_on     VARCHAR(32)  NOT NULL DEFAULT 'none',
    environment VARCHAR(16)  NOT NULL DEFAULT 'dev',
    status      VARCHAR(32)  NOT NULL DEFAULT 'active',
    kong_id     VARCHAR(64)  NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT gateway_upstreams_tenant_env_name_key UNIQUE (tenant_id, environment, name),
    CONSTRAINT gateway_upstreams_id_tenant_key UNIQUE (id, tenant_id),
    CONSTRAINT gateway_upstreams_algorithm_check CHECK (algorithm IN ('round-robin', 'consistent-hashing', 'least-connections')),
    CONSTRAINT gateway_upstreams_hash_on_check CHECK (hash_on IN ('none', 'consumer', 'ip', 'header', 'cookie'))
);

CREATE TABLE IF NOT EXISTS gateway_targets (
    id          VARCHAR(36) PRIMARY KEY,
    tenant_id   VARCHAR(36)  NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    upstream_id VARCHAR(36)  NOT NULL,
    target      VARCHAR(255) NOT NULL,
    weight      INT          NOT NULL DEFAULT 100,
    environment VARCHAR(16)  NOT NULL DEFAULT 'dev',
    status      VARCHAR(32)  NOT NULL DEFAULT 'active',
    kong_id     VARCHAR(64)  NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT gateway_targets_upstream_target_key UNIQUE (upstream_id, target),
    CONSTRAINT gateway_targets_id_tenant_key UNIQUE (id, tenant_id),
    CONSTRAINT gateway_targets_weight_check CHECK (weight >= 0 AND weight <= 65535)
);

ALTER TABLE services ADD COLUMN IF NOT EXISTS upstream_id VARCHAR(36);

CREATE INDEX IF NOT EXISTS idx_gateway_upstreams_tenant ON gateway_upstreams(tenant_id);
CREATE INDEX IF NOT EXISTS idx_gateway_targets_tenant ON gateway_targets(tenant_id);
CREATE INDEX IF NOT EXISTS idx_gateway_targets_upstream ON gateway_targets(upstream_id);
CREATE INDEX IF NOT EXISTS idx_services_upstream ON services(upstream_id);

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'gateway_targets_upstream_tenant_fkey') THEN
        ALTER TABLE gateway_targets
            ADD CONSTRAINT gateway_targets_upstream_tenant_fkey
            FOREIGN KEY (upstream_id, tenant_id) REFERENCES gateway_upstreams(id, tenant_id) ON DELETE CASCADE;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'services_upstream_tenant_fkey') THEN
        ALTER TABLE services
            ADD CONSTRAINT services_upstream_tenant_fkey
            FOREIGN KEY (upstream_id, tenant_id) REFERENCES gateway_upstreams(id, tenant_id);
    END IF;
END $$;

DROP TRIGGER IF EXISTS trg_gateway_upstreams_updated_at ON gateway_upstreams;
CREATE TRIGGER trg_gateway_upstreams_updated_at BEFORE UPDATE ON gateway_upstreams
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

DROP TRIGGER IF EXISTS trg_gateway_targets_updated_at ON gateway_targets;
CREATE TRIGGER trg_gateway_targets_updated_at BEFORE UPDATE ON gateway_targets
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

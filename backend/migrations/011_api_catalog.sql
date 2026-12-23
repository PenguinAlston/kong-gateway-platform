-- API Catalog: business API entries, definition versions, and mappings onto
-- existing Kong services and routes. Additive and idempotent.

CREATE TABLE IF NOT EXISTS api_catalog (
    id           VARCHAR(36) PRIMARY KEY,
    tenant_id    VARCHAR(36)  NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    environment  VARCHAR(16)  NOT NULL DEFAULT 'dev',
    name         VARCHAR(128) NOT NULL,
    slug         VARCHAR(64)  NOT NULL,
    description  VARCHAR(512) NOT NULL DEFAULT '',
    status       VARCHAR(32)  NOT NULL DEFAULT 'active',
    created_at   TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at   TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT api_catalog_env_check CHECK (environment IN ('dev', 'staging', 'prod')),
    CONSTRAINT api_catalog_status_check CHECK (status IN ('active', 'disabled')),
    CONSTRAINT api_catalog_tenant_env_slug_key UNIQUE (tenant_id, environment, slug),
    CONSTRAINT api_catalog_id_tenant_key UNIQUE (id, tenant_id)
);

CREATE INDEX IF NOT EXISTS idx_api_catalog_tenant ON api_catalog(tenant_id);
CREATE INDEX IF NOT EXISTS idx_api_catalog_tenant_env ON api_catalog(tenant_id, environment);

CREATE TABLE IF NOT EXISTS api_definitions (
    id                 VARCHAR(36) PRIMARY KEY,
    tenant_id          VARCHAR(36)  NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    catalog_id         VARCHAR(36)  NOT NULL,
    version            VARCHAR(64)  NOT NULL,
    title              VARCHAR(128) NOT NULL DEFAULT '',
    description        VARCHAR(1024) NOT NULL DEFAULT '',
    status             VARCHAR(32)  NOT NULL DEFAULT 'draft',
    openapi_document   TEXT,
    openapi_spec_type  VARCHAR(16)  NOT NULL DEFAULT '',
    openapi_title      VARCHAR(256) NOT NULL DEFAULT '',
    openapi_version    VARCHAR(64)  NOT NULL DEFAULT '',
    created_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT api_definitions_status_check CHECK (status IN ('draft', 'published', 'deprecated')),
    CONSTRAINT api_definitions_catalog_version_key UNIQUE (catalog_id, version),
    CONSTRAINT api_definitions_id_tenant_key UNIQUE (id, tenant_id)
);

CREATE INDEX IF NOT EXISTS idx_api_definitions_catalog ON api_definitions(catalog_id);
CREATE INDEX IF NOT EXISTS idx_api_definitions_tenant ON api_definitions(tenant_id);

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'api_definitions_catalog_tenant_fkey') THEN
        ALTER TABLE api_definitions
            ADD CONSTRAINT api_definitions_catalog_tenant_fkey
            FOREIGN KEY (catalog_id, tenant_id) REFERENCES api_catalog(id, tenant_id) ON DELETE CASCADE;
    END IF;
END $$;

CREATE TABLE IF NOT EXISTS api_gateway_mappings (
    id             VARCHAR(36) PRIMARY KEY,
    tenant_id      VARCHAR(36) NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    catalog_id     VARCHAR(36) NOT NULL,
    definition_id  VARCHAR(36),
    service_id     VARCHAR(36),
    route_id       VARCHAR(36),
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT api_gateway_mappings_target_check CHECK (service_id IS NOT NULL OR route_id IS NOT NULL)
);

CREATE INDEX IF NOT EXISTS idx_api_gateway_mappings_catalog ON api_gateway_mappings(catalog_id);
CREATE INDEX IF NOT EXISTS idx_api_gateway_mappings_tenant ON api_gateway_mappings(tenant_id);
CREATE INDEX IF NOT EXISTS idx_api_gateway_mappings_service ON api_gateway_mappings(service_id);
CREATE INDEX IF NOT EXISTS idx_api_gateway_mappings_route ON api_gateway_mappings(route_id);

CREATE UNIQUE INDEX IF NOT EXISTS api_gateway_mappings_catalog_route_key
    ON api_gateway_mappings (catalog_id, route_id) WHERE route_id IS NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS api_gateway_mappings_catalog_service_key
    ON api_gateway_mappings (catalog_id, service_id) WHERE service_id IS NOT NULL AND route_id IS NULL;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'api_gateway_mappings_catalog_tenant_fkey') THEN
        ALTER TABLE api_gateway_mappings
            ADD CONSTRAINT api_gateway_mappings_catalog_tenant_fkey
            FOREIGN KEY (catalog_id, tenant_id) REFERENCES api_catalog(id, tenant_id) ON DELETE CASCADE;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'api_gateway_mappings_definition_fkey') THEN
        ALTER TABLE api_gateway_mappings
            ADD CONSTRAINT api_gateway_mappings_definition_fkey
            FOREIGN KEY (definition_id) REFERENCES api_definitions(id) ON DELETE SET NULL;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'api_gateway_mappings_service_fkey') THEN
        ALTER TABLE api_gateway_mappings
            ADD CONSTRAINT api_gateway_mappings_service_fkey
            FOREIGN KEY (service_id) REFERENCES services(id) ON DELETE CASCADE;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'api_gateway_mappings_route_fkey') THEN
        ALTER TABLE api_gateway_mappings
            ADD CONSTRAINT api_gateway_mappings_route_fkey
            FOREIGN KEY (route_id) REFERENCES routes(id) ON DELETE CASCADE;
    END IF;
END $$;

DROP TRIGGER IF EXISTS trg_api_catalog_updated_at ON api_catalog;
CREATE TRIGGER trg_api_catalog_updated_at BEFORE UPDATE ON api_catalog
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

DROP TRIGGER IF EXISTS trg_api_definitions_updated_at ON api_definitions;
CREATE TRIGGER trg_api_definitions_updated_at BEFORE UPDATE ON api_definitions
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

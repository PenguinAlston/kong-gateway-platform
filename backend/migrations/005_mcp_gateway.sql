-- MCP Gateway: registered MCP servers and REST-to-MCP tool mappings.
-- Idempotent and compatible with the pg_advisory_lock migration runner on PostgreSQL 17.
-- IDs stay VARCHAR(36) to match tenants/services/routes. Composite uniqueness follows
-- 004_tenant_integrity.sql so tenant-matching foreign keys can be declared.

CREATE TABLE IF NOT EXISTS mcp_servers (
    id                      VARCHAR(36) PRIMARY KEY,
    tenant_id               VARCHAR(36)  NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    env                     VARCHAR(16)  NOT NULL DEFAULT 'dev',
    name                    VARCHAR(128) NOT NULL,
    slug                    VARCHAR(64)  NOT NULL,
    description             VARCHAR(512) NOT NULL DEFAULT '',
    mode                    VARCHAR(32)  NOT NULL,
    transport               VARCHAR(32)  NOT NULL DEFAULT 'streamable_http',
    upstream_url            VARCHAR(512) NOT NULL,
    gateway_path            VARCHAR(255) NOT NULL,
    auth_type               VARCHAR(32)  NOT NULL DEFAULT 'key-auth',
    rate_limit_rpm          INT,
    read_timeout_ms         INT          NOT NULL DEFAULT 300000,
    write_timeout_ms        INT          NOT NULL DEFAULT 300000,
    connect_timeout_ms      INT          NOT NULL DEFAULT 10000,
    kong_service_id         VARCHAR(64)  NOT NULL DEFAULT '',
    kong_route_id           VARCHAR(64)  NOT NULL DEFAULT '',
    kong_auth_plugin_id     VARCHAR(64)  NOT NULL DEFAULT '',
    kong_rate_plugin_id     VARCHAR(64)  NOT NULL DEFAULT '',
    kong_transform_plugin_id VARCHAR(64) NOT NULL DEFAULT '',
    status                  VARCHAR(32)  NOT NULL DEFAULT 'active',
    created_at              TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at              TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT mcp_servers_env_check CHECK (env IN ('dev', 'staging', 'prod')),
    CONSTRAINT mcp_servers_mode_check CHECK (mode IN ('proxy', 'rest_adapter')),
    CONSTRAINT mcp_servers_transport_check CHECK (transport IN ('streamable_http', 'sse')),
    CONSTRAINT mcp_servers_auth_check CHECK (auth_type IN ('key-auth', 'jwt', 'none')),
    CONSTRAINT mcp_servers_status_check CHECK (status IN ('active', 'disabled', 'deleting', 'kong_deleted')),
    CONSTRAINT mcp_servers_tenant_env_slug_key UNIQUE (tenant_id, env, slug),
    CONSTRAINT mcp_servers_env_path_key UNIQUE (env, gateway_path)
);

CREATE TABLE IF NOT EXISTS mcp_tools (
    id            VARCHAR(36) PRIMARY KEY,
    tenant_id     VARCHAR(36)  NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    server_id     VARCHAR(36)  NOT NULL,
    service_id    VARCHAR(36),
    route_id      VARCHAR(36),
    name          VARCHAR(64)  NOT NULL,
    description   VARCHAR(512) NOT NULL DEFAULT '',
    http_method   VARCHAR(16)  NOT NULL,
    path_template VARCHAR(512) NOT NULL,
    input_schema  JSONB        NOT NULL DEFAULT '{"type":"object","properties":{}}',
    param_mapping JSONB        NOT NULL DEFAULT '{}',
    timeout_ms    INT          NOT NULL DEFAULT 30000,
    enabled       BOOLEAN      NOT NULL DEFAULT TRUE,
    created_at    TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT mcp_tools_method_check CHECK (http_method IN ('GET', 'POST', 'PUT', 'PATCH', 'DELETE')),
    CONSTRAINT mcp_tools_server_name_key UNIQUE (server_id, name)
);

CREATE INDEX IF NOT EXISTS idx_mcp_servers_tenant ON mcp_servers(tenant_id);
CREATE INDEX IF NOT EXISTS idx_mcp_servers_tenant_env ON mcp_servers(tenant_id, env);
CREATE INDEX IF NOT EXISTS idx_mcp_tools_tenant ON mcp_tools(tenant_id);
CREATE INDEX IF NOT EXISTS idx_mcp_tools_server ON mcp_tools(server_id);

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'mcp_servers_id_tenant_key') THEN
        ALTER TABLE mcp_servers ADD CONSTRAINT mcp_servers_id_tenant_key UNIQUE (id, tenant_id);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'services_id_tenant_key') THEN
        ALTER TABLE services ADD CONSTRAINT services_id_tenant_key UNIQUE (id, tenant_id);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'routes_id_tenant_key') THEN
        ALTER TABLE routes ADD CONSTRAINT routes_id_tenant_key UNIQUE (id, tenant_id);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'mcp_tools_server_tenant_fkey') THEN
        ALTER TABLE mcp_tools
            ADD CONSTRAINT mcp_tools_server_tenant_fkey
            FOREIGN KEY (server_id, tenant_id) REFERENCES mcp_servers(id, tenant_id) ON DELETE CASCADE;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'mcp_tools_service_tenant_fkey') THEN
        ALTER TABLE mcp_tools
            ADD CONSTRAINT mcp_tools_service_tenant_fkey
            FOREIGN KEY (service_id, tenant_id) REFERENCES services(id, tenant_id) ON DELETE SET NULL (service_id);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'mcp_tools_route_tenant_fkey') THEN
        ALTER TABLE mcp_tools
            ADD CONSTRAINT mcp_tools_route_tenant_fkey
            FOREIGN KEY (route_id, tenant_id) REFERENCES routes(id, tenant_id) ON DELETE SET NULL (route_id);
    END IF;
END $$;

DROP TRIGGER IF EXISTS trg_mcp_servers_updated_at ON mcp_servers;
CREATE TRIGGER trg_mcp_servers_updated_at BEFORE UPDATE ON mcp_servers
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

DROP TRIGGER IF EXISTS trg_mcp_tools_updated_at ON mcp_tools;
CREATE TRIGGER trg_mcp_tools_updated_at BEFORE UPDATE ON mcp_tools
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

-- MCP Consumers and tool-level grants. Additive and idempotent.
-- Each MCP consumer is a named client identity backed by a consumer_apps row
-- so API key / JWT issuance stays on the existing App credential path.

CREATE TABLE IF NOT EXISTS mcp_consumers (
    id           VARCHAR(36) PRIMARY KEY,
    tenant_id    VARCHAR(36)  NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    app_id       VARCHAR(36)  NOT NULL,
    name         VARCHAR(128) NOT NULL,
    slug         VARCHAR(64)  NOT NULL,
    description  VARCHAR(512) NOT NULL DEFAULT '',
    status       VARCHAR(32)  NOT NULL DEFAULT 'active',
    created_at   TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at   TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT mcp_consumers_status_check CHECK (status IN ('active', 'disabled')),
    CONSTRAINT mcp_consumers_tenant_slug_key UNIQUE (tenant_id, slug),
    CONSTRAINT mcp_consumers_tenant_app_key UNIQUE (tenant_id, app_id),
    CONSTRAINT mcp_consumers_id_tenant_key UNIQUE (id, tenant_id)
);

CREATE INDEX IF NOT EXISTS idx_mcp_consumers_tenant ON mcp_consumers(tenant_id);
CREATE INDEX IF NOT EXISTS idx_mcp_consumers_app ON mcp_consumers(app_id);

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'mcp_consumers_app_tenant_fkey') THEN
        ALTER TABLE mcp_consumers
            ADD CONSTRAINT mcp_consumers_app_tenant_fkey
            FOREIGN KEY (app_id, tenant_id) REFERENCES consumer_apps(id, tenant_id);
    END IF;
END $$;

ALTER TABLE mcp_servers ADD COLUMN IF NOT EXISTS tool_auth_mode VARCHAR(16) NOT NULL DEFAULT 'allow';

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'mcp_servers_tool_auth_mode_check') THEN
        ALTER TABLE mcp_servers
            ADD CONSTRAINT mcp_servers_tool_auth_mode_check
            CHECK (tool_auth_mode IN ('allow', 'deny'));
    END IF;
END $$;

CREATE TABLE IF NOT EXISTS mcp_tool_grants (
    id           VARCHAR(36) PRIMARY KEY,
    tenant_id    VARCHAR(36) NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    consumer_id  VARCHAR(36) NOT NULL,
    server_id    VARCHAR(36) NOT NULL,
    tool_id      VARCHAR(36) NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT mcp_tool_grants_consumer_tool_key UNIQUE (consumer_id, tool_id),
    CONSTRAINT mcp_tool_grants_id_tenant_key UNIQUE (id, tenant_id)
);

CREATE INDEX IF NOT EXISTS idx_mcp_tool_grants_tenant ON mcp_tool_grants(tenant_id);
CREATE INDEX IF NOT EXISTS idx_mcp_tool_grants_consumer ON mcp_tool_grants(consumer_id);
CREATE INDEX IF NOT EXISTS idx_mcp_tool_grants_server ON mcp_tool_grants(server_id);
CREATE INDEX IF NOT EXISTS idx_mcp_tool_grants_tool ON mcp_tool_grants(tool_id);

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'mcp_tools_id_tenant_key') THEN
        ALTER TABLE mcp_tools ADD CONSTRAINT mcp_tools_id_tenant_key UNIQUE (id, tenant_id);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'mcp_tool_grants_consumer_tenant_fkey') THEN
        ALTER TABLE mcp_tool_grants
            ADD CONSTRAINT mcp_tool_grants_consumer_tenant_fkey
            FOREIGN KEY (consumer_id, tenant_id) REFERENCES mcp_consumers(id, tenant_id) ON DELETE CASCADE;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'mcp_tool_grants_server_tenant_fkey') THEN
        ALTER TABLE mcp_tool_grants
            ADD CONSTRAINT mcp_tool_grants_server_tenant_fkey
            FOREIGN KEY (server_id, tenant_id) REFERENCES mcp_servers(id, tenant_id) ON DELETE CASCADE;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'mcp_tool_grants_tool_tenant_fkey') THEN
        ALTER TABLE mcp_tool_grants
            ADD CONSTRAINT mcp_tool_grants_tool_tenant_fkey
            FOREIGN KEY (tool_id, tenant_id) REFERENCES mcp_tools(id, tenant_id) ON DELETE CASCADE;
    END IF;
END $$;

DROP TRIGGER IF EXISTS trg_mcp_consumers_updated_at ON mcp_consumers;
CREATE TRIGGER trg_mcp_consumers_updated_at BEFORE UPDATE ON mcp_consumers
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

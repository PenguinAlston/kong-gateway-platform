-- Split MCP connection data onto mcp_upstreams. mcp_servers keeps path, auth,
-- limit, and protocol. upstream_url stays on mcp_servers for one release so
-- existing APIs remain backward compatible. Idempotent for the advisory-lock runner.

CREATE TABLE IF NOT EXISTS mcp_upstreams (
    id          VARCHAR(36) PRIMARY KEY,
    tenant_id   VARCHAR(36)  NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    env         VARCHAR(16)  NOT NULL DEFAULT 'dev',
    name        VARCHAR(128) NOT NULL,
    mode        VARCHAR(32)  NOT NULL,
    url         VARCHAR(512) NOT NULL,
    status      VARCHAR(32)  NOT NULL DEFAULT 'active',
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT mcp_upstreams_env_check CHECK (env IN ('dev', 'staging', 'prod')),
    CONSTRAINT mcp_upstreams_mode_check CHECK (mode IN ('proxy', 'rest_adapter')),
    CONSTRAINT mcp_upstreams_status_check CHECK (status IN ('active', 'disabled')),
    CONSTRAINT mcp_upstreams_id_tenant_key UNIQUE (id, tenant_id)
);

CREATE INDEX IF NOT EXISTS idx_mcp_upstreams_tenant ON mcp_upstreams(tenant_id);
CREATE INDEX IF NOT EXISTS idx_mcp_upstreams_tenant_env ON mcp_upstreams(tenant_id, env);

ALTER TABLE mcp_servers ADD COLUMN IF NOT EXISTS upstream_id VARCHAR(36);

-- Backfill one upstream per existing gateway server. Reuse the server id so the
-- mapping is deterministic if this file is inspected after a partial apply.
INSERT INTO mcp_upstreams (id, tenant_id, env, name, mode, url, status, created_at, updated_at)
SELECT s.id, s.tenant_id, s.env, s.name, s.mode, s.upstream_url,
       CASE WHEN s.status IN ('active', 'disabled') THEN s.status ELSE 'active' END,
       s.created_at, s.updated_at
FROM mcp_servers s
WHERE (s.upstream_id IS NULL OR s.upstream_id = '')
  AND NOT EXISTS (SELECT 1 FROM mcp_upstreams u WHERE u.id = s.id);

UPDATE mcp_servers
SET upstream_id = id
WHERE upstream_id IS NULL OR upstream_id = '';

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'mcp_servers_upstream_tenant_fkey') THEN
        ALTER TABLE mcp_servers
            ADD CONSTRAINT mcp_servers_upstream_tenant_fkey
            FOREIGN KEY (upstream_id, tenant_id) REFERENCES mcp_upstreams(id, tenant_id);
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_mcp_servers_upstream ON mcp_servers(upstream_id);

DROP TRIGGER IF EXISTS trg_mcp_upstreams_updated_at ON mcp_upstreams;
CREATE TRIGGER trg_mcp_upstreams_updated_at BEFORE UPDATE ON mcp_upstreams
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

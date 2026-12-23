-- MCP Resources, Prompts, and multi-upstream aggregation.
-- Additive and idempotent for the advisory-lock migration runner.

CREATE TABLE IF NOT EXISTS mcp_resources (
    id          VARCHAR(36) PRIMARY KEY,
    tenant_id   VARCHAR(36)  NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    server_id   VARCHAR(36)  NOT NULL,
    name        VARCHAR(128) NOT NULL,
    uri         VARCHAR(512) NOT NULL,
    description VARCHAR(512) NOT NULL DEFAULT '',
    mime_type   VARCHAR(128) NOT NULL DEFAULT 'text/plain',
    content     TEXT         NOT NULL DEFAULT '',
    enabled     BOOLEAN      NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT mcp_resources_server_name_key UNIQUE (server_id, name),
    CONSTRAINT mcp_resources_server_uri_key UNIQUE (server_id, uri),
    CONSTRAINT mcp_resources_id_tenant_key UNIQUE (id, tenant_id)
);

CREATE INDEX IF NOT EXISTS idx_mcp_resources_tenant ON mcp_resources(tenant_id);
CREATE INDEX IF NOT EXISTS idx_mcp_resources_server ON mcp_resources(server_id);

CREATE TABLE IF NOT EXISTS mcp_prompts (
    id          VARCHAR(36) PRIMARY KEY,
    tenant_id   VARCHAR(36)  NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    server_id   VARCHAR(36)  NOT NULL,
    name        VARCHAR(64)  NOT NULL,
    description VARCHAR(512) NOT NULL DEFAULT '',
    arguments   JSONB        NOT NULL DEFAULT '[]',
    template    TEXT         NOT NULL DEFAULT '',
    enabled     BOOLEAN      NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT mcp_prompts_server_name_key UNIQUE (server_id, name),
    CONSTRAINT mcp_prompts_id_tenant_key UNIQUE (id, tenant_id)
);

CREATE INDEX IF NOT EXISTS idx_mcp_prompts_tenant ON mcp_prompts(tenant_id);
CREATE INDEX IF NOT EXISTS idx_mcp_prompts_server ON mcp_prompts(server_id);

CREATE TABLE IF NOT EXISTS mcp_server_upstreams (
    id          VARCHAR(36) PRIMARY KEY,
    tenant_id   VARCHAR(36) NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    server_id   VARCHAR(36) NOT NULL,
    upstream_id VARCHAR(36) NOT NULL,
    namespace   VARCHAR(32) NOT NULL,
    is_primary  BOOLEAN     NOT NULL DEFAULT FALSE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT mcp_server_upstreams_server_upstream_key UNIQUE (server_id, upstream_id),
    CONSTRAINT mcp_server_upstreams_server_namespace_key UNIQUE (server_id, namespace),
    CONSTRAINT mcp_server_upstreams_id_tenant_key UNIQUE (id, tenant_id)
);

CREATE INDEX IF NOT EXISTS idx_mcp_server_upstreams_tenant ON mcp_server_upstreams(tenant_id);
CREATE INDEX IF NOT EXISTS idx_mcp_server_upstreams_server ON mcp_server_upstreams(server_id);
CREATE INDEX IF NOT EXISTS idx_mcp_server_upstreams_upstream ON mcp_server_upstreams(upstream_id);

ALTER TABLE mcp_tools ADD COLUMN IF NOT EXISTS upstream_id VARCHAR(36);
ALTER TABLE mcp_tools ADD COLUMN IF NOT EXISTS source_name VARCHAR(64) NOT NULL DEFAULT '';
ALTER TABLE mcp_tools ALTER COLUMN name TYPE VARCHAR(128);

UPDATE mcp_tools SET source_name = name WHERE source_name = '' OR source_name IS NULL;

INSERT INTO mcp_server_upstreams (id, tenant_id, server_id, upstream_id, namespace, is_primary, created_at)
SELECT s.id, s.tenant_id, s.id, s.upstream_id,
       CASE
         WHEN s.slug ~ '^[a-z0-9][a-z0-9-]{0,31}$' THEN s.slug
         ELSE 'primary'
       END,
       TRUE, s.created_at
FROM mcp_servers s
WHERE s.upstream_id IS NOT NULL AND s.upstream_id <> ''
  AND NOT EXISTS (
      SELECT 1 FROM mcp_server_upstreams b WHERE b.server_id = s.id AND b.upstream_id = s.upstream_id
  );

UPDATE mcp_tools t
SET upstream_id = s.upstream_id
FROM mcp_servers s
WHERE t.server_id = s.id
  AND (t.upstream_id IS NULL OR t.upstream_id = '')
  AND s.upstream_id IS NOT NULL AND s.upstream_id <> '';

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'mcp_resources_server_tenant_fkey') THEN
        ALTER TABLE mcp_resources
            ADD CONSTRAINT mcp_resources_server_tenant_fkey
            FOREIGN KEY (server_id, tenant_id) REFERENCES mcp_servers(id, tenant_id) ON DELETE CASCADE;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'mcp_prompts_server_tenant_fkey') THEN
        ALTER TABLE mcp_prompts
            ADD CONSTRAINT mcp_prompts_server_tenant_fkey
            FOREIGN KEY (server_id, tenant_id) REFERENCES mcp_servers(id, tenant_id) ON DELETE CASCADE;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'mcp_server_upstreams_server_tenant_fkey') THEN
        ALTER TABLE mcp_server_upstreams
            ADD CONSTRAINT mcp_server_upstreams_server_tenant_fkey
            FOREIGN KEY (server_id, tenant_id) REFERENCES mcp_servers(id, tenant_id) ON DELETE CASCADE;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'mcp_server_upstreams_upstream_tenant_fkey') THEN
        ALTER TABLE mcp_server_upstreams
            ADD CONSTRAINT mcp_server_upstreams_upstream_tenant_fkey
            FOREIGN KEY (upstream_id, tenant_id) REFERENCES mcp_upstreams(id, tenant_id);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'mcp_tools_upstream_tenant_fkey') THEN
        ALTER TABLE mcp_tools
            ADD CONSTRAINT mcp_tools_upstream_tenant_fkey
            FOREIGN KEY (upstream_id, tenant_id) REFERENCES mcp_upstreams(id, tenant_id) ON DELETE SET NULL (upstream_id);
    END IF;
END $$;

DROP TRIGGER IF EXISTS trg_mcp_resources_updated_at ON mcp_resources;
CREATE TRIGGER trg_mcp_resources_updated_at BEFORE UPDATE ON mcp_resources
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

DROP TRIGGER IF EXISTS trg_mcp_prompts_updated_at ON mcp_prompts;
CREATE TRIGGER trg_mcp_prompts_updated_at BEFORE UPDATE ON mcp_prompts
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

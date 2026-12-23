-- Include MCP in new revisions and record Deployment jobs.
-- Additive only. Old snapshots without an MCP section stay unmanaged on rollback.

CREATE TABLE IF NOT EXISTS deployments (
    id              VARCHAR(36) PRIMARY KEY,
    tenant_id       VARCHAR(36)  NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    cluster_id      VARCHAR(36)  REFERENCES kong_clusters(id) ON DELETE SET NULL,
    environment     VARCHAR(16)  NOT NULL DEFAULT 'dev',
    revision_id     VARCHAR(36)  REFERENCES config_versions(id) ON DELETE SET NULL,
    action          VARCHAR(32)  NOT NULL,
    status          VARCHAR(16)  NOT NULL DEFAULT 'pending',
    logs            TEXT         NOT NULL DEFAULT '',
    failure_reason  TEXT         NOT NULL DEFAULT '',
    created_by      VARCHAR(36),
    started_at      TIMESTAMPTZ,
    finished_at     TIMESTAMPTZ,
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT deployments_env_check CHECK (environment IN ('dev', 'staging', 'prod')),
    CONSTRAINT deployments_action_check CHECK (action IN ('publish', 'rollback')),
    CONSTRAINT deployments_status_check CHECK (status IN ('pending', 'running', 'succeeded', 'failed'))
);

CREATE INDEX IF NOT EXISTS idx_deployments_tenant_env ON deployments(tenant_id, environment, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_deployments_revision ON deployments(revision_id);

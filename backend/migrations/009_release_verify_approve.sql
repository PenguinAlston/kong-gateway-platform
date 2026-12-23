-- Verify after Deploy, retry failed jobs, and optional prod approval.
-- Additive only. Existing deployments stay readable; new columns default empty.

ALTER TABLE deployments ADD COLUMN IF NOT EXISTS verified_at TIMESTAMPTZ;
ALTER TABLE deployments ADD COLUMN IF NOT EXISTS verify_result TEXT NOT NULL DEFAULT '';

CREATE TABLE IF NOT EXISTS release_policies (
    id                     VARCHAR(36) PRIMARY KEY,
    tenant_id              VARCHAR(36) REFERENCES tenants(id) ON DELETE CASCADE,
    require_prod_approval  BOOLEAN     NOT NULL DEFAULT FALSE,
    updated_by             VARCHAR(36),
    created_at             TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at             TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_release_policies_platform
    ON release_policies ((tenant_id IS NULL)) WHERE tenant_id IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS idx_release_policies_tenant
    ON release_policies (tenant_id) WHERE tenant_id IS NOT NULL;

INSERT INTO release_policies (id, tenant_id, require_prod_approval)
SELECT 'platform', NULL, FALSE
WHERE NOT EXISTS (SELECT 1 FROM release_policies WHERE tenant_id IS NULL);

CREATE TABLE IF NOT EXISTS release_approvals (
    id            VARCHAR(36) PRIMARY KEY,
    tenant_id     VARCHAR(36)  NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    environment   VARCHAR(16)  NOT NULL,
    status        VARCHAR(16)  NOT NULL DEFAULT 'pending',
    desired_hash  VARCHAR(64)  NOT NULL,
    requested_by  VARCHAR(36)  NOT NULL,
    decided_by    VARCHAR(36),
    reason        TEXT         NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    decided_at    TIMESTAMPTZ,
    CONSTRAINT release_approvals_env_check CHECK (environment IN ('dev', 'staging', 'prod')),
    CONSTRAINT release_approvals_status_check CHECK (status IN ('pending', 'approved', 'rejected'))
);

CREATE INDEX IF NOT EXISTS idx_release_approvals_tenant_env
    ON release_approvals (tenant_id, environment, created_at DESC);

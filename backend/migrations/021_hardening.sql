-- Explicit API access policy, and assistant rows stay bound to one tenant.
ALTER TABLE api_catalog
    ADD COLUMN IF NOT EXISTS access_policy VARCHAR(32) NOT NULL DEFAULT 'tenant_open';

ALTER TABLE api_catalog DROP CONSTRAINT IF EXISTS api_catalog_access_policy_check;
ALTER TABLE api_catalog
    ADD CONSTRAINT api_catalog_access_policy_check
    CHECK (access_policy IN ('tenant_open', 'subscription_required', 'deny_all'));

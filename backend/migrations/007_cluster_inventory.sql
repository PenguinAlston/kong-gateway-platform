-- Single-cluster inventory, health timestamps, and immutable config revisions.
-- Additive only: new columns, backfill, checks, and an immutability trigger.

ALTER TABLE kong_clusters ADD COLUMN IF NOT EXISTS proxy_url VARCHAR(512) NOT NULL DEFAULT '';
ALTER TABLE kong_clusters ADD COLUMN IF NOT EXISTS auth_type VARCHAR(16) NOT NULL DEFAULT 'none';
ALTER TABLE kong_clusters ADD COLUMN IF NOT EXISTS auth_token TEXT NOT NULL DEFAULT '';
ALTER TABLE kong_clusters ADD COLUMN IF NOT EXISTS auth_username VARCHAR(128) NOT NULL DEFAULT '';
ALTER TABLE kong_clusters ADD COLUMN IF NOT EXISTS auth_password TEXT NOT NULL DEFAULT '';
ALTER TABLE kong_clusters ADD COLUMN IF NOT EXISTS auth_api_key TEXT NOT NULL DEFAULT '';
ALTER TABLE kong_clusters ADD COLUMN IF NOT EXISTS auth_api_key_header VARCHAR(64) NOT NULL DEFAULT 'apikey';

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'kong_clusters_auth_type_check') THEN
        ALTER TABLE kong_clusters
            ADD CONSTRAINT kong_clusters_auth_type_check
            CHECK (auth_type IN ('none', 'token', 'basic', 'api_key'));
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'kong_clusters_status_check') THEN
        ALTER TABLE kong_clusters
            ADD CONSTRAINT kong_clusters_status_check
            CHECK (status IN ('active', 'disabled'));
    END IF;
END $$;

ALTER TABLE config_versions ADD COLUMN IF NOT EXISTS resource_kinds JSONB NOT NULL DEFAULT '["services","routes","plugins"]'::jsonb;

-- Backfill cluster_id when the default cluster already exists. Fresh boots seed
-- the cluster after migrations, so application code also requires cluster_id.
UPDATE config_versions
SET cluster_id = (SELECT id FROM kong_clusters WHERE name = 'default' LIMIT 1)
WHERE (cluster_id IS NULL OR cluster_id = '')
  AND EXISTS (SELECT 1 FROM kong_clusters WHERE name = 'default');

UPDATE config_versions
SET resource_kinds = '["services","routes","plugins"]'::jsonb
WHERE resource_kinds IS NULL OR resource_kinds = '[]'::jsonb;

CREATE OR REPLACE FUNCTION prevent_config_version_snapshot_mutation()
RETURNS trigger AS $$
BEGIN
    IF NEW.config_snapshot IS DISTINCT FROM OLD.config_snapshot
       OR NEW.tenant_id IS DISTINCT FROM OLD.tenant_id
       OR NEW.environment IS DISTINCT FROM OLD.environment
       OR NEW.version_number IS DISTINCT FROM OLD.version_number
       OR NEW.resource_kinds IS DISTINCT FROM OLD.resource_kinds THEN
        RAISE EXCEPTION 'config version snapshots are immutable';
    END IF;
    -- Allow a one-time cluster_id fill for rows created before the default cluster existed.
    IF NEW.cluster_id IS DISTINCT FROM OLD.cluster_id
       AND NOT ((OLD.cluster_id IS NULL OR OLD.cluster_id = '') AND NEW.cluster_id IS NOT NULL AND NEW.cluster_id <> '') THEN
        RAISE EXCEPTION 'config version snapshots are immutable';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_config_versions_immutable ON config_versions;
CREATE TRIGGER trg_config_versions_immutable
    BEFORE UPDATE ON config_versions
    FOR EACH ROW EXECUTE FUNCTION prevent_config_version_snapshot_mutation();

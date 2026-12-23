-- Plugin Consumer scope. Additive and idempotent.
-- Kong OSS Admin API supports plugins bound to a Consumer. Global plugins
-- keep service_id, route_id, and consumer_id empty.

ALTER TABLE plugins ADD COLUMN IF NOT EXISTS consumer_id VARCHAR(36);

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'plugins_consumer_tenant_fkey') THEN
        ALTER TABLE plugins
            ADD CONSTRAINT plugins_consumer_tenant_fkey
            FOREIGN KEY (consumer_id, tenant_id) REFERENCES consumer_apps(id, tenant_id) ON DELETE CASCADE;
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_plugins_consumer ON plugins(consumer_id);

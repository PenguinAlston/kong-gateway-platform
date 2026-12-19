-- Composite uniqueness and tenant-matching foreign keys.
-- Safe for existing data: unique (id, tenant_id) is implied by the primary key.
-- Foreign keys are added only when every current row already matches tenant_id,
-- so a dirty database still starts and schema_migrations can record this file.

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'services_id_tenant_key') THEN
        ALTER TABLE services ADD CONSTRAINT services_id_tenant_key UNIQUE (id, tenant_id);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'routes_id_tenant_key') THEN
        ALTER TABLE routes ADD CONSTRAINT routes_id_tenant_key UNIQUE (id, tenant_id);
    END IF;
END $$;

DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM routes r
        JOIN services s ON s.id = r.service_id
        WHERE r.tenant_id <> s.tenant_id
    ) THEN
        RAISE NOTICE 'skipping routes_service_tenant_fkey because existing rows cross tenants';
    ELSIF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'routes_service_tenant_fkey') THEN
        ALTER TABLE routes
            ADD CONSTRAINT routes_service_tenant_fkey
            FOREIGN KEY (service_id, tenant_id) REFERENCES services(id, tenant_id) ON DELETE CASCADE;
    END IF;
END $$;

DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM plugins p
        JOIN services s ON s.id = p.service_id
        WHERE p.service_id IS NOT NULL AND p.tenant_id <> s.tenant_id
    ) THEN
        RAISE NOTICE 'skipping plugins_service_tenant_fkey because existing rows cross tenants';
    ELSIF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'plugins_service_tenant_fkey') THEN
        ALTER TABLE plugins
            ADD CONSTRAINT plugins_service_tenant_fkey
            FOREIGN KEY (service_id, tenant_id) REFERENCES services(id, tenant_id) ON DELETE CASCADE;
    END IF;
END $$;

DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM plugins p
        JOIN routes r ON r.id = p.route_id
        WHERE p.route_id IS NOT NULL AND p.tenant_id <> r.tenant_id
    ) THEN
        RAISE NOTICE 'skipping plugins_route_tenant_fkey because existing rows cross tenants';
    ELSIF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'plugins_route_tenant_fkey') THEN
        ALTER TABLE plugins
            ADD CONSTRAINT plugins_route_tenant_fkey
            FOREIGN KEY (route_id, tenant_id) REFERENCES routes(id, tenant_id) ON DELETE CASCADE;
    END IF;
END $$;

DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM rate_limits rl
        JOIN routes r ON r.id = rl.route_id
        WHERE rl.tenant_id <> r.tenant_id
    ) THEN
        RAISE NOTICE 'skipping rate_limits_route_tenant_fkey because existing rows cross tenants';
    ELSIF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'rate_limits_route_tenant_fkey') THEN
        ALTER TABLE rate_limits
            ADD CONSTRAINT rate_limits_route_tenant_fkey
            FOREIGN KEY (route_id, tenant_id) REFERENCES routes(id, tenant_id) ON DELETE CASCADE;
    END IF;
END $$;

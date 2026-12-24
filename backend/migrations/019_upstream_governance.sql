-- Upstream node governance: health checks, target management vs health,
-- and Service timeout / retry fields that Kong 3.9.5 can execute.
-- Additive and idempotent.

ALTER TABLE gateway_upstreams ADD COLUMN IF NOT EXISTS display_name VARCHAR(128) NOT NULL DEFAULT '';
ALTER TABLE gateway_upstreams ADD COLUMN IF NOT EXISTS description TEXT NOT NULL DEFAULT '';
ALTER TABLE gateway_upstreams ADD COLUMN IF NOT EXISTS hash_on_header VARCHAR(128) NOT NULL DEFAULT '';
ALTER TABLE gateway_upstreams ADD COLUMN IF NOT EXISTS hash_fallback VARCHAR(32) NOT NULL DEFAULT 'none';
ALTER TABLE gateway_upstreams ADD COLUMN IF NOT EXISTS hash_on_cookie VARCHAR(128) NOT NULL DEFAULT '';
ALTER TABLE gateway_upstreams ADD COLUMN IF NOT EXISTS hash_on_cookie_path VARCHAR(255) NOT NULL DEFAULT '/';
ALTER TABLE gateway_upstreams ADD COLUMN IF NOT EXISTS host_header VARCHAR(255) NOT NULL DEFAULT '';
ALTER TABLE gateway_upstreams ADD COLUMN IF NOT EXISTS health_check JSONB NOT NULL DEFAULT '{}'::jsonb;
ALTER TABLE gateway_upstreams ADD COLUMN IF NOT EXISTS connect_timeout INT NOT NULL DEFAULT 60000;
ALTER TABLE gateway_upstreams ADD COLUMN IF NOT EXISTS write_timeout INT NOT NULL DEFAULT 60000;
ALTER TABLE gateway_upstreams ADD COLUMN IF NOT EXISTS read_timeout INT NOT NULL DEFAULT 60000;
ALTER TABLE gateway_upstreams ADD COLUMN IF NOT EXISTS retries INT NOT NULL DEFAULT 5;

ALTER TABLE gateway_upstreams DROP CONSTRAINT IF EXISTS gateway_upstreams_algorithm_check;
ALTER TABLE gateway_upstreams
    ADD CONSTRAINT gateway_upstreams_algorithm_check
    CHECK (algorithm IN ('round-robin', 'consistent-hashing', 'least-connections', 'latency'));

ALTER TABLE gateway_upstreams DROP CONSTRAINT IF EXISTS gateway_upstreams_hash_fallback_check;
ALTER TABLE gateway_upstreams
    ADD CONSTRAINT gateway_upstreams_hash_fallback_check
    CHECK (hash_fallback IN ('none', 'consumer', 'ip', 'header', 'cookie'));

ALTER TABLE gateway_targets ADD COLUMN IF NOT EXISTS name VARCHAR(128) NOT NULL DEFAULT '';
ALTER TABLE gateway_targets ADD COLUMN IF NOT EXISTS enabled BOOLEAN NOT NULL DEFAULT TRUE;
ALTER TABLE gateway_targets ADD COLUMN IF NOT EXISTS last_health_status VARCHAR(32) NOT NULL DEFAULT 'unknown';
ALTER TABLE gateway_targets ADD COLUMN IF NOT EXISTS last_health_check_at TIMESTAMPTZ;

UPDATE gateway_targets SET status = 'enabled' WHERE status = 'active';
UPDATE gateway_upstreams SET status = 'enabled' WHERE status = 'active';

ALTER TABLE services ADD COLUMN IF NOT EXISTS connect_timeout INT NOT NULL DEFAULT 60000;
ALTER TABLE services ADD COLUMN IF NOT EXISTS write_timeout INT NOT NULL DEFAULT 60000;
ALTER TABLE services ADD COLUMN IF NOT EXISTS read_timeout INT NOT NULL DEFAULT 60000;
ALTER TABLE services ADD COLUMN IF NOT EXISTS retries INT NOT NULL DEFAULT 5;

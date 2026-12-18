-- Persistent alert firings. Idempotent so a retried migration does not fail.

CREATE TABLE IF NOT EXISTS alert_events (
    id          VARCHAR(36) PRIMARY KEY,
    rule_id     VARCHAR(36),
    tenant_id   VARCHAR(36) NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    rule_name   VARCHAR(128) NOT NULL DEFAULT '',
    metric      VARCHAR(32) NOT NULL,
    threshold   DOUBLE PRECISION NOT NULL DEFAULT 0,
    value       DOUBLE PRECISION NOT NULL DEFAULT 0,
    status      VARCHAR(32) NOT NULL DEFAULT 'firing',
    message     TEXT NOT NULL DEFAULT '',
    fired_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_alert_events_tenant_fired ON alert_events (tenant_id, fired_at DESC);
CREATE INDEX IF NOT EXISTS idx_alert_events_rule_fired ON alert_events (rule_id, fired_at DESC);

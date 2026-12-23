-- MCP analytics and request logs. Additive and idempotent.
-- MCP Gateway routes keep a Kong http-log plugin ID so ingest can attribute
-- MCP traffic separately from REST routes. Request logs retain 7 days.

ALTER TABLE mcp_servers ADD COLUMN IF NOT EXISTS kong_log_plugin_id VARCHAR(64) NOT NULL DEFAULT '';

CREATE TABLE IF NOT EXISTS mcp_usage_stats (
    id               BIGSERIAL PRIMARY KEY,
    tenant_id        VARCHAR(36) NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    mcp_server_id    VARCHAR(36) NOT NULL DEFAULT '',
    stat_date        DATE        NOT NULL,
    request_count    BIGINT      NOT NULL DEFAULT 0,
    error_count      BIGINT      NOT NULL DEFAULT 0,
    total_latency_ms BIGINT      NOT NULL DEFAULT 0,
    CONSTRAINT mcp_usage_stats_tenant_server_date_key UNIQUE (tenant_id, mcp_server_id, stat_date)
);

CREATE INDEX IF NOT EXISTS idx_mcp_usage_stats_tenant_date ON mcp_usage_stats(tenant_id, stat_date DESC);
CREATE INDEX IF NOT EXISTS idx_mcp_servers_kong_route ON mcp_servers(kong_route_id);

CREATE TABLE IF NOT EXISTS request_logs (
    id               VARCHAR(36) PRIMARY KEY,
    tenant_id        VARCHAR(36)  NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    kind             VARCHAR(16)  NOT NULL,
    route_id         VARCHAR(36)  NOT NULL DEFAULT '',
    route_name       VARCHAR(128) NOT NULL DEFAULT '',
    mcp_server_id    VARCHAR(36)  NOT NULL DEFAULT '',
    mcp_server_name  VARCHAR(128) NOT NULL DEFAULT '',
    method           VARCHAR(16)  NOT NULL DEFAULT '',
    path             VARCHAR(512) NOT NULL DEFAULT '',
    status           INT          NOT NULL DEFAULT 0,
    latency_ms       BIGINT       NOT NULL DEFAULT 0,
    client_ip        VARCHAR(64)  NOT NULL DEFAULT '',
    request_headers  JSONB        NOT NULL DEFAULT '{}',
    created_at       TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT request_logs_kind_check CHECK (kind IN ('api', 'mcp'))
);

CREATE INDEX IF NOT EXISTS idx_request_logs_tenant_created ON request_logs(tenant_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_request_logs_route ON request_logs(route_id);
CREATE INDEX IF NOT EXISTS idx_request_logs_mcp_server ON request_logs(mcp_server_id);
CREATE INDEX IF NOT EXISTS idx_request_logs_status ON request_logs(status);
CREATE INDEX IF NOT EXISTS idx_request_logs_created ON request_logs(created_at);

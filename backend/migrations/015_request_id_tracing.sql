-- Call tracing: persist the already-validated request id on request logs.
-- Additive and idempotent. Existing rows keep an empty request_id.

ALTER TABLE request_logs ADD COLUMN IF NOT EXISTS request_id VARCHAR(128) NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS idx_request_logs_request_id ON request_logs(request_id);

-- +goose Up
CREATE TABLE mcp_idempotency (
  token_id TEXT NOT NULL REFERENCES mcp_tokens(id) ON DELETE CASCADE,
  idem_key TEXT NOT NULL,
  execution_id TEXT NOT NULL,
  created_at INTEGER NOT NULL,
  PRIMARY KEY (token_id, idem_key)
);
CREATE INDEX idx_mcp_idempotency_execution ON mcp_idempotency(execution_id);

-- +goose Down
DROP TABLE mcp_idempotency;

-- +goose Up
CREATE TABLE mcp_feedback (
  id TEXT PRIMARY KEY,
  category TEXT NOT NULL,
  severity TEXT NOT NULL DEFAULT 'medium',
  tool_name TEXT NOT NULL DEFAULT '',
  title TEXT NOT NULL,
  detail TEXT NOT NULL,
  suggestion TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'open',
  resolution_note TEXT NOT NULL DEFAULT '',
  submitter_id TEXT NOT NULL DEFAULT '',
  submitter_username TEXT NOT NULL DEFAULT '',
  submitter_name TEXT NOT NULL DEFAULT '',
  submitter_role TEXT NOT NULL DEFAULT '',
  token_id TEXT NOT NULL DEFAULT '',
  token_name TEXT NOT NULL DEFAULT '',
  token_scopes_json TEXT NOT NULL DEFAULT '[]',
  client TEXT NOT NULL DEFAULT '',
  client_ip TEXT NOT NULL DEFAULT '',
  platform_version TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL,
  updated_by TEXT NOT NULL DEFAULT '',
  updated_by_name TEXT NOT NULL DEFAULT ''
);
CREATE INDEX idx_mcp_feedback_created ON mcp_feedback(created_at DESC);
CREATE INDEX idx_mcp_feedback_status ON mcp_feedback(status);
CREATE INDEX idx_mcp_feedback_tool ON mcp_feedback(tool_name);

-- +goose Down
DROP TABLE mcp_feedback;

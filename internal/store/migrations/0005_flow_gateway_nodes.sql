-- +goose Up
CREATE TABLE flow_nodes_new (
  id TEXT PRIMARY KEY,
  flow_id TEXT NOT NULL REFERENCES flows(id) ON DELETE CASCADE,
  node_key TEXT NOT NULL,
  type TEXT NOT NULL CHECK (type IN ('start','tool','gateway')),
  name TEXT NOT NULL DEFAULT '',
  tool_id TEXT NOT NULL DEFAULT '',
  mapping_json TEXT NOT NULL DEFAULT '{}',
  timeout_sec INTEGER NOT NULL DEFAULT 0,
  retry_count INTEGER NOT NULL DEFAULT 0,
  retry_delay_sec INTEGER NOT NULL DEFAULT 0,
  join_mode TEXT NOT NULL DEFAULT 'any',
  x REAL NOT NULL DEFAULT 0,
  y REAL NOT NULL DEFAULT 0,
  UNIQUE(flow_id, node_key)
);
INSERT INTO flow_nodes_new
  (id, flow_id, node_key, type, name, tool_id, mapping_json, timeout_sec, retry_count, retry_delay_sec, join_mode, x, y)
SELECT id, flow_id, node_key, type, name, tool_id, mapping_json, timeout_sec, retry_count, retry_delay_sec, join_mode, x, y
FROM flow_nodes;
DROP TABLE flow_nodes;
ALTER TABLE flow_nodes_new RENAME TO flow_nodes;
CREATE INDEX idx_flow_nodes_flow ON flow_nodes(flow_id);
CREATE INDEX idx_flow_nodes_tool ON flow_nodes(tool_id);

-- +goose Down
DELETE FROM flow_nodes WHERE type = 'gateway';
CREATE TABLE flow_nodes_old (
  id TEXT PRIMARY KEY,
  flow_id TEXT NOT NULL REFERENCES flows(id) ON DELETE CASCADE,
  node_key TEXT NOT NULL,
  type TEXT NOT NULL CHECK (type IN ('start','tool')),
  name TEXT NOT NULL DEFAULT '',
  tool_id TEXT NOT NULL DEFAULT '',
  mapping_json TEXT NOT NULL DEFAULT '{}',
  timeout_sec INTEGER NOT NULL DEFAULT 0,
  retry_count INTEGER NOT NULL DEFAULT 0,
  retry_delay_sec INTEGER NOT NULL DEFAULT 0,
  join_mode TEXT NOT NULL DEFAULT 'any',
  x REAL NOT NULL DEFAULT 0,
  y REAL NOT NULL DEFAULT 0,
  UNIQUE(flow_id, node_key)
);
INSERT INTO flow_nodes_old
  (id, flow_id, node_key, type, name, tool_id, mapping_json, timeout_sec, retry_count, retry_delay_sec, join_mode, x, y)
SELECT id, flow_id, node_key, type, name, tool_id, mapping_json, timeout_sec, retry_count, retry_delay_sec, join_mode, x, y
FROM flow_nodes;
DROP TABLE flow_nodes;
ALTER TABLE flow_nodes_old RENAME TO flow_nodes;
CREATE INDEX idx_flow_nodes_flow ON flow_nodes(flow_id);
CREATE INDEX idx_flow_nodes_tool ON flow_nodes(tool_id);

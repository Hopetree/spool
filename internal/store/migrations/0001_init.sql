-- +goose Up

CREATE TABLE users (
  id TEXT PRIMARY KEY,
  username TEXT NOT NULL UNIQUE,
  display_name TEXT NOT NULL DEFAULT '',
  password_hash TEXT NOT NULL,
  role TEXT NOT NULL CHECK (role IN ('admin','operator','viewer')),
  enabled INTEGER NOT NULL DEFAULT 1,
  must_change_password INTEGER NOT NULL DEFAULT 0,
  last_login_at INTEGER,
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
);

CREATE TABLE sessions (
  id TEXT PRIMARY KEY,
  user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  token_hash TEXT NOT NULL UNIQUE,
  ip TEXT NOT NULL DEFAULT '',
  user_agent TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL,
  expires_at INTEGER NOT NULL
);
CREATE INDEX idx_sessions_user ON sessions(user_id);
CREATE INDEX idx_sessions_expires ON sessions(expires_at);

CREATE TABLE audit_logs (
  id TEXT PRIMARY KEY,
  ts INTEGER NOT NULL,
  user_id TEXT NOT NULL DEFAULT '',
  username_snapshot TEXT NOT NULL DEFAULT '',
  action TEXT NOT NULL,
  resource_type TEXT NOT NULL DEFAULT '',
  resource_id TEXT NOT NULL DEFAULT '',
  resource_name TEXT NOT NULL DEFAULT '',
  summary_json TEXT NOT NULL DEFAULT '{}',
  ip TEXT NOT NULL DEFAULT '',
  user_agent TEXT NOT NULL DEFAULT ''
);
CREATE INDEX idx_audit_ts ON audit_logs(ts DESC);
CREATE INDEX idx_audit_action ON audit_logs(action);

CREATE TABLE credentials (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL UNIQUE,
  auth_type TEXT NOT NULL CHECK (auth_type IN ('password','private_key')),
  username TEXT NOT NULL,
  secret_enc BLOB NOT NULL,
  passphrase_enc BLOB,
  description TEXT NOT NULL DEFAULT '',
  created_by TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
);

CREATE TABLE host_groups (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL UNIQUE,
  description TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
);

CREATE TABLE hosts (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL UNIQUE,
  address TEXT NOT NULL,
  port INTEGER NOT NULL DEFAULT 22,
  group_id TEXT REFERENCES host_groups(id) ON DELETE SET NULL,
  credential_id TEXT NOT NULL REFERENCES credentials(id) ON DELETE RESTRICT,
  enabled INTEGER NOT NULL DEFAULT 1,
  fingerprint TEXT NOT NULL DEFAULT '',
  fingerprint_type TEXT NOT NULL DEFAULT '',
  capability_json TEXT NOT NULL DEFAULT '{}',
  last_test_at INTEGER,
  last_test_ok INTEGER,
  note TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
);
CREATE INDEX idx_hosts_group ON hosts(group_id);
CREATE INDEX idx_hosts_credential ON hosts(credential_id);

CREATE TABLE host_tags (
  host_id TEXT NOT NULL REFERENCES hosts(id) ON DELETE CASCADE,
  tag TEXT NOT NULL,
  PRIMARY KEY (host_id, tag)
);
CREATE INDEX idx_host_tags_tag ON host_tags(tag);

CREATE TABLE tools (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL UNIQUE,
  category TEXT NOT NULL DEFAULT '',
  description TEXT NOT NULL DEFAULT '',
  enabled INTEGER NOT NULL DEFAULT 1,
  current_version_id TEXT NOT NULL DEFAULT '',
  created_by TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
);
CREATE INDEX idx_tools_category ON tools(category);

CREATE TABLE tool_versions (
  id TEXT PRIMARY KEY,
  tool_id TEXT NOT NULL REFERENCES tools(id) ON DELETE CASCADE,
  version_no INTEGER NOT NULL,
  type TEXT NOT NULL CHECK (type IN ('shell','python')),
  interpreter TEXT NOT NULL,
  content TEXT NOT NULL,
  params_json TEXT NOT NULL DEFAULT '[]',
  host_default_ids_json TEXT NOT NULL DEFAULT '[]',
  default_timeout_sec INTEGER NOT NULL DEFAULT 300,
  sudo INTEGER NOT NULL DEFAULT 0,
  content_hash TEXT NOT NULL,
  change_note TEXT NOT NULL DEFAULT '',
  created_by TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL,
  UNIQUE(tool_id, version_no)
);
CREATE INDEX idx_tool_versions_tool ON tool_versions(tool_id);

CREATE TABLE executions (
  id TEXT PRIMARY KEY,
  kind TEXT NOT NULL,
  source TEXT NOT NULL DEFAULT 'manual',
  ref_id TEXT NOT NULL DEFAULT '',
  schedule_id TEXT NOT NULL DEFAULT '',
  name_snapshot TEXT NOT NULL DEFAULT '',
  params_json TEXT NOT NULL DEFAULT '{}',
  sensitive_params_enc BLOB,
  plan_json TEXT NOT NULL DEFAULT '{}',
  host_total INTEGER NOT NULL DEFAULT 0,
  host_success INTEGER NOT NULL DEFAULT 0,
  host_failed INTEGER NOT NULL DEFAULT 0,
  host_cancelled INTEGER NOT NULL DEFAULT 0,
  status TEXT NOT NULL,
  failure_reason TEXT NOT NULL DEFAULT '',
  error_summary TEXT NOT NULL DEFAULT '',
  cancel_requested INTEGER NOT NULL DEFAULT 0,
  created_by TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL,
  started_at INTEGER,
  finished_at INTEGER
);
CREATE INDEX idx_exec_created ON executions(created_at DESC);
CREATE INDEX idx_exec_status ON executions(status);
CREATE INDEX idx_exec_ref ON executions(ref_id);
CREATE INDEX idx_exec_schedule ON executions(schedule_id);

CREATE TABLE host_runs (
  id TEXT PRIMARY KEY,
  execution_id TEXT NOT NULL REFERENCES executions(id) ON DELETE CASCADE,
  host_id TEXT NOT NULL DEFAULT '',
  host_name_snapshot TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL,
  failure_reason TEXT NOT NULL DEFAULT '',
  error_message TEXT NOT NULL DEFAULT '',
  started_at INTEGER,
  finished_at INTEGER
);
CREATE INDEX idx_host_runs_exec ON host_runs(execution_id);

CREATE TABLE step_runs (
  id TEXT PRIMARY KEY,
  host_run_id TEXT NOT NULL REFERENCES host_runs(id) ON DELETE CASCADE,
  node_id TEXT NOT NULL DEFAULT '',
  name_snapshot TEXT NOT NULL DEFAULT '',
  tool_id TEXT NOT NULL DEFAULT '',
  tool_version_id TEXT NOT NULL DEFAULT '',
  tool_version_no INTEGER NOT NULL DEFAULT 0,
  content_hash TEXT NOT NULL DEFAULT '',
  interpreter TEXT NOT NULL DEFAULT '',
  sudo INTEGER NOT NULL DEFAULT 0,
  status TEXT NOT NULL,
  failure_reason TEXT NOT NULL DEFAULT '',
  exit_code INTEGER,
  error_message TEXT NOT NULL DEFAULT '',
  attempt INTEGER NOT NULL DEFAULT 0,
  started_at INTEGER,
  finished_at INTEGER,
  log_events INTEGER NOT NULL DEFAULT 0,
  log_bytes INTEGER NOT NULL DEFAULT 0,
  truncated INTEGER NOT NULL DEFAULT 0,
  dropped_bytes INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX idx_step_runs_host ON step_runs(host_run_id);
CREATE INDEX idx_step_runs_tool_version ON step_runs(tool_version_id);
CREATE INDEX idx_step_runs_node ON step_runs(node_id);

CREATE TABLE flows (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL UNIQUE,
  category TEXT NOT NULL DEFAULT '',
  description TEXT NOT NULL DEFAULT '',
  params_json TEXT NOT NULL DEFAULT '[]',
  max_duration_sec INTEGER NOT NULL DEFAULT 3600,
  enabled INTEGER NOT NULL DEFAULT 1,
  created_by TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
);
CREATE INDEX idx_flows_category ON flows(category);

CREATE TABLE flow_nodes (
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
  x REAL NOT NULL DEFAULT 0,
  y REAL NOT NULL DEFAULT 0,
  UNIQUE(flow_id, node_key)
);
CREATE INDEX idx_flow_nodes_flow ON flow_nodes(flow_id);
CREATE INDEX idx_flow_nodes_tool ON flow_nodes(tool_id);

CREATE TABLE flow_edges (
  id TEXT PRIMARY KEY,
  flow_id TEXT NOT NULL REFERENCES flows(id) ON DELETE CASCADE,
  from_key TEXT NOT NULL,
  to_key TEXT NOT NULL,
  condition TEXT NOT NULL DEFAULT 'success',
  condition_value TEXT NOT NULL DEFAULT ''
);
CREATE INDEX idx_flow_edges_flow ON flow_edges(flow_id);

CREATE TABLE notify_channels (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL UNIQUE,
  type TEXT NOT NULL CHECK (type IN ('webhook','feishu','dingtalk','wecom')),
  config_json TEXT NOT NULL DEFAULT '{}',
  secret_enc BLOB,
  enabled INTEGER NOT NULL DEFAULT 1,
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
);

CREATE TABLE notify_deliveries (
  id TEXT PRIMARY KEY,
  execution_id TEXT NOT NULL DEFAULT '',
  channel_id TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL,
  attempts INTEGER NOT NULL DEFAULT 0,
  request_snippet TEXT NOT NULL DEFAULT '',
  response_snippet TEXT NOT NULL DEFAULT '',
  error TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL
);
CREATE INDEX idx_deliveries_exec ON notify_deliveries(execution_id);
CREATE INDEX idx_deliveries_created ON notify_deliveries(created_at DESC);

CREATE TABLE schedules (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL UNIQUE,
  category TEXT NOT NULL DEFAULT '',
  target_kind TEXT NOT NULL CHECK (target_kind IN ('tool','flow')),
  target_ref_id TEXT NOT NULL,
  params_json TEXT NOT NULL DEFAULT '{}',
  sensitive_params_enc BLOB,
  host_ids_json TEXT NOT NULL DEFAULT '[]',
  cron_expr TEXT NOT NULL,
  concurrency_policy TEXT NOT NULL DEFAULT 'skip',
  notify_channel_ids_json TEXT NOT NULL DEFAULT '[]',
  notify_events TEXT NOT NULL DEFAULT 'failure',
  enabled INTEGER NOT NULL DEFAULT 1,
  last_run_at INTEGER,
  next_run_at INTEGER,
  created_by TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
);
CREATE INDEX idx_schedules_enabled ON schedules(enabled);
CREATE INDEX idx_schedules_category ON schedules(category);
CREATE INDEX idx_schedules_target ON schedules(target_kind, target_ref_id);

CREATE TABLE transfers (
  id TEXT PRIMARY KEY,
  direction TEXT NOT NULL CHECK (direction IN ('upload','download')),
  file_name TEXT NOT NULL DEFAULT '',
  size_bytes INTEGER NOT NULL DEFAULT 0,
  target_total INTEGER NOT NULL DEFAULT 0,
  status TEXT NOT NULL,
  created_by TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL,
  finished_at INTEGER
);
CREATE INDEX idx_transfers_created ON transfers(created_at DESC);

CREATE TABLE transfer_targets (
  id TEXT PRIMARY KEY,
  transfer_id TEXT NOT NULL REFERENCES transfers(id) ON DELETE CASCADE,
  host_id TEXT NOT NULL DEFAULT '',
  host_name_snapshot TEXT NOT NULL DEFAULT '',
  remote_path TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL,
  bytes_done INTEGER NOT NULL DEFAULT 0,
  error TEXT NOT NULL DEFAULT '',
  started_at INTEGER,
  finished_at INTEGER
);
CREATE INDEX idx_transfer_targets_transfer ON transfer_targets(transfer_id);

CREATE TABLE platform_env_vars (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL UNIQUE,
  description TEXT NOT NULL DEFAULT '',
  sensitive INTEGER NOT NULL DEFAULT 0,
  value_enc BLOB NOT NULL,
  created_by TEXT NOT NULL DEFAULT '',
  updated_by TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
);

-- +goose Down
DROP TABLE platform_env_vars;
DROP TABLE transfer_targets;
DROP TABLE transfers;
DROP TABLE schedules;
DROP TABLE notify_deliveries;
DROP TABLE notify_channels;
DROP TABLE flow_edges;
DROP TABLE flow_nodes;
DROP TABLE flows;
DROP TABLE step_runs;
DROP TABLE host_runs;
DROP TABLE executions;
DROP TABLE tool_versions;
DROP TABLE tools;
DROP TABLE host_tags;
DROP TABLE hosts;
DROP TABLE host_groups;
DROP TABLE credentials;
DROP TABLE audit_logs;
DROP TABLE sessions;
DROP TABLE users;

-- +goose Up
ALTER TABLE notify_channels RENAME TO notify_channels_old;
CREATE TABLE notify_channels (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL UNIQUE,
  type TEXT NOT NULL CHECK (type IN ('webhook','feishu','dingtalk','wecom','email')),
  config_json TEXT NOT NULL DEFAULT '{}',
  secret_enc BLOB,
  enabled INTEGER NOT NULL DEFAULT 1,
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
);
INSERT INTO notify_channels (id, name, type, config_json, secret_enc, enabled, created_at, updated_at)
SELECT id, name, type, config_json, secret_enc, enabled, created_at, updated_at FROM notify_channels_old;
DROP TABLE notify_channels_old;

-- +goose Down
DELETE FROM notify_channels WHERE type = 'email';
ALTER TABLE notify_channels RENAME TO notify_channels_old;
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
INSERT INTO notify_channels (id, name, type, config_json, secret_enc, enabled, created_at, updated_at)
SELECT id, name, type, config_json, secret_enc, enabled, created_at, updated_at FROM notify_channels_old;
DROP TABLE notify_channels_old;

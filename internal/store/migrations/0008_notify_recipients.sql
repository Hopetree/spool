-- +goose Up

-- Recipients are users, not part of the channel configuration. Each user
-- stores their own notification address.
ALTER TABLE users ADD COLUMN email TEXT NOT NULL DEFAULT '';
ALTER TABLE schedules ADD COLUMN notify_user_ids_json TEXT NOT NULL DEFAULT '[]';

-- Only email notification is supported for now. Remove legacy webhook-style
-- channels and tighten the type constraint.
DELETE FROM notify_channels WHERE type <> 'email';
ALTER TABLE notify_channels RENAME TO notify_channels_old;
CREATE TABLE notify_channels (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL UNIQUE,
  type TEXT NOT NULL CHECK (type IN ('email')),
  config_json TEXT NOT NULL DEFAULT '{}',
  secret_enc BLOB,
  enabled INTEGER NOT NULL DEFAULT 1,
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
);
INSERT INTO notify_channels (id, name, type, config_json, secret_enc, enabled, created_at, updated_at)
SELECT id, name, type, config_json, secret_enc, enabled, created_at, updated_at FROM notify_channels_old;
DROP TABLE notify_channels_old;

-- Drop references to channels removed above so schedules do not keep stale IDs.
UPDATE schedules
SET notify_channel_ids_json = (
  SELECT COALESCE(json_group_array(value), '[]')
  FROM json_each(schedules.notify_channel_ids_json)
  WHERE value IN (SELECT id FROM notify_channels)
)
WHERE notify_channel_ids_json <> '[]';

-- +goose Down

ALTER TABLE schedules DROP COLUMN notify_user_ids_json;
ALTER TABLE users DROP COLUMN email;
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

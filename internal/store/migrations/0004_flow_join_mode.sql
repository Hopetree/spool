-- +goose Up
ALTER TABLE flow_nodes ADD COLUMN join_mode TEXT NOT NULL DEFAULT 'any';

-- +goose Down
ALTER TABLE flow_nodes DROP COLUMN join_mode;

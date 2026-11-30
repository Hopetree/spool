-- +goose Up
ALTER TABLE schedules ADD COLUMN category TEXT NOT NULL DEFAULT '';
CREATE INDEX idx_schedules_category ON schedules(category);

-- +goose Down
DROP INDEX idx_schedules_category;
ALTER TABLE schedules DROP COLUMN category;

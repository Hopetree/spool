-- +goose Up
CREATE INDEX IF NOT EXISTS idx_audit_user ON audit_logs(user_id);
CREATE INDEX IF NOT EXISTS idx_audit_resource_type ON audit_logs(resource_type);

-- +goose Down
DROP INDEX IF EXISTS idx_audit_user;
DROP INDEX IF EXISTS idx_audit_resource_type;

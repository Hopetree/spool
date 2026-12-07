package tool

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// ImportPreview describes what an import package would do, including conflicts
// that block the import.
type ImportPreview struct {
	Action           string   `json:"action"` // create | update
	ToolID           string   `json:"tool_id"`
	Name             string   `json:"name"`
	Category         string   `json:"category"`
	Description      string   `json:"description"`
	Enabled          bool     `json:"enabled"`
	Type             string   `json:"type"`
	VersionNo        int      `json:"version_no"`
	CurrentVersionNo int      `json:"current_version_no,omitempty"`
	ParamCount       int      `json:"param_count"`
	Conflicts        []string `json:"conflicts"`
	Warnings         []string `json:"warnings"`
}

func addConflict(list []string, message string) []string {
	for _, existing := range list {
		if existing == message {
			return list
		}
	}
	return append(list, message)
}

// PreviewImport validates a package against the current database without
// changing anything. Host references must already be resolved to hostIDs;
// unresolved references are reported in warnings.
func (s *Service) PreviewImport(ctx context.Context, pkg *Package, hostIDs []string, warnings []string) (*ImportPreview, error) {
	in := pkg.toInput(hostIDs)
	preview := &ImportPreview{
		Action:    "create",
		ToolID:    pkg.ToolID,
		Name:      in.Name,
		Category:  in.Category,
		Enabled:   pkg.Enabled,
		Type:      in.Type,
		VersionNo: pkg.VersionNo,
		Conflicts: []string{},
		Warnings:  append([]string{}, warnings...),
	}
	if !toolIDRe.MatchString(pkg.ToolID) {
		preview.Conflicts = addConflict(preview.Conflicts, "工具 ID 格式不正确")
	}
	if pkg.VersionNo < 1 {
		preview.Conflicts = addConflict(preview.Conflicts, "版本号必须大于 0")
	}
	if err := validateInput(&in); err != nil {
		preview.Conflicts = addConflict(preview.Conflicts, err.Error())
	}
	preview.Name = in.Name
	preview.Category = in.Category
	preview.Description = in.Description
	preview.Type = in.Type
	preview.ParamCount = len(in.Params)

	existing, err := s.Get(ctx, pkg.ToolID)
	switch {
	case err == nil:
		preview.Action = "update"
		preview.CurrentVersionNo = existing.VersionNo
		if pkg.VersionNo <= existing.VersionNo {
			preview.Conflicts = addConflict(preview.Conflicts, fmt.Sprintf(
				"版本号 v%d 不高于当前版本 v%d", pkg.VersionNo, existing.VersionNo))
		}
	case errors.Is(err, ErrNotFound):
		preview.Action = "create"
	default:
		return nil, err
	}

	var owner string
	err = s.db.GetContext(ctx, &owner, `SELECT id FROM tools WHERE name = ?`, in.Name)
	switch {
	case err == nil && owner != pkg.ToolID:
		preview.Conflicts = addConflict(preview.Conflicts, "工具名称已存在")
	case err != nil && !errors.Is(err, sql.ErrNoRows):
		return nil, fmt.Errorf("check tool name: %w", err)
	}
	return preview, nil
}

// Import applies a validated package. When the tool ID exists it appends a new
// version; otherwise it creates a tool with the package's ID and version.
func (s *Service) Import(ctx context.Context, pkg *Package, hostIDs []string, actorID string) (*Detail, bool, error) {
	in := pkg.toInput(hostIDs)
	if !toolIDRe.MatchString(pkg.ToolID) {
		return nil, false, invalid("工具 ID 格式不正确")
	}
	if pkg.VersionNo < 1 {
		return nil, false, invalid("版本号必须大于 0")
	}
	if err := validateInput(&in); err != nil {
		return nil, false, err
	}

	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, false, fmt.Errorf("begin import: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var owner string
	err = tx.GetContext(ctx, &owner, `SELECT id FROM tools WHERE name = ?`, in.Name)
	switch {
	case err == nil && owner != pkg.ToolID:
		return nil, false, invalid("工具名称已存在")
	case err != nil && !errors.Is(err, sql.ErrNoRows):
		return nil, false, fmt.Errorf("check tool name: %w", err)
	}

	var existing struct {
		ID        string `db:"id"`
		Enabled   bool   `db:"enabled"`
		VersionNo int    `db:"version_no"`
	}
	err = tx.GetContext(ctx, &existing, `SELECT t.id, t.enabled, COALESCE(v.version_no, 0) AS version_no
		FROM tools t LEFT JOIN tool_versions v ON v.id = t.current_version_id
		WHERE t.id = ?`, pkg.ToolID)
	created := false
	switch {
	case err == nil:
		if pkg.VersionNo <= existing.VersionNo {
			return nil, false, invalid(fmt.Sprintf(
				"版本号 v%d 必须大于当前版本 v%d", pkg.VersionNo, existing.VersionNo))
		}
		versionID, err := s.insertVersion(ctx, tx, pkg.ToolID, in, pkg.VersionNo, actorID)
		if err != nil {
			return nil, false, err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE tools SET name = ?, category = ?, description = ?,
			current_version_id = ?, updated_at = ? WHERE id = ?`,
			in.Name, in.Category, in.Description, versionID, s.nowMs(), pkg.ToolID); err != nil {
			if ue := uniqueNameError(err); ue != nil {
				return nil, false, ue
			}
			return nil, false, fmt.Errorf("update imported tool: %w", err)
		}
	case errors.Is(err, sql.ErrNoRows):
		now := s.nowMs()
		_, err = tx.ExecContext(ctx, `INSERT INTO tools
			(id, name, category, description, enabled, current_version_id, created_by, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, '', ?, ?, ?)`,
			pkg.ToolID, in.Name, in.Category, in.Description, pkg.Enabled, actorID, now, now)
		if err != nil {
			if ue := uniqueNameError(err); ue != nil {
				return nil, false, ue
			}
			return nil, false, fmt.Errorf("insert imported tool: %w", err)
		}
		versionID, err := s.insertVersion(ctx, tx, pkg.ToolID, in, pkg.VersionNo, actorID)
		if err != nil {
			return nil, false, err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE tools SET current_version_id = ? WHERE id = ?`, versionID, pkg.ToolID); err != nil {
			return nil, false, fmt.Errorf("set imported current version: %w", err)
		}
		created = true
	default:
		return nil, false, fmt.Errorf("check imported tool: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, false, fmt.Errorf("commit import: %w", err)
	}
	detail, err := s.Get(ctx, pkg.ToolID)
	if err != nil {
		return nil, false, err
	}
	return detail, created, nil
}

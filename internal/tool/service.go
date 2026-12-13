package tool

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/Hopetree/spool/internal/store"
)

type toolRow struct {
	ID               string `db:"id"`
	Name             string `db:"name"`
	Category         string `db:"category"`
	Description      string `db:"description"`
	Enabled          bool   `db:"enabled"`
	CurrentVersionID string `db:"current_version_id"`
	CreatedAt        int64  `db:"created_at"`
	UpdatedAt        int64  `db:"updated_at"`
	VersionNo        int    `db:"version_no"`
	Type             string `db:"type"`
	Interpreter      string `db:"interpreter"`
	ParamsJSON       string `db:"params_json"`
	HostDefaultJSON  string `db:"host_default_ids_json"`
	TimeoutSec       int    `db:"default_timeout_sec"`
	Sudo             bool   `db:"sudo"`
	ContentHash      string `db:"content_hash"`
}

type versionRow struct {
	ID              string `db:"id"`
	ToolID          string `db:"tool_id"`
	VersionNo       int    `db:"version_no"`
	Type            string `db:"type"`
	Interpreter     string `db:"interpreter"`
	Content         string `db:"content"`
	ParamsJSON      string `db:"params_json"`
	HostDefaultJSON string `db:"host_default_ids_json"`
	TimeoutSec      int    `db:"default_timeout_sec"`
	Sudo            bool   `db:"sudo"`
	ContentHash     string `db:"content_hash"`
	ChangeNote      string `db:"change_note"`
	CreatedBy       string `db:"created_by"`
	CreatedByName   string `db:"created_by_name"`
	CreatedAt       int64  `db:"created_at"`
}

func parseHostDefault(raw string) []string {
	ids := []string{}
	if raw != "" {
		_ = json.Unmarshal([]byte(raw), &ids)
	}
	if ids == nil {
		ids = []string{}
	}
	return ids
}

func (r versionRow) toVersion() (Version, error) {
	params := []Param{}
	if r.ParamsJSON != "" {
		if err := json.Unmarshal([]byte(r.ParamsJSON), &params); err != nil {
			return Version{}, fmt.Errorf("parse params: %w", err)
		}
	}
	return Version{
		ID:            r.ID,
		ToolID:        r.ToolID,
		VersionNo:     r.VersionNo,
		Type:          r.Type,
		Interpreter:   r.Interpreter,
		Content:       r.Content,
		Params:        params,
		HostParam:     HostParam{DefaultHostIDs: parseHostDefault(r.HostDefaultJSON)},
		TimeoutSec:    r.TimeoutSec,
		Sudo:          r.Sudo,
		ContentHash:   r.ContentHash,
		ChangeNote:    r.ChangeNote,
		CreatedBy:     r.CreatedBy,
		CreatedByName: r.CreatedByName,
		CreatedAt:     r.CreatedAt,
	}, nil
}

// Service manages tools and immutable versions.
type Service struct {
	db  *sqlx.DB
	now func() time.Time
}

// NewService builds a tool Service.
func NewService(db *sqlx.DB) *Service { return &Service{db: db, now: time.Now} }

func (s *Service) nowMs() int64 { return s.now().UnixMilli() }

const toolSelect = `SELECT t.id, t.name, t.category, t.description, t.enabled, t.current_version_id, t.created_at, t.updated_at,
	v.version_no, v.type, v.interpreter, v.params_json, v.host_default_ids_json,
	v.default_timeout_sec, v.sudo, v.content_hash
	FROM tools t JOIN tool_versions v ON v.id = t.current_version_id`

func (r toolRow) toTool() Tool {
	params := []Param{}
	if r.ParamsJSON != "" {
		_ = json.Unmarshal([]byte(r.ParamsJSON), &params)
	}
	return Tool{
		ID:          r.ID,
		Name:        r.Name,
		Category:    r.Category,
		Description: r.Description,
		Enabled:     r.Enabled,
		VersionNo:   r.VersionNo,
		Type:        r.Type,
		Interpreter: r.Interpreter,
		TimeoutSec:  r.TimeoutSec,
		Sudo:        r.Sudo,
		ContentHash: r.ContentHash,
		ParamCount:  len(params),
		Params:      params,
		HostParam:   HostParam{DefaultHostIDs: parseHostDefault(r.HostDefaultJSON)},
		CreatedAt:   r.CreatedAt,
		UpdatedAt:   r.UpdatedAt,
	}
}

// List returns a page of tools and the total count.
func (s *Service) List(ctx context.Context, f ListFilter) ([]Tool, int64, error) {
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PageSize < 1 {
		f.PageSize = 20
	}
	if f.PageSize > 100 {
		f.PageSize = 100
	}
	where := []string{"1=1"}
	args := []any{}
	if kw := strings.TrimSpace(f.Keyword); kw != "" {
		where = append(where, "(t.name LIKE ? OR t.description LIKE ? OR v.content LIKE ?)")
		like := "%" + kw + "%"
		args = append(args, like, like, like)
	}
	if f.Uncategorized {
		where = append(where, "t.category = ''")
	} else if f.Category != "" {
		where = append(where, "(t.category = ? OR t.category LIKE ?)")
		args = append(args, f.Category, f.Category+"/%")
	}
	if f.Enabled != nil {
		where = append(where, "t.enabled = ?")
		args = append(args, *f.Enabled)
	}
	if f.Type != "" {
		where = append(where, "v.type = ?")
		args = append(args, f.Type)
	}
	cond := strings.Join(where, " AND ")
	var total int64
	if err := s.db.GetContext(ctx, &total, `SELECT count(*) FROM tools t
		JOIN tool_versions v ON v.id = t.current_version_id WHERE `+cond, args...); err != nil {
		return nil, 0, fmt.Errorf("count tools: %w", err)
	}
	pageArgs := append([]any{}, args...)
	pageArgs = append(pageArgs, f.PageSize, (f.Page-1)*f.PageSize)
	rows := []toolRow{}
	if err := s.db.SelectContext(ctx, &rows, toolSelect+` WHERE `+cond+` ORDER BY t.updated_at DESC, t.name ASC LIMIT ? OFFSET ?`, pageArgs...); err != nil {
		return nil, 0, fmt.Errorf("list tools: %w", err)
	}
	out := make([]Tool, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.toTool())
	}
	return out, total, nil
}

// Get returns a tool with its current version.
func (s *Service) Get(ctx context.Context, id string) (*Detail, error) {
	var t toolRow
	err := s.db.GetContext(ctx, &t, toolSelect+` WHERE t.id = ?`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get tool: %w", err)
	}
	var v versionRow
	if err := s.db.GetContext(ctx, &v, `SELECT v.*, COALESCE(u.username, NULLIF(u.display_name, ''), v.created_by) AS created_by_name
		FROM tool_versions v LEFT JOIN users u ON u.id = v.created_by WHERE v.id = ?`, t.CurrentVersionID); err != nil {
		return nil, fmt.Errorf("get current version: %w", err)
	}
	version, err := v.toVersion()
	if err != nil {
		return nil, err
	}
	return &Detail{Tool: t.toTool(), Version: version}, nil
}

func marshalParams(params []Param) (string, error) {
	if params == nil {
		params = []Param{}
	}
	b, err := json.Marshal(params)
	if err != nil {
		return "", fmt.Errorf("marshal params: %w", err)
	}
	return string(b), nil
}

func (s *Service) insertVersion(ctx context.Context, tx *sqlx.Tx, toolID string, in Input, versionNo int, actorID string) (string, error) {
	paramsJSON, err := marshalParams(in.Params)
	if err != nil {
		return "", err
	}
	hostDefaultJSON, err := json.Marshal(in.HostParam.DefaultHostIDs)
	if err != nil {
		return "", fmt.Errorf("marshal host defaults: %w", err)
	}
	id := store.NewULID()
	_, err = tx.ExecContext(ctx, `INSERT INTO tool_versions
		(id, tool_id, version_no, type, interpreter, content, params_json, host_default_ids_json,
		 default_timeout_sec, sudo, content_hash, change_note, created_by, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, toolID, versionNo, in.Type, in.Interpreter, in.Content, paramsJSON,
		string(hostDefaultJSON),
		in.TimeoutSec, in.Sudo, HashContent(in.Content), in.ChangeNote, actorID, s.nowMs())
	if err != nil {
		return "", fmt.Errorf("insert version: %w", err)
	}
	return id, nil
}

func uniqueNameError(err error) error {
	if err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed") {
		return invalid("工具名称已存在")
	}
	return nil
}

// Create inserts a tool. VersionNo may set a non-default initial version;
// zero keeps the usual version 1.
func (s *Service) Create(ctx context.Context, in Input, actorID string) (*Detail, error) {
	if err := validateInput(&in); err != nil {
		return nil, err
	}
	versionNo := in.VersionNo
	if versionNo == 0 {
		versionNo = 1
	}
	if versionNo < 1 {
		return nil, invalid("版本号必须大于 0")
	}
	id := store.NewULID()
	now := s.nowMs()
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(ctx, `INSERT INTO tools
		(id, name, category, description, enabled, current_version_id, created_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, 1, '', ?, ?, ?)`,
		id, in.Name, in.Category, in.Description, actorID, now, now)
	if err != nil {
		if ue := uniqueNameError(err); ue != nil {
			return nil, ue
		}
		return nil, fmt.Errorf("insert tool: %w", err)
	}
	versionID, err := s.insertVersion(ctx, tx, id, in, versionNo, actorID)
	if err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE tools SET current_version_id = ? WHERE id = ?`, versionID, id); err != nil {
		return nil, fmt.Errorf("set current version: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit tool: %w", err)
	}
	return s.Get(ctx, id)
}

func (s *Service) nextVersionNo(ctx context.Context, tx *sqlx.Tx, toolID string) (int, error) {
	var no int
	err := tx.GetContext(ctx, &no, `SELECT COALESCE(max(version_no), 0) + 1 FROM tool_versions WHERE tool_id = ?`, toolID)
	if err != nil {
		return 0, fmt.Errorf("next version: %w", err)
	}
	return no, nil
}

func (s *Service) checkSensitiveDowngrade(ctx context.Context, actorID string, oldParams, newParams []Param) error {
	if actorID == "" {
		return nil
	}
	var role string
	if err := s.db.GetContext(ctx, &role, `SELECT role FROM users WHERE id = ?`, actorID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return fmt.Errorf("load actor role: %w", err)
	}
	if role == "admin" {
		return nil
	}
	oldSensitive := map[string]bool{}
	for _, p := range oldParams {
		if p.Sensitive {
			oldSensitive[p.Name] = true
		}
	}
	for _, p := range newParams {
		if oldSensitive[p.Name] && !p.Sensitive {
			return invalid(fmt.Sprintf("参数 %q 不能由操作员取消敏感标记，请联系管理员", p.Name))
		}
	}
	return nil
}

// Update creates a new version and makes it current. VersionNo may skip ahead;
// a manual value must be greater than the current version.
func (s *Service) Update(ctx context.Context, id string, in Input, actorID string) (*Detail, error) {
	existing, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := validateInput(&in); err != nil {
		return nil, err
	}
	if err := s.checkSensitiveDowngrade(ctx, actorID, existing.Version.Params, in.Params); err != nil {
		return nil, err
	}
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	no := in.VersionNo
	if no != 0 {
		if no <= existing.VersionNo {
			return nil, invalid(fmt.Sprintf("新版本号 v%d 必须大于当前版本 v%d", no, existing.VersionNo))
		}
	} else {
		no, err = s.nextVersionNo(ctx, tx, id)
		if err != nil {
			return nil, err
		}
	}
	versionID, err := s.insertVersion(ctx, tx, id, in, no, actorID)
	if err != nil {
		return nil, err
	}
	_, err = tx.ExecContext(ctx, `UPDATE tools SET name = ?, category = ?, description = ?, current_version_id = ?, updated_at = ? WHERE id = ?`,
		in.Name, in.Category, in.Description, versionID, s.nowMs(), id)
	if err != nil {
		if ue := uniqueNameError(err); ue != nil {
			return nil, ue
		}
		return nil, fmt.Errorf("update tool: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit tool: %w", err)
	}
	return s.Get(ctx, id)
}

// SetEnabled toggles whether a tool can be selected.
func (s *Service) SetEnabled(ctx context.Context, id string, enabled bool) error {
	res, err := s.db.ExecContext(ctx, `UPDATE tools SET enabled = ?, updated_at = ? WHERE id = ?`, enabled, s.nowMs(), id)
	if err != nil {
		return fmt.Errorf("set enabled: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// Delete removes a tool only when it has no execution history.
func (s *Service) Delete(ctx context.Context, id string) error {
	if _, err := s.Get(ctx, id); err != nil {
		return err
	}
	var history int
	err := s.db.GetContext(ctx, &history, `SELECT count(*) FROM step_runs s
		JOIN tool_versions v ON v.id = s.tool_version_id WHERE v.tool_id = ?`, id)
	if err != nil {
		return fmt.Errorf("check history: %w", err)
	}
	var flowRefs int
	if err := s.db.GetContext(ctx, &flowRefs, `SELECT count(*) FROM flow_nodes WHERE type = 'tool' AND tool_id = ?`, id); err != nil {
		return fmt.Errorf("check flow refs: %w", err)
	}
	if history > 0 || flowRefs > 0 {
		return ErrHasHistory
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM tools WHERE id = ?`, id); err != nil {
		return fmt.Errorf("delete tool: %w", err)
	}
	return nil
}

// Versions lists all versions newest first.
func (s *Service) Versions(ctx context.Context, toolID string) ([]Version, error) {
	if _, err := s.Get(ctx, toolID); err != nil {
		return nil, err
	}
	rows := []versionRow{}
	if err := s.db.SelectContext(ctx, &rows, `SELECT v.*, COALESCE(u.username, NULLIF(u.display_name, ''), v.created_by) AS created_by_name
		FROM tool_versions v LEFT JOIN users u ON u.id = v.created_by
		WHERE v.tool_id = ? ORDER BY v.version_no DESC`, toolID); err != nil {
		return nil, fmt.Errorf("list versions: %w", err)
	}
	out := make([]Version, 0, len(rows))
	for _, r := range rows {
		v, err := r.toVersion()
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

// Version returns one specific version.
func (s *Service) Version(ctx context.Context, toolID string, versionNo int) (*Version, error) {
	var r versionRow
	err := s.db.GetContext(ctx, &r, `SELECT v.*, COALESCE(u.username, NULLIF(u.display_name, ''), v.created_by) AS created_by_name
		FROM tool_versions v LEFT JOIN users u ON u.id = v.created_by
		WHERE v.tool_id = ? AND v.version_no = ?`, toolID, versionNo)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get version: %w", err)
	}
	v, err := r.toVersion()
	if err != nil {
		return nil, err
	}
	return &v, nil
}

// Rollback copies an old version's content into a new current version.
func (s *Service) Rollback(ctx context.Context, toolID string, versionNo int, note, actorID string) (*Detail, error) {
	current, err := s.Get(ctx, toolID)
	if err != nil {
		return nil, err
	}
	target, err := s.Version(ctx, toolID, versionNo)
	if err != nil {
		return nil, err
	}
	if note == "" {
		note = fmt.Sprintf("回滚到 v%d", versionNo)
	}
	return s.Update(ctx, toolID, Input{
		Name:        current.Name,
		Category:    current.Category,
		Description: current.Description,
		Type:        target.Type,
		Interpreter: target.Interpreter,
		Content:     target.Content,
		Params:      target.Params,
		HostParam:   target.HostParam,
		TimeoutSec:  target.TimeoutSec,
		Sudo:        target.Sudo,
		ChangeNote:  note,
	}, actorID)
}

// Copy clones a tool's current content under a new name.
func (s *Service) Copy(ctx context.Context, toolID, actorID string) (*Detail, error) {
	src, err := s.Get(ctx, toolID)
	if err != nil {
		return nil, err
	}
	base := src.Name + "-copy"
	name := base
	for i := 2; i < 100; i++ {
		var n int
		if err := s.db.GetContext(ctx, &n, `SELECT count(*) FROM tools WHERE name = ?`, name); err != nil {
			return nil, fmt.Errorf("check name: %w", err)
		}
		if n == 0 {
			break
		}
		name = fmt.Sprintf("%s-%d", base, i)
	}
	return s.Create(ctx, Input{
		Name:        name,
		Category:    src.Category,
		Description: src.Description,
		Type:        src.Version.Type,
		Interpreter: src.Version.Interpreter,
		Content:     src.Version.Content,
		Params:      src.Version.Params,
		HostParam:   src.Version.HostParam,
		TimeoutSec:  src.Version.TimeoutSec,
		Sudo:        src.Version.Sudo,
		ChangeNote:  fmt.Sprintf("复制自 %s v%d", src.Name, src.Version.VersionNo),
	}, actorID)
}

// Categories returns category paths with tool counts.
func (s *Service) Categories(ctx context.Context) ([]CategoryCount, error) {
	var rows []struct {
		Category string `db:"category"`
		Count    int    `db:"count"`
	}
	if err := s.db.SelectContext(ctx, &rows, `SELECT category, count(*) AS count FROM tools GROUP BY category ORDER BY category`); err != nil {
		return nil, fmt.Errorf("list categories: %w", err)
	}
	out := make([]CategoryCount, 0, len(rows))
	for _, r := range rows {
		out = append(out, CategoryCount{Path: r.Category, Count: r.Count})
	}
	return out, nil
}

// DeleteVersion removes a non-current version without execution history.
func (s *Service) DeleteVersion(ctx context.Context, toolID string, versionNo int) error {
	detail, err := s.Get(ctx, toolID)
	if err != nil {
		return err
	}
	v, err := s.Version(ctx, toolID, versionNo)
	if err != nil {
		return err
	}
	if v.ID == detail.Version.ID {
		return ErrCurrentVersion
	}
	var n int
	if err := s.db.GetContext(ctx, &n, `SELECT count(*) FROM step_runs WHERE tool_version_id = ?`, v.ID); err != nil {
		return fmt.Errorf("check version history: %w", err)
	}
	if n > 0 {
		return ErrVersionHasHistory
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM tool_versions WHERE id = ?`, v.ID); err != nil {
		return fmt.Errorf("delete version: %w", err)
	}
	return nil
}

// FlowRef is a flow node that references the tool.
type FlowRef struct {
	FlowID      string `db:"flow_id" json:"flow_id"`
	FlowName    string `db:"flow_name" json:"flow_name"`
	FlowEnabled bool   `db:"flow_enabled" json:"flow_enabled"`
	NodeName    string `db:"node_name" json:"node_name"`
}

// ScheduleRef is a schedule that references the tool.
type ScheduleRef struct {
	ID       string `db:"id" json:"id"`
	Name     string `db:"name" json:"name"`
	CronExpr string `db:"cron_expr" json:"cron_expr"`
	Enabled  bool   `db:"enabled" json:"enabled"`
}

// References lists flows and schedules using the tool.
type References struct {
	Flows     []FlowRef     `json:"flows"`
	Schedules []ScheduleRef `json:"schedules"`
}

// References returns objects that reference the tool.
func (s *Service) References(ctx context.Context, toolID string) (*References, error) {
	if _, err := s.Get(ctx, toolID); err != nil {
		return nil, err
	}
	flows := []FlowRef{}
	err := s.db.SelectContext(ctx, &flows, `SELECT f.id AS flow_id, f.name AS flow_name, f.enabled AS flow_enabled,
		n.name AS node_name
		FROM flow_nodes n
		JOIN flows f ON f.id = n.flow_id
		WHERE n.type = 'tool' AND n.tool_id = ?
		ORDER BY f.name, n.name`, toolID)
	if err != nil {
		return nil, fmt.Errorf("list flow refs: %w", err)
	}
	schedules := []ScheduleRef{}
	err = s.db.SelectContext(ctx, &schedules, `SELECT id, name, cron_expr, enabled FROM schedules
		WHERE target_kind = 'tool' AND target_ref_id = ? ORDER BY name`, toolID)
	if err != nil {
		return nil, fmt.Errorf("list schedule refs: %w", err)
	}
	return &References{Flows: flows, Schedules: schedules}, nil
}

package mcp

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/Hopetree/spool/internal/store"
)

// Feedback categories, severities and statuses.
const (
	FeedbackCategoryDescriptionMismatch = "description_mismatch"
	FeedbackCategoryAmbiguousParams     = "ambiguous_params"
	FeedbackCategoryUnclearError        = "unclear_error"
	FeedbackCategoryMissingCapability   = "missing_capability"
	FeedbackCategoryRuntimeError        = "runtime_error"
	FeedbackCategoryOther               = "other"

	FeedbackSeverityLow    = "low"
	FeedbackSeverityMedium = "medium"
	FeedbackSeverityHigh   = "high"

	FeedbackStatusOpen       = "open"
	FeedbackStatusInProgress = "in_progress"
	FeedbackStatusResolved   = "resolved"
	FeedbackStatusIgnored    = "ignored"
)

var (
	feedbackCategories = map[string]bool{
		FeedbackCategoryDescriptionMismatch: true,
		FeedbackCategoryAmbiguousParams:     true,
		FeedbackCategoryUnclearError:        true,
		FeedbackCategoryMissingCapability:   true,
		FeedbackCategoryRuntimeError:        true,
		FeedbackCategoryOther:               true,
	}
	feedbackSeverities = map[string]bool{
		FeedbackSeverityLow: true, FeedbackSeverityMedium: true, FeedbackSeverityHigh: true,
	}
	feedbackStatuses = map[string]bool{
		FeedbackStatusOpen: true, FeedbackStatusInProgress: true,
		FeedbackStatusResolved: true, FeedbackStatusIgnored: true,
	}
)

// ErrFeedbackNotFound is returned when an MCP feedback record does not exist.
var ErrFeedbackNotFound = errors.New("MCP feedback not found")

// Feedback is the public view of an agent-submitted MCP feedback record.
type Feedback struct {
	ID                string   `json:"id"`
	Category          string   `json:"category"`
	Severity          string   `json:"severity"`
	ToolName          string   `json:"tool_name"`
	Title             string   `json:"title"`
	Detail            string   `json:"detail"`
	Suggestion        string   `json:"suggestion"`
	Status            string   `json:"status"`
	ResolutionNote    string   `json:"resolution_note"`
	SubmitterID       string   `json:"submitter_id"`
	SubmitterUsername string   `json:"submitter_username"`
	SubmitterName     string   `json:"submitter_name"`
	SubmitterRole     string   `json:"submitter_role"`
	TokenID           string   `json:"token_id"`
	TokenName         string   `json:"token_name"`
	TokenScopes       []string `json:"token_scopes"`
	Client            string   `json:"client"`
	ClientIP          string   `json:"client_ip"`
	PlatformVersion   string   `json:"platform_version"`
	CreatedAt         int64    `json:"created_at"`
	UpdatedAt         int64    `json:"updated_at"`
	UpdatedBy         string   `json:"updated_by"`
	UpdatedByName     string   `json:"updated_by_name"`
}

type feedbackRow struct {
	ID                string `db:"id"`
	Category          string `db:"category"`
	Severity          string `db:"severity"`
	ToolName          string `db:"tool_name"`
	Title             string `db:"title"`
	Detail            string `db:"detail"`
	Suggestion        string `db:"suggestion"`
	Status            string `db:"status"`
	ResolutionNote    string `db:"resolution_note"`
	SubmitterID       string `db:"submitter_id"`
	SubmitterUsername string `db:"submitter_username"`
	SubmitterName     string `db:"submitter_name"`
	SubmitterRole     string `db:"submitter_role"`
	TokenID           string `db:"token_id"`
	TokenName         string `db:"token_name"`
	TokenScopesJSON   string `db:"token_scopes_json"`
	Client            string `db:"client"`
	ClientIP          string `db:"client_ip"`
	PlatformVersion   string `db:"platform_version"`
	CreatedAt         int64  `db:"created_at"`
	UpdatedAt         int64  `db:"updated_at"`
	UpdatedBy         string `db:"updated_by"`
	UpdatedByName     string `db:"updated_by_name"`
}

func (r feedbackRow) view() Feedback {
	scopes := []string{}
	if r.TokenScopesJSON != "" {
		_ = json.Unmarshal([]byte(r.TokenScopesJSON), &scopes)
	}
	if scopes == nil {
		scopes = []string{}
	}
	return Feedback{
		ID: r.ID, Category: r.Category, Severity: r.Severity, ToolName: r.ToolName,
		Title: r.Title, Detail: r.Detail, Suggestion: r.Suggestion,
		Status: r.Status, ResolutionNote: r.ResolutionNote,
		SubmitterID: r.SubmitterID, SubmitterUsername: r.SubmitterUsername,
		SubmitterName: r.SubmitterName, SubmitterRole: r.SubmitterRole,
		TokenID: r.TokenID, TokenName: r.TokenName, TokenScopes: scopes,
		Client: r.Client, ClientIP: r.ClientIP, PlatformVersion: r.PlatformVersion,
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
		UpdatedBy: r.UpdatedBy, UpdatedByName: r.UpdatedByName,
	}
}

// FeedbackInput holds fields submitted by an MCP agent.
type FeedbackInput struct {
	Category   string
	Severity   string
	ToolName   string
	Title      string
	Detail     string
	Suggestion string
}

// FeedbackFilter narrows feedback list queries.
type FeedbackFilter struct {
	Status   string
	Category string
	Severity string
	ToolName string
	Keyword  string
	TokenID  string
	Page     int
	PageSize int
}

// FeedbackUpdateInput carries admin triage fields.
type FeedbackUpdateInput struct {
	Status         string
	ResolutionNote string
}

func runeLen(s string) int { return len([]rune(s)) }

func normalizeFeedbackInput(in FeedbackInput) (FeedbackInput, error) {
	in.Category = strings.TrimSpace(in.Category)
	in.Severity = strings.TrimSpace(in.Severity)
	in.ToolName = strings.TrimSpace(in.ToolName)
	in.Title = strings.TrimSpace(in.Title)
	in.Detail = strings.TrimSpace(in.Detail)
	in.Suggestion = strings.TrimSpace(in.Suggestion)
	if in.Severity == "" {
		in.Severity = FeedbackSeverityMedium
	}
	if !feedbackCategories[in.Category] {
		return in, &ValidationError{Message: "category 必须是 description_mismatch、ambiguous_params、unclear_error、missing_capability、runtime_error 或 other"}
	}
	if !feedbackSeverities[in.Severity] {
		return in, &ValidationError{Message: "severity 必须是 low、medium 或 high"}
	}
	if in.Title == "" || runeLen(in.Title) > 120 {
		return in, &ValidationError{Message: "title 不能为空且不能超过 120 个字符"}
	}
	if in.Detail == "" || runeLen(in.Detail) > 4000 {
		return in, &ValidationError{Message: "detail 不能为空且不能超过 4000 个字符"}
	}
	if runeLen(in.ToolName) > 100 {
		return in, &ValidationError{Message: "tool_name 不能超过 100 个字符"}
	}
	if runeLen(in.Suggestion) > 2000 {
		return in, &ValidationError{Message: "suggestion 不能超过 2000 个字符"}
	}
	return in, nil
}

// CreateFeedback records an agent-submitted MCP feedback item.
func (s *Service) CreateFeedback(ctx context.Context, info *AuthInfo, meta CallMeta, in FeedbackInput) (*Feedback, error) {
	if info == nil || info.User.ID == "" {
		return nil, &ValidationError{Message: "缺少提交反馈的用户身份"}
	}
	normalized, err := normalizeFeedbackInput(in)
	if err != nil {
		return nil, err
	}
	scopes := make([]string, 0, len(info.Scopes))
	for scope, enabled := range info.Scopes {
		if enabled {
			scopes = append(scopes, scope)
		}
	}
	sort.Strings(scopes)
	scopesJSON, _ := json.Marshal(scopes)
	displayName := info.User.DisplayName
	if strings.TrimSpace(displayName) == "" {
		displayName = info.User.Username
	}
	now := s.now().UnixMilli()
	row := feedbackRow{
		ID: store.NewULID(), Category: normalized.Category, Severity: normalized.Severity,
		ToolName: normalized.ToolName, Title: normalized.Title, Detail: normalized.Detail,
		Suggestion: normalized.Suggestion, Status: FeedbackStatusOpen,
		SubmitterID: info.User.ID, SubmitterUsername: info.User.Username,
		SubmitterName: displayName, SubmitterRole: info.User.Role,
		TokenID: info.TokenID, TokenName: info.TokenName, TokenScopesJSON: string(scopesJSON),
		Client: meta.Client, ClientIP: meta.IP, PlatformVersion: s.version,
		CreatedAt: now, UpdatedAt: now,
	}
	if _, err := s.db.NamedExecContext(ctx, feedbackInsertSQL, row); err != nil {
		return nil, fmt.Errorf("保存 MCP 反馈失败: %w", err)
	}
	return s.GetFeedback(ctx, row.ID)
}

const feedbackInsertSQL = `INSERT INTO mcp_feedback
	(id, category, severity, tool_name, title, detail, suggestion, status, resolution_note,
	 submitter_id, submitter_username, submitter_name, submitter_role,
	 token_id, token_name, token_scopes_json, client, client_ip, platform_version,
	 created_at, updated_at, updated_by, updated_by_name)
	VALUES
	(:id, :category, :severity, :tool_name, :title, :detail, :suggestion, :status, :resolution_note,
	 :submitter_id, :submitter_username, :submitter_name, :submitter_role,
	 :token_id, :token_name, :token_scopes_json, :client, :client_ip, :platform_version,
	 :created_at, :updated_at, :updated_by, :updated_by_name)`

// GetFeedback returns one feedback record by ID.
func (s *Service) GetFeedback(ctx context.Context, id string) (*Feedback, error) {
	var row feedbackRow
	err := s.db.GetContext(ctx, &row, `SELECT * FROM mcp_feedback WHERE id = ?`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrFeedbackNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("查询 MCP 反馈失败: %w", err)
	}
	item := row.view()
	return &item, nil
}

// ListFeedback returns a paged feedback list plus total, status counts.
func (s *Service) ListFeedback(ctx context.Context, f FeedbackFilter) ([]Feedback, int64, map[string]int64, error) {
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
	if v := strings.TrimSpace(f.Status); v != "" {
		where = append(where, "status = ?")
		args = append(args, v)
	}
	if v := strings.TrimSpace(f.Category); v != "" {
		where = append(where, "category = ?")
		args = append(args, v)
	}
	if v := strings.TrimSpace(f.Severity); v != "" {
		where = append(where, "severity = ?")
		args = append(args, v)
	}
	if v := strings.TrimSpace(f.ToolName); v != "" {
		where = append(where, "tool_name = ?")
		args = append(args, v)
	}
	if v := strings.TrimSpace(f.TokenID); v != "" {
		where = append(where, "token_id = ?")
		args = append(args, v)
	}
	if kw := strings.TrimSpace(f.Keyword); kw != "" {
		like := "%" + kw + "%"
		where = append(where, `(title LIKE ? OR detail LIKE ? OR suggestion LIKE ? OR resolution_note LIKE ?
			OR tool_name LIKE ? OR submitter_username LIKE ? OR submitter_name LIKE ? OR token_name LIKE ?)`)
		for i := 0; i < 8; i++ {
			args = append(args, like)
		}
	}
	cond := strings.Join(where, " AND ")
	var total int64
	if err := s.db.GetContext(ctx, &total, `SELECT count(*) FROM mcp_feedback WHERE `+cond, args...); err != nil {
		return nil, 0, nil, fmt.Errorf("统计 MCP 反馈失败: %w", err)
	}
	queryArgs := append(append([]any{}, args...), f.PageSize, (f.Page-1)*f.PageSize)
	var rows []feedbackRow
	if err := s.db.SelectContext(ctx, &rows, `SELECT * FROM mcp_feedback WHERE `+cond+
		` ORDER BY created_at DESC, id DESC LIMIT ? OFFSET ?`, queryArgs...); err != nil {
		return nil, 0, nil, fmt.Errorf("查询 MCP 反馈失败: %w", err)
	}
	items := make([]Feedback, 0, len(rows))
	for _, row := range rows {
		items = append(items, row.view())
	}
	counts := map[string]int64{}
	for status := range feedbackStatuses {
		counts[status] = 0
	}
	countRows, err := s.db.QueryContext(ctx, `SELECT status, count(*) FROM mcp_feedback GROUP BY status`)
	if err != nil {
		return nil, 0, nil, fmt.Errorf("统计 MCP 反馈状态失败: %w", err)
	}
	defer countRows.Close()
	for countRows.Next() {
		var status string
		var n int64
		if err := countRows.Scan(&status, &n); err != nil {
			return nil, 0, nil, fmt.Errorf("读取 MCP 反馈统计失败: %w", err)
		}
		counts[status] = n
	}
	return items, total, counts, countRows.Err()
}

// UpdateFeedback updates triage status and resolution note (admin only).
func (s *Service) UpdateFeedback(ctx context.Context, id string, in FeedbackUpdateInput, actorID, actorName string) (*Feedback, error) {
	if _, err := s.GetFeedback(ctx, id); err != nil {
		return nil, err
	}
	in.Status = strings.TrimSpace(in.Status)
	in.ResolutionNote = strings.TrimSpace(in.ResolutionNote)
	if !feedbackStatuses[in.Status] {
		return nil, &ValidationError{Message: "status 必须是 open、in_progress、resolved 或 ignored"}
	}
	if runeLen(in.ResolutionNote) > 2000 {
		return nil, &ValidationError{Message: "resolution_note 不能超过 2000 个字符"}
	}
	now := s.now().UnixMilli()
	_, err := s.db.ExecContext(ctx, `UPDATE mcp_feedback
		SET status = ?, resolution_note = ?, updated_at = ?, updated_by = ?, updated_by_name = ?
		WHERE id = ?`, in.Status, in.ResolutionNote, now, actorID, actorName, id)
	if err != nil {
		return nil, fmt.Errorf("更新 MCP 反馈失败: %w", err)
	}
	return s.GetFeedback(ctx, id)
}

// DeleteFeedback removes one feedback record and returns the deleted snapshot.
func (s *Service) DeleteFeedback(ctx context.Context, id string) (*Feedback, error) {
	item, err := s.GetFeedback(ctx, id)
	if err != nil {
		return nil, err
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM mcp_feedback WHERE id = ?`, id); err != nil {
		return nil, fmt.Errorf("删除 MCP 反馈失败: %w", err)
	}
	return item, nil
}

// DeleteFeedbackBatch removes existing feedback records by ID in one transaction.
func (s *Service) DeleteFeedbackBatch(ctx context.Context, ids []string) ([]Feedback, error) {
	seen := map[string]bool{}
	clean := make([]string, 0, len(ids))
	for _, raw := range ids {
		id := strings.TrimSpace(raw)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		clean = append(clean, id)
	}
	if len(clean) == 0 {
		return nil, &ValidationError{Message: "ids 不能为空"}
	}
	if len(clean) > 200 {
		return nil, &ValidationError{Message: "单次最多删除 200 条反馈"}
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(clean)), ",")
	args := make([]any, len(clean))
	for i, id := range clean {
		args[i] = id
	}
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("开启删除事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	var rows []feedbackRow
	if err := tx.SelectContext(ctx, &rows, `SELECT * FROM mcp_feedback WHERE id IN (`+placeholders+`)`, args...); err != nil {
		return nil, fmt.Errorf("查询待删除反馈失败: %w", err)
	}
	if len(rows) == 0 {
		return []Feedback{}, nil
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM mcp_feedback WHERE id IN (`+placeholders+`)`, args...); err != nil {
		return nil, fmt.Errorf("批量删除 MCP 反馈失败: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("提交删除事务失败: %w", err)
	}
	items := make([]Feedback, 0, len(rows))
	for _, row := range rows {
		items = append(items, row.view())
	}
	return items, nil
}

func feedbackAgentView(item Feedback, viewerTokenID string) map[string]any {
	return map[string]any{
		"id": item.ID, "category": item.Category, "severity": item.Severity,
		"tool_name": item.ToolName, "title": item.Title, "detail": item.Detail,
		"suggestion": item.Suggestion, "status": item.Status,
		"resolution_note": item.ResolutionNote,
		"same_token":      item.TokenID != "" && item.TokenID == viewerTokenID,
		"created_at":      item.CreatedAt, "updated_at": item.UpdatedAt,
	}
}

func (s *Service) mcpFeedbackList(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
	page, size := pageArgs(args)
	filter := FeedbackFilter{
		Status: argString(args, "status"), Category: argString(args, "category"),
		Severity: argString(args, "severity"), ToolName: argString(args, "tool_name"),
		Keyword: argString(args, "keyword"), Page: page, PageSize: size,
	}
	if sameToken, _ := argBool(args, "same_token"); sameToken && info != nil {
		filter.TokenID = info.TokenID
	}
	items, total, counts, err := s.ListFeedback(ctx, filter)
	if err != nil {
		return nil, err
	}
	viewerTokenID := ""
	if info != nil {
		viewerTokenID = info.TokenID
	}
	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		out = append(out, feedbackAgentView(item, viewerTokenID))
	}
	return map[string]any{
		"items": out, "total": total, "page": page, "page_size": size,
		"status_counts": counts,
	}, nil
}

func (s *Service) feedbackToolDefs() []toolDefinition {
	filterProps := map[string]any{
		"keyword":    strProp("按标题、详情、建议、工具名或处理备注搜索相似问题"),
		"tool_name":  strProp("按相关 MCP 工具名精确过滤，例如 flows_create"),
		"category":   enumProp("问题分类：description_mismatch 描述/返回与实际不符；ambiguous_params 参数或用法说明有歧义；unclear_error 报错信息不清；missing_capability 缺少工具/参数/能力；runtime_error 工具调用异常或结果异常；other 其他", "description_mismatch", "ambiguous_params", "unclear_error", "missing_capability", "runtime_error", "other"),
		"severity":   enumProp("优先级：low 低（文案/示例优化，不阻断任务）；medium 中（需要额外试错或绕路，但不阻断主流程）；high 高（阻断任务、频繁失败或可能造成错误结果）", "low", "medium", "high"),
		"status":     enumProp("处理状态：open 待处理；in_progress 处理中；resolved 已解决；ignored 已忽略", "open", "in_progress", "resolved", "ignored"),
		"same_token": boolProp("true 只看当前 Token 提交的反馈，默认 false 查看全部"),
	}
	return []toolDefinition{
		{
			Name: "mcp_feedback_list", Category: "MCP 反馈", Title: "查询 MCP 反馈",
			scope: "any", role: "viewer", readOnly: true,
			Description: "查询已上报的 MCP 问题反馈，用于提交前查重和查看处理进度。上报新问题前，建议先用 keyword 或 tool_name 搜索是否已有相似反馈；已有未忽略的相似问题时不要重复提交。所有有效 Token 均可调用；默认查看全部反馈，传 same_token=true 只看当前 Token 提交的记录（按 Token 而非用户区分 Agent）。返回：反馈 id、分类、优先级、工具名、标题、详情、建议、状态、处理备注、是否来自当前 Token、时间。",
			InputSchema: pagedSchema(filterProps),
			handler:     s.mcpFeedbackList,
		},
		{
			Name: "mcp_feedback_submit", Category: "MCP 反馈", Title: "上报 MCP 问题",
			scope: "any", role: "viewer", nonDestructive: true,
			Description: "当使用 Spool MCP 过程中发现工具描述、参数说明、错误提示、返回结果或实际能力存在问题时，向平台开发者上报反馈。提交前应先用 mcp_feedback_list 按 tool_name 或 keyword 搜索是否已有相似反馈，不要重复提交相同问题。分类优先级：先判断是否属于“描述与实际不符/参数不清/报错不清/缺少能力/调用或结果异常”，都不符合再选 other。所有有效 Token 均可调用；提交后会记录到平台供管理员查看处理。请勿在反馈中包含密码、Token、私钥或其他敏感值。",
			InputSchema: schema(map[string]any{
				"category": enumProp("问题分类（按以下顺序判断）：description_mismatch 描述/返回与实际不符；ambiguous_params 参数名/类型/格式/必填性/来源或用法说明有歧义、不清晰；unclear_error 报错信息/错误码/校验提示不清，无法判断如何修正；missing_capability 缺少工具/参数/批量或查询能力；runtime_error 工具调用异常、超时、权限或返回结果异常；other 以上都不符合（需在 detail 说明）",
					"description_mismatch", "ambiguous_params", "unclear_error", "missing_capability", "runtime_error", "other"),
				"severity":   enumProp("优先级（按影响选择，省略默认 medium）：low 低=仅文案/示例/易用性优化，不影响正确调用；medium 中=容易误解、需要额外试错或绕路，但仍能完成任务；high 高=阻断任务、频繁失败、无可靠绕过方式，或可能造成错误执行/结果", "low", "medium", "high"),
				"tool_name":  strProp("相关 MCP 工具名，例如 flows_create、tools_run；对整体 MCP 使用的反馈可省略"),
				"title":      strProp("问题标题，简明概括，最多 120 字"),
				"detail":     strProp("问题详情：你当时想做什么、实际发生了什么、与工具描述或预期的差异；最多 4000 字"),
				"suggestion": strProp("可选：你希望工具描述、参数 schema 或返回结果如何改进；最多 2000 字"),
			}, "category", "title", "detail"),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				item, err := s.CreateFeedback(ctx, info, callMetaFromContext(ctx), FeedbackInput{
					Category: argString(args, "category"), Severity: argString(args, "severity"),
					ToolName: argString(args, "tool_name"), Title: argString(args, "title"),
					Detail: argString(args, "detail"), Suggestion: argString(args, "suggestion"),
				})
				if err != nil {
					return nil, err
				}
				return map[string]any{
					"id": item.ID, "status": item.Status, "created_at": item.CreatedAt,
					"message": "反馈已提交，平台管理员会查看并跟进。",
				}, nil
			},
		},
		{
			Name: "mcp_feedback_update", Category: "MCP 反馈", Title: "更新 MCP 反馈处理结果",
			scope: "admin", role: "admin", nonDestructive: true,
			Description: "更新 MCP 问题反馈的处理状态与处理备注（仅管理员）。开发者修复工具描述、参数说明或错误信息后，先用 mcp_feedback_list 找到反馈 id，再调用本工具将状态更新为 resolved 并记录处理备注。省略的字段保留原值；status 必须是 open、in_progress、resolved 或 ignored；resolution_note 最多 2000 字，传空字符串表示清空。",
			InputSchema: schema(map[string]any{
				"id":              strProp("反馈 ID，来自 mcp_feedback_list"),
				"status":          enumProp("处理状态：open 待处理；in_progress 处理中；resolved 已解决；ignored 已忽略；省略保留当前状态", "open", "in_progress", "resolved", "ignored"),
				"resolution_note": strProp("处理备注，记录修复内容、发布版本或忽略原因；省略保留原备注，传空字符串清空；最多 2000 字"),
			}, "id"),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				id := argString(args, "id")
				if id == "" {
					return nil, &ValidationError{Message: "缺少反馈 ID"}
				}
				existing, err := s.GetFeedback(ctx, id)
				if err != nil {
					return nil, err
				}
				in := FeedbackUpdateInput{Status: existing.Status, ResolutionNote: existing.ResolutionNote}
				if _, ok := args["status"]; ok {
					in.Status = argString(args, "status")
				}
				if _, ok := args["resolution_note"]; ok {
					in.ResolutionNote = argString(args, "resolution_note")
				}
				updated, err := s.UpdateFeedback(ctx, id, in, info.User.ID, info.User.Username)
				if err != nil {
					return nil, err
				}
				return map[string]any{
					"id": updated.ID, "title": updated.Title, "tool_name": updated.ToolName,
					"category": updated.Category, "severity": updated.Severity,
					"status": updated.Status, "resolution_note": updated.ResolutionNote,
					"updated_at": updated.UpdatedAt, "updated_by_name": updated.UpdatedByName,
					"message": "反馈处理结果已更新。",
				}, nil
			},
		},
	}
}

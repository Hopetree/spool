package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Hopetree/spool/internal/audit"
	"github.com/Hopetree/spool/internal/exec"
	"github.com/Hopetree/spool/internal/flow"
	"github.com/Hopetree/spool/internal/host"
	"github.com/Hopetree/spool/internal/schedule"
	"github.com/Hopetree/spool/internal/tool"
	"github.com/Hopetree/spool/internal/transfer"
)

type toolDefinition struct {
	Name        string         `json:"name"`
	Title       string         `json:"title,omitempty"`
	Category    string         `json:"category,omitempty"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
	Annotations map[string]any `json:"annotations,omitempty"`

	scope          string
	role           string
	readOnly       bool
	nonDestructive bool
	handler        func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error)
}

func (d toolDefinition) public() toolDefinition {
	d.handler = nil
	readOnly := d.scope == "read" || d.readOnly
	openWorld := false
	switch d.Name {
	case "tools_run", "flows_run", "adhoc_run", "schedules_run", "executions_rerun",
		"executions_retry", "hosts_test", "notify_channels_test":
		openWorld = true
	}
	d.Annotations = map[string]any{
		"readOnlyHint":    readOnly,
		"destructiveHint": !readOnly && !d.nonDestructive,
		"idempotentHint":  readOnly,
		"openWorldHint":   openWorld,
	}
	return d
}

// CatalogTool is the access-page view of one MCP tool.
type CatalogTool struct {
	Name        string `json:"name"`
	Title       string `json:"title,omitempty"`
	Category    string `json:"category,omitempty"`
	Description string `json:"description"`
	Scope       string `json:"scope"`
	Role        string `json:"role"`
}

// Catalog returns all tools for the access page. The page intentionally shows
// admin-only tools even when the current token cannot call them.
func (s *Service) Catalog() []CatalogTool {
	defs := s.toolDefs()
	out := make([]CatalogTool, 0, len(defs))
	for _, def := range defs {
		out = append(out, CatalogTool{
			Name: def.Name, Title: def.Title, Category: def.Category,
			Description: def.Description, Scope: def.scope, Role: def.role,
		})
	}
	return out
}

func strProp(description string) map[string]any {
	return map[string]any{"type": "string", "description": description}
}

func intProp(description string) map[string]any {
	return map[string]any{"type": "integer", "description": description}
}

func boolProp(description string) map[string]any {
	return map[string]any{"type": "boolean", "description": description}
}

func enumProp(description string, values ...string) map[string]any {
	return map[string]any{"type": "string", "description": description, "enum": values}
}

func schema(props map[string]any, required ...string) map[string]any {
	out := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
	if len(required) > 0 {
		out["required"] = required
	}
	return out
}

func pagedSchema(props map[string]any, required ...string) map[string]any {
	props["page"] = intProp("页码，从 1 开始")
	props["page_size"] = intProp("每页数量，1-100，默认 20")
	return schema(props, required...)
}

func (s *Service) toolDefs() []toolDefinition {
	defs := []toolDefinition{
		{
			Name: "spool_overview", Category: "平台概览", Title: "平台概览", scope: "read", role: "viewer",
			Description: "查询平台版本、当前用户、资源总数、可用 MCP 工具与问题反馈入口。使用 MCP 时若发现工具描述与实际不符、参数说明有歧义或错误信息不清，可先调用 mcp_feedback_list 查重，再用 mcp_feedback_submit 反馈。",
			InputSchema: schema(map[string]any{}),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				counts := map[string]int{}
				for key, query := range map[string]string{
					"hosts":      `SELECT count(*) FROM hosts`,
					"tools":      `SELECT count(*) FROM tools`,
					"flows":      `SELECT count(*) FROM flows`,
					"schedules":  `SELECT count(*) FROM schedules`,
					"executions": `SELECT count(*) FROM executions`,
					"envars":     `SELECT count(*) FROM platform_env_vars`,
				} {
					var n int
					if err := s.db.GetContext(ctx, &n, query); err != nil {
						return nil, fmt.Errorf("统计 %s 失败: %w", key, err)
					}
					counts[key] = n
				}
				names := []string{}
				for _, def := range s.toolDefs() {
					if canAccess(info, def) {
						names = append(names, def.Name)
					}
				}
				return map[string]any{
					"version": s.version,
					"user": map[string]any{
						"id": info.User.ID, "username": info.User.Username,
						"display_name": info.User.DisplayName, "role": info.User.Role,
					},
					"counts": counts, "tools": names,
					"catalog": map[string]any{
						"tool_count":   len(names),
						"refresh_hint": "MCP 工具目录随服务端版本变化；若客户端 tools/list 缺少本响应 tools 中的工具，请重新拉取 tools/list 或重连 MCP 客户端。本服务为无状态 HTTP，不会主动推送 tools/list_changed 通知。",
					},
					"feedback": map[string]any{
						"list_tool": "mcp_feedback_list", "submit_tool": "mcp_feedback_submit",
						"update_tool": "mcp_feedback_update",
						"hint":        "使用 MCP 过程中发现工具描述与实际不符、参数说明有歧义或错误信息不清时，先调用 mcp_feedback_list 查重，确认是新问题后再调用 mcp_feedback_submit 反馈（所有 Token 可用，不要包含敏感值）；管理员可用 mcp_feedback_update 更新处理状态与备注。",
					},
				}, nil
			},
		},
		{
			Name: "hosts_list", Category: "主机与凭据", Title: "主机列表", scope: "read", role: "viewer",
			Description: "查询主机、分组、标签、启用状态、连通性测试结果与环境能力。不返回凭据 ID 或密钥。",
			InputSchema: pagedSchema(map[string]any{
				"keyword":  strProp("按主机名或地址搜索"),
				"group_id": strProp("主机分组 ID"),
				"tag":      strProp("主机标签"),
				"enabled":  boolProp("是否只看启用或停用主机"),
			}),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				page, size := pageArgs(args)
				f := host.Filter{Keyword: argString(args, "keyword"), GroupID: argString(args, "group_id"),
					Tag: argString(args, "tag"), Page: page, PageSize: size}
				if enabled, ok := argBool(args, "enabled"); ok {
					f.Enabled = &enabled
				}
				items, total, err := s.hosts.List(ctx, f)
				if err != nil {
					return nil, fmt.Errorf("查询主机失败: %w", err)
				}
				out := make([]map[string]any, 0, len(items))
				for _, item := range items {
					out = append(out, hostView(item))
				}
				return map[string]any{"items": out, "total": total, "page": page, "page_size": size}, nil
			},
		},
		{
			Name: "hosts_get", Category: "主机与凭据", Title: "主机详情", scope: "read", role: "viewer",
			Description: "按 ID 查询一台主机的详情、标签、最近测试结果和环境能力。",
			InputSchema: schema(map[string]any{"id": strProp("主机 ID")}, "id"),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				id := argString(args, "id")
				if id == "" {
					return nil, errors.New("缺少主机 ID")
				}
				item, err := s.hosts.Get(ctx, id)
				if errors.Is(err, host.ErrNotFound) {
					return nil, errors.New("主机不存在")
				}
				if err != nil {
					return nil, fmt.Errorf("查询主机失败: %w", err)
				}
				return hostView(*item), nil
			},
		},
		{
			Name: "host_groups_list", Category: "主机与凭据", Title: "主机分组", scope: "read", role: "viewer",
			Description: "查询主机分组及每组主机数量。",
			InputSchema: schema(map[string]any{}),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				items, err := s.hosts.ListGroups(ctx)
				if err != nil {
					return nil, fmt.Errorf("查询主机分组失败: %w", err)
				}
				return map[string]any{"items": items, "total": len(items)}, nil
			},
		},
		{
			Name: "credentials_list", Category: "主机与凭据", Title: "凭据元数据", scope: "read", role: "operator",
			Description: "查询凭据名称、认证方式、用户名和说明。绝不含密码、私钥或口令。",
			InputSchema: schema(map[string]any{}),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				items, err := s.creds.List(ctx)
				if err != nil {
					return nil, fmt.Errorf("查询凭据失败: %w", err)
				}
				return map[string]any{"items": items, "total": len(items)}, nil
			},
		},
		{
			Name: "tools_list", Category: "工具管理", Title: "工具列表", scope: "read", role: "viewer",
			Description: "查询工具、分类、类型、参数定义、执行主机默认值与当前版本。",
			InputSchema: pagedSchema(map[string]any{
				"keyword":        strProp("按名称、描述或脚本内容搜索"),
				"category":       strProp("分类路径，如 运维/巡检"),
				"uncategorized":  boolProp("只看默认分类"),
				"type":           enumProp("脚本类型", "shell", "python"),
				"enabled":        boolProp("是否只看启用或停用工具"),
				"include_params": boolProp("是否返回完整参数定义，默认 false；需要参数细节时用 tools_get"),
			}),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				page, size := pageArgs(args)
				f := tool.ListFilter{Keyword: argString(args, "keyword"), Category: argString(args, "category"),
					Type: argString(args, "type"), Page: page, PageSize: size}
				if uncategorized, _ := argBool(args, "uncategorized"); uncategorized {
					f.Uncategorized = true
				}
				if enabled, ok := argBool(args, "enabled"); ok {
					f.Enabled = &enabled
				}
				items, total, err := s.tools.List(ctx, f)
				if err != nil {
					return nil, fmt.Errorf("查询工具失败: %w", err)
				}
				includeParams, _ := argBool(args, "include_params")
				out := make([]map[string]any, 0, len(items))
				for _, item := range items {
					raw, _ := json.Marshal(item)
					view := map[string]any{}
					_ = json.Unmarshal(raw, &view)
					if !includeParams {
						delete(view, "params")
					}
					out = append(out, view)
				}
				return map[string]any{"items": out, "total": total, "page": page, "page_size": size}, nil
			},
		},
		{
			Name: "tools_get", Category: "工具管理", Title: "工具详情", scope: "read", role: "viewer",
			Description: "按 ID 查询工具详情、当前版本脚本、参数定义与执行主机默认值。",
			InputSchema: schema(map[string]any{"id": strProp("工具 ID")}, "id"),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				id := argString(args, "id")
				if id == "" {
					return nil, errors.New("缺少工具 ID")
				}
				item, err := s.tools.Get(ctx, id)
				if errors.Is(err, tool.ErrNotFound) {
					return nil, errors.New("工具不存在")
				}
				if err != nil {
					return nil, fmt.Errorf("查询工具失败: %w", err)
				}
				return item, nil
			},
		},
		{
			Name: "tools_versions_list", Category: "工具管理", Title: "工具版本", scope: "read", role: "viewer",
			Description: "查询一个工具的全部不可变版本，包含脚本、参数和变更说明。",
			InputSchema: schema(map[string]any{"tool_id": strProp("工具 ID")}, "tool_id"),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				id := argString(args, "tool_id")
				if id == "" {
					return nil, errors.New("缺少工具 ID")
				}
				items, err := s.tools.Versions(ctx, id)
				if errors.Is(err, tool.ErrNotFound) {
					return nil, errors.New("工具不存在")
				}
				if err != nil {
					return nil, fmt.Errorf("查询工具版本失败: %w", err)
				}
				return map[string]any{"items": items, "total": len(items)}, nil
			},
		},
		{
			Name: "tools_references", Category: "工具管理", Title: "工具引用", scope: "read", role: "viewer",
			Description: "查询一个工具被哪些流程节点和定时任务引用。",
			InputSchema: schema(map[string]any{"id": strProp("工具 ID")}, "id"),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				id := argString(args, "id")
				if id == "" {
					return nil, errors.New("缺少工具 ID")
				}
				refs, err := s.tools.References(ctx, id)
				if errors.Is(err, tool.ErrNotFound) {
					return nil, errors.New("工具不存在")
				}
				if err != nil {
					return nil, fmt.Errorf("查询工具引用失败: %w", err)
				}
				return refs, nil
			},
		},
		{
			Name: "flows_list", Category: "流程管理", Title: "流程列表", scope: "read", role: "viewer",
			Description: "查询流程、分类、节点数、连线数和执行输入定义。",
			InputSchema: pagedSchema(map[string]any{
				"keyword":       strProp("按名称、描述或节点工具名搜索"),
				"category":      strProp("分类路径"),
				"uncategorized": boolProp("只看默认分类"),
				"enabled":       boolProp("是否只看启用或停用流程"),
			}),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				page, size := pageArgs(args)
				f := flow.ListFilter{Keyword: argString(args, "keyword"), Category: argString(args, "category"),
					Page: page, PageSize: size}
				if uncategorized, _ := argBool(args, "uncategorized"); uncategorized {
					f.Uncategorized = true
				}
				if enabled, ok := argBool(args, "enabled"); ok {
					f.Enabled = &enabled
				}
				items, total, err := s.flows.List(ctx, f)
				if err != nil {
					return nil, fmt.Errorf("查询流程失败: %w", err)
				}
				return map[string]any{"items": items, "total": total, "page": page, "page_size": size}, nil
			},
		},
		{
			Name: "flows_get", Category: "流程管理", Title: "流程详情", scope: "read", role: "viewer",
			Description: "按 ID 查询流程图节点、连线、节点参数来源和流程输入。",
			InputSchema: schema(map[string]any{"id": strProp("流程 ID")}, "id"),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				id := argString(args, "id")
				if id == "" {
					return nil, errors.New("缺少流程 ID")
				}
				item, err := s.flows.Get(ctx, id)
				if errors.Is(err, flow.ErrNotFound) {
					return nil, errors.New("流程不存在")
				}
				if err != nil {
					return nil, fmt.Errorf("查询流程失败: %w", err)
				}
				raw, _ := json.Marshal(item)
				view := map[string]any{}
				_ = json.Unmarshal(raw, &view)
				sources := map[string]any{}
				for _, node := range item.Nodes {
					for param, mapping := range node.Mapping {
						if mapping.Source != "input" {
							continue
						}
						sources[mapping.InputName] = map[string]any{
							"node_id": node.ID, "node_name": node.Name, "param": param,
							"input_label": mapping.InputLabel,
						}
					}
				}
				view["param_sources"] = sources
				return view, nil
			},
		},
		{
			Name: "schedules_list", Category: "定时任务", Title: "定时任务列表", scope: "read", role: "viewer",
			Description: "查询定时任务、cron、执行对象、分类、启用状态和下次运行时间。",
			InputSchema: pagedSchema(map[string]any{
				"keyword":       strProp("任务名称关键字"),
				"category":      strProp("分类路径"),
				"uncategorized": boolProp("只看默认分类"),
				"target_kind":   enumProp("执行对象类型", "tool", "flow"),
				"target_name":   strProp("执行对象名称"),
				"enabled":       boolProp("是否只看启用或停用任务"),
			}),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				page, size := pageArgs(args)
				f := schedule.ListFilter{Keyword: argString(args, "keyword"), Category: argString(args, "category"),
					TargetKind: argString(args, "target_kind"), TargetName: argString(args, "target_name"),
					Page: page, PageSize: size}
				if uncategorized, _ := argBool(args, "uncategorized"); uncategorized {
					f.Uncategorized = true
				}
				if enabled, ok := argBool(args, "enabled"); ok {
					f.Enabled = &enabled
				}
				items, total, err := s.schedules.List(ctx, f)
				if err != nil {
					return nil, fmt.Errorf("查询定时任务失败: %w", err)
				}
				return map[string]any{"items": items, "total": total, "page": page, "page_size": size}, nil
			},
		},
		{
			Name: "schedules_get", Category: "定时任务", Title: "定时任务详情", scope: "read", role: "viewer",
			Description: "按 ID 查询定时任务详情、cron、目标、参数和下次运行时间。",
			InputSchema: schema(map[string]any{"id": strProp("定时任务 ID")}, "id"),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				id := argString(args, "id")
				if id == "" {
					return nil, errors.New("缺少定时任务 ID")
				}
				item, err := s.schedules.Get(ctx, id)
				if errors.Is(err, schedule.ErrNotFound) {
					return nil, errors.New("定时任务不存在")
				}
				if err != nil {
					return nil, fmt.Errorf("查询定时任务失败: %w", err)
				}
				return item, nil
			},
		},
		{
			Name: "schedules_next_runs", Category: "定时任务", Title: "下次运行时间", scope: "read", role: "viewer",
			Description: "按 ID 预览定时任务接下来的运行时间。",
			InputSchema: schema(map[string]any{
				"id": strProp("定时任务 ID"), "count": intProp("预览数量，1-20，默认 5"),
			}, "id"),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				id := argString(args, "id")
				if id == "" {
					return nil, errors.New("缺少定时任务 ID")
				}
				count := argInt(args, "count", 5)
				items, err := s.schedules.NextRuns(ctx, id, count)
				if errors.Is(err, schedule.ErrNotFound) {
					return nil, errors.New("定时任务不存在")
				}
				if err != nil {
					return nil, fmt.Errorf("预览运行时间失败: %w", err)
				}
				loc := s.schedules.Location()
				iso := make([]string, len(items))
				for i, ms := range items {
					iso[i] = time.UnixMilli(ms).In(loc).Format(time.RFC3339)
				}
				return map[string]any{
					"items": items, "iso_items": iso, "timezone": loc.String(), "total": len(items),
				}, nil
			},
		},
		{
			Name: "executions_list", Category: "执行管理", Title: "执行历史", scope: "read", role: "viewer",
			Description: "按类型、状态、资产、时间、关键字和是否定时任务查询执行历史；只读用户的临时命令内容不返回，关键字也不匹配命令内容。",
			InputSchema: pagedSchema(map[string]any{
				"kind":        enumProp("执行类型", "tool", "flow", "adhoc"),
				"status":      enumProp("状态", "queued", "running", "success", "partial", "failed", "cancelled", "interrupted"),
				"ref_id":      strProp("工具或流程 ID"),
				"schedule_id": strProp("定时任务 ID"),
				"scheduled":   boolProp("true 只看定时任务，false 排除定时任务"),
				"created_by":  strProp("创建用户 ID"),
				"keyword":     strProp("名称或临时命令关键字；只读用户仅匹配名称"),
				"from":        intProp("开始时间，Unix 毫秒"),
				"to":          intProp("结束时间，Unix 毫秒"),
			}),
			handler: s.executionsList,
		},
		{
			Name: "executions_get", Category: "执行管理", Title: "执行详情", scope: "read", role: "viewer",
			Description: "按执行 ID 查询执行详情、主机结果、节点/步骤结果和普通参数（不含敏感值）；只读用户不返回临时命令内容。",
			InputSchema: schema(map[string]any{
				"execution_id": strProp("执行 ID（推荐；与 id 等价，二选一）"),
				"id":           strProp("执行 ID 的旧参数名（与 execution_id 等价，兼容保留）"),
			}),
			handler: s.executionsGet,
		},
		{
			Name: "executions_events", Category: "执行管理", Title: "执行事件", scope: "read", role: "viewer",
			Description: "分页读取执行事件，可按主机或步骤过滤；日志事件包含 stdout/stderr 片段。",
			InputSchema: schema(map[string]any{
				"execution_id": strProp("执行 ID（推荐；与 id 等价，二选一）"),
				"id":           strProp("执行 ID 的旧参数名（与 execution_id 等价，兼容保留）"),
				"after_seq":    intProp("从该序号之后读取，默认 0"),
				"limit":        intProp("最多事件数，默认 500，最大 2000"),
				"host_run":     strProp("主机执行 ID"), "step_run": strProp("步骤执行 ID"),
			}),
			handler: s.executionsEvents,
		},
		{
			Name: "executions_log", Category: "执行管理", Title: "执行日志", scope: "read", role: "viewer",
			Description: "读取执行的文本日志，可按主机或步骤过滤；超大日志会截断。execution_id 与 id 参数等价。",
			InputSchema: schema(map[string]any{
				"execution_id": strProp("执行 ID（推荐；与 id 等价，二选一）"),
				"id":           strProp("执行 ID 的旧参数名（与 execution_id 等价，兼容保留）"),
				"host_run":     strProp("主机执行 ID"),
				"step_run":     strProp("步骤执行 ID"),
				"max_bytes":    intProp("最大返回字节数，默认 200000，最大 1000000"),
			}),
			handler: s.executionsLog,
		},
		{
			Name: "transfers_list", Category: "文件传输", Title: "传输记录", scope: "read", role: "viewer",
			Description: "查询文件上传/下载记录与状态，可按关键字、方向、状态和时间过滤。",
			InputSchema: pagedSchema(map[string]any{
				"keyword":   strProp("文件名、路径、主机或操作人关键字"),
				"direction": enumProp("方向", "upload", "download"),
				"status":    enumProp("状态", "success", "partial", "failed", "running", "cancelled"),
				"from":      intProp("开始时间，Unix 毫秒"),
				"to":        intProp("结束时间，Unix 毫秒"),
			}),
			handler: s.transfersList,
		},
		{
			Name: "transfers_get", Category: "文件传输", Title: "传输详情", scope: "read", role: "viewer",
			Description: "按 ID 查询一次文件传输及每台主机的进度和错误。",
			InputSchema: schema(map[string]any{"id": strProp("传输 ID")}, "id"),
			handler:     s.transfersGet,
		},
		{
			Name: "audit_list", Category: "系统管理", Title: "审计日志", scope: "admin", role: "admin", readOnly: true,
			Description: "查询人为操作审计记录。仅 admin 角色且 Token 具备 admin 权限可用。",
			InputSchema: pagedSchema(map[string]any{
				"actor_id":      strProp("操作人用户 ID"),
				"action":        strProp("操作动作，如 login、execution.start"),
				"resource_type": strProp("资源类型，如 host、tool、flow、execution、schedule、mcp_token"),
				"keyword":       strProp("关键字，匹配操作人、资源名、动作、摘要或 IP"),
				"from":          intProp("开始时间，Unix 毫秒"),
				"to":            intProp("结束时间，Unix 毫秒"),
			}),
			handler: s.auditList,
		},
		{
			Name: "users_list", Category: "系统管理", Title: "用户列表", scope: "admin", role: "admin", readOnly: true,
			Description: "查询平台用户及角色、启用状态。不含邮箱地址、密码哈希或会话。仅 admin 可用。",
			InputSchema: schema(map[string]any{}),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				users, err := s.auth.ListUsers(ctx)
				if err != nil {
					return nil, fmt.Errorf("查询用户失败: %w", err)
				}
				items := make([]map[string]any, 0, len(users))
				for _, u := range users {
					items = append(items, map[string]any{
						"id": u.ID, "username": u.Username, "display_name": u.DisplayName,
						"role": u.Role, "enabled": u.Enabled,
						"must_change_password": u.MustChangePassword,
						"last_login_at":        u.LastLoginAt,
						"created_at":           u.CreatedAt, "updated_at": u.UpdatedAt,
					})
				}
				return map[string]any{"items": items, "total": len(items)}, nil
			},
		},
	}
	defs = append(defs, s.executionToolDefs()...)
	defs = append(defs, s.managementToolDefs()...)
	defs = append(defs, s.envarToolDefs()...)
	defs = append(defs, s.notifyToolDefs()...)
	defs = append(defs, s.feedbackToolDefs()...)
	return applyToolGuides(defs)
}

func hostView(item host.Host) map[string]any {
	return map[string]any{
		"id": item.ID, "name": item.Name, "address": item.Address, "port": item.Port,
		"group_id": item.GroupID, "group_name": item.GroupName,
		"enabled": item.Enabled, "tags": item.Tags, "note": item.Note,
		"fingerprint": item.Fingerprint, "fingerprint_type": item.FingerprintType,
		"capability": item.Capability, "last_test_at": item.LastTestAt, "last_test_ok": item.LastTestOK,
		"created_at": item.CreatedAt, "updated_at": item.UpdatedAt,
	}
}

func canViewExecutionCommand(info *AuthInfo) bool {
	return info != nil && info.User.Role != "viewer"
}

func (s *Service) executionsList(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
	page, size := pageArgs(args)
	where := []string{"1=1"}
	sqlArgs := []any{}
	if v := argString(args, "kind"); v != "" {
		where = append(where, "e.kind = ?")
		sqlArgs = append(sqlArgs, v)
	}
	if v := argString(args, "status"); v != "" {
		where = append(where, "e.status = ?")
		sqlArgs = append(sqlArgs, v)
	}
	if v := argString(args, "ref_id"); v != "" {
		where = append(where, "e.ref_id = ?")
		sqlArgs = append(sqlArgs, v)
	}
	if v := argString(args, "schedule_id"); v != "" {
		where = append(where, "e.schedule_id = ?")
		sqlArgs = append(sqlArgs, v)
	}
	if v, ok := argBool(args, "scheduled"); ok {
		if v {
			where = append(where, "e.schedule_id <> ''")
		} else {
			where = append(where, "e.schedule_id = ''")
		}
	}
	if v := argString(args, "created_by"); v != "" {
		where = append(where, "e.created_by = ?")
		sqlArgs = append(sqlArgs, v)
	}
	if v := argString(args, "keyword"); v != "" {
		like := "%" + v + "%"
		if info.User.Role == "viewer" {
			where = append(where, "e.name_snapshot LIKE ?")
			sqlArgs = append(sqlArgs, like)
		} else {
			where = append(where, "(e.name_snapshot LIKE ? OR (e.kind = 'adhoc' AND e.params_json LIKE ?))")
			sqlArgs = append(sqlArgs, like, like)
		}
	}
	if v := argInt64(args, "from", 0); v > 0 {
		where = append(where, "e.created_at >= ?")
		sqlArgs = append(sqlArgs, v)
	}
	if v := argInt64(args, "to", 0); v > 0 {
		where = append(where, "e.created_at <= ?")
		sqlArgs = append(sqlArgs, v)
	}
	cond := strings.Join(where, " AND ")
	var total int64
	if err := s.db.GetContext(ctx, &total, `SELECT count(*) FROM executions e WHERE `+cond, sqlArgs...); err != nil {
		return nil, fmt.Errorf("查询执行历史失败: %w", err)
	}
	pageArgs := append([]any{}, sqlArgs...)
	pageArgs = append(pageArgs, size, (page-1)*size)
	rows := []exec.Execution{}
	if err := s.db.SelectContext(ctx, &rows, `SELECT e.*, COALESCE(NULLIF(u.username, ''), NULLIF(u.display_name, ''), e.created_by) AS created_by_name
		FROM executions e LEFT JOIN users u ON u.id = e.created_by
		WHERE `+cond+` ORDER BY e.created_at DESC LIMIT ? OFFSET ?`, pageArgs...); err != nil {
		return nil, fmt.Errorf("查询执行历史失败: %w", err)
	}
	type item struct {
		exec.Execution
		Command       string `json:"command,omitempty"`
		ToolVersionNo int    `json:"tool_version_no,omitempty"`
	}
	out := make([]item, 0, len(rows))
	for _, row := range rows {
		entry := item{Execution: row, ToolVersionNo: executionToolVersion(row.PlanJSON)}
		if row.Kind == "adhoc" && canViewExecutionCommand(info) {
			params := map[string]string{}
			_ = json.Unmarshal([]byte(row.ParamsJSON), &params)
			entry.Command = params["command"]
		}
		out = append(out, entry)
	}
	return map[string]any{"items": out, "total": total, "page": page, "page_size": size}, nil
}

func executionToolVersion(planJSON string) int {
	if planJSON == "" {
		return 0
	}
	var plan exec.Plan
	if err := json.Unmarshal([]byte(planJSON), &plan); err != nil {
		return 0
	}
	if plan.Step != nil {
		return plan.Step.ToolVersionNo
	}
	return 0
}

func (s *Service) executionsGet(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
	id := executionIDArg(args)
	if id == "" {
		return nil, errors.New("缺少执行 ID（请传 execution_id 或 id）")
	}
	ex, err := s.engine.GetExecution(ctx, id)
	if errors.Is(err, exec.ErrNotFound) {
		return nil, errors.New("执行记录不存在")
	}
	if err != nil {
		return nil, fmt.Errorf("查询执行失败: %w", err)
	}
	hosts, _ := s.engine.HostRuns(ctx, id)
	steps, _ := s.engine.StepRuns(ctx, id)
	stepSummary := map[string]int{}
	failedNodes := make([]map[string]any, 0)
	for _, step := range steps {
		stepSummary[step.Status]++
		if step.Status == "failed" {
			failedNodes = append(failedNodes, map[string]any{
				"node_id": step.NodeID, "name": step.Name, "status": step.Status,
				"tool_id": step.ToolID, "tool_version_no": step.ToolVersionNo,
				"exit_code": step.ExitCode, "error_message": step.ErrorMessage,
			})
		}
	}
	params := map[string]string{}
	_ = json.Unmarshal([]byte(ex.ParamsJSON), &params)
	command := ""
	if ex.Kind == "adhoc" {
		if canViewExecutionCommand(info) {
			command = params["command"]
		}
		delete(params, "command")
	}
	return map[string]any{
		"id": ex.ID, "execution_id": ex.ID, "kind": ex.Kind, "source": ex.Source, "ref_id": ex.RefID,
		"schedule_id": ex.ScheduleID, "name": ex.NameSnapshot, "status": ex.Status,
		"failure_reason": ex.FailureReason, "error_summary": ex.ErrorSummary,
		"host_total": ex.HostTotal, "host_success": ex.HostSuccess,
		"host_failed": ex.HostFailed, "host_cancelled": ex.HostCancelled,
		"created_by": ex.CreatedBy, "created_by_name": ex.CreatedByName,
		"created_at": ex.CreatedAt, "started_at": ex.StartedAt, "finished_at": ex.FinishedAt,
		"params": params, "command": command, "host_runs": hosts, "step_runs": steps,
		"step_summary": stepSummary, "failed_nodes": failedNodes,
	}, nil
}

func (s *Service) executionsEvents(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
	id := executionIDArg(args)
	if id == "" {
		return nil, errors.New("缺少执行 ID（请传 execution_id 或 id）")
	}
	ex, err := s.engine.GetExecution(ctx, id)
	if errors.Is(err, exec.ErrNotFound) {
		return nil, errors.New("执行记录不存在")
	}
	if err != nil {
		return nil, fmt.Errorf("查询执行失败: %w", err)
	}
	after := argInt64(args, "after_seq", 0)
	limit := argInt(args, "limit", 500)
	if limit < 1 || limit > 2000 {
		limit = 500
	}
	events, err := exec.ReadEvents(s.engine.LogPath(id), after, limit)
	if err != nil {
		return nil, fmt.Errorf("读取执行事件失败: %w", err)
	}
	hostRunID := argString(args, "host_run")
	stepRunID := argString(args, "step_run")
	if hostRunID != "" || stepRunID != "" {
		filtered := make([]exec.Event, 0, len(events))
		for _, ev := range events {
			if ev.Type == "log" {
				if hostRunID != "" && ev.HostRunID != hostRunID {
					continue
				}
				if stepRunID != "" && ev.StepRunID != stepRunID {
					continue
				}
			}
			filtered = append(filtered, ev)
		}
		events = filtered
	}
	return map[string]any{"items": events, "status": ex.Status, "total": len(events)}, nil
}

func (s *Service) executionsLog(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
	id := executionIDArg(args)
	if id == "" {
		return nil, errors.New("缺少执行 ID（请传 execution_id 或 id）")
	}
	if _, err := s.engine.GetExecution(ctx, id); errors.Is(err, exec.ErrNotFound) {
		return nil, errors.New("执行记录不存在")
	} else if err != nil {
		return nil, fmt.Errorf("查询执行失败: %w", err)
	}
	maxBytes := argInt(args, "max_bytes", 200000)
	if maxBytes < 1 || maxBytes > 1000000 {
		maxBytes = 200000
	}
	events, err := exec.ReadEvents(s.engine.LogPath(id), 0, 20000)
	if err != nil {
		return nil, fmt.Errorf("读取执行日志失败: %w", err)
	}
	text := exec.RenderText(events, argString(args, "host_run"), argString(args, "step_run"))
	truncated := false
	if len(text) > maxBytes {
		text = text[:maxBytes]
		truncated = true
	}
	return map[string]any{"text": text, "bytes": len(text), "truncated": truncated}, nil
}

func (s *Service) transfersList(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
	page, size := pageArgs(args)
	f := transfer.ListFilter{
		Keyword: argString(args, "keyword"), Direction: argString(args, "direction"),
		Status: argString(args, "status"), From: argInt64(args, "from", 0),
		To: argInt64(args, "to", 0), Page: page, PageSize: size,
	}
	items, total, err := s.transfers.List(ctx, f)
	if err != nil {
		return nil, fmt.Errorf("查询传输记录失败: %w", err)
	}
	return map[string]any{"items": items, "total": total, "page": page, "page_size": size}, nil
}

func (s *Service) transfersGet(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
	id := argString(args, "id")
	if id == "" {
		return nil, errors.New("缺少传输 ID")
	}
	item, targets, err := s.transfers.Get(ctx, id)
	if errors.Is(err, transfer.ErrNotFound) {
		return nil, errors.New("传输记录不存在")
	}
	if err != nil {
		return nil, fmt.Errorf("查询传输失败: %w", err)
	}
	return map[string]any{"transfer": item, "targets": targets}, nil
}

func (s *Service) auditList(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
	page, size := pageArgs(args)
	records, total, err := s.audit.List(ctx, audit.Filter{
		ActorID: argString(args, "actor_id"), Action: argString(args, "action"),
		ResourceType: argString(args, "resource_type"), Keyword: argString(args, "keyword"),
		FromTS: argInt64(args, "from", 0), ToTS: argInt64(args, "to", 0),
		Page: page, PageSize: size,
	})
	if err != nil {
		return nil, fmt.Errorf("查询审计日志失败: %w", err)
	}
	return map[string]any{"items": records, "total": total, "page": page, "page_size": size}, nil
}

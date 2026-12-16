package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/Hopetree/spool/internal/credential"
	"github.com/Hopetree/spool/internal/flow"
	"github.com/Hopetree/spool/internal/host"
	"github.com/Hopetree/spool/internal/schedule"
	"github.com/Hopetree/spool/internal/tool"
)

func objectProp(description string) map[string]any {
	return map[string]any{"type": "object", "description": description}
}

func objectArrayProp(description string) map[string]any {
	return map[string]any{
		"type": "array", "description": description,
		"items": map[string]any{"type": "object"},
	}
}

func decodeArg(args map[string]any, key string, out any) error {
	raw, ok := args[key]
	if !ok || raw == nil {
		return nil
	}
	b, err := json.Marshal(raw)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, out); err != nil {
		return fmt.Errorf("%s 格式不正确: %w", key, err)
	}
	return nil
}

func (s *Service) managementToolDefs() []toolDefinition {
	return []toolDefinition{
		{
			Name: "hosts_create", Category: "主机与凭据", Title: "新增主机", scope: "admin", role: "admin",
			Description: "新增一台主机。需要凭据 ID；可设置分组、端口、标签、备注和启用状态。",
			InputSchema: schema(map[string]any{
				"name": strProp("主机名称"), "address": strProp("地址"), "port": intProp("SSH 端口，默认 22"),
				"group_id": strProp("主机分组 ID"), "credential_id": strProp("凭据 ID"),
				"enabled": boolProp("是否启用，默认 true"), "note": strProp("备注"),
				"tags": arrayStringProp("标签列表"),
			}, "name", "address", "credential_id"),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				var in hostArg
				if err := decodeObject(args, &in); err != nil {
					return nil, err
				}
				item, err := s.hosts.Create(ctx, in.toInput())
				if err != nil {
					return nil, executionError(err)
				}
				return hostView(*item), nil
			},
		},
		{
			Name: "hosts_update", Category: "主机与凭据", Title: "编辑主机", scope: "admin", role: "admin",
			Description: "更新主机信息、凭据引用、分组、标签、备注和启用状态；修改地址或端口会清除已记录的主机指纹。",
			InputSchema: schema(map[string]any{
				"id": strProp("主机 ID"), "name": strProp("主机名称"), "address": strProp("地址"),
				"port": intProp("SSH 端口"), "group_id": strProp("主机分组 ID"), "credential_id": strProp("凭据 ID"),
				"enabled": boolProp("是否启用"), "note": strProp("备注"), "tags": arrayStringProp("标签列表"),
			}, "id", "name", "address", "credential_id"),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				id := argString(args, "id")
				if id == "" {
					return nil, errors.New("缺少主机 ID")
				}
				existing, err := s.hosts.Get(ctx, id)
				if err != nil {
					return nil, executionError(err)
				}
				var in hostArg
				if err := decodeObject(args, &in); err != nil {
					return nil, err
				}
				if in.Port == 0 {
					in.Port = existing.Port
				}
				if in.Enabled == nil {
					enabled := existing.Enabled
					in.Enabled = &enabled
				}
				if _, ok := args["group_id"]; !ok && existing.GroupID != nil {
					in.GroupID = *existing.GroupID
				}
				if _, ok := args["note"]; !ok {
					in.Note = existing.Note
				}
				if _, ok := args["tags"]; !ok {
					in.Tags = existing.Tags
				}
				item, err := s.hosts.Update(ctx, id, in.toInput())
				if err != nil {
					return nil, executionError(err)
				}
				return hostView(*item), nil
			},
		},
		{
			Name: "hosts_delete", Category: "主机与凭据", Title: "删除主机", scope: "admin", role: "admin",
			Description: "删除主机。执行历史中的主机快照保留。",
			InputSchema: schema(map[string]any{"id": strProp("主机 ID")}, "id"),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				id := argString(args, "id")
				if id == "" {
					return nil, errors.New("缺少主机 ID")
				}
				if err := s.hosts.Delete(ctx, id); err != nil {
					return nil, executionError(err)
				}
				return map[string]any{"id": id, "deleted": true}, nil
			},
		},
		{
			Name: "hosts_import", Category: "主机与凭据", Title: "批量导入主机", scope: "admin", role: "admin",
			Description: "按 JSON 行批量创建主机，单次最多 500 行；逐行返回成功和失败结果。",
			InputSchema: schema(map[string]any{
				"rows": objectArrayProp("主机行，字段同 hosts_create"),
			}, "rows"),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				var rows []hostArg
				if err := decodeArg(args, "rows", &rows); err != nil {
					return nil, err
				}
				if len(rows) == 0 {
					return nil, errors.New("rows 不能为空")
				}
				if len(rows) > 500 {
					return nil, errors.New("单次最多导入 500 行")
				}
				created := []map[string]any{}
				failures := []map[string]any{}
				for i, row := range rows {
					item, err := s.hosts.Create(ctx, row.toInput())
					if err != nil {
						failures = append(failures, map[string]any{
							"row": i + 1, "name": row.Name, "error": executionError(err).Error(),
						})
						continue
					}
					created = append(created, hostView(*item))
				}
				return map[string]any{"created": created, "created_count": len(created), "failures": failures, "failed_count": len(failures)}, nil
			},
		},
		{
			Name: "hosts_fingerprint_update", Category: "主机与凭据", Title: "更新主机指纹", scope: "admin", role: "admin",
			Description: "在确认指纹变化后更新主机可信指纹。",
			InputSchema: schema(map[string]any{
				"id": strProp("主机 ID"), "fingerprint": strProp("指纹"), "key_type": strProp("密钥类型"),
			}, "id", "fingerprint", "key_type"),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				id := argString(args, "id")
				if id == "" {
					return nil, errors.New("缺少主机 ID")
				}
				item, err := s.hosts.SetFingerprint(ctx, id, argString(args, "fingerprint"), argString(args, "key_type"))
				if err != nil {
					return nil, executionError(err)
				}
				return hostView(*item), nil
			},
		},
		{
			Name: "host_groups_create", Category: "主机与凭据", Title: "新增主机分组", scope: "admin", role: "admin",
			Description: "新增主机分组。", InputSchema: schema(map[string]any{
				"name": strProp("分组名称"), "description": strProp("说明"),
			}, "name"),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				return s.hosts.CreateGroup(ctx, host.GroupInput{Name: argString(args, "name"), Description: argString(args, "description")})
			},
		},
		{
			Name: "host_groups_update", Category: "主机与凭据", Title: "编辑主机分组", scope: "admin", role: "admin",
			Description: "更新主机分组名称或说明。", InputSchema: schema(map[string]any{
				"id": strProp("分组 ID"), "name": strProp("分组名称"), "description": strProp("说明"),
			}, "id", "name"),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				id := argString(args, "id")
				if id == "" {
					return nil, errors.New("缺少分组 ID")
				}
				return s.hosts.UpdateGroup(ctx, id, host.GroupInput{Name: argString(args, "name"), Description: argString(args, "description")})
			},
		},
		{
			Name: "host_groups_delete", Category: "主机与凭据", Title: "删除主机分组", scope: "admin", role: "admin",
			Description: "删除主机分组；组内主机会变为未分组。", InputSchema: schema(map[string]any{"id": strProp("分组 ID")}, "id"),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				id := argString(args, "id")
				if id == "" {
					return nil, errors.New("缺少分组 ID")
				}
				if err := s.hosts.DeleteGroup(ctx, id); err != nil {
					return nil, executionError(err)
				}
				return map[string]any{"id": id, "deleted": true}, nil
			},
		},
		{
			Name: "credentials_create", Category: "主机与凭据", Title: "新增凭据", scope: "admin", role: "admin",
			Description: "新增密码或私钥凭据。密钥只写入，不会在响应中返回。",
			InputSchema: schema(map[string]any{
				"name": strProp("凭据名称"), "auth_type": enumProp("认证方式", "password", "private_key"),
				"username": strProp("登录用户名"), "secret": strProp("密码或私钥正文"),
				"passphrase": strProp("私钥口令，可选"), "description": strProp("说明"),
			}, "name", "auth_type", "username", "secret"),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				item, err := s.creds.Create(ctx, credential.Input{
					Name: argString(args, "name"), AuthType: argString(args, "auth_type"), Username: argString(args, "username"),
					Secret: argString(args, "secret"), Passphrase: argString(args, "passphrase"), Description: argString(args, "description"),
				}, info.User.ID)
				if err != nil {
					return nil, executionError(err)
				}
				return item, nil
			},
		},
		{
			Name: "credentials_update", Category: "主机与凭据", Title: "编辑凭据", scope: "admin", role: "admin",
			Description: "更新凭据元数据；secret/passphrase 留空表示保持原值。",
			InputSchema: schema(map[string]any{
				"id": strProp("凭据 ID"), "name": strProp("凭据名称"), "auth_type": enumProp("认证方式", "password", "private_key"),
				"username": strProp("登录用户名"), "secret": strProp("新密码或私钥，留空保持"),
				"passphrase": strProp("新私钥口令，留空保持"), "description": strProp("说明"),
			}, "id", "name", "auth_type", "username"),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				id := argString(args, "id")
				if id == "" {
					return nil, errors.New("缺少凭据 ID")
				}
				item, err := s.creds.Update(ctx, id, credential.Input{
					Name: argString(args, "name"), AuthType: argString(args, "auth_type"), Username: argString(args, "username"),
					Secret: argString(args, "secret"), Passphrase: argString(args, "passphrase"), Description: argString(args, "description"),
				})
				if err != nil {
					return nil, executionError(err)
				}
				return item, nil
			},
		},
		{
			Name: "credentials_delete", Category: "主机与凭据", Title: "删除凭据", scope: "admin", role: "admin",
			Description: "删除未被主机引用的凭据。", InputSchema: schema(map[string]any{"id": strProp("凭据 ID")}, "id"),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				id := argString(args, "id")
				if id == "" {
					return nil, errors.New("缺少凭据 ID")
				}
				if err := s.creds.Delete(ctx, id); err != nil {
					return nil, executionError(err)
				}
				return map[string]any{"id": id, "deleted": true}, nil
			},
		},
		{
			Name: "tools_create", Category: "工具管理", Title: "新建工具", scope: "execute", role: "operator",
			Description: "创建工具 v1；params 使用工具参数定义数组，host_param 使用默认执行主机配置。敏感参数不能设置默认值。",
			InputSchema: toolSchema(true),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				var in toolArg
				if err := decodeObject(args, &in); err != nil {
					return nil, err
				}
				item, err := s.tools.Create(ctx, in.toInput(), info.User.ID)
				if err != nil {
					return nil, executionError(err)
				}
				return item, nil
			},
		},
		{
			Name: "tools_update", Category: "工具管理", Title: "更新工具", scope: "execute", role: "operator",
			Description: "保存工具新版本；需要传入完整的名称、类型、脚本和参数定义。敏感参数不能设置默认值；非管理员不能将原敏感参数改为非敏感。",
			InputSchema: toolSchema(false),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				id := argString(args, "id")
				if id == "" {
					return nil, errors.New("缺少工具 ID")
				}
				var in toolArg
				if err := decodeObject(args, &in); err != nil {
					return nil, err
				}
				item, err := s.tools.Update(ctx, id, in.toInput(), info.User.ID)
				if err != nil {
					return nil, executionError(err)
				}
				return item, nil
			},
		},
		{
			Name: "tools_copy", Category: "工具管理", Title: "克隆工具", scope: "execute", role: "operator",
			Description: "克隆工具当前版本为新工具。", InputSchema: schema(map[string]any{"id": strProp("工具 ID")}, "id"),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				id := argString(args, "id")
				if id == "" {
					return nil, errors.New("缺少工具 ID")
				}
				item, err := s.tools.Copy(ctx, id, info.User.ID)
				if err != nil {
					return nil, executionError(err)
				}
				return item, nil
			},
		},
		{
			Name: "tools_enable", Category: "工具管理", Title: "启停工具", scope: "execute", role: "operator",
			Description: "启用或停用工具。", InputSchema: schema(map[string]any{
				"id": strProp("工具 ID"), "enabled": boolProp("是否启用"),
			}, "id", "enabled"),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				id := argString(args, "id")
				enabled, ok := argBool(args, "enabled")
				if id == "" || !ok {
					return nil, errors.New("需要 id 和 enabled")
				}
				if err := s.tools.SetEnabled(ctx, id, enabled); err != nil {
					return nil, executionError(err)
				}
				return map[string]any{"id": id, "enabled": enabled}, nil
			},
		},
		{
			Name: "tools_rollback", Category: "工具管理", Title: "回滚工具版本", scope: "execute", role: "operator",
			Description: "把指定历史版本内容复制为新的当前版本。", InputSchema: schema(map[string]any{
				"id": strProp("工具 ID"), "version_no": intProp("要回滚的版本号"), "change_note": strProp("变更说明"),
			}, "id", "version_no"),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				id := argString(args, "id")
				versionNo := argInt(args, "version_no", 0)
				if id == "" || versionNo < 1 {
					return nil, errors.New("需要 id 和 version_no")
				}
				item, err := s.tools.Rollback(ctx, id, versionNo, argString(args, "change_note"), info.User.ID)
				if err != nil {
					return nil, executionError(err)
				}
				return item, nil
			},
		},
		{
			Name: "tools_version_delete", Category: "工具管理", Title: "删除工具版本", scope: "execute", role: "operator",
			Description: "删除非当前且无执行历史的工具版本。", InputSchema: schema(map[string]any{
				"id": strProp("工具 ID"), "version_no": intProp("版本号"),
			}, "id", "version_no"),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				id := argString(args, "id")
				versionNo := argInt(args, "version_no", 0)
				if id == "" || versionNo < 1 {
					return nil, errors.New("需要 id 和 version_no")
				}
				if err := s.tools.DeleteVersion(ctx, id, versionNo); err != nil {
					return nil, executionError(err)
				}
				return map[string]any{"id": id, "version_no": versionNo, "deleted": true}, nil
			},
		},
		{
			Name: "tools_delete", Category: "工具管理", Title: "删除工具", scope: "execute", role: "operator",
			Description: "删除未被流程引用且无执行历史的工具。", InputSchema: schema(map[string]any{"id": strProp("工具 ID")}, "id"),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				id := argString(args, "id")
				if id == "" {
					return nil, errors.New("缺少工具 ID")
				}
				if err := s.tools.Delete(ctx, id); err != nil {
					return nil, executionError(err)
				}
				return map[string]any{"id": id, "deleted": true}, nil
			},
		},
		{
			Name: "flows_create", Category: "流程管理", Title: "新建流程", scope: "execute", role: "operator",
			Description: "创建流程定义；nodes/edges 使用流程图节点与连线结构，节点参数映射沿用平台模型。",
			InputSchema: flowSchema(true),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				var in flowArg
				if err := decodeObject(args, &in); err != nil {
					return nil, err
				}
				if err := prepareFlowLayout(&in); err != nil {
					return nil, err
				}
				item, err := s.flows.Create(ctx, in.toInput(), info.User.ID)
				if err != nil {
					return nil, executionError(err)
				}
				return item, nil
			},
		},
		{
			Name: "flows_update", Category: "流程管理", Title: "更新流程", scope: "execute", role: "operator",
			Description: "整体替换流程定义；需要传入完整的节点、连线和基本信息。",
			InputSchema: flowSchema(false),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				id := argString(args, "id")
				if id == "" {
					return nil, errors.New("缺少流程 ID")
				}
				var in flowArg
				if err := decodeObject(args, &in); err != nil {
					return nil, err
				}
				if err := prepareFlowLayout(&in); err != nil {
					return nil, err
				}
				item, err := s.flows.Update(ctx, id, in.toInput())
				if err != nil {
					return nil, executionError(err)
				}
				return item, nil
			},
		},
		{
			Name: "flows_copy", Category: "流程管理", Title: "克隆流程", scope: "execute", role: "operator",
			Description: "克隆流程定义。", InputSchema: schema(map[string]any{"id": strProp("流程 ID")}, "id"),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				id := argString(args, "id")
				if id == "" {
					return nil, errors.New("缺少流程 ID")
				}
				item, err := s.flows.Copy(ctx, id, info.User.ID)
				if err != nil {
					return nil, executionError(err)
				}
				return item, nil
			},
		},
		{
			Name: "flows_enable", Category: "流程管理", Title: "启停流程", scope: "execute", role: "operator",
			Description: "启用或停用流程。", InputSchema: schema(map[string]any{
				"id": strProp("流程 ID"), "enabled": boolProp("是否启用"),
			}, "id", "enabled"),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				id := argString(args, "id")
				enabled, ok := argBool(args, "enabled")
				if id == "" || !ok {
					return nil, errors.New("需要 id 和 enabled")
				}
				if err := s.flows.SetEnabled(ctx, id, enabled); err != nil {
					return nil, executionError(err)
				}
				return map[string]any{"id": id, "enabled": enabled}, nil
			},
		},
		{
			Name: "flows_delete", Category: "流程管理", Title: "删除流程", scope: "execute", role: "operator",
			Description: "删除流程定义；历史执行快照保留。", InputSchema: schema(map[string]any{"id": strProp("流程 ID")}, "id"),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				id := argString(args, "id")
				if id == "" {
					return nil, errors.New("缺少流程 ID")
				}
				if err := s.flows.Delete(ctx, id); err != nil {
					return nil, executionError(err)
				}
				return map[string]any{"id": id, "deleted": true}, nil
			},
		},
		{
			Name: "schedules_create", Category: "定时任务", Title: "新建定时任务", scope: "execute", role: "operator",
			Description: "创建定时任务；工具目标必须提供 host_ids，流程目标使用流程内节点主机。通知为可选项：提供 notify_channel_ids 时必须同时提供 notify_user_ids，邮件发送到所选用户个人信息中的邮箱。",
			InputSchema: scheduleSchema(true),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				var in scheduleArg
				if err := decodeObject(args, &in); err != nil {
					return nil, err
				}
				item, err := s.schedules.Create(ctx, in.toInput(), info.User.ID)
				if err != nil {
					return nil, executionError(err)
				}
				return item, nil
			},
		},
		{
			Name: "schedules_update", Category: "定时任务", Title: "更新定时任务", scope: "execute", role: "operator",
			Description: "更新定时任务配置；敏感参数留空表示沿用原值。通知渠道与通知对象必须成对配置：省略任一字段时保留原值。",
			InputSchema: scheduleSchema(false),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				id := argString(args, "id")
				if id == "" {
					return nil, errors.New("缺少定时任务 ID")
				}
				existing, err := s.schedules.Get(ctx, id)
				if err != nil {
					return nil, executionError(err)
				}
				var in scheduleArg
				if err := decodeObject(args, &in); err != nil {
					return nil, err
				}
				if _, ok := args["category"]; !ok {
					in.Category = existing.Category
				}
				if _, ok := args["params"]; !ok {
					in.Params = existing.Params
				}
				if _, ok := args["host_ids"]; !ok {
					in.HostIDs = existing.HostIDs
				}
				if in.ConcurrencyPolicy == "" {
					in.ConcurrencyPolicy = existing.ConcurrencyPolicy
				}
				if _, ok := args["notify_channel_ids"]; !ok {
					in.NotifyChannelIDs = existing.NotifyChannelIDs
				}
				if _, ok := args["notify_user_ids"]; !ok {
					in.NotifyUserIDs = existing.NotifyUserIDs
				}
				if in.NotifyEvents == "" {
					in.NotifyEvents = existing.NotifyEvents
				}
				if in.Enabled == nil {
					enabled := existing.Enabled
					in.Enabled = &enabled
				}
				item, err := s.schedules.Update(ctx, id, in.toInput())
				if err != nil {
					return nil, executionError(err)
				}
				return item, nil
			},
		},
		{
			Name: "schedules_enable", Category: "定时任务", Title: "启停定时任务", scope: "execute", role: "operator",
			Description: "启用或停用定时任务。", InputSchema: schema(map[string]any{
				"id": strProp("定时任务 ID"), "enabled": boolProp("是否启用"),
			}, "id", "enabled"),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				id := argString(args, "id")
				enabled, ok := argBool(args, "enabled")
				if id == "" || !ok {
					return nil, errors.New("需要 id 和 enabled")
				}
				if err := s.schedules.SetEnabled(ctx, id, enabled); err != nil {
					return nil, executionError(err)
				}
				return map[string]any{"id": id, "enabled": enabled}, nil
			},
		},
		{
			Name: "schedules_delete", Category: "定时任务", Title: "删除定时任务", scope: "execute", role: "operator",
			Description: "删除定时任务并移除调度。", InputSchema: schema(map[string]any{"id": strProp("定时任务 ID")}, "id"),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				id := argString(args, "id")
				if id == "" {
					return nil, errors.New("缺少定时任务 ID")
				}
				if err := s.schedules.Delete(ctx, id); err != nil {
					return nil, executionError(err)
				}
				return map[string]any{"id": id, "deleted": true}, nil
			},
		},
		{
			Name: "schedules_preview", Category: "定时任务", Title: "预览 cron", scope: "execute", role: "operator",
			Description: "预览任意 cron 表达式接下来的运行时间。", InputSchema: schema(map[string]any{
				"cron_expr": strProp("5 段 cron 表达式"), "count": intProp("数量，1-20，默认 5"),
			}, "cron_expr"),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				expr := argString(args, "cron_expr")
				if expr == "" {
					return nil, errors.New("缺少 cron_expr")
				}
				items, err := s.schedules.Preview(expr, argInt(args, "count", 5))
				if err != nil {
					return nil, executionError(err)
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
	}
}

func decodeObject(args map[string]any, out any) error {
	b, err := json.Marshal(args)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, out); err != nil {
		return fmt.Errorf("参数格式不正确: %w", err)
	}
	return nil
}

type hostArg struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Address      string   `json:"address"`
	Port         int      `json:"port"`
	GroupID      string   `json:"group_id"`
	CredentialID string   `json:"credential_id"`
	Enabled      *bool    `json:"enabled"`
	Note         string   `json:"note"`
	Tags         []string `json:"tags"`
}

func (in hostArg) toInput() host.Input {
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	return host.Input{
		Name: in.Name, Address: in.Address, Port: in.Port, GroupID: in.GroupID,
		CredentialID: in.CredentialID, Enabled: enabled, Note: in.Note, Tags: in.Tags,
	}
}

type toolArg struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	Category    string         `json:"category"`
	Description string         `json:"description"`
	Type        string         `json:"type"`
	Interpreter string         `json:"interpreter"`
	Content     string         `json:"content"`
	Params      []tool.Param   `json:"params"`
	HostParam   tool.HostParam `json:"host_param"`
	TimeoutSec  int            `json:"timeout_sec"`
	Sudo        bool           `json:"sudo"`
	ChangeNote  string         `json:"change_note"`
	VersionNo   int            `json:"version_no"`
}

func (in toolArg) toInput() tool.Input {
	return tool.Input{
		Name: in.Name, Category: in.Category, Description: in.Description,
		Type: in.Type, Interpreter: in.Interpreter, Content: in.Content,
		Params: in.Params, HostParam: in.HostParam, TimeoutSec: in.TimeoutSec,
		Sudo: in.Sudo, ChangeNote: in.ChangeNote, VersionNo: in.VersionNo,
	}
}

func toolSchema(create bool) map[string]any {
	props := map[string]any{
		"name": strProp("工具名称"), "category": strProp("分类，如 运维/巡检"),
		"description": strProp("描述"), "type": enumProp("脚本类型", "shell", "python"),
		"interpreter": strProp("解释器，必须是单个可执行文件名或绝对路径；留空按类型默认"), "content": strProp("脚本内容"),
		"params":      objectArrayProp("参数定义数组，最多 50 个；type 支持 string/int/bool/select/multiline，multiline 可设 rows（1-20，默认 3）；敏感参数不能有默认值，元素字段同工具参数模型"),
		"host_param":  objectProp("执行主机默认值，如 {\"default_host_ids\":[\"id\"]}"),
		"timeout_sec": intProp("默认超时秒数"), "sudo": boolProp("是否 sudo -n 执行"),
		"change_note": strProp("变更说明"),
	}
	if create {
		return schema(props, "name", "type", "content")
	}
	props["id"] = strProp("工具 ID")
	props["version_no"] = intProp("新版本号，可选；必须大于当前版本，留空自动递增")
	return schema(props, "id", "name", "type", "content")
}

type flowNodeArg struct {
	ID            string                  `json:"id"`
	Type          string                  `json:"type"`
	Name          string                  `json:"name"`
	ToolID        string                  `json:"tool_id"`
	Mapping       map[string]flow.Mapping `json:"mapping"`
	TimeoutSec    int                     `json:"timeout_sec"`
	RetryCount    int                     `json:"retry_count"`
	RetryDelaySec int                     `json:"retry_delay_sec"`
	JoinMode      string                  `json:"join_mode"`
	X             float64                 `json:"x"`
	Y             float64                 `json:"y"`
}

type flowEdgeArg struct {
	From      string `json:"from"`
	To        string `json:"to"`
	Condition string `json:"condition"`
	Value     string `json:"value"`
}

type flowArg struct {
	ID             string        `json:"id"`
	Name           string        `json:"name"`
	Category       string        `json:"category"`
	Description    string        `json:"description"`
	MaxDurationSec int           `json:"max_duration_sec"`
	Layout         string        `json:"layout"`
	Nodes          []flowNodeArg `json:"nodes"`
	Edges          []flowEdgeArg `json:"edges"`
}

func (in flowArg) toInput() flow.Input {
	out := flow.Input{Name: in.Name, Category: in.Category, Description: in.Description, MaxDurationSec: in.MaxDurationSec}
	for _, n := range in.Nodes {
		out.Nodes = append(out.Nodes, flow.NodeInput{
			ID: n.ID, Type: n.Type, Name: n.Name, ToolID: n.ToolID, Mapping: n.Mapping,
			TimeoutSec: n.TimeoutSec, RetryCount: n.RetryCount, RetryDelaySec: n.RetryDelaySec,
			JoinMode: n.JoinMode, X: n.X, Y: n.Y,
		})
	}
	for _, e := range in.Edges {
		out.Edges = append(out.Edges, flow.EdgeInput{From: e.From, To: e.To, Condition: e.Condition, Value: e.Value})
	}
	return out
}

func numberProp(description string) map[string]any {
	return map[string]any{"type": "number", "description": description}
}

func mappingSchema() map[string]any {
	return map[string]any{
		"oneOf": []any{
			schema(map[string]any{
				"source": enumProp("来源：固定值", "literal"),
				"value":  strProp("固定值"),
			}, "source"),
			schema(map[string]any{
				"source":      enumProp("来源：执行时输入", "input"),
				"input_name":  strProp("流程输入名，全局唯一；不要把同一个 input_name 绑定到多个节点"),
				"input_label": strProp("流程输入显示标题，可选；同一流程内必须唯一"),
			}, "source", "input_name"),
			schema(map[string]any{
				"source":      enumProp("来源：引用上游节点输出参数", "node"),
				"ref_node_id": strProp("上游节点 ID"),
				"ref_param":   strProp("上游节点的参数名"),
			}, "source", "ref_node_id", "ref_param"),
		},
	}
}

func flowNodeSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"id":              strProp("节点 ID，start 节点必须使用 start"),
			"type":            enumProp("节点类型", "start", "tool", "gateway"),
			"name":            strProp("节点名称；gateway 必填"),
			"tool_id":         strProp("tool 节点的工具 ID；start/gateway 必须为空"),
			"mapping":         map[string]any{"type": "object", "description": "工具参数名到参数来源的映射，每个参数只能声明一次", "additionalProperties": mappingSchema()},
			"timeout_sec":     intProp("工具节点超时秒数，默认使用工具设置"),
			"retry_count":     intProp("失败重试次数"),
			"retry_delay_sec": intProp("重试间隔秒数"),
			"join_mode":       enumProp("合流模式：any 任一入边满足即执行，all 所有入边都满足才执行", "any", "all"),
			"x":               numberProp("画布横坐标"),
			"y":               numberProp("画布纵坐标"),
		},
		"required":             []string{"id", "type"},
		"additionalProperties": false,
	}
}

func flowEdgeSchema() map[string]any {
	return schema(map[string]any{
		"from":      strProp("起点节点 ID"),
		"to":        strProp("终点节点 ID"),
		"condition": enumProp("触发条件，默认 always", "always", "success", "failure", "output_contains", "output_not_contains"),
		"value":     strProp("output_contains/output_not_contains 的匹配文本"),
	}, "from", "to")
}

func flowSchema(create bool) map[string]any {
	props := map[string]any{
		"name": strProp("流程名称"), "category": strProp("分类"),
		"description": strProp("描述"), "max_duration_sec": intProp("最大执行时长，默认 3600"),
		"layout": enumProp("节点坐标：manual 使用传入的 x/y；auto 按 DAG 层级自动排布", "manual", "auto"),
		"nodes":  map[string]any{"type": "array", "description": "流程节点数组，包含 start、tool，可选 gateway", "items": flowNodeSchema()},
		"edges":  map[string]any{"type": "array", "description": "连线数组", "items": flowEdgeSchema()},
	}
	if create {
		return schema(props, "name", "nodes", "edges")
	}
	props["id"] = strProp("流程 ID")
	return schema(props, "id", "name", "nodes", "edges")
}

type scheduleArg struct {
	ID                string            `json:"id"`
	Name              string            `json:"name"`
	Category          string            `json:"category"`
	TargetKind        string            `json:"target_kind"`
	TargetRefID       string            `json:"target_ref_id"`
	Params            map[string]string `json:"params"`
	HostIDs           []string          `json:"host_ids"`
	CronExpr          string            `json:"cron_expr"`
	ConcurrencyPolicy string            `json:"concurrency_policy"`
	NotifyChannelIDs  []string          `json:"notify_channel_ids"`
	NotifyUserIDs     []string          `json:"notify_user_ids"`
	NotifyEvents      string            `json:"notify_events"`
	Enabled           *bool             `json:"enabled"`
}

func (in scheduleArg) toInput() schedule.Input {
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	return schedule.Input{
		Name: in.Name, Category: in.Category, TargetKind: in.TargetKind, TargetRefID: in.TargetRefID,
		Params: in.Params, HostIDs: in.HostIDs, CronExpr: in.CronExpr,
		ConcurrencyPolicy: in.ConcurrencyPolicy, NotifyChannelIDs: in.NotifyChannelIDs,
		NotifyUserIDs: in.NotifyUserIDs, NotifyEvents: in.NotifyEvents, Enabled: enabled,
	}
}

func scheduleSchema(create bool) map[string]any {
	props := map[string]any{
		"name": strProp("任务名称"), "category": strProp("分类"),
		"target_kind":        enumProp("执行对象类型", "tool", "flow"),
		"target_ref_id":      strProp("工具或流程 ID"),
		"params":             stringMapProp("执行参数，敏感参数留空表示沿用原值"),
		"host_ids":           arrayStringProp("工具目标的主机 ID 列表；流程目标可省略"),
		"cron_expr":          strProp("5 段 cron 表达式"),
		"concurrency_policy": enumProp("并发策略", "skip", "queue"),
		"notify_channel_ids": arrayStringProp("通知渠道 ID 数组；配置后必须同时提供 notify_user_ids"),
		"notify_user_ids":    arrayStringProp("通知对象用户 ID 数组，来自 notify_recipients_list；邮件发送到各用户个人邮箱"),
		"notify_events":      enumProp("通知时机", "failure", "always"),
		"enabled":            boolProp("是否启用，默认 true"),
	}
	if create {
		return schema(props, "name", "target_kind", "target_ref_id", "cron_expr")
	}
	props["id"] = strProp("定时任务 ID")
	return schema(props, "id", "name", "target_kind", "target_ref_id", "cron_expr")
}

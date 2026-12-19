package mcp

import (
	"context"
	"errors"
	"fmt"

	"github.com/Hopetree/spool/internal/envars"
)

// envarsArg mirrors the platform environment variable input.
type envarsArg struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Value       string `json:"value"`
	Description string `json:"description"`
	Sensitive   bool   `json:"sensitive"`
}

func (in envarsArg) toInput() envars.Input {
	return envars.Input{
		Name: in.Name, Value: in.Value, Description: in.Description, Sensitive: in.Sensitive,
	}
}

// rawStringArg keeps surrounding whitespace, which environment values may use.
func rawStringArg(args map[string]any, key string) string {
	v, ok := args[key]
	if !ok || v == nil {
		return ""
	}
	s, _ := v.(string)
	return s
}

func envarError(err error) error {
	var ve *envars.ValidationError
	switch {
	case errors.As(err, &ve):
		return errors.New(ve.Message)
	case errors.Is(err, envars.ErrNotFound):
		return errors.New("环境变量不存在")
	default:
		return err
	}
}

func (s *Service) findEnvar(ctx context.Context, id, name string) (*envars.EnvVar, error) {
	if id == "" && name == "" {
		return nil, errors.New("需要 id 或 name")
	}
	items, err := s.envars.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("查询环境变量失败: %w", err)
	}
	for i := range items {
		if id != "" && items[i].ID == id {
			return &items[i], nil
		}
		if id == "" && items[i].Name == name {
			return &items[i], nil
		}
	}
	return nil, fmt.Errorf("环境变量不存在: %w", envars.ErrNotFound)
}

func (s *Service) envarToolDefs() []toolDefinition {
	return []toolDefinition{
		{
			Name: "envars_list", Category: "系统管理", Title: "环境变量列表", scope: "read", role: "viewer",
			Description: "查询平台环境变量的名称、说明、敏感标记、更新人和更新时间；非敏感值直接返回，敏感值不返回明文。工具执行、流程工具节点和临时命令都会自动注入 SP_ 环境变量，工具/流程显式同名参数优先。",
			InputSchema: schema(map[string]any{}),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				items, err := s.envars.List(ctx)
				if err != nil {
					return nil, fmt.Errorf("查询环境变量失败: %w", err)
				}
				return map[string]any{"items": items, "total": len(items)}, nil
			},
		},
		{
			Name: "envars_get", Category: "系统管理", Title: "环境变量详情", scope: "read", role: "viewer",
			Description: "按 ID 或变量名查询单个平台环境变量；非敏感值返回明文，敏感值不返回。",
			InputSchema: schema(map[string]any{
				"id":   strProp("环境变量 ID"),
				"name": strProp("环境变量名，如 SP_APP_URL"),
			}),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				id := argString(args, "id")
				name := argString(args, "name")
				item, err := s.findEnvar(ctx, id, name)
				if err != nil {
					return nil, err
				}
				return item, nil
			},
		},
		{
			Name: "envars_create", Category: "系统管理", Title: "新增环境变量", scope: "admin", role: "admin",
			Description: "新增平台环境变量（仅管理员）。变量名必须使用 SP_ 前缀且只含大写字母和下划线；值写入后加密保存。",
			InputSchema: schema(map[string]any{
				"name":        strProp("变量名，必须使用 SP_ 前缀且只含大写字母和下划线，如 SP_APP_URL"),
				"value":       strProp("变量值；保存后加密，敏感值不会在后续查询中返回"),
				"description": strProp("说明，最多 200 字"),
				"sensitive":   boolProp("是否敏感，默认 false；敏感值不会通过 MCP 返回明文"),
			}, "name", "value"),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				item, err := s.envars.Create(ctx, envars.Input{
					Name:        argString(args, "name"),
					Value:       rawStringArg(args, "value"),
					Description: argString(args, "description"),
					Sensitive:   boolArg(args, "sensitive"),
				}, info.User.ID)
				if err != nil {
					return nil, envarError(err)
				}
				return item, nil
			},
		},
		{
			Name: "envars_update", Category: "系统管理", Title: "编辑环境变量", scope: "admin", role: "admin",
			Description: "更新平台环境变量（仅管理员）。变量名创建后不可修改；value 留空表示保持原值；省略的字段保留原值。",
			InputSchema: schema(map[string]any{
				"id":          strProp("环境变量 ID，来自 envars_list"),
				"value":       strProp("新变量值；留空保持原值，保存后加密"),
				"description": strProp("新说明；省略保留原说明，传空字符串表示清空"),
				"sensitive":   boolProp("新的敏感标记；省略保留原设置"),
			}, "id"),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				id := argString(args, "id")
				if id == "" {
					return nil, errors.New("缺少环境变量 ID")
				}
				existing, err := s.findEnvar(ctx, id, "")
				if err != nil {
					return nil, err
				}
				in := envars.Input{
					Name: existing.Name, Value: rawStringArg(args, "value"),
					Description: existing.Description, Sensitive: existing.Sensitive,
				}
				if _, ok := args["description"]; ok {
					in.Description = argString(args, "description")
				}
				if v, ok := argBool(args, "sensitive"); ok {
					in.Sensitive = v
				}
				item, err := s.envars.Update(ctx, id, in, info.User.ID)
				if err != nil {
					return nil, envarError(err)
				}
				return item, nil
			},
		},
		{
			Name: "envars_delete", Category: "系统管理", Title: "删除环境变量", scope: "admin", role: "admin",
			Description: "删除平台环境变量（仅管理员）。删除不影响历史执行快照，但后续执行不再注入该变量。",
			InputSchema: schema(map[string]any{"id": strProp("环境变量 ID，来自 envars_list")}, "id"),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				id := argString(args, "id")
				if id == "" {
					return nil, errors.New("缺少环境变量 ID")
				}
				if err := s.envars.Delete(ctx, id); err != nil {
					return nil, envarError(err)
				}
				return map[string]any{"id": id, "deleted": true}, nil
			},
		},
		{
			Name: "envars_import", Category: "系统管理", Title: "批量导入环境变量", scope: "admin", role: "admin",
			Description: "按 JSON 行批量创建平台环境变量（仅管理员）；逐行返回成功和失败结果，单行失败不影响其他行。",
			InputSchema: schema(map[string]any{
				"rows": objectArrayProp("环境变量行数组，每项字段同 envars_create：name、value 必填，可选 description、sensitive"),
			}, "rows"),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				var rows []envarsArg
				if err := decodeArg(args, "rows", &rows); err != nil {
					return nil, err
				}
				if len(rows) == 0 {
					return nil, errors.New("rows 不能为空")
				}
				if len(rows) > 500 {
					return nil, errors.New("单次最多导入 500 个环境变量")
				}
				created := make([]envars.EnvVar, 0, len(rows))
				failures := make([]map[string]any, 0)
				for i, row := range rows {
					item, err := s.envars.Create(ctx, row.toInput(), info.User.ID)
					if err != nil {
						failures = append(failures, map[string]any{
							"row": i + 1, "name": row.Name, "error": envarError(err).Error(),
						})
						continue
					}
					created = append(created, *item)
				}
				return map[string]any{
					"created": created, "created_count": len(created),
					"failures": failures, "failed_count": len(failures),
				}, nil
			},
		},
	}
}

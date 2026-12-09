package mcp

import (
	"context"
	"errors"
	"fmt"

	"github.com/Hopetree/spool/internal/notify"
)

type notifyChannelArg struct {
	ID      string             `json:"id"`
	Name    string             `json:"name"`
	Type    string             `json:"type"`
	Secret  string             `json:"secret"`
	Email   notify.EmailConfig `json:"email"`
	Enabled *bool              `json:"enabled"`
}

func (in notifyChannelArg) toInput() notify.Input {
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	return notify.Input{
		Name: in.Name, Type: in.Type, Secret: in.Secret,
		Email: in.Email, Enabled: enabled,
	}
}

func notifyChannelView(ch notify.Channel) map[string]any {
	return map[string]any{
		"id": ch.ID, "name": ch.Name, "type": ch.Type,
		"enabled": ch.Enabled, "has_secret": ch.HasSecret,
	}
}

func notifyError(err error) error {
	var ve *notify.ValidationError
	switch {
	case errors.As(err, &ve):
		return errors.New(ve.Message)
	case errors.Is(err, notify.ErrNotFound):
		return errors.New("通知渠道不存在")
	default:
		return err
	}
}

func emailChannelSchema() map[string]any {
	return schema(map[string]any{
		"host":      strProp("SMTP 服务器"),
		"port":      intProp("SMTP 端口；省略时按加密方式取 465/587/25"),
		"username":  strProp("SMTP 用户名；留空表示服务器不需要认证"),
		"from":      strProp("发件人邮箱"),
		"from_name": strProp("发件人名称"),
		"tls":       enumProp("加密方式", "ssl", "starttls", "none"),
	}, "host", "from")
}

func (s *Service) notifyToolDefs() []toolDefinition {
	return []toolDefinition{
		{
			Name: "notify_channels_list", Category: "通知渠道", Title: "通知渠道列表", scope: "read", role: "viewer",
			Description: "查询通知渠道元数据。返回：渠道 id、名称、类型（email）、启用状态、是否有 SMTP 密码；不返回 SMTP 地址或密码。通知对象是用户，不在渠道里配置。",
			InputSchema: schema(map[string]any{}),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				channels, err := s.notifier.List(ctx)
				if err != nil {
					return nil, fmt.Errorf("查询通知渠道失败: %w", err)
				}
				items := make([]map[string]any, 0, len(channels))
				for _, ch := range channels {
					items = append(items, notifyChannelView(ch))
				}
				return map[string]any{"items": items, "total": len(items)}, nil
			},
		},
		{
			Name: "notify_recipients_list", Category: "通知渠道", Title: "通知对象列表", scope: "read", role: "viewer",
			Description: "查询可选的定时任务通知对象（平台用户）。返回：用户 id、用户名、显示名、启用状态、是否已配置接收邮箱；不返回邮箱地址。下一步：把用户 id 放入 schedules_create/schedules_update 的 notify_user_ids。",
			InputSchema: schema(map[string]any{}),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				users, err := s.auth.ListNotifyRecipients(ctx)
				if err != nil {
					return nil, fmt.Errorf("查询通知对象失败: %w", err)
				}
				return map[string]any{"items": users, "total": len(users)}, nil
			},
		},
		{
			Name: "notify_channels_get", Category: "通知渠道", Title: "通知渠道详情", scope: "read", role: "viewer",
			Description: "按 ID 查询通知渠道元数据；不返回 SMTP 地址或密码。",
			InputSchema: schema(map[string]any{"id": strProp("通知渠道 ID")}, "id"),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				id := argString(args, "id")
				if id == "" {
					return nil, errors.New("缺少通知渠道 ID")
				}
				ch, err := s.notifier.Get(ctx, id)
				if err != nil {
					return nil, notifyError(err)
				}
				return notifyChannelView(*ch), nil
			},
		},
		{
			Name: "notify_channels_create", Category: "通知渠道", Title: "新增通知渠道", scope: "admin", role: "admin",
			Description: "新增邮件通知渠道（仅管理员）。只需配置 SMTP；收件人由定时任务选择用户后读取其个人邮箱，不在渠道中配置。secret 为 SMTP 密码，只写入，不会在响应中返回。",
			InputSchema: schema(map[string]any{
				"name":    strProp("渠道名称，平台内唯一"),
				"type":    enumProp("渠道类型，目前仅支持 email", "email"),
				"enabled": boolProp("是否启用，默认 true"),
				"secret":  strProp("SMTP 密码或授权码；只写入，不返回"),
				"email":   emailChannelSchema(),
			}, "name", "email"),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				var in notifyChannelArg
				if err := decodeObject(args, &in); err != nil {
					return nil, err
				}
				ch, err := s.notifier.Create(ctx, in.toInput())
				if err != nil {
					return nil, notifyError(err)
				}
				return notifyChannelView(*ch), nil
			},
		},
		{
			Name: "notify_channels_update", Category: "通知渠道", Title: "编辑通知渠道", scope: "admin", role: "admin",
			Description: "更新邮件通知渠道（仅管理员）。省略的字段保留原值；secret 留空表示不修改 SMTP 密码。",
			InputSchema: schema(map[string]any{
				"id":      strProp("通知渠道 ID"),
				"name":    strProp("新名称；省略保留原值"),
				"type":    enumProp("渠道类型，目前仅支持 email", "email"),
				"enabled": boolProp("是否启用；省略保留原值"),
				"secret":  strProp("新 SMTP 密码；留空保持原值"),
				"email":   emailChannelSchema(),
			}, "id"),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				id := argString(args, "id")
				if id == "" {
					return nil, errors.New("缺少通知渠道 ID")
				}
				existing, err := s.notifier.Get(ctx, id)
				if err != nil {
					return nil, notifyError(err)
				}
				in := notify.Input{
					Name: existing.Name, Type: existing.Type,
					Enabled: existing.Enabled,
				}
				if existing.Email != nil {
					in.Email = *existing.Email
				}
				if _, ok := args["name"]; ok {
					in.Name = argString(args, "name")
				}
				if _, ok := args["type"]; ok {
					in.Type = argString(args, "type")
				}
				if _, ok := args["secret"]; ok {
					in.Secret = rawStringArg(args, "secret")
				}
				if value, ok := argBool(args, "enabled"); ok {
					in.Enabled = value
				}
				if _, ok := args["email"]; ok {
					if err := decodeArg(args, "email", &in.Email); err != nil {
						return nil, err
					}
				}
				ch, err := s.notifier.Update(ctx, id, in)
				if err != nil {
					return nil, notifyError(err)
				}
				return notifyChannelView(*ch), nil
			},
		},
		{
			Name: "notify_channels_delete", Category: "通知渠道", Title: "删除通知渠道", scope: "admin", role: "admin",
			Description: "删除通知渠道（仅管理员）。删除后引用该渠道的定时任务不会再收到通知。",
			InputSchema: schema(map[string]any{"id": strProp("通知渠道 ID")}, "id"),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				id := argString(args, "id")
				if id == "" {
					return nil, errors.New("缺少通知渠道 ID")
				}
				if err := s.notifier.Delete(ctx, id); err != nil {
					return nil, notifyError(err)
				}
				return map[string]any{"id": id, "deleted": true}, nil
			},
		},
		{
			Name: "notify_channels_test", Category: "通知渠道", Title: "测试通知渠道", scope: "admin", role: "admin",
			Description: "向指定通知渠道发送一条测试邮件（仅管理员）。必须传入 user_id：测试邮件会发送到该用户个人资料中配置的邮箱；用户未启用或未配置邮箱时失败。",
			InputSchema: schema(map[string]any{
				"id":      strProp("通知渠道 ID"),
				"user_id": strProp("测试接收用户 ID，来自 notify_recipients_list"),
			}, "id", "user_id"),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				id := argString(args, "id")
				userID := argString(args, "user_id")
				if id == "" || userID == "" {
					return nil, errors.New("需要 id 和 user_id")
				}
				response, err := s.notifier.Test(ctx, id, userID)
				if err != nil {
					return nil, notifyError(err)
				}
				return map[string]any{"ok": true, "user_id": userID, "response": response}, nil
			},
		},
	}
}

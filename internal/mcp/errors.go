package mcp

import (
	"errors"
	"strings"

	"github.com/Hopetree/spool/internal/credential"
	"github.com/Hopetree/spool/internal/envars"
	"github.com/Hopetree/spool/internal/exec"
	"github.com/Hopetree/spool/internal/flow"
	"github.com/Hopetree/spool/internal/host"
	"github.com/Hopetree/spool/internal/schedule"
	"github.com/Hopetree/spool/internal/sshx"
	"github.com/Hopetree/spool/internal/tool"
)

// errorInfo is the machine-readable error payload returned by tools/call.
type errorInfo struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Hint    string         `json:"hint,omitempty"`
	Details map[string]any `json:"details,omitempty"`
}

func classifyToolError(err error) errorInfo {
	info := errorInfo{Code: "error", Message: "操作失败，请稍后重试"}

	var fe *flow.ValidationError
	var te *tool.ValidationError
	var ee *envars.ValidationError
	var he *host.ValidationError
	var ce *credential.ValidationError
	var se *schedule.ValidationError
	var mve *ValidationError
	var ke *sshx.HostKeyError
	switch {
	case errors.As(err, &ke):
		info.Code = "host_key_mismatch"
		info.Message = "主机指纹未知或已变化，请确认后更新指纹"
		info.Details = map[string]any{
			"expected": ke.Expected, "actual": ke.Actual,
			"key_type": ke.KeyType, "changed": ke.Changed,
		}
	case errors.As(err, &fe), errors.As(err, &te), errors.As(err, &ee),
		errors.As(err, &he), errors.As(err, &ce), errors.As(err, &se), errors.As(err, &mve):
		info.Code = "validation_error"
	case errors.Is(err, tool.ErrNotFound), errors.Is(err, flow.ErrNotFound),
		errors.Is(err, host.ErrNotFound), errors.Is(err, credential.ErrNotFound),
		errors.Is(err, schedule.ErrNotFound), errors.Is(err, envars.ErrNotFound),
		errors.Is(err, exec.ErrNotFound), errors.Is(err, ErrFeedbackNotFound):
		info.Code = "not_found"
	case errors.Is(err, tool.ErrHasHistory), errors.Is(err, tool.ErrCurrentVersion),
		errors.Is(err, tool.ErrVersionHasHistory):
		info.Code = "conflict"
	}
	if info.Code != "error" && info.Code != "host_key_mismatch" {
		info.Message = err.Error()
	}
	if info.Code == "host_key_mismatch" {
		info.Message += "（actual=" + ke.Actual + ", key_type=" + ke.KeyType + "）"
	}
	info.Hint = toolErrorHint(err)
	return info
}

func toolErrorHint(err error) string {
	var ke *sshx.HostKeyError
	switch {
	case errors.As(err, &ke):
		return "确认 actual 指纹来自可信主机后，调用 hosts_fingerprint_update 更新指纹，再重新测试。"
	case errors.Is(err, tool.ErrHasHistory):
		return "有引用或执行历史的工具不能删除，只能停用；先用 tools_references 检查引用。执行历史默认保留 90 天并自动清理，到期且无引用后可删除；MCP 不提供强制清理历史。"
	case errors.Is(err, tool.ErrCurrentVersion):
		return "当前版本不可删除，只能删除非当前版本。"
	case errors.Is(err, tool.ErrVersionHasHistory):
		return "该版本已有执行历史，不能删除；如只需替换内容，请保存新版本。"
	case errors.Is(err, schedule.ErrNotFound):
		return "先用 schedules_list 获取任务 ID。"
	case errors.Is(err, flow.ErrNotFound):
		return "先用 flows_list 获取流程 ID。"
	case errors.Is(err, tool.ErrNotFound):
		return "先用 tools_list 获取工具 ID。"
	case errors.Is(err, ErrFeedbackNotFound):
		return "先用 mcp_feedback_list 获取反馈 ID。"
	}

	message := err.Error()
	switch {
	case strings.Contains(message, "只有执行失败的流程可以重试"):
		return "executions_retry 仅用于 kind=flow 且 status=failed/partial 的执行；普通工具或完整重跑请用 executions_rerun。"
	case strings.Contains(message, "没有可重试的失败节点"):
		return "该执行没有 failed 状态的步骤；先用 executions_get 查看 step_runs 确认失败位置。"
	case strings.Contains(message, "最新版本"):
		return "重试会使用工具当前版本；请先用 tools_get 查看新版本参数，修正工具版本或流程配置后再重试。"
	case strings.Contains(message, "流程输入名"):
		return "同一个 input_name 只能绑定一次；复用上游节点的值请改用 source:\"node\" 引用上游参数。"
	case strings.Contains(message, "流程输入显示标题"):
		return "input_label 需要在流程内唯一；可留空以使用工具参数的显示名。"
	case strings.Contains(message, "敏感参数") && strings.Contains(message, "默认值"):
		return "敏感参数不能设置默认值；请清空 default 后重试，运行时通过 params 传入具体值。"
	case strings.Contains(message, "取消敏感标记"):
		return "只有管理员可以取消敏感标记；操作员请保留 sensitive=true，或联系管理员处理。"
	case strings.Contains(message, "参数名"):
		return "工具参数名必须是合法环境变量名，且不能以 SP_ 或 SPOOL_ 开头。"
	case strings.Contains(message, "通知对象"):
		return "通知配置需要同时提供 notify_channel_ids 和 notify_user_ids；渠道来自 notify_channels_list，用户来自 notify_recipients_list，邮件发送到用户个人邮箱。"
	case strings.Contains(message, "通知渠道"):
		return "通知渠道 ID 来自 notify_channels_list；如果不再需要通知，请同时清空 notify_channel_ids 和 notify_user_ids。"
	case strings.Contains(message, "cron"):
		return "cron 使用 5 段格式，并按服务器 SPOOL_TIMEZONE 解释。"
	}
	return ""
}

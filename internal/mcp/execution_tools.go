package mcp

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Hopetree/spool/internal/credential"
	"github.com/Hopetree/spool/internal/exec"
	"github.com/Hopetree/spool/internal/flow"
	"github.com/Hopetree/spool/internal/host"
	"github.com/Hopetree/spool/internal/runner"
	"github.com/Hopetree/spool/internal/schedule"
	"github.com/Hopetree/spool/internal/tool"
)

func arrayStringProp(description string) map[string]any {
	return map[string]any{
		"type": "array", "description": description,
		"items": map[string]any{"type": "string"},
	}
}

func stringMapProp(description string) map[string]any {
	return map[string]any{
		"type": "object", "description": description,
		"additionalProperties": map[string]any{"type": "string"},
	}
}

func (s *Service) executionToolDefs() []toolDefinition {
	return []toolDefinition{
		{
			Name: "hosts_test", Category: "主机与凭据", Title: "主机连通性测试", scope: "admin", role: "admin",
			Description: "测试主机 SSH 连通性并刷新环境能力探测结果。",
			InputSchema: schema(map[string]any{"id": strProp("主机 ID")}, "id"),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				id := argString(args, "id")
				if id == "" {
					return nil, errors.New("缺少主机 ID")
				}
				result, err := s.hosts.Test(ctx, id)
				if err != nil {
					return nil, err
				}
				return result, nil
			},
		},
		{
			Name: "tools_run", Category: "工具管理", Title: "执行工具", scope: "execute", role: "operator",
			Description: "在指定主机上执行工具当前版本，返回 execution_id；省略 host_ids 时使用工具默认主机。敏感参数通过 params 传入并由服务端加密保存，审计不记录参数内容。",
			InputSchema: schema(map[string]any{
				"tool_id":         strProp("工具 ID"),
				"host_ids":        arrayStringProp("目标主机 ID 列表；省略时使用工具默认主机"),
				"params":          stringMapProp("工具参数；敏感参数会加密保存，不写入审计"),
				"idempotency_key": strProp("幂等键，可选；同一 Token 重复提交返回第一次的 execution_id"),
			}, "tool_id"),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				toolID := argString(args, "tool_id")
				if toolID == "" {
					return nil, errors.New("缺少工具 ID")
				}
				hostIDs := argStrings(args, "host_ids")
				if len(hostIDs) == 0 {
					detail, err := s.tools.Get(ctx, toolID)
					if err != nil {
						return nil, executionError(err)
					}
					hostIDs = detail.HostParam.DefaultHostIDs
					if len(hostIDs) == 0 {
						return nil, errors.New("未指定 host_ids，且工具没有默认执行主机")
					}
				}
				ex, replayed, err := s.runIdempotent(ctx, info, argString(args, "idempotency_key"), func() (*exec.Execution, error) {
					return s.runner.Submit(ctx, runner.SubmitRequest{
						Kind: "tool", RefID: toolID, HostIDs: hostIDs,
						Params: argStringMap(args, "params"), ActorID: info.User.ID,
					})
				})
				if err != nil {
					return nil, executionError(err)
				}
				return executionOutcome(ex, replayed), nil
			},
		},
		{
			Name: "flows_run", Category: "流程管理", Title: "执行流程", scope: "execute", role: "operator",
			Description: "执行流程，节点执行主机按流程内配置解析；返回 execution_id，可用 executions_wait 等待结果。敏感输入通过 params 传入并由服务端加密保存，审计不记录输入内容。",
			InputSchema: schema(map[string]any{
				"flow_id":         strProp("流程 ID"),
				"params":          stringMapProp("流程执行输入；敏感输入会加密保存，不写入审计"),
				"idempotency_key": strProp("幂等键，可选；同一 Token 重复提交返回第一次的 execution_id"),
			}, "flow_id"),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				flowID := argString(args, "flow_id")
				if flowID == "" {
					return nil, errors.New("缺少流程 ID")
				}
				ex, replayed, err := s.runIdempotent(ctx, info, argString(args, "idempotency_key"), func() (*exec.Execution, error) {
					return s.runner.Submit(ctx, runner.SubmitRequest{
						Kind: "flow", RefID: flowID,
						Params: argStringMap(args, "params"), ActorID: info.User.ID,
					})
				})
				if err != nil {
					return nil, executionError(err)
				}
				return executionOutcome(ex, replayed), nil
			},
		},
		{
			Name: "adhoc_run", Category: "执行管理", Title: "临时命令", scope: "execute", role: "operator",
			Description: "在指定主机上执行一段 shell 命令，返回 execution_id；命令内容会写入执行记录，执行时自动注入平台 SP_ 环境变量。",
			InputSchema: schema(map[string]any{
				"command":         strProp("shell 命令"),
				"host_ids":        arrayStringProp("目标主机 ID 列表"),
				"timeout_sec":     intProp("超时秒数，默认 300，最大 86400"),
				"sudo":            boolProp("是否使用 sudo -n 执行"),
				"idempotency_key": strProp("幂等键，可选；同一 Token 重复提交返回第一次的 execution_id"),
			}, "command", "host_ids"),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				command := argString(args, "command")
				hostIDs := argStrings(args, "host_ids")
				if command == "" || len(hostIDs) == 0 {
					return nil, errors.New("command 和 host_ids 不能为空")
				}
				ex, replayed, err := s.runIdempotent(ctx, info, argString(args, "idempotency_key"), func() (*exec.Execution, error) {
					return s.runner.Submit(ctx, runner.SubmitRequest{
						Kind: "adhoc", Command: command, HostIDs: hostIDs,
						TimeoutSec: argInt(args, "timeout_sec", 300), Sudo: boolArg(args, "sudo"),
						ActorID: info.User.ID,
					})
				})
				if err != nil {
					return nil, executionError(err)
				}
				return executionOutcome(ex, replayed), nil
			},
		},
		{
			Name: "executions_cancel", Category: "执行管理", Title: "取消执行", scope: "execute", role: "operator",
			Description: "取消整个执行，或只取消一台主机的执行。取消是异步的，可用 executions_wait 等待终态。",
			InputSchema: schema(map[string]any{
				"execution_id": strProp("执行 ID（推荐；与 id 等价，二选一）"),
				"id":           strProp("执行 ID 的旧参数名（与 execution_id 等价，兼容保留）"),
				"host_run_id":  strProp("可选：只取消该主机执行"),
			}),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				execID := executionIDArg(args)
				if execID == "" {
					return nil, errors.New("缺少执行 ID（请传 execution_id 或 id）")
				}
				hostRunID := argString(args, "host_run_id")
				if hostRunID != "" {
					var n int
					if err := s.db.GetContext(ctx, &n, `SELECT count(*) FROM host_runs WHERE id = ? AND execution_id = ?`,
						hostRunID, execID); err != nil {
						return nil, fmt.Errorf("查询主机执行失败: %w", err)
					}
					if n == 0 {
						return nil, errors.New("主机执行记录不存在或不属于该执行")
					}
					if err := s.engine.CancelHostRun(ctx, hostRunID); err != nil {
						return nil, executionError(err)
					}
					return map[string]any{"id": execID, "execution_id": execID, "host_run_id": hostRunID, "status": "cancel_requested"}, nil
				}
				if err := s.engine.Cancel(ctx, execID); err != nil {
					return nil, executionError(err)
				}
				return map[string]any{"id": execID, "execution_id": execID, "status": "cancel_requested"}, nil
			},
		},
		{
			Name: "executions_rerun", Category: "执行管理", Title: "重跑执行", scope: "execute", role: "operator",
			Description: "按历史执行的目标主机与参数重新提交执行（工具/流程使用当前版本）。",
			InputSchema: schema(map[string]any{
				"execution_id":    strProp("原执行 ID（推荐；与 id 等价，二选一）"),
				"id":              strProp("原执行 ID 的旧参数名（与 execution_id 等价，兼容保留）"),
				"idempotency_key": strProp("幂等键，可选；同一 Token 重复提交返回第一次的 execution_id"),
			}),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				execID := executionIDArg(args)
				if execID == "" {
					return nil, errors.New("缺少执行 ID（请传 execution_id 或 id）")
				}
				ex, replayed, err := s.runIdempotent(ctx, info, argString(args, "idempotency_key"), func() (*exec.Execution, error) {
					return s.runner.Rerun(ctx, execID, info.User.ID)
				})
				if err != nil {
					return nil, executionError(err)
				}
				return executionOutcome(ex, replayed), nil
			},
		},
		{
			Name: "executions_retry", Category: "执行管理", Title: "重试失败流程", scope: "execute", role: "operator",
			Description: "从失败节点继续重试一个失败的流程执行。沿用原执行快照；失败节点在其全部目标主机上重跑，已成功节点不重跑；本次可能执行的节点使用工具最新版本。仅适用于 kind=flow 且状态为 failed/partial 的执行。",
			InputSchema: schema(map[string]any{
				"execution_id": strProp("失败的流程执行 ID（推荐；与 id 等价，二选一）"),
				"id":           strProp("失败的流程执行 ID 的旧参数名（与 execution_id 等价，兼容保留）"),
			}),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				execID := executionIDArg(args)
				if execID == "" {
					return nil, errors.New("缺少执行 ID（请传 execution_id 或 id）")
				}
				ex, nodes, err := s.engine.RetryFlow(ctx, execID)
				if err != nil {
					return nil, executionError(err)
				}
				return map[string]any{
					"id": ex.ID, "execution_id": ex.ID, "status": ex.Status, "retried_nodes": nodes,
				}, nil
			},
		},
		{
			Name: "executions_wait", Category: "执行管理", Title: "等待执行结束", scope: "execute", role: "operator",
			Description: "在指定时间内等待执行进入终态并返回摘要；超时返回当前状态。timeout_sec 超出 1-120 时返回 validation_error。",
			InputSchema: schema(map[string]any{
				"execution_id": strProp("执行 ID（推荐；与 id 等价，二选一）"),
				"id":           strProp("执行 ID 的旧参数名（与 execution_id 等价，兼容保留）"),
				"timeout_sec":  intProp("最长等待秒数，1-120，默认 30"),
			}),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				execID := executionIDArg(args)
				if execID == "" {
					return nil, errors.New("缺少执行 ID（请传 execution_id 或 id）")
				}
				timeout := 30
				if _, present := args["timeout_sec"]; present {
					timeout = argInt(args, "timeout_sec", 0)
					if timeout < 1 || timeout > 120 {
						return nil, &ValidationError{Message: "timeout_sec 必须在 1-120 秒之间"}
					}
				}
				start := time.Now()
				deadline := start.Add(time.Duration(timeout) * time.Second)
				for {
					ex, err := s.engine.GetExecution(ctx, execID)
					if err != nil {
						return nil, executionError(err)
					}
					if terminalStatus(ex.Status) {
						out := executionSummary(ex)
						out["waited_ms"] = time.Since(start).Milliseconds()
						return out, nil
					}
					if !time.Now().Before(deadline) {
						out := executionSummary(ex)
						out["timed_out"] = true
						out["waited_ms"] = time.Since(start).Milliseconds()
						return out, nil
					}
					select {
					case <-ctx.Done():
						return nil, ctx.Err()
					case <-time.After(500 * time.Millisecond):
					}
				}
			},
		},
		{
			Name: "schedules_run", Category: "定时任务", Title: "立即执行定时任务", scope: "execute", role: "operator",
			Description: "手动触发一个定时任务，返回 execution_id；不会修改任务的 cron 或上次运行时间。",
			InputSchema: schema(map[string]any{
				"schedule_id":     strProp("定时任务 ID"),
				"idempotency_key": strProp("幂等键，可选；同一 Token 重复提交返回第一次的 execution_id"),
			}, "schedule_id"),
			handler: func(ctx context.Context, info *AuthInfo, args map[string]any) (any, error) {
				scheduleID := argString(args, "schedule_id")
				if scheduleID == "" {
					return nil, errors.New("缺少定时任务 ID")
				}
				ex, replayed, err := s.runIdempotent(ctx, info, argString(args, "idempotency_key"), func() (*exec.Execution, error) {
					return s.schedules.RunNow(ctx, scheduleID, info.User.ID)
				})
				if err != nil {
					if errors.Is(err, schedule.ErrNotFound) {
						return nil, errors.New("定时任务不存在")
					}
					return nil, err
				}
				return executionOutcome(ex, replayed), nil
			},
		},
	}
}

func boolArg(args map[string]any, key string) bool {
	value, _ := argBool(args, key)
	return value
}

func executionIDArg(args map[string]any) string {
	if id := argString(args, "execution_id"); id != "" {
		return id
	}
	return argString(args, "id")
}

func terminalStatus(status string) bool {
	switch status {
	case "success", "partial", "failed", "cancelled", "interrupted":
		return true
	}
	return false
}

func executionSummary(ex *exec.Execution) map[string]any {
	return map[string]any{
		"id": ex.ID, "execution_id": ex.ID, "kind": ex.Kind, "source": ex.Source, "ref_id": ex.RefID,
		"schedule_id": ex.ScheduleID, "name": ex.NameSnapshot, "status": ex.Status,
		"host_total": ex.HostTotal, "host_success": ex.HostSuccess,
		"host_failed": ex.HostFailed, "host_cancelled": ex.HostCancelled,
		"failure_reason": ex.FailureReason, "error_summary": ex.ErrorSummary,
		"created_by": ex.CreatedBy, "created_by_name": ex.CreatedByName,
		"created_at": ex.CreatedAt, "started_at": ex.StartedAt, "finished_at": ex.FinishedAt,
	}
}

func executionOutcome(ex *exec.Execution, replayed bool) map[string]any {
	out := executionSummary(ex)
	out["idempotent_replay"] = replayed
	return out
}

func executionError(err error) error {
	var retryErr *exec.RetryError
	switch {
	case errors.Is(err, exec.ErrRetryNotAllowed):
		return errors.New("只有执行失败的流程可以重试")
	case errors.Is(err, exec.ErrRetryNoFailedNode):
		return errors.New("没有可重试的失败节点")
	case errors.As(err, &retryErr):
		return errors.New(retryErr.Message)
	case errors.Is(err, runner.ErrToolDisabled):
		return errors.New("工具已停用")
	case errors.Is(err, runner.ErrFlowDisabled):
		return errors.New("流程已停用")
	case errors.Is(err, runner.ErrInvalidCommand):
		return errors.New("命令不能为空")
	case errors.Is(err, runner.ErrUnsupportedKind):
		return errors.New("不支持的执行类型")
	case errors.Is(err, exec.ErrNoHosts):
		return errors.New("没有可执行的主机")
	case errors.Is(err, exec.ErrNotFound):
		return errors.New("执行记录不存在")
	case errors.Is(err, tool.ErrNotFound):
		return errors.New("工具不存在")
	case errors.Is(err, flow.ErrNotFound):
		return errors.New("流程不存在")
	case errors.Is(err, flow.ErrDisabled):
		return errors.New("流程已停用")
	case errors.Is(err, host.ErrNotFound):
		return errors.New("主机或分组不存在")
	case errors.Is(err, credential.ErrNotFound):
		return errors.New("凭据不存在")
	case errors.Is(err, tool.ErrHasHistory):
		return errors.New("工具已被流程或执行历史使用，只能停用")
	case errors.Is(err, tool.ErrCurrentVersion):
		return errors.New("不能删除当前版本")
	case errors.Is(err, tool.ErrVersionHasHistory):
		return errors.New("该版本已有执行历史，不能删除")
	case errors.Is(err, schedule.ErrNotFound):
		return errors.New("定时任务不存在")
	default:
		return err
	}
}

func (s *Service) runIdempotent(ctx context.Context, info *AuthInfo, key string,
	fn func() (*exec.Execution, error)) (*exec.Execution, bool, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		ex, err := fn()
		return ex, false, err
	}
	if len(key) > 128 {
		return nil, false, errors.New("idempotency_key 不能超过 128 个字符")
	}
	var existingID string
	err := s.db.GetContext(ctx, &existingID, `SELECT execution_id FROM mcp_idempotency
		WHERE token_id = ? AND idem_key = ?`, info.TokenID, key)
	if err == nil {
		ex, getErr := s.engine.GetExecution(ctx, existingID)
		if getErr == nil {
			return ex, true, nil
		}
		_, _ = s.db.ExecContext(ctx, `DELETE FROM mcp_idempotency WHERE token_id = ? AND idem_key = ?`, info.TokenID, key)
	} else if !errors.Is(err, sql.ErrNoRows) {
		return nil, false, fmt.Errorf("读取幂等记录失败: %w", err)
	}
	ex, err := fn()
	if err != nil {
		return nil, false, err
	}
	res, err := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO mcp_idempotency
		(token_id, idem_key, execution_id, created_at) VALUES (?, ?, ?, ?)`,
		info.TokenID, key, ex.ID, s.now().UnixMilli())
	if err == nil {
		if n, _ := res.RowsAffected(); n == 0 {
			var winner string
			if err := s.db.GetContext(ctx, &winner, `SELECT execution_id FROM mcp_idempotency
				WHERE token_id = ? AND idem_key = ?`, info.TokenID, key); err == nil {
				if old, getErr := s.engine.GetExecution(ctx, winner); getErr == nil {
					return old, true, nil
				}
			}
		}
	}
	return ex, false, nil
}

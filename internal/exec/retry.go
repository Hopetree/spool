package exec

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/jmoiron/sqlx"

	"github.com/Hopetree/spool/internal/tool"
)

// Retry errors returned to the API layer.
var (
	ErrRetryNotAllowed   = errors.New("only failed flow executions can be retried")
	ErrRetryNoFailedNode = errors.New("no failed nodes to retry")
)

// RetryError is a user-facing reason why a flow execution cannot be retried.
type RetryError struct{ Message string }

func (e *RetryError) Error() string { return e.Message }

func retryInvalid(format string, args ...any) error {
	return &RetryError{Message: fmt.Sprintf(format, args...)}
}

type retryToolVersion struct {
	Name        string `db:"name"`
	Enabled     bool   `db:"enabled"`
	VersionID   string `db:"version_id"`
	VersionNo   int    `db:"version_no"`
	Type        string `db:"type"`
	Interpreter string `db:"interpreter"`
	Content     string `db:"content"`
	ParamsJSON  string `db:"params_json"`
	TimeoutSec  int    `db:"default_timeout_sec"`
	Sudo        bool   `db:"sudo"`
	ContentHash string `db:"content_hash"`
	Params      []tool.Param
}

// RetryFlow resumes a failed flow execution from its failed nodes. Successful
// nodes are kept as-is; every node that may run during the retry is refreshed
// to its tool's current version. Already queued/skipped downstream nodes are
// activated normally by the graph once a retried node produces a result.
func (e *Engine) RetryFlow(ctx context.Context, execID string) (*Execution, []string, error) {
	old, err := e.GetExecution(ctx, execID)
	if err != nil {
		return nil, nil, err
	}
	if old.Kind != "flow" || (old.Status != "failed" && old.Status != "partial") {
		return nil, nil, ErrRetryNotAllowed
	}
	var plan Plan
	if err := json.Unmarshal([]byte(old.PlanJSON), &plan); err != nil || plan.Graph == nil {
		return nil, nil, retryInvalid("执行计划不完整，无法重试")
	}

	steps, err := e.StepRuns(ctx, execID)
	if err != nil {
		return nil, nil, err
	}
	statusesByNode := map[string][]string{}
	for _, sr := range steps {
		if sr.NodeID == "" {
			continue
		}
		statusesByNode[sr.NodeID] = append(statusesByNode[sr.NodeID], sr.Status)
	}
	failed := map[string]bool{}
	completed := map[string]bool{}
	for nodeID, statuses := range statusesByNode {
		allSuccess := len(statuses) > 0
		for _, status := range statuses {
			if status != "success" {
				allSuccess = false
			}
			if status == "failed" {
				failed[nodeID] = true
			}
		}
		if allSuccess {
			completed[nodeID] = true
		}
	}
	if len(failed) == 0 {
		return nil, nil, ErrRetryNoFailedNode
	}
	nodes := nodeMap(plan.Graph)
	for id := range failed {
		node := nodes[id]
		if node == nil || node.Type != "tool" {
			return nil, nil, retryInvalid("失败节点已不在执行计划中，无法重试")
		}
	}

	sensitive, err := e.DecryptSensitive(old)
	if err != nil {
		return nil, nil, fmt.Errorf("decrypt sensitive params: %w", err)
	}
	reachable := retryReachable(plan.Graph, failed)
	if err := e.refreshRetryNodes(ctx, plan.Graph, reachable, completed, sensitive); err != nil {
		return nil, nil, err
	}
	if e.envProvider != nil {
		values, err := e.envProvider(ctx)
		if err != nil {
			return nil, nil, fmt.Errorf("load platform env: %w", err)
		}
		if len(values) > 0 {
			applyPlatformEnv(&plan, values, sensitive)
		}
	}

	planJSON, err := json.Marshal(plan)
	if err != nil {
		return nil, nil, fmt.Errorf("marshal retry plan: %w", err)
	}
	var sensitiveEnc []byte
	if len(sensitive) > 0 {
		payload, err := json.Marshal(sensitive)
		if err != nil {
			return nil, nil, err
		}
		sensitiveEnc, err = e.creds.EncryptSensitive(payload, execID)
		if err != nil {
			return nil, nil, err
		}
	}

	failedIDs := make([]string, 0, len(failed))
	for id := range failed {
		failedIDs = append(failedIDs, id)
	}
	sort.Strings(failedIDs)
	roots := failedRoots(plan.Graph, failed)

	tx, err := e.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("begin retry: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx, `UPDATE executions SET status='queued', plan_json=?, sensitive_params_enc=?,
		failure_reason='', error_summary='', cancel_requested=0, host_success=0, host_failed=0, host_cancelled=0,
		started_at=NULL, finished_at=NULL WHERE id=? AND status IN ('failed','partial')`,
		string(planJSON), sensitiveEnc, execID)
	if err != nil {
		return nil, nil, fmt.Errorf("prepare retry: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, nil, ErrRetryNotAllowed
	}
	for _, node := range plan.Graph.Nodes {
		if node.Type != "tool" || !reachable[node.ID] || completed[node.ID] {
			continue
		}
		if _, err := tx.ExecContext(ctx, `UPDATE step_runs SET tool_id = ?, tool_version_id = ?, tool_version_no = ?,
			content_hash = ?, interpreter = ?, sudo = ?
			WHERE node_id = ? AND host_run_id IN (SELECT id FROM host_runs WHERE execution_id = ?)`,
			node.ToolID, node.ToolVersionID, node.ToolVersionNo, node.ContentHash,
			node.Interpreter, node.Sudo, node.ID, execID); err != nil {
			return nil, nil, fmt.Errorf("refresh step tool versions: %w", err)
		}
	}
	q, args, err := sqlx.In(`UPDATE step_runs SET status='queued', failure_reason='', exit_code=NULL,
		error_message='', attempt=0, started_at=NULL, finished_at=NULL, log_events=0, log_bytes=0,
		truncated=0, dropped_bytes=0
		WHERE node_id IN (?) AND host_run_id IN (SELECT id FROM host_runs WHERE execution_id = ?)`,
		failedIDs, execID)
	if err != nil {
		return nil, nil, err
	}
	if _, err := tx.ExecContext(ctx, e.db.Rebind(q), args...); err != nil {
		return nil, nil, fmt.Errorf("reset failed steps: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE host_runs SET status='queued', failure_reason='', error_message='',
		started_at=NULL, finished_at=NULL WHERE execution_id=? AND (status <> 'success' OR id IN
		(SELECT host_run_id FROM step_runs WHERE status <> 'success'))`, execID); err != nil {
		return nil, nil, fmt.Errorf("reset hosts: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, nil, fmt.Errorf("commit retry: %w", err)
	}

	e.wg.Add(1)
	go func() {
		defer e.wg.Done()
		e.runExecution(execID, roots)
	}()
	ex, err := e.GetExecution(ctx, execID)
	if err != nil {
		return nil, nil, err
	}
	return ex, failedIDs, nil
}

func nodeMap(graph *GraphPlan) map[string]*GraphNode {
	out := make(map[string]*GraphNode, len(graph.Nodes))
	for i := range graph.Nodes {
		out[graph.Nodes[i].ID] = &graph.Nodes[i]
	}
	return out
}

// failedRoots returns failed nodes that are not downstream of another failed
// node. Downstream failures are retried only if their incoming edges match the
// new upstream result.
func failedRoots(graph *GraphPlan, failed map[string]bool) map[string]bool {
	incoming := map[string][]string{}
	for _, edge := range graph.Edges {
		incoming[edge.To] = append(incoming[edge.To], edge.From)
	}
	roots := map[string]bool{}
	for id := range failed {
		seen := map[string]bool{}
		stack := append([]string{}, incoming[id]...)
		hasFailedAncestor := false
		for len(stack) > 0 && !hasFailedAncestor {
			current := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if seen[current] {
				continue
			}
			seen[current] = true
			if failed[current] {
				hasFailedAncestor = true
				break
			}
			stack = append(stack, incoming[current]...)
		}
		if !hasFailedAncestor {
			roots[id] = true
		}
	}
	return roots
}

// retryReachable marks failed nodes and all downstream nodes. Only nodes in
// this set can newly run during a retry.
func retryReachable(graph *GraphPlan, failed map[string]bool) map[string]bool {
	outgoing := map[string][]string{}
	for _, edge := range graph.Edges {
		outgoing[edge.From] = append(outgoing[edge.From], edge.To)
	}
	reachable := map[string]bool{}
	queue := make([]string, 0, len(failed))
	for id := range failed {
		reachable[id] = true
		queue = append(queue, id)
	}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		for _, next := range outgoing[id] {
			if reachable[next] {
				continue
			}
			reachable[next] = true
			queue = append(queue, next)
		}
	}
	return reachable
}

func (e *Engine) refreshRetryNodes(ctx context.Context, graph *GraphPlan,
	reachable, completed map[string]bool, sensitive map[string]string) error {
	cache := map[string]*retryToolVersion{}
	for i := range graph.Nodes {
		node := &graph.Nodes[i]
		if node.Type != "tool" || !reachable[node.ID] || completed[node.ID] || node.ToolID == "" {
			continue
		}
		tv := cache[node.ToolID]
		if tv == nil {
			loaded, err := e.loadRetryTool(ctx, node.ToolID)
			if err != nil {
				return retryInvalid("节点 %q 无法使用工具最新版本：%s", node.Name, err.Error())
			}
			cache[node.ToolID] = loaded
			tv = loaded
		}

		values := map[string]string{}
		for name, value := range node.Params {
			values[name] = value
		}
		for name, key := range node.SensitiveParams {
			if value, ok := sensitive[key]; ok {
				values[name] = value
			}
		}
		prefix := "n." + node.ID + "."
		for key := range sensitive {
			if strings.HasPrefix(key, prefix) {
				delete(sensitive, key)
			}
		}

		declared := make(map[string]bool, len(tv.Params))
		params := make([]tool.Param, 0, len(tv.Params))
		for _, param := range tv.Params {
			if param.Type == "host" {
				continue
			}
			declared[param.Name] = true
			params = append(params, param)
		}
		filtered := make(map[string]string, len(values))
		for name, value := range values {
			if declared[name] {
				filtered[name] = value
			}
		}
		validated, err := tool.ValidateValues(params, filtered)
		if err != nil {
			return retryInvalid("节点 %q 在使用工具 %q 最新版本 v%d 时参数校验失败：%s",
				node.Name, tv.Name, tv.VersionNo, err.Error())
		}
		plain := map[string]string{}
		sensitiveParams := map[string]string{}
		for _, param := range params {
			value := validated[param.Name]
			if param.Sensitive {
				key := prefix + param.Name
				sensitive[key] = value
				sensitiveParams[param.Name] = key
				continue
			}
			plain[param.Name] = value
		}

		timeout := node.TimeoutSec
		var oldDefault int
		if err := e.db.GetContext(ctx, &oldDefault, `SELECT default_timeout_sec FROM tool_versions WHERE id = ?`,
			node.ToolVersionID); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if oldDefault == 0 || node.TimeoutSec == oldDefault {
			timeout = tv.TimeoutSec
		}

		node.ToolName = tv.Name
		node.ToolVersionID = tv.VersionID
		node.ToolVersionNo = tv.VersionNo
		node.ContentHash = tv.ContentHash
		node.ToolType = tv.Type
		node.Interpreter = tv.Interpreter
		node.Content = tv.Content
		node.Sudo = tv.Sudo
		node.TimeoutSec = timeout
		node.Params = plain
		node.SensitiveParams = sensitiveParams
	}
	return nil
}

func (e *Engine) loadRetryTool(ctx context.Context, toolID string) (*retryToolVersion, error) {
	var row retryToolVersion
	err := e.db.GetContext(ctx, &row, `SELECT t.name, t.enabled, v.id AS version_id, v.version_no, v.type,
		v.interpreter, v.content, v.params_json, v.default_timeout_sec, v.sudo, v.content_hash
		FROM tools t JOIN tool_versions v ON v.id = t.current_version_id WHERE t.id = ?`, toolID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errors.New("工具不存在")
	}
	if err != nil {
		return nil, err
	}
	if !row.Enabled {
		return nil, fmt.Errorf("工具 %q 已停用", row.Name)
	}
	if row.ParamsJSON != "" {
		if err := json.Unmarshal([]byte(row.ParamsJSON), &row.Params); err != nil {
			return nil, fmt.Errorf("工具参数格式不正确")
		}
	}
	return &row, nil
}

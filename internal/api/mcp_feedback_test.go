package api

import (
	"strings"
	"testing"
)

func TestMCPFeedbackImprovements(t *testing.T) {
	e := newTestEnv(t)
	admin := adminCookie(t, e)
	cred := createTestCredential(t, e, admin)
	host := createTestHost(t, e, admin, cred["id"].(string))
	tool := createTestTool(t, e, admin, []map[string]any{
		{"name": "ENV", "type": "string", "required": true},
	})
	token := createMCPToken(t, e, admin, "feedback", []string{"read", "execute", "admin"})
	hostID := host["id"].(string)
	toolID := tool["id"].(string)

	// tools_list is lightweight by default and can include params on demand.
	list := mcpManageOK(t, e, token, "tools_list", map[string]any{"page_size": 100})
	for _, raw := range list["items"].([]any) {
		if _, ok := raw.(map[string]any)["params"]; ok {
			t.Fatalf("tools_list should omit params by default: %+v", raw)
		}
	}
	full := mcpManageOK(t, e, token, "tools_list", map[string]any{"page_size": 100, "include_params": true})
	foundParams := false
	for _, raw := range full["items"].([]any) {
		item := raw.(map[string]any)
		if item["id"] == toolID {
			if _, ok := item["params"]; !ok {
				t.Fatalf("include_params did not return params: %+v", item)
			}
			foundParams = true
		}
	}
	if !foundParams {
		t.Fatal("tool missing from tools_list")
	}

	// Auto layout and derived flow inputs.
	flow := mcpManageOK(t, e, token, "flows_create", map[string]any{
		"name": "反馈验证流程", "layout": "auto",
		"nodes": []map[string]any{
			{"id": "start", "type": "start", "name": "开始"},
			{"id": "step1", "type": "tool", "name": "第一步", "tool_id": toolID,
				"mapping": map[string]any{"ENV": map[string]any{"source": "input", "input_name": "ENV", "input_label": "环境"}}},
		},
		"edges": []map[string]any{{"from": "start", "to": "step1", "condition": "always"}},
	})
	if flow["node_count"] != float64(1) || flow["total_node_count"] != float64(2) || flow["edge_count"] != float64(1) {
		t.Fatalf("flow counts = %+v", flow)
	}
	nodes := flow["nodes"].([]any)
	startNode := nodes[0].(map[string]any)
	toolNode := nodes[1].(map[string]any)
	if startNode["x"] != float64(0) || startNode["y"] != float64(40) ||
		toolNode["x"] != float64(260) || toolNode["y"] != float64(40) {
		t.Fatalf("auto layout = %+v", nodes)
	}
	detail := mcpManageOK(t, e, token, "flows_get", map[string]any{"id": flow["id"].(string)})
	sources, _ := detail["param_sources"].(map[string]any)
	envSource, _ := sources["ENV"].(map[string]any)
	if envSource["node_id"] != "step1" || envSource["param"] != "ENV" {
		t.Fatalf("param_sources = %+v", detail["param_sources"])
	}

	// Duplicate input names return a structured error with a reusable hint.
	dup := mcpToolCall(t, e, token, "flows_create", map[string]any{
		"name": "重复输入流程",
		"nodes": []map[string]any{
			{"id": "start", "type": "start", "name": "开始"},
			{"id": "a", "type": "tool", "name": "A", "tool_id": toolID,
				"mapping": map[string]any{"ENV": map[string]any{"source": "input", "input_name": "ENV"}}},
			{"id": "b", "type": "tool", "name": "B", "tool_id": toolID,
				"mapping": map[string]any{"ENV": map[string]any{"source": "input", "input_name": "ENV"}}},
		},
		"edges": []map[string]any{
			{"from": "start", "to": "a", "condition": "always"},
			{"from": "start", "to": "b", "condition": "always"},
		},
	})
	if !dup.Result.IsError || !strings.Contains(dup.Result.StructuredContent["message"].(string), "流程输入名") {
		t.Fatalf("duplicate input error = %+v", dup)
	}
	if hint, _ := dup.Result.StructuredContent["hint"].(string); !strings.Contains(hint, "source") {
		t.Fatalf("duplicate input hint = %q", hint)
	}

	// Cron preview exposes timezone and ISO timestamps.
	preview := mcpManageOK(t, e, token, "schedules_preview", map[string]any{"cron_expr": "0 2 * * *", "count": 2})
	if preview["timezone"] == "" || len(preview["iso_items"].([]any)) != 2 {
		t.Fatalf("schedules_preview = %+v", preview)
	}

	// Execution details include node-level summaries.
	run := mcpManageOK(t, e, token, "tools_run", map[string]any{
		"tool_id": toolID, "host_ids": []string{hostID}, "params": map[string]string{"ENV": "prod"},
	})
	execID := run["id"].(string)
	mcpManageOK(t, e, token, "executions_wait", map[string]any{"execution_id": execID, "timeout_sec": 10})
	execDetail := mcpManageOK(t, e, token, "executions_get", map[string]any{"id": execID})
	if _, ok := execDetail["step_summary"]; !ok {
		t.Fatalf("executions_get missing step_summary: %+v", execDetail)
	}
	if _, ok := execDetail["failed_nodes"]; !ok {
		t.Fatalf("executions_get missing failed_nodes: %+v", execDetail)
	}

	// Validation errors carry machine-readable code/message.
	bad := mcpToolCall(t, e, token, "tools_create", map[string]any{"name": "missing-content", "type": "shell"})
	if !bad.Result.IsError || bad.Result.StructuredContent["code"] != "validation_error" {
		t.Fatalf("error payload = %+v", bad)
	}
	if message, _ := bad.Result.StructuredContent["message"].(string); message == "" {
		t.Fatalf("error payload missing message: %+v", bad)
	}
}

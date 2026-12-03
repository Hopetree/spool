package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func flowBody(name, toolA, toolB string) map[string]any {
	return map[string]any{
		"name": name, "category": "运维/巡检", "description": "flow",
		"max_duration_sec": 600,
		"nodes": []map[string]any{
			{"id": "start", "type": "start", "name": "开始", "x": 0, "y": 0},
			{
				"id": "step1", "type": "tool", "name": "step1", "tool_id": toolA,
				"timeout_sec": 10, "x": 260, "y": 0,
				"mapping": map[string]any{
					"ENV":   map[string]string{"source": "input", "input_name": "ENV", "input_label": "环境"},
					"TOKEN": map[string]string{"source": "input", "input_name": "SECRET", "input_label": "令牌"},
				},
			},
			{"id": "cleanup", "type": "tool", "name": "cleanup", "tool_id": toolB, "x": 520, "y": 0},
		},
		"edges": []map[string]string{
			{"from": "start", "to": "step1", "condition": "always"},
			{"from": "step1", "to": "cleanup", "condition": "always"},
		},
	}
}

func createFlowTools(t *testing.T, e *testEnv, admin *http.Cookie) (string, string) {
	t.Helper()
	a := createNamedTool(t, e, admin, "flow-tool", []map[string]any{
		{"name": "ENV", "type": "string", "default": "prod"},
		{"name": "TOKEN", "type": "string", "sensitive": true},
	})
	b := createNamedTool(t, e, admin, "cleanup-tool", nil)
	return a["id"].(string), b["id"].(string)
}

func createTestFlow(t *testing.T, e *testEnv, admin *http.Cookie, name string) map[string]any {
	t.Helper()
	toolA, toolB := createFlowTools(t, e, admin)
	w := e.do(t, http.MethodPost, "/api/v1/flows", flowBody(name, toolA, toolB), admin)
	if w.Code != http.StatusCreated {
		t.Fatalf("create flow: status = %d, body = %s", w.Code, w.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body
}

func TestFlowCRUDApi(t *testing.T) {
	e := newTestEnv(t)
	admin := adminCookie(t, e)
	toolA, toolB := createFlowTools(t, e, admin)
	w := e.do(t, http.MethodPost, "/api/v1/flows", flowBody("deploy", toolA, toolB), admin)
	if w.Code != http.StatusCreated {
		t.Fatalf("create flow: status = %d, body = %s", w.Code, w.Body.String())
	}
	var created map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &created)
	id := created["id"].(string)
	if created["node_count"] != float64(2) || created["edge_count"] != float64(2) {
		t.Fatalf("created = %+v", created)
	}
	if created["category"] != "运维/巡检" {
		t.Fatalf("created category = %+v", created["category"])
	}

	w = e.do(t, http.MethodGet, "/api/v1/flows/categories", nil, admin)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "运维/巡检") {
		t.Fatalf("flow categories status=%d body=%s", w.Code, w.Body.String())
	}
	w = e.do(t, http.MethodGet, "/api/v1/flows?category=运维", nil, admin)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "deploy") {
		t.Fatalf("flow category filter status=%d body=%s", w.Code, w.Body.String())
	}

	w = e.do(t, http.MethodGet, "/api/v1/flows", nil, admin)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "deploy") {
		t.Fatalf("list status=%d body=%s", w.Code, w.Body.String())
	}

	w = e.do(t, http.MethodPut, "/api/v1/flows/"+id, flowBody("deploy-v2", toolA, toolB), admin)
	if w.Code != http.StatusOK {
		t.Fatalf("update status = %d, body = %s", w.Code, w.Body.String())
	}

	if w := e.do(t, http.MethodPost, "/api/v1/flows/"+id+"/copy", nil, admin); w.Code != http.StatusCreated {
		t.Fatalf("copy status = %d, body = %s", w.Code, w.Body.String())
	}

	operator := ensureOperator(t, e)
	if w := e.do(t, http.MethodPost, "/api/v1/flows", flowBody("operator-flow", toolA, toolB), operator); w.Code != http.StatusCreated {
		t.Fatalf("operator create status = %d, body = %s", w.Code, w.Body.String())
	}
	if e.auditCount(t, "flow.create") != 2 || e.auditCount(t, "flow.update") != 1 || e.auditCount(t, "flow.copy") != 1 {
		t.Fatal("flow audit entries missing")
	}
}

func TestExecuteFlowAndRerun(t *testing.T) {
	e := newTestEnv(t)
	admin := adminCookie(t, e)
	cred := createTestCredential(t, e, admin)
	host := createTestHost(t, e, admin, cred["id"].(string))
	flow := createTestFlow(t, e, admin, "deploy")
	hostID := host["id"].(string)
	for _, raw := range flow["nodes"].([]any) {
		node := raw.(map[string]any)
		toolID, _ := node["tool_id"].(string)
		if toolID == "" {
			continue
		}
		if _, err := e.store.DB.Exec(`UPDATE tool_versions SET host_default_ids_json = ? WHERE tool_id = ?`,
			`["`+hostID+`"]`, toolID); err != nil {
			t.Fatal(err)
		}
	}
	operator := ensureOperator(t, e)

	w := e.do(t, http.MethodPost, "/api/v1/executions", map[string]any{
		"kind": "flow", "ref_id": flow["id"], "params": map[string]string{"ENV": "prod", "SECRET": "s3cr3t"},
		"host_ids": []string{host["id"].(string)},
	}, operator)
	if w.Code != http.StatusCreated {
		t.Fatalf("execute flow status = %d, body = %s", w.Code, w.Body.String())
	}
	var created map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &created)
	execID := created["id"].(string)

	detail := waitExecution(t, e, operator, execID)
	if detail["status"] != "success" || detail["kind"] != "flow" {
		t.Fatalf("detail = %+v", detail)
	}
	steps := detail["step_runs"].([]any)
	if len(steps) != 2 {
		t.Fatalf("steps = %d", len(steps))
	}
	for _, raw := range steps {
		if raw.(map[string]any)["status"] != "success" {
			t.Fatalf("step = %+v", raw)
		}
	}
	params := detail["params"].(map[string]any)
	if params["ENV"] != "prod" {
		t.Fatalf("params = %v", params)
	}
	if _, ok := params["SECRET"]; ok {
		t.Fatalf("sensitive flow param leaked: %v", params)
	}

	graph, ok := detail["graph"].(map[string]any)
	if !ok {
		t.Fatalf("flow execution detail missing graph: %+v", detail)
	}
	nodes := graph["nodes"].([]any)
	edges := graph["edges"].([]any)
	if len(nodes) != 3 || len(edges) != 2 {
		t.Fatalf("graph nodes=%d edges=%d", len(nodes), len(edges))
	}
	for _, raw := range nodes {
		n := raw.(map[string]any)
		if n["id"] == "step1" {
			if n["tool_name"] == "" || n["x"] != float64(260) {
				t.Fatalf("graph node step1 = %+v", n)
			}
		}
	}

	w = e.do(t, http.MethodGet, "/api/v1/executions/"+execID+"/events", nil, operator)
	if w.Code != http.StatusOK || strings.Count(w.Body.String(), "hello") < 2 {
		t.Fatalf("events status=%d body=%s", w.Code, w.Body.String())
	}

	firstStepID := steps[0].(map[string]any)["id"].(string)
	w = e.do(t, http.MethodGet, "/api/v1/executions/"+execID+"/events?step_run="+firstStepID, nil, operator)
	if w.Code != http.StatusOK || strings.Count(w.Body.String(), "hello") != 1 {
		t.Fatalf("step filtered events status=%d body=%s", w.Code, w.Body.String())
	}

	w = e.do(t, http.MethodPost, "/api/v1/executions/"+execID+"/rerun", nil, operator)
	if w.Code != http.StatusCreated {
		t.Fatalf("rerun status = %d, body = %s", w.Code, w.Body.String())
	}
	var rerun map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &rerun)
	if again := waitExecution(t, e, operator, rerun["id"].(string)); again["status"] != "success" {
		t.Fatalf("rerun detail = %+v", again)
	}
	if e.auditCount(t, "execution.start") != 1 || e.auditCount(t, "execution.rerun") != 1 {
		t.Fatal("execution audit entries missing")
	}
}

func TestFlowValidationApi(t *testing.T) {
	e := newTestEnv(t)
	admin := adminCookie(t, e)
	w := e.do(t, http.MethodPost, "/api/v1/flows", flowBody("bad", "missing", "missing"), admin)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
}

func TestFlowDisabledApi(t *testing.T) {
	e := newTestEnv(t)
	admin := adminCookie(t, e)
	cred := createTestCredential(t, e, admin)
	host := createTestHost(t, e, admin, cred["id"].(string))
	flow := createTestFlow(t, e, admin, "deploy")
	id := flow["id"].(string)
	if w := e.do(t, http.MethodPost, "/api/v1/flows/"+id+"/enabled", map[string]any{"enabled": false}, admin); w.Code != http.StatusNoContent {
		t.Fatalf("disable status = %d", w.Code)
	}
	operator := ensureOperator(t, e)
	w := e.do(t, http.MethodPost, "/api/v1/executions", map[string]any{
		"kind": "flow", "ref_id": id, "params": map[string]string{"SECRET": "x"},
		"host_ids": []string{host["id"].(string)},
	}, operator)
	if w.Code != http.StatusConflict {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
}

func TestFlowJoinModeApi(t *testing.T) {
	e := newTestEnv(t)
	admin := adminCookie(t, e)
	toolA, toolB := createFlowTools(t, e, admin)
	body := flowBody("join-all", toolA, toolB)
	nodes := body["nodes"].([]map[string]any)
	nodes[2]["join_mode"] = "all"
	w := e.do(t, http.MethodPost, "/api/v1/flows", body, admin)
	if w.Code != http.StatusCreated {
		t.Fatalf("create flow: status=%d body=%s", w.Code, w.Body.String())
	}
	var created struct {
		Nodes []struct {
			ID       string `json:"id"`
			JoinMode string `json:"join_mode"`
		} `json:"nodes"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	for _, node := range created.Nodes {
		if node.ID == "cleanup" && node.JoinMode != "all" {
			t.Fatalf("join_mode = %q", node.JoinMode)
		}
	}
}

func TestFlowGatewayApi(t *testing.T) {
	e := newTestEnv(t)
	admin := adminCookie(t, e)
	_, tool := createFlowTools(t, e, admin)
	body := map[string]any{
		"name": "gateway-api", "category": "测试/合并", "description": "gateway", "max_duration_sec": 600,
		"nodes": []map[string]any{
			{"id": "start", "type": "start", "name": "开始", "x": 0, "y": 0},
			{"id": "a", "type": "tool", "name": "a", "tool_id": tool, "x": 200, "y": -60},
			{"id": "b", "type": "tool", "name": "b", "tool_id": tool, "x": 200, "y": 60},
			{"id": "gw", "type": "gateway", "name": "合并", "join_mode": "all", "x": 420, "y": 0},
			{"id": "c", "type": "tool", "name": "c", "tool_id": tool, "x": 620, "y": 0},
		},
		"edges": []map[string]any{
			{"from": "start", "to": "a", "condition": "always"},
			{"from": "start", "to": "b", "condition": "always"},
			{"from": "a", "to": "gw", "condition": "success"},
			{"from": "b", "to": "gw", "condition": "success"},
			{"from": "gw", "to": "c", "condition": "always"},
		},
	}
	w := e.do(t, http.MethodPost, "/api/v1/flows", body, admin)
	if w.Code != http.StatusCreated {
		t.Fatalf("create gateway flow: status=%d body=%s", w.Code, w.Body.String())
	}
	var created struct {
		ID    string `json:"id"`
		Nodes []struct {
			ID       string `json:"id"`
			Type     string `json:"type"`
			JoinMode string `json:"join_mode"`
		} `json:"nodes"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, node := range created.Nodes {
		if node.ID == "gw" {
			found = true
			if node.Type != "gateway" || node.JoinMode != "all" {
				t.Fatalf("gateway node = %+v", node)
			}
		}
	}
	if !found {
		t.Fatalf("gateway node missing: %s", w.Body.String())
	}
	w = e.do(t, http.MethodGet, "/api/v1/flows/"+created.ID, nil, admin)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"type":"gateway"`) {
		t.Fatalf("get gateway flow: status=%d body=%s", w.Code, w.Body.String())
	}
}

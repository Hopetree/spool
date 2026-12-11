package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"
)

func waitExecutionStatus(t *testing.T, e *testEnv, id string) string {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		ex, err := e.engine.GetExecution(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		switch ex.Status {
		case "success", "partial", "failed", "cancelled", "interrupted":
			return ex.Status
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("execution did not reach a terminal status")
	return ""
}

func TestRetryFlowExecutionApi(t *testing.T) {
	e := newTestEnv(t)
	admin := adminCookie(t, e)
	cred := createTestCredential(t, e, admin)
	host := createTestHost(t, e, admin, cred["id"].(string))
	hostID := host["id"].(string)
	tool := createNamedTool(t, e, admin, "retry-tool", nil)
	toolID := tool["id"].(string)
	if _, err := e.store.DB.Exec(`UPDATE tool_versions SET host_default_ids_json = ?
		WHERE id = (SELECT current_version_id FROM tools WHERE id = ?)`, fmt.Sprintf(`["%s"]`, hostID), toolID); err != nil {
		t.Fatal(err)
	}
	flow := map[string]any{
		"name": "retry-flow", "max_duration_sec": 600,
		"nodes": []map[string]any{
			{"id": "start", "type": "start", "name": "开始", "x": 0, "y": 0},
			{"id": "step1", "type": "tool", "name": "step1", "tool_id": toolID, "x": 260, "y": 0},
		},
		"edges": []map[string]string{{"from": "start", "to": "step1", "condition": "always"}},
	}
	w := e.do(t, http.MethodPost, "/api/v1/flows", flow, admin)
	if w.Code != http.StatusCreated {
		t.Fatalf("create flow = %d %s", w.Code, w.Body.String())
	}
	var flowBody struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &flowBody)
	if flowBody.ID == "" {
		t.Fatalf("flow id missing: %s", w.Body.String())
	}

	e.runner.mu.Lock()
	e.runner.code = 1
	e.runner.mu.Unlock()
	w = e.do(t, http.MethodPost, "/api/v1/executions", map[string]any{
		"kind": "flow", "ref_id": flowBody.ID,
	}, admin)
	if w.Code != http.StatusCreated {
		t.Fatalf("create execution = %d %s", w.Code, w.Body.String())
	}
	var first struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &first)
	if status := waitExecutionStatus(t, e, first.ID); status != "failed" {
		t.Fatalf("initial status = %q", status)
	}

	// Publish a new tool version, then retry the failed flow.
	w = e.do(t, http.MethodPut, "/api/v1/tools/"+toolID, map[string]any{
		"name": "retry-tool", "description": "demo tool", "type": "shell",
		"interpreter": "/bin/bash", "content": "echo v2", "params": []map[string]any{},
		"timeout_sec": 30, "host_param": map[string]any{"default_host_ids": []string{hostID}},
		"change_note": "retry uses latest",
	}, admin)
	if w.Code != http.StatusOK {
		t.Fatalf("update tool = %d %s", w.Code, w.Body.String())
	}
	e.runner.mu.Lock()
	e.runner.code = 0
	e.runner.mu.Unlock()

	w = e.do(t, http.MethodPost, "/api/v1/executions/"+first.ID+"/retry", nil, admin)
	if w.Code != http.StatusOK {
		t.Fatalf("retry = %d %s", w.Code, w.Body.String())
	}
	var retryBody struct {
		Execution    map[string]any `json:"execution"`
		RetriedNodes []string       `json:"retried_nodes"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &retryBody); err != nil {
		t.Fatal(err)
	}
	if len(retryBody.RetriedNodes) != 1 || retryBody.RetriedNodes[0] != "step1" {
		t.Fatalf("retried_nodes = %v", retryBody.RetriedNodes)
	}
	if status := waitExecutionStatus(t, e, first.ID); status != "success" {
		t.Fatalf("retry status = %q", status)
	}
	steps, err := e.engine.StepRuns(context.Background(), first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(steps) != 1 || steps[0].Status != "success" || steps[0].ToolVersionNo != 2 {
		t.Fatalf("steps = %+v", steps)
	}
	if e.auditCount(t, "execution.retry") != 1 {
		t.Fatal("execution.retry audit missing")
	}

	viewer := ensureUser(t, e, "retry-viewer", "viewer")
	if w := e.do(t, http.MethodPost, "/api/v1/executions/"+first.ID+"/retry", nil, viewer); w.Code != http.StatusForbidden {
		t.Fatalf("viewer retry = %d, want 403", w.Code)
	}
	if w := e.do(t, http.MethodPost, "/api/v1/executions/"+first.ID+"/retry", nil, admin); w.Code != http.StatusConflict {
		t.Fatalf("retry success execution = %d, want 409: %s", w.Code, w.Body.String())
	}
}

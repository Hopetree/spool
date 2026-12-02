package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func createMCPToken(t *testing.T, e *testEnv, cookie *http.Cookie, name string, scopes []string) string {
	t.Helper()
	w := e.do(t, http.MethodPost, "/api/v1/mcp/tokens", map[string]any{
		"name": name, "scopes": scopes, "expires_in_days": 1,
	}, cookie)
	if w.Code != http.StatusCreated {
		t.Fatalf("create token: status=%d body=%s", w.Code, w.Body.String())
	}
	var body struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body.Token
}

type mcpCallEnvelope struct {
	Result struct {
		StructuredContent map[string]any `json:"structuredContent"`
		IsError           bool           `json:"isError"`
	} `json:"result"`
	Error any `json:"error"`
}

func mcpToolCall(t *testing.T, e *testEnv, token, name string, args map[string]any) mcpCallEnvelope {
	t.Helper()
	w := mcpRequest(t, e, token, map[string]any{
		"jsonrpc": "2.0", "id": 7, "method": "tools/call",
		"params": map[string]any{"name": name, "arguments": args},
	})
	if w.Code != http.StatusOK {
		t.Fatalf("%s status=%d body=%s", name, w.Code, w.Body.String())
	}
	if w.Body.String() == "" {
		t.Fatalf("%s empty response", name)
	}
	var envelope mcpCallEnvelope
	if err := json.Unmarshal(w.Body.Bytes(), &envelope); err != nil {
		t.Fatal(err)
	}
	return envelope
}

func TestMCPExecutionTools(t *testing.T) {
	e := newTestEnv(t)
	admin := adminCookie(t, e)
	cred := createTestCredential(t, e, admin)
	host := createTestHost(t, e, admin, cred["id"].(string))
	tool := createTestTool(t, e, admin, nil)
	hostID := host["id"].(string)
	toolID := tool["id"].(string)

	readToken := createMCPToken(t, e, admin, "read-only", []string{"read"})
	execToken := createMCPToken(t, e, admin, "runner", []string{"read", "execute"})

	w := mcpRequest(t, e, readToken, map[string]any{"jsonrpc": "2.0", "id": 2, "method": "tools/list"})
	if strings.Contains(w.Body.String(), `"tools_run"`) {
		t.Fatalf("read token saw execute tool: %s", w.Body.String())
	}
	if !strings.Contains(w.Body.String(), `"hosts_list"`) {
		t.Fatalf("read token missing read tools: %s", w.Body.String())
	}

	w = mcpRequest(t, e, execToken, map[string]any{"jsonrpc": "2.0", "id": 3, "method": "tools/list"})
	if !strings.Contains(w.Body.String(), `"tools_run"`) || !strings.Contains(w.Body.String(), `"executions_wait"`) {
		t.Fatalf("execute token missing execution tools: %s", w.Body.String())
	}

	w = e.do(t, http.MethodPost, "/api/v1/tools", map[string]any{
		"name": "default-host-tool", "type": "shell", "content": "echo default",
		"host_param": map[string]any{"default_host_ids": []string{hostID}},
	}, admin)
	if w.Code != http.StatusCreated {
		t.Fatalf("create default-host tool: %d %s", w.Code, w.Body.String())
	}
	var defaultTool map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &defaultTool)
	defaultRun := mcpToolCall(t, e, execToken, "tools_run", map[string]any{
		"tool_id": defaultTool["id"].(string), "params": map[string]string{},
	})
	defaultID, _ := defaultRun.Result.StructuredContent["id"].(string)
	if defaultRun.Result.IsError || defaultID == "" {
		t.Fatalf("tools_run with default hosts = %+v", defaultRun)
	}
	defaultWait := mcpToolCall(t, e, execToken, "executions_wait", map[string]any{
		"execution_id": defaultID, "timeout_sec": 10,
	})
	if defaultWait.Result.IsError || defaultWait.Result.StructuredContent["status"] != "success" {
		t.Fatalf("default host wait = %+v", defaultWait)
	}

	run := mcpToolCall(t, e, execToken, "tools_run", map[string]any{
		"tool_id": toolID, "host_ids": []string{hostID}, "params": map[string]string{},
		"idempotency_key": "run-once",
	})
	execID, _ := run.Result.StructuredContent["id"].(string)
	if run.Result.IsError || execID == "" {
		t.Fatalf("tools_run = %+v", run)
	}

	replay := mcpToolCall(t, e, execToken, "tools_run", map[string]any{
		"tool_id": toolID, "host_ids": []string{hostID}, "params": map[string]string{},
		"idempotency_key": "run-once",
	})
	if replay.Result.StructuredContent["id"] != execID || replay.Result.StructuredContent["idempotent_replay"] != true {
		t.Fatalf("idempotency replay = %+v", replay)
	}

	wait := mcpToolCall(t, e, execToken, "executions_wait", map[string]any{
		"execution_id": execID, "timeout_sec": 10,
	})
	if wait.Result.IsError || wait.Result.StructuredContent["status"] != "success" {
		t.Fatalf("executions_wait = %+v", wait)
	}

	adhoc := mcpToolCall(t, e, execToken, "adhoc_run", map[string]any{
		"command": "echo hi", "host_ids": []string{hostID}, "timeout_sec": 10,
	})
	adhocID, _ := adhoc.Result.StructuredContent["id"].(string)
	if adhoc.Result.IsError || adhocID == "" {
		t.Fatalf("adhoc_run = %+v", adhoc)
	}
	adhocWait := mcpToolCall(t, e, execToken, "executions_wait", map[string]any{
		"execution_id": adhocID, "timeout_sec": 10,
	})
	if adhocWait.Result.IsError || adhocWait.Result.StructuredContent["status"] != "success" {
		t.Fatalf("adhoc wait = %+v", adhocWait)
	}

	rerun := mcpToolCall(t, e, execToken, "executions_rerun", map[string]any{"execution_id": execID})
	rerunID, _ := rerun.Result.StructuredContent["id"].(string)
	if rerun.Result.IsError || rerunID == "" || rerunID == execID {
		t.Fatalf("executions_rerun = %+v", rerun)
	}
	rerunWait := mcpToolCall(t, e, execToken, "executions_wait", map[string]any{
		"execution_id": rerunID, "timeout_sec": 10,
	})
	if rerunWait.Result.IsError || rerunWait.Result.StructuredContent["status"] != "success" {
		t.Fatalf("rerun wait = %+v", rerunWait)
	}

	if n := e.auditCount(t, "mcp.call"); n < 7 {
		t.Fatalf("mcp.call audit = %d", n)
	}
}

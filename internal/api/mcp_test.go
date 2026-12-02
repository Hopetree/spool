package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func mcpRequest(t *testing.T, e *testEnv, token string, body any) *httptest.ResponseRecorder {
	t.Helper()
	b, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	e.router.ServeHTTP(w, req)
	return w
}

func TestMCPTokenAndReadOnlyEndpoint(t *testing.T) {
	e := newTestEnv(t)
	admin := adminCookie(t, e)

	w := e.do(t, http.MethodPost, "/api/v1/mcp/tokens", map[string]any{
		"name": "api-test", "scopes": []string{"read"}, "expires_in_days": 30,
	}, admin)
	if w.Code != http.StatusCreated {
		t.Fatalf("create token: status=%d body=%s", w.Code, w.Body.String())
	}
	var created struct {
		Token string `json:"token"`
		Item  struct {
			ID string `json:"id"`
		} `json:"item"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(created.Token, "spool_mcp_") || created.Item.ID == "" {
		t.Fatalf("created = %+v", created)
	}

	w = e.do(t, http.MethodGet, "/api/v1/mcp/tokens", nil, admin)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "api-test") {
		t.Fatalf("list tokens: status=%d body=%s", w.Code, w.Body.String())
	}

	w = mcpRequest(t, e, "", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize"})
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status=%d", w.Code)
	}

	init := map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": map[string]any{"protocolVersion": "2025-03-26"}}
	w = mcpRequest(t, e, created.Token, init)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "protocolVersion") {
		t.Fatalf("initialize: status=%d body=%s", w.Code, w.Body.String())
	}

	list := map[string]any{"jsonrpc": "2.0", "id": 2, "method": "tools/list"}
	w = mcpRequest(t, e, created.Token, list)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "hosts_list") || strings.Contains(w.Body.String(), "audit_list") {
		t.Fatalf("tools/list: status=%d body=%s", w.Code, w.Body.String())
	}

	call := map[string]any{
		"jsonrpc": "2.0", "id": 3, "method": "tools/call",
		"params": map[string]any{"name": "spool_overview", "arguments": map[string]any{}},
	}
	w = mcpRequest(t, e, created.Token, call)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "structuredContent") {
		t.Fatalf("tools/call: status=%d body=%s", w.Code, w.Body.String())
	}

	if n := e.auditCount(t, "mcp.token.create"); n != 1 {
		t.Fatalf("token create audit = %d", n)
	}
	if n := e.auditCount(t, "mcp.call"); n < 1 {
		t.Fatalf("mcp.call audit = %d", n)
	}

	w = e.do(t, http.MethodPost, "/api/v1/mcp/tokens/"+created.Item.ID+"/revoke", nil, admin)
	if w.Code != http.StatusNoContent {
		t.Fatalf("revoke: status=%d body=%s", w.Code, w.Body.String())
	}
	w = mcpRequest(t, e, created.Token, init)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("revoked token status=%d body=%s", w.Code, w.Body.String())
	}
}

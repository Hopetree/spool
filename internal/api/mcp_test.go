package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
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
	if w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("mcp response should disable caching, got %q", w.Header().Get("Cache-Control"))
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

	operator := ensureOperator(t, e)
	if w := e.do(t, http.MethodPut, "/api/v1/mcp/tokens/"+created.Item.ID, map[string]any{
		"name": "should-fail", "scopes": []string{"read"}, "expires_at": time.Now().Add(time.Hour).UnixMilli(),
	}, operator); w.Code != http.StatusForbidden {
		t.Fatalf("operator update token status = %d, want 403", w.Code)
	}

	expiresAt := time.Now().Add(24 * time.Hour).UnixMilli()
	w = e.do(t, http.MethodPut, "/api/v1/mcp/tokens/"+created.Item.ID, map[string]any{
		"name": "api-test-edited", "scopes": []string{"read", "execute"}, "expires_at": expiresAt,
	}, admin)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "api-test-edited") || !strings.Contains(w.Body.String(), "execute") {
		t.Fatalf("update token: status=%d body=%s", w.Code, w.Body.String())
	}
	if w = mcpRequest(t, e, created.Token, init); w.Code != http.StatusOK {
		t.Fatalf("token should survive metadata update: status=%d", w.Code)
	}

	w = e.do(t, http.MethodPost, "/api/v1/mcp/tokens/"+created.Item.ID+"/rotate", nil, admin)
	if w.Code != http.StatusOK {
		t.Fatalf("rotate token: status=%d body=%s", w.Code, w.Body.String())
	}
	var rotated struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &rotated); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(rotated.Token, "spool_mcp_") || rotated.Token == created.Token {
		t.Fatalf("rotated token = %+v", rotated)
	}
	if w = mcpRequest(t, e, created.Token, init); w.Code != http.StatusUnauthorized {
		t.Fatalf("old token should be invalid after rotate: status=%d", w.Code)
	}
	if w = mcpRequest(t, e, rotated.Token, init); w.Code != http.StatusOK {
		t.Fatalf("new token should work after rotate: status=%d body=%s", w.Code, w.Body.String())
	}

	w = e.do(t, http.MethodPost, "/api/v1/mcp/tokens/"+created.Item.ID+"/revoke", nil, admin)
	if w.Code != http.StatusNoContent {
		t.Fatalf("revoke: status=%d body=%s", w.Code, w.Body.String())
	}
	w = mcpRequest(t, e, rotated.Token, init)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("revoked token status=%d body=%s", w.Code, w.Body.String())
	}
	if w = e.do(t, http.MethodPut, "/api/v1/mcp/tokens/"+created.Item.ID, map[string]any{
		"name": "revoked-edit", "scopes": []string{"read"}, "expires_at": nil,
	}, admin); w.Code != http.StatusBadRequest {
		t.Fatalf("revoked token update status=%d, want 400", w.Code)
	}
	if w = e.do(t, http.MethodPost, "/api/v1/mcp/tokens/"+created.Item.ID+"/rotate", nil, admin); w.Code != http.StatusBadRequest {
		t.Fatalf("revoked token rotate status=%d, want 400", w.Code)
	}

	w = e.do(t, http.MethodDelete, "/api/v1/mcp/tokens/"+created.Item.ID, nil, admin)
	if w.Code != http.StatusNoContent {
		t.Fatalf("delete token: status=%d body=%s", w.Code, w.Body.String())
	}
	w = e.do(t, http.MethodGet, "/api/v1/mcp/tokens", nil, admin)
	if w.Code != http.StatusOK || strings.Contains(w.Body.String(), "api-test-edited") {
		t.Fatalf("deleted token still listed: %s", w.Body.String())
	}
	for _, action := range []string{"mcp.token.update", "mcp.token.rotate", "mcp.token.delete"} {
		if n := e.auditCount(t, action); n != 1 {
			t.Fatalf("%s audit = %d", action, n)
		}
	}
}

func TestMCPAllowsBrowserExtensionOrigin(t *testing.T) {
	e := newTestEnv(t)
	admin := adminCookie(t, e)
	token := createMCPToken(t, e, admin, "extension", []string{"read"})
	body := []byte(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26"}}`)
	req := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Origin", "chrome-extension://abcdefghijklmnop")
	w := httptest.NewRecorder()
	e.router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("extension origin status = %d, body = %s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "protocolVersion") {
		t.Fatalf("extension origin response = %s", w.Body.String())
	}
}

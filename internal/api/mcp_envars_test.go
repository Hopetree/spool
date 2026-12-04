package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func createMCPTokenForUser(t *testing.T, e *testEnv, admin *http.Cookie, name, username string, scopes []string) string {
	t.Helper()
	var userID string
	if err := e.store.DB.Get(&userID, `SELECT id FROM users WHERE username = ?`, username); err != nil {
		t.Fatal(err)
	}
	w := e.do(t, http.MethodPost, "/api/v1/mcp/tokens", map[string]any{
		"name": name, "user_id": userID, "scopes": scopes, "expires_in_days": 1,
	}, admin)
	if w.Code != http.StatusCreated {
		t.Fatalf("create token for %s: status=%d body=%s", username, w.Code, w.Body.String())
	}
	var body struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body.Token
}

func TestMCPEnvarTools(t *testing.T) {
	e := newTestEnv(t)
	admin := adminCookie(t, e)
	adminToken := createMCPToken(t, e, admin, "env-admin", []string{"read", "execute", "admin"})

	created := mcpManageOK(t, e, adminToken, "envars_create", map[string]any{
		"name": "SP_MCP_VISIBLE", "value": "visible", "description": "created via mcp", "sensitive": false,
	})
	createdID := created["id"].(string)
	if created["name"] != "SP_MCP_VISIBLE" || created["sensitive"] != false {
		t.Fatalf("envars_create = %+v", created)
	}
	secret := mcpManageOK(t, e, adminToken, "envars_create", map[string]any{
		"name": "SP_MCP_SECRET", "value": "hidden-value", "description": "secret", "sensitive": true,
	})
	raw, _ := json.Marshal(secret)
	if strings.Contains(string(raw), "hidden-value") {
		t.Fatalf("sensitive value leaked: %s", raw)
	}

	ensureUser(t, e, "viewer1", "viewer")
	viewerToken := createMCPTokenForUser(t, e, admin, "env-viewer", "viewer1", []string{"read"})
	listed := mcpManageOK(t, e, viewerToken, "envars_list", map[string]any{})
	items := listed["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("viewer envars_list = %+v", listed)
	}
	found := map[string]map[string]any{}
	for _, item := range items {
		entry := item.(map[string]any)
		found[entry["name"].(string)] = entry
	}
	if found["SP_MCP_VISIBLE"]["value"] != "visible" {
		t.Fatalf("non-sensitive value missing: %+v", found["SP_MCP_VISIBLE"])
	}
	if _, ok := found["SP_MCP_SECRET"]["value"]; ok {
		t.Fatalf("sensitive value leaked in list: %+v", found["SP_MCP_SECRET"])
	}
	got := mcpManageOK(t, e, viewerToken, "envars_get", map[string]any{"name": "SP_MCP_VISIBLE"})
	if got["value"] != "visible" || got["description"] != "created via mcp" {
		t.Fatalf("envars_get by name = %+v", got)
	}

	if call := mcpToolCall(t, e, viewerToken, "envars_create", map[string]any{
		"name": "SP_NOPE", "value": "x",
	}); call.Error == nil {
		t.Fatalf("viewer envars_create should be denied: %+v", call)
	}

	ensureOperator(t, e)
	operatorToken := createMCPTokenForUser(t, e, admin, "env-operator", "operator1", []string{"read", "execute"})
	if call := mcpToolCall(t, e, operatorToken, "envars_delete", map[string]any{"id": createdID}); call.Error == nil {
		t.Fatalf("operator envars_delete should be denied: %+v", call)
	}
	mcpManageOK(t, e, operatorToken, "envars_list", map[string]any{})

	updated := mcpManageOK(t, e, adminToken, "envars_update", map[string]any{
		"id": createdID, "description": "updated",
	})
	if updated["description"] != "updated" {
		t.Fatalf("envars_update = %+v", updated)
	}
	afterUpdate := mcpManageOK(t, e, adminToken, "envars_get", map[string]any{"id": createdID})
	if afterUpdate["value"] != "visible" || afterUpdate["sensitive"] != false {
		t.Fatalf("envars_update should preserve value/sensitive: %+v", afterUpdate)
	}

	imported := mcpManageOK(t, e, adminToken, "envars_import", map[string]any{
		"rows": []map[string]any{
			{"name": "SP_MCP_IMPORT", "value": "imp"},
			{"name": "SP_MCP_VISIBLE", "value": "dup"},
		},
	})
	if imported["created_count"] != float64(1) || imported["failed_count"] != float64(1) {
		t.Fatalf("envars_import = %+v", imported)
	}

	if deleted := mcpManageOK(t, e, adminToken, "envars_delete", map[string]any{"id": createdID}); deleted["deleted"] != true {
		t.Fatalf("envars_delete = %+v", deleted)
	}
	w := mcpRequest(t, e, adminToken, map[string]any{
		"jsonrpc": "2.0", "id": 8, "method": "tools/call",
		"params": map[string]any{"name": "envars_get", "arguments": map[string]any{"id": createdID}},
	})
	if !strings.Contains(w.Body.String(), "环境变量不存在") {
		t.Fatalf("deleted envars_get = %s", w.Body.String())
	}
}

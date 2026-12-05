package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestMCPNotifyChannelTools(t *testing.T) {
	e := newTestEnv(t)
	admin := adminCookie(t, e)
	adminToken := createMCPToken(t, e, admin, "notify-admin", []string{"read", "execute", "admin"})

	ensureUser(t, e, "viewer1", "viewer")
	viewerToken := createMCPTokenForUser(t, e, admin, "notify-viewer", "viewer1", []string{"read"})
	ensureOperator(t, e)
	operatorToken := createMCPTokenForUser(t, e, admin, "notify-operator", "operator1", []string{"read", "execute"})

	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	created := mcpManageOK(t, e, adminToken, "notify_channels_create", map[string]any{
		"name": "mcp-hook", "type": "webhook", "url": srv.URL, "secret": "sign-token", "enabled": true,
	})
	channelID := created["id"].(string)
	if created["type"] != "webhook" || created["has_secret"] != true {
		t.Fatalf("notify_channels_create = %+v", created)
	}
	raw, _ := json.Marshal(created)
	if strings.Contains(string(raw), srv.URL) || strings.Contains(string(raw), "sign-token") {
		t.Fatalf("create response leaked config: %s", raw)
	}

	// Read-only users can list and get metadata, but not write.
	list := mcpManageOK(t, e, viewerToken, "notify_channels_list", map[string]any{})
	items := list["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("viewer list = %+v", list)
	}
	item := items[0].(map[string]any)
	if _, ok := item["url"]; ok {
		t.Fatalf("list leaked url: %+v", item)
	}
	got := mcpManageOK(t, e, viewerToken, "notify_channels_get", map[string]any{"id": channelID})
	if got["name"] != "mcp-hook" {
		t.Fatalf("notify_channels_get = %+v", got)
	}
	if _, ok := got["email"]; ok {
		t.Fatalf("get leaked email config: %+v", got)
	}
	if call := mcpToolCall(t, e, viewerToken, "notify_channels_create", map[string]any{
		"name": "nope", "type": "webhook", "url": srv.URL,
	}); call.Error == nil {
		t.Fatalf("viewer notify create should be denied: %+v", call)
	}
	if call := mcpToolCall(t, e, operatorToken, "notify_channels_delete", map[string]any{"id": channelID}); call.Error == nil {
		t.Fatalf("operator notify delete should be denied: %+v", call)
	}

	// Partial update preserves the omitted URL and secret.
	updated := mcpManageOK(t, e, adminToken, "notify_channels_update", map[string]any{
		"id": channelID, "name": "mcp-hook-2",
	})
	if updated["name"] != "mcp-hook-2" || updated["has_secret"] != true {
		t.Fatalf("notify_channels_update = %+v", updated)
	}

	testResult := mcpManageOK(t, e, adminToken, "notify_channels_test", map[string]any{"id": channelID})
	if testResult["ok"] != true {
		t.Fatalf("notify_channels_test = %+v", testResult)
	}
	if atomic.LoadInt32(&hits) == 0 {
		t.Fatal("test notification did not reach the webhook")
	}

	email := mcpManageOK(t, e, adminToken, "notify_channels_create", map[string]any{
		"name": "mcp-mail", "type": "email",
		"email": map[string]any{
			"host": "smtp.example.com", "port": 465, "username": "sender@example.com",
			"from": "sender@example.com", "from_name": "Spool", "tls": "ssl",
			"to": []string{"ops@example.com"},
		},
	})
	if email["type"] != "email" || email["has_secret"] != false {
		t.Fatalf("email channel = %+v", email)
	}
	emailID := email["id"].(string)

	mcpManageOK(t, e, adminToken, "notify_channels_delete", map[string]any{"id": channelID})
	mcpManageOK(t, e, adminToken, "notify_channels_delete", map[string]any{"id": emailID})
	list = mcpManageOK(t, e, adminToken, "notify_channels_list", map[string]any{})
	if list["total"] != float64(0) {
		t.Fatalf("channels not deleted: %+v", list)
	}
}

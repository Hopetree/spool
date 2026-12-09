package api

import (
	"encoding/json"
	"net/http"
	"strings"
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

	smtpHost, smtpPort, smtpRecipients := startAPITestSMTP(t)

	created := mcpManageOK(t, e, adminToken, "notify_channels_create", map[string]any{
		"name": "mcp-mail", "type": "email", "secret": "smtp-password", "enabled": true,
		"email": map[string]any{
			"host": smtpHost, "port": smtpPort, "from": "spool@example.com",
			"from_name": "Spool", "tls": "none",
		},
	})
	channelID := created["id"].(string)
	if created["type"] != "email" || created["has_secret"] != true {
		t.Fatalf("notify_channels_create = %+v", created)
	}
	raw, _ := json.Marshal(created)
	if strings.Contains(string(raw), smtpHost) || strings.Contains(string(raw), "smtp-password") {
		t.Fatalf("create response leaked config: %s", raw)
	}

	// Read-only users can list, get and discover recipients, but not write.
	list := mcpManageOK(t, e, viewerToken, "notify_channels_list", map[string]any{})
	items := list["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("viewer list = %+v", list)
	}
	item := items[0].(map[string]any)
	if _, ok := item["email"]; ok {
		t.Fatalf("list leaked email config: %+v", item)
	}
	got := mcpManageOK(t, e, viewerToken, "notify_channels_get", map[string]any{"id": channelID})
	if got["name"] != "mcp-mail" {
		t.Fatalf("notify_channels_get = %+v", got)
	}
	if call := mcpToolCall(t, e, viewerToken, "notify_channels_create", map[string]any{
		"name": "nope", "type": "email",
		"email": map[string]any{"host": smtpHost, "from": "a@b.com"},
	}); call.Error == nil {
		t.Fatalf("viewer notify create should be denied: %+v", call)
	}
	if call := mcpToolCall(t, e, operatorToken, "notify_channels_delete", map[string]any{"id": channelID}); call.Error == nil {
		t.Fatalf("operator notify delete should be denied: %+v", call)
	}

	// Partial update preserves the omitted SMTP config and secret.
	updated := mcpManageOK(t, e, adminToken, "notify_channels_update", map[string]any{
		"id": channelID, "name": "mcp-mail-2",
	})
	if updated["name"] != "mcp-mail-2" || updated["has_secret"] != true {
		t.Fatalf("notify_channels_update = %+v", updated)
	}

	// Recipients are users with their own email; the list does not expose it.
	w := e.do(t, http.MethodPost, "/api/v1/users", map[string]any{
		"username": "rcpt", "display_name": "接收人", "email": "rcpt@example.com",
		"role": "operator", "password": "rcptpass123",
	}, admin)
	if w.Code != http.StatusCreated {
		t.Fatalf("create user = %d %s", w.Code, w.Body.String())
	}
	var user map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &user)
	recipients := mcpManageOK(t, e, viewerToken, "notify_recipients_list", map[string]any{})
	recRaw, _ := json.Marshal(recipients)
	if strings.Contains(string(recRaw), "rcpt@example.com") || !strings.Contains(string(recRaw), `"has_email":true`) {
		t.Fatalf("notify_recipients_list = %s", recRaw)
	}
	users := mcpManageOK(t, e, adminToken, "users_list", map[string]any{})
	usersRaw, _ := json.Marshal(users)
	if strings.Contains(string(usersRaw), "rcpt@example.com") {
		t.Fatalf("users_list leaked email: %s", usersRaw)
	}

	if call := mcpToolCall(t, e, adminToken, "notify_channels_test", map[string]any{"id": channelID}); !call.Result.IsError {
		t.Fatalf("test without user should fail: %+v", call)
	}
	testResult := mcpManageOK(t, e, adminToken, "notify_channels_test", map[string]any{
		"id": channelID, "user_id": user["id"],
	})
	if testResult["ok"] != true {
		t.Fatalf("notify_channels_test = %+v", testResult)
	}
	if len(*smtpRecipients) == 0 || !strings.Contains(strings.Join(*smtpRecipients, ","), "rcpt@example.com") {
		t.Fatalf("SMTP recipients = %v", *smtpRecipients)
	}

	email := mcpManageOK(t, e, adminToken, "notify_channels_create", map[string]any{
		"name": "mcp-mail-3", "type": "email",
		"email": map[string]any{
			"host": "smtp.example.com", "port": 465, "from": "sender@example.com", "tls": "ssl",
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

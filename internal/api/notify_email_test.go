package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestEmailChannelApi(t *testing.T) {
	e := newTestEnv(t)
	admin := adminCookie(t, e)
	operator := ensureOperator(t, e)

	body := map[string]any{
		"name": "mail", "type": "email", "enabled": true, "secret": "smtp-password",
		"email": map[string]any{
			"host": "smtp.example.com", "port": 465, "username": "sender@example.com",
			"from": "sender@example.com", "from_name": "Spool", "tls": "ssl",
			"to": []string{"ops@example.com"},
		},
	}
	if w := e.do(t, http.MethodPost, "/api/v1/notify-channels", body, operator); w.Code != http.StatusForbidden {
		t.Fatalf("operator create status = %d, want 403", w.Code)
	}
	w := e.do(t, http.MethodPost, "/api/v1/notify-channels", body, admin)
	if w.Code != http.StatusCreated {
		t.Fatalf("create email channel status = %d, body = %s", w.Code, w.Body.String())
	}
	var created map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	email, _ := created["email"].(map[string]any)
	if email["host"] != "smtp.example.com" || email["port"] != float64(465) || created["has_secret"] != true {
		t.Fatalf("created = %+v", created)
	}
	if strings.Contains(w.Body.String(), "smtp-password") {
		t.Fatal("SMTP password leaked in API response")
	}

	w = e.do(t, http.MethodPut, "/api/v1/notify-channels/"+created["id"].(string), map[string]any{
		"name": "mail", "type": "email", "enabled": false,
		"email": map[string]any{
			"host": "smtp.example.com", "port": 465, "username": "sender@example.com",
			"from": "sender@example.com", "tls": "ssl", "to": []string{"ops@example.com"},
		},
	}, admin)
	if w.Code != http.StatusOK {
		t.Fatalf("update email channel status = %d, body = %s", w.Code, w.Body.String())
	}
	var updated map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &updated)
	if updated["has_secret"] != true || updated["enabled"] != false {
		t.Fatalf("updated = %+v", updated)
	}

	w = e.do(t, http.MethodPost, "/api/v1/notify-channels", map[string]any{
		"name": "bad-mail", "type": "email", "enabled": true,
		"email": map[string]any{"host": "smtp.example.com", "from": "not-an-email"},
	}, admin)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("invalid email channel status = %d, want 400", w.Code)
	}
}

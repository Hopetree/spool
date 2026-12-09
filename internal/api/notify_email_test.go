package api

import (
	"bufio"
	"encoding/json"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// startAPITestSMTP accepts SMTP deliveries and records recipients.
func startAPITestSMTP(t *testing.T) (string, int, *[]string) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	host, portText, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(portText)
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	recipients := &[]string{}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				write := func(line string) { _, _ = conn.Write([]byte(line + "\r\n")) }
				reader := bufio.NewReader(conn)
				write("220 test ESMTP")
				for {
					line, err := reader.ReadString('\n')
					if err != nil {
						return
					}
					command := strings.TrimSpace(line)
					upper := strings.ToUpper(command)
					switch {
					case strings.HasPrefix(upper, "EHLO"):
						write("250-test")
						write("250 OK")
					case strings.HasPrefix(upper, "AUTH"):
						write("235 Authentication successful")
					case strings.HasPrefix(upper, "RCPT TO:"):
						mu.Lock()
						*recipients = append(*recipients, strings.TrimSpace(command[len("RCPT TO:"):]))
						mu.Unlock()
						write("250 OK")
					case strings.HasPrefix(upper, "HELO"), strings.HasPrefix(upper, "MAIL FROM"):
						write("250 OK")
					case upper == "DATA":
						write("354 End data with <CR><LF>.<CR><LF>")
						for {
							part, err := reader.ReadString('\n')
							if err != nil {
								return
							}
							if strings.TrimRight(part, "\r\n") == "." {
								break
							}
						}
						write("250 OK")
					case upper == "QUIT":
						write("221 Bye")
						return
					default:
						write("250 OK")
					}
				}
			}(conn)
		}
	}()
	t.Cleanup(func() { _ = ln.Close() })
	return host, port, recipients
}

func TestEmailChannelApi(t *testing.T) {
	e := newTestEnv(t)
	admin := adminCookie(t, e)
	operator := ensureOperator(t, e)
	host, port, recipients := startAPITestSMTP(t)

	body := map[string]any{
		"name": "mail", "type": "email", "enabled": true, "secret": "smtp-password",
		"email": map[string]any{
			"host": host, "port": port, "username": "sender@example.com",
			"from": "sender@example.com", "from_name": "Spool", "tls": "none",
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
	if email["host"] != host || email["port"] != float64(port) || created["has_secret"] != true {
		t.Fatalf("created = %+v", created)
	}
	if strings.Contains(w.Body.String(), "smtp-password") {
		t.Fatal("SMTP password leaked in API response")
	}
	if _, ok := email["to"]; ok {
		t.Fatalf("channel must not contain recipients: %+v", email)
	}

	w = e.do(t, http.MethodPut, "/api/v1/notify-channels/"+created["id"].(string), map[string]any{
		"name": "mail", "type": "email", "enabled": false,
		"email": map[string]any{
			"host": host, "port": port, "username": "sender@example.com",
			"from": "sender@example.com", "tls": "none",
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
		"email": map[string]any{"host": host, "from": "not-an-email"},
	}, admin)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("invalid email channel status = %d, want 400", w.Code)
	}
	w = e.do(t, http.MethodPost, "/api/v1/notify-channels", map[string]any{
		"name": "hook", "type": "webhook", "enabled": true,
	}, admin)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("non-email channel status = %d, want 400", w.Code)
	}

	// Create a recipient user and send a test message to that user's email.
	w = e.do(t, http.MethodPost, "/api/v1/users", map[string]any{
		"username": "rcpt", "display_name": "接收人", "email": "rcpt@example.com",
		"role": "operator", "password": "rcptpass123",
	}, admin)
	if w.Code != http.StatusCreated {
		t.Fatalf("create user status = %d, body = %s", w.Code, w.Body.String())
	}
	var user map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &user)
	if user["email"] != "rcpt@example.com" {
		t.Fatalf("user email = %+v", user)
	}

	w = e.do(t, http.MethodPost, "/api/v1/notify-channels/"+created["id"].(string)+"/test",
		map[string]any{"user_id": user["id"]}, admin)
	if w.Code != http.StatusOK {
		t.Fatalf("test channel status = %d, body = %s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "rcpt@example.com") {
		t.Fatalf("test response = %s", w.Body.String())
	}
	if len(*recipients) == 0 || !strings.Contains(strings.Join(*recipients, ","), "rcpt@example.com") {
		t.Fatalf("SMTP recipients = %v", *recipients)
	}

	// The recipients endpoint exposes display metadata but not the address.
	w = e.do(t, http.MethodGet, "/api/v1/notify-recipients", nil, operator)
	if w.Code != http.StatusOK {
		t.Fatalf("recipients status = %d", w.Code)
	}
	if strings.Contains(w.Body.String(), "rcpt@example.com") {
		t.Fatalf("recipients leaked email: %s", w.Body.String())
	}
	if !strings.Contains(w.Body.String(), `"has_email":true`) {
		t.Fatalf("recipients = %s", w.Body.String())
	}
}

func TestProfileEmailApi(t *testing.T) {
	e := newTestEnv(t)
	admin := adminCookie(t, e)
	w := e.do(t, http.MethodPut, "/api/v1/auth/profile", map[string]any{"email": "admin@example.com"}, admin)
	if w.Code != http.StatusOK {
		t.Fatalf("update profile status = %d, body = %s", w.Code, w.Body.String())
	}
	var view map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &view)
	if view["email"] != "admin@example.com" {
		t.Fatalf("profile = %+v", view)
	}
	w = e.do(t, http.MethodGet, "/api/v1/auth/me", nil, admin)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "admin@example.com") {
		t.Fatalf("me = %d %s", w.Code, w.Body.String())
	}
	if w := e.do(t, http.MethodPut, "/api/v1/auth/profile", map[string]any{"email": "bad"}, admin); w.Code != http.StatusBadRequest {
		t.Fatalf("invalid email status = %d", w.Code)
	}
}

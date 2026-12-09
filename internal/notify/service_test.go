package notify

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Hopetree/spool/internal/credential"
	"github.com/Hopetree/spool/internal/store"
)

func newNotifyFixture(t *testing.T, baseURL string) (*Service, *store.Store) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(); err != nil {
		t.Fatal(err)
	}
	cipher, err := credential.NewCipher(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	creds := credential.NewService(st.DB, cipher)
	return NewService(st.DB, creds, baseURL), st
}

func TestChannelCRUDAndSecret(t *testing.T) {
	svc, _ := newNotifyFixture(t, "")
	ctx := context.Background()
	ch, err := svc.Create(ctx, Input{
		Name: "mail", Type: "email", Secret: "smtp-password", Enabled: true,
		Email: EmailConfig{
			Host: "smtp.example.com", Port: 465, Username: "sender@example.com",
			From: "sender@example.com", FromName: "Spool", TLS: "ssl",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !ch.HasSecret || ch.Email == nil || ch.Email.Host != "smtp.example.com" {
		t.Fatalf("channel = %+v", ch)
	}
	raw, _ := json.Marshal(ch)
	if strings.Contains(string(raw), "smtp-password") {
		t.Fatal("secret leaked in JSON")
	}
	updated, err := svc.Update(ctx, ch.ID, Input{
		Name: "mail2", Type: "email", Enabled: false,
		Email: EmailConfig{
			Host: "smtp.example.com", Port: 587, From: "sender@example.com", TLS: "starttls",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !updated.HasSecret || updated.Enabled || updated.Name != "mail2" {
		t.Fatalf("updated = %+v", updated)
	}
	list, err := svc.List(ctx)
	if err != nil || len(list) != 1 {
		t.Fatalf("list = %v err=%v", list, err)
	}
	if err := svc.Delete(ctx, ch.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Get(ctx, ch.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("get deleted = %v", err)
	}
}

func TestEmailChannelValidation(t *testing.T) {
	svc, _ := newNotifyFixture(t, "")
	ctx := context.Background()
	invalid := []Input{
		{Name: "bad", Type: "webhook", Enabled: true, Email: EmailConfig{Host: "smtp.example.com", From: "a@b.com"}},
		{Name: "bad", Type: "email", Enabled: true, Email: EmailConfig{From: "a@b.com", TLS: "ssl"}},
		{Name: "bad", Type: "email", Enabled: true, Email: EmailConfig{Host: "smtp.example.com", From: "not-an-email", TLS: "ssl"}},
		{Name: "bad", Type: "email", Enabled: true, Email: EmailConfig{Host: "smtp.example.com", From: "a@b.com", TLS: "ftp"}},
		{Name: "bad", Type: "email", Enabled: true, Email: EmailConfig{Host: "smtp.example.com", Port: 70000, From: "a@b.com", TLS: "ssl"}},
	}
	for i, in := range invalid {
		if _, err := svc.Create(ctx, in); err == nil {
			t.Fatalf("invalid channel case %d should fail", i)
		}
	}
	// Type is optional and defaults to email; port is derived from TLS.
	ch, err := svc.Create(ctx, Input{
		Name: "defaults", Enabled: true,
		Email: EmailConfig{Host: "smtp.example.com", From: "a@b.com", TLS: "starttls"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if ch.Type != "email" || ch.Email.Port != 587 {
		t.Fatalf("defaults = %+v", ch)
	}
}

func startTestSMTPServer(t *testing.T) (string, int, <-chan string) {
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
	messages := make(chan string, 8)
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
					command := strings.TrimRight(line, "\r\n")
					upper := strings.ToUpper(command)
					switch {
					case strings.HasPrefix(upper, "EHLO"):
						write("250-test")
						write("250 OK")
					case strings.HasPrefix(upper, "HELO"),
						strings.HasPrefix(upper, "MAIL FROM"),
						strings.HasPrefix(upper, "RCPT TO"):
						write("250 OK")
					case upper == "DATA":
						write("354 End data with <CR><LF>.<CR><LF>")
						var body strings.Builder
						for {
							part, err := reader.ReadString('\n')
							if err != nil {
								return
							}
							if strings.TrimRight(part, "\r\n") == "." {
								break
							}
							body.WriteString(part)
						}
						messages <- body.String()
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
	return host, port, messages
}

func TestEmailSend(t *testing.T) {
	host, port, messages := startTestSMTPServer(t)
	svc, _ := newNotifyFixture(t, "")
	ch, err := svc.Create(context.Background(), Input{
		Name: "mail", Type: "email", Enabled: true,
		Email: EmailConfig{
			Host: host, Port: port, From: "spool@example.com", FromName: "Spool", TLS: "none",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	_, resp, err := svc.Send(context.Background(), *ch, "第一行\n第二行", []string{"ops@example.com", "dev@example.com"})
	if err != nil {
		t.Fatalf("send email: %v", err)
	}
	if !strings.Contains(resp, "邮件已发送") {
		t.Fatalf("response = %q", resp)
	}
	select {
	case message := <-messages:
		if !strings.Contains(message, "From: ") ||
			!strings.Contains(message, "To: ops@example.com, dev@example.com") ||
			!strings.Contains(message, "Subject: ") {
			t.Fatalf("message headers = %q", message)
		}
		parts := strings.SplitN(message, "\r\n\r\n", 2)
		if len(parts) != 2 {
			t.Fatalf("message body missing: %q", message)
		}
		encoded := strings.ReplaceAll(parts[1], "\r\n", "")
		decoded, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil || string(decoded) != "第一行\n第二行" {
			t.Fatalf("message body = %q err=%v", decoded, err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("SMTP server did not receive the message")
	}
}

func insertUser(t *testing.T, st *store.Store, id, email string, enabled bool) {
	t.Helper()
	now := time.Now().UnixMilli()
	_, err := st.DB.Exec(`INSERT INTO users (id, username, display_name, email, password_hash, role, enabled, must_change_password, created_at, updated_at)
		VALUES (?, ?, ?, ?, 'x', 'operator', ?, 0, ?, ?)`, id, id, id, email, enabled, now, now)
	if err != nil {
		t.Fatal(err)
	}
}

func TestNotifyExecutionUsesSelectedUserEmails(t *testing.T) {
	host, port, messages := startTestSMTPServer(t)
	svc, st := newNotifyFixture(t, "http://spool.test")
	ch, err := svc.Create(context.Background(), Input{
		Name: "mail", Type: "email", Enabled: true,
		Email: EmailConfig{Host: host, Port: port, From: "spool@example.com", TLS: "none"},
	})
	if err != nil {
		t.Fatal(err)
	}
	insertUser(t, st, "u1", "one@example.com", true)
	insertUser(t, st, "u2", "two@example.com", true)
	insertUser(t, st, "u3", "", true)
	insertUser(t, st, "u4", "disabled@example.com", false)
	now := time.Now().UnixMilli()
	_, err = st.DB.Exec(`INSERT INTO schedules (id, name, target_kind, target_ref_id, cron_expr,
		notify_channel_ids_json, notify_user_ids_json, notify_events, created_at, updated_at)
		VALUES ('s1', 'job', 'tool', 't1', '* * * * *', ?, '["u1","u2","u3","u4"]', 'failure', ?, ?)`,
		`["`+ch.ID+`"]`, now, now)
	if err != nil {
		t.Fatal(err)
	}

	svc.NotifyExecution(context.Background(), ExecutionNotice{ID: "e1", Name: "job", Status: "success", ScheduleID: "s1"})
	time.Sleep(150 * time.Millisecond)
	select {
	case <-messages:
		t.Fatal("success should not notify")
	default:
	}

	svc.NotifyExecution(context.Background(), ExecutionNotice{
		ID: "e2", Name: "job", Status: "failed", ScheduleID: "s1", HostTotal: 1, HostFailed: 1, ErrorSummary: "1 台失败",
	})
	select {
	case message := <-messages:
		if !strings.Contains(message, "one@example.com") || !strings.Contains(message, "two@example.com") {
			t.Fatalf("recipients missing: %q", message)
		}
		if strings.Contains(message, "disabled@example.com") {
			t.Fatalf("disabled user should be skipped: %q", message)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("failure notification was not sent")
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		var deliveries int
		_ = st.DB.Get(&deliveries, `SELECT count(*) FROM notify_deliveries WHERE execution_id = 'e2' AND status = 'success'`)
		if deliveries == 1 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("delivery record missing")
}

func TestTestChannelRequiresUser(t *testing.T) {
	host, port, messages := startTestSMTPServer(t)
	svc, st := newNotifyFixture(t, "")
	ch, err := svc.Create(context.Background(), Input{
		Name: "mail", Type: "email", Enabled: true,
		Email: EmailConfig{Host: host, Port: port, From: "spool@example.com", TLS: "none"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Test(context.Background(), ch.ID, ""); err == nil {
		t.Fatal("empty user should fail")
	}
	insertUser(t, st, "noemail", "", true)
	if _, err := svc.Test(context.Background(), ch.ID, "noemail"); err == nil {
		t.Fatal("user without email should fail")
	}
	insertUser(t, st, "ok", "ok@example.com", true)
	if _, err := svc.Test(context.Background(), ch.ID, "ok"); err != nil {
		t.Fatalf("test channel: %v", err)
	}
	select {
	case message := <-messages:
		if !strings.Contains(message, "ok@example.com") || !strings.Contains(message, "Subject: ") {
			t.Fatalf("test message = %q", message)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("test message not received")
	}
}

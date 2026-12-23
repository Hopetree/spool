package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Hopetree/spool/internal/auth"
	"github.com/Hopetree/spool/internal/schedule"
	"github.com/Hopetree/spool/internal/sshx"
	"github.com/Hopetree/spool/internal/store"
)

func newMCPTestService(t *testing.T) (*Service, *store.Store, string, string) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(); err != nil {
		t.Fatal(err)
	}
	adminID := store.NewULID()
	viewerID := store.NewULID()
	now := time.Now().UnixMilli()
	for _, user := range []struct {
		id, username, role string
		mustChange         bool
	}{
		{adminID, "admin", "admin", false},
		{viewerID, "viewer", "viewer", false},
	} {
		_, err := st.DB.Exec(`INSERT INTO users
			(id, username, display_name, password_hash, role, enabled, must_change_password, created_at, updated_at)
			VALUES (?, ?, ?, 'x', ?, 1, ?, ?, ?)`,
			user.id, user.username, user.username, user.role, user.mustChange, now, now)
		if err != nil {
			t.Fatal(err)
		}
	}
	svc := &Service{db: st.DB, version: "test", nowFn: func() time.Time { return time.UnixMilli(now) }}
	return svc, st, adminID, viewerID
}

func TestTokenLifecycleAndAuthentication(t *testing.T) {
	svc, st, adminID, _ := newMCPTestService(t)
	ctx := context.Background()
	token, plaintext, err := svc.CreateToken(ctx, TokenInput{
		Name: "desktop", UserID: adminID, Scopes: []string{"read"}, ExpiresInDays: 30,
	}, adminID)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(plaintext, "spool_mcp_") || token.Name != "desktop" {
		t.Fatalf("token = %+v plaintext=%q", token, plaintext)
	}
	var stored string
	if err := st.DB.Get(&stored, `SELECT token_hash FROM mcp_tokens WHERE id = ?`, token.ID); err != nil {
		t.Fatal(err)
	}
	if stored == plaintext || stored == "" {
		t.Fatal("token was not hashed")
	}
	info, err := svc.Authenticate(ctx, plaintext, "127.0.0.1", "test-client")
	if err != nil {
		t.Fatal(err)
	}
	if info.User.ID != adminID || !info.Scopes["read"] {
		t.Fatalf("info = %+v", info)
	}
	items, err := svc.ListTokens(ctx)
	if err != nil || len(items) != 1 {
		t.Fatalf("items=%+v err=%v", items, err)
	}
	if info, err := svc.Authenticate(ctx, plaintext, "127.0.0.1", "test-client"); err != nil || info.User.Username != "admin" {
		t.Fatalf("auth after use: %+v %v", info, err)
	}
	var lastUsed *int64
	if err := st.DB.Get(&lastUsed, `SELECT last_used_at FROM mcp_tokens WHERE id = ?`, token.ID); err != nil {
		t.Fatal(err)
	}
	if lastUsed == nil {
		t.Fatal("last_used_at was not updated")
	}
	if err := svc.RevokeToken(ctx, token.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Authenticate(ctx, plaintext, "", ""); err != ErrUnauthorized {
		t.Fatalf("err = %v", err)
	}
}

func TestTokenExpiryAndValidation(t *testing.T) {
	svc, st, adminID, _ := newMCPTestService(t)
	ctx := context.Background()
	now := time.Now()
	svc.SetNowForTest(func() time.Time { return now })
	token, plaintext, err := svc.CreateToken(ctx, TokenInput{
		Name: "short", UserID: adminID, Scopes: []string{"read"}, ExpiresInDays: 1,
	}, adminID)
	if err != nil {
		t.Fatal(err)
	}
	_ = token
	now = now.Add(48 * time.Hour)
	if _, err := svc.Authenticate(ctx, plaintext, "", ""); err != ErrUnauthorized {
		t.Fatalf("expired token err = %v", err)
	}
	if _, _, err := svc.CreateToken(ctx, TokenInput{
		Name: "bad-scope", UserID: adminID, Scopes: []string{"root"},
	}, adminID); err == nil {
		t.Fatal("expected invalid scope")
	}
	disabledID := store.NewULID()
	_, _ = st.DB.Exec(`INSERT INTO users
		(id, username, display_name, password_hash, role, enabled, must_change_password, created_at, updated_at)
		VALUES (?, 'locked', 'locked', 'x', 'viewer', 1, 1, 1, 1)`, disabledID)
	if _, _, err := svc.CreateToken(ctx, TokenInput{Name: "locked", UserID: disabledID}, adminID); err == nil {
		t.Fatal("expected must-change-password user to be rejected")
	}
}

func TestProtocolInitializeAndToolsList(t *testing.T) {
	svc, _, adminID, viewerID := newMCPTestService(t)
	ctx := context.Background()
	viewer := &AuthInfo{User: auth.User{ID: viewerID, Username: "viewer", Role: "viewer"},
		Scopes: map[string]bool{"read": true}}
	admin := &AuthInfo{User: auth.User{ID: adminID, Username: "admin", Role: "admin"},
		Scopes: map[string]bool{"read": true, "admin": true}}
	operator := &AuthInfo{User: auth.User{ID: adminID, Username: "operator", Role: "operator"},
		Scopes: map[string]bool{"read": true}}

	resp, has := svc.HandleRPC(ctx, viewer, []byte(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05"}}`), CallMeta{})
	if !has || resp.Error != nil {
		t.Fatalf("initialize = %+v", resp)
	}
	result := resp.Result.(map[string]any)
	if result["protocolVersion"] != "2024-11-05" {
		t.Fatalf("version = %v", result["protocolVersion"])
	}
	instructions, _ := result["instructions"].(string)
	for _, want := range []string{"spool_overview", "tools_list", "tools_run", "executions_wait", "文件传输", "【问题反馈】", "mcp_feedback_list", "mcp_feedback_submit"} {
		if !strings.Contains(instructions, want) {
			t.Fatalf("initialize instructions missing %q: %s", want, instructions)
		}
	}

	resp, has = svc.HandleRPC(ctx, viewer, []byte(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`), CallMeta{})
	if !has || resp.Error != nil {
		t.Fatalf("tools/list = %+v", resp)
	}
	body, _ := json.Marshal(resp.Result)
	viewerBody := string(body)
	if !strings.Contains(viewerBody, "hosts_list") || !strings.Contains(viewerBody, "envars_list") ||
		!strings.Contains(viewerBody, "notify_channels_list") || !strings.Contains(viewerBody, "notify_channels_get") ||
		!strings.Contains(viewerBody, "notify_recipients_list") || !strings.Contains(viewerBody, "mcp_feedback_list") ||
		!strings.Contains(viewerBody, "mcp_feedback_submit") {
		t.Fatalf("tools = %s", viewerBody)
	}
	for _, name := range []string{"audit_list", "credentials_list", "notify_channels_create", "notify_channels_test", "envars_create", "envars_import", "mcp_feedback_update"} {
		if strings.Contains(viewerBody, `"name":"`+name+`"`) {
			t.Fatalf("viewer saw admin tool %s", name)
		}
	}

	resp, has = svc.HandleRPC(ctx, operator, []byte(`{"jsonrpc":"2.0","id":3,"method":"tools/list"}`), CallMeta{})
	operatorBody := mustJSON(t, resp.Result)
	if !has || !strings.Contains(operatorBody, "credentials_list") || !strings.Contains(operatorBody, "notify_channels_list") ||
		!strings.Contains(operatorBody, "notify_recipients_list") || strings.Contains(operatorBody, "audit_list") {
		t.Fatalf("operator tools = %+v", resp)
	}

	operatorExec := &AuthInfo{User: auth.User{ID: adminID, Username: "operator", Role: "operator"},
		Scopes: map[string]bool{"read": true, "execute": true}}
	resp, has = svc.HandleRPC(ctx, operatorExec, []byte(`{"jsonrpc":"2.0","id":6,"method":"tools/list"}`), CallMeta{})
	execBody := mustJSON(t, resp.Result)
	for _, name := range []string{"tools_create", "flows_create", "schedules_create", "tools_run", "credentials_list", "envars_list", "notify_recipients_list"} {
		if !strings.Contains(execBody, `"name":"`+name+`"`) {
			t.Fatalf("operator execute token missing %s", name)
		}
	}
	for _, name := range []string{"hosts_create", "host_groups_create", "credentials_create", "hosts_test", "audit_list", "envars_create", "envars_import", "notify_channels_create", "notify_channels_update", "notify_channels_delete", "notify_channels_test", "mcp_feedback_update"} {
		if strings.Contains(execBody, `"name":"`+name+`"`) {
			t.Fatalf("operator execute token saw admin tool %s", name)
		}
	}

	resp, has = svc.HandleRPC(ctx, admin, []byte(`{"jsonrpc":"2.0","id":3,"method":"tools/list"}`), CallMeta{})
	adminBody := mustJSON(t, resp.Result)
	if !has || !strings.Contains(adminBody, "audit_list") || !strings.Contains(adminBody, "credentials_list") ||
		!strings.Contains(adminBody, "envars_create") || !strings.Contains(adminBody, "envars_import") ||
		!strings.Contains(adminBody, "notify_channels_create") || !strings.Contains(adminBody, "mcp_feedback_update") {
		t.Fatalf("admin tools = %+v", resp)
	}

	resp, has = svc.HandleRPC(ctx, viewer, []byte(`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"audit_list","arguments":{}}}`), CallMeta{})
	if !has || resp.Error == nil || resp.Error.Code != -32003 {
		t.Fatalf("admin call as viewer = %+v", resp)
	}

	resp, has = svc.HandleRPC(ctx, admin, []byte(`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"spool_overview","arguments":{}}}`), CallMeta{})
	if !has || resp.Error != nil {
		t.Fatalf("overview = %+v", resp)
	}
	call, ok := resp.Result.(toolCallResult)
	if !ok || call.IsError {
		t.Fatalf("overview result = %#v", resp.Result)
	}
	if _, has := svc.HandleRPC(ctx, viewer, []byte(`{"jsonrpc":"2.0","method":"notifications/initialized"}`), CallMeta{}); has {
		t.Fatal("notification should not have a response")
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestCatalogUsesFunctionalCategories(t *testing.T) {
	svc, _, _, _ := newMCPTestService(t)
	counts := map[string]int{}
	for _, tool := range svc.Catalog() {
		counts[tool.Category]++
	}
	want := map[string]int{
		"平台概览":   1,
		"主机与凭据":  16,
		"工具管理":   12,
		"流程管理":   8,
		"定时任务":   9,
		"通知渠道":   7,
		"执行管理":   9,
		"文件传输":   2,
		"系统管理":   8,
		"MCP 反馈": 3,
	}
	for category, n := range want {
		if counts[category] != n {
			t.Fatalf("category %q count = %d, want %d (all=%v)", category, counts[category], n, counts)
		}
	}
	if _, ok := counts["执行操作"]; ok {
		t.Fatalf("execution tools must use functional categories, got %v", counts)
	}
	if total := len(svc.Catalog()); total != 75 {
		t.Fatalf("catalog total = %d, want 75", total)
	}
}

func TestScheduleNotificationErrorsIncludeHint(t *testing.T) {
	info := classifyToolError(&schedule.ValidationError{Message: "配置通知渠道后请选择通知对象"})
	if info.Code != "validation_error" {
		t.Fatalf("code = %q", info.Code)
	}
	for _, want := range []string{"notify_channel_ids", "notify_user_ids", "notify_recipients_list"} {
		if !strings.Contains(info.Hint, want) {
			t.Fatalf("hint missing %q: %s", want, info.Hint)
		}
	}
	info = classifyToolError(&schedule.ValidationError{Message: "包含不存在的通知渠道"})
	if !strings.Contains(info.Hint, "notify_channels_list") {
		t.Fatalf("channel hint = %s", info.Hint)
	}
}

func TestToolAnnotationsReflectWriteTools(t *testing.T) {
	svc, _, _, _ := newMCPTestService(t)
	found := map[string]toolDefinition{}
	for _, def := range svc.toolDefs() {
		found[def.Name] = def.public()
	}
	for _, name := range []string{"hosts_list", "tools_get", "audit_list", "notify_channels_list", "notify_recipients_list", "notify_channels_get"} {
		if found[name].Annotations["readOnlyHint"] != true {
			t.Fatalf("%s should be read-only: %v", name, found[name].Annotations)
		}
	}
	for _, name := range []string{"hosts_create", "hosts_delete", "tools_run", "schedules_update", "executions_retry", "envars_create", "envars_import", "notify_channels_create", "notify_channels_update", "notify_channels_delete", "notify_channels_test"} {
		if found[name].Annotations["readOnlyHint"] != false || found[name].Annotations["destructiveHint"] != true {
			t.Fatalf("%s should be a write tool: %v", name, found[name].Annotations)
		}
	}
}

func TestExecutionToolsAcceptBothIDAliasesInSchema(t *testing.T) {
	svc, _, _, _ := newMCPTestService(t)
	found := map[string]toolDefinition{}
	for _, def := range svc.toolDefs() {
		found[def.Name] = def
	}
	for _, name := range []string{
		"executions_get", "executions_events", "executions_log", "executions_cancel",
		"executions_rerun", "executions_retry", "executions_wait",
	} {
		def, ok := found[name]
		if !ok {
			t.Fatalf("missing tool %s", name)
		}
		props, _ := def.InputSchema["properties"].(map[string]any)
		for _, key := range []string{"execution_id", "id"} {
			prop, ok := props[key].(map[string]any)
			if !ok || strings.TrimSpace(prop["description"].(string)) == "" {
				t.Fatalf("%s missing %s alias schema: %+v", name, key, props)
			}
		}
		if required, _ := def.InputSchema["required"].([]string); len(required) > 0 {
			t.Fatalf("%s should let client omit either alias, required=%v", name, required)
		}
	}
}

func TestHostKeyErrorExposesFingerprintDetails(t *testing.T) {
	err := fmt.Errorf("probe: %w", &sshx.HostKeyError{
		Expected: "SHA256:old", Actual: "SHA256:new", KeyType: "ssh-ed25519", Changed: true,
	})
	info := classifyToolError(err)
	if info.Code != "host_key_mismatch" || !strings.Contains(info.Message, "SHA256:new") {
		t.Fatalf("info = %+v", info)
	}
	if info.Details["actual"] != "SHA256:new" || info.Details["key_type"] != "ssh-ed25519" {
		t.Fatalf("details = %+v", info.Details)
	}
	result := toolErrorResult(err)
	value, ok := result.StructuredContent.(map[string]any)
	if !ok || value["actual"] != "SHA256:new" || value["changed"] != true {
		t.Fatalf("structured = %#v", result.StructuredContent)
	}
	if !strings.Contains(fmt.Sprint(value["hint"]), "hosts_fingerprint_update") {
		t.Fatalf("hint = %v", value["hint"])
	}
}

func TestExecutionAdhocCommandHiddenFromViewer(t *testing.T) {
	svc, st, adminID, viewerID := newMCPTestService(t)
	ctx := context.Background()
	execID := store.NewULID()
	if _, err := st.DB.Exec(`INSERT INTO executions
		(id, kind, source, ref_id, schedule_id, name_snapshot, params_json, plan_json,
		 host_total, host_success, host_failed, host_cancelled, status, created_by, created_at)
		VALUES (?, 'adhoc', 'manual', '', '', '临时命令', ?, '{}', 1, 1, 0, 0, 'success', ?, ?)`,
		execID, `{"command":"echo secret-token"}`, adminID, time.Now().UnixMilli()); err != nil {
		t.Fatal(err)
	}
	viewer := &AuthInfo{User: auth.User{ID: viewerID, Username: "viewer", Role: "viewer"},
		Scopes: map[string]bool{"read": true}}
	admin := &AuthInfo{User: auth.User{ID: adminID, Username: "admin", Role: "admin"},
		Scopes: map[string]bool{"read": true, "admin": true}}

	viewerAll, err := svc.executionsList(ctx, viewer, map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	body := mustJSON(t, viewerAll)
	if strings.Contains(body, "secret-token") || strings.Contains(body, `"command"`) {
		t.Fatalf("viewer saw command: %s", body)
	}

	viewerSearch, err := svc.executionsList(ctx, viewer, map[string]any{"keyword": "secret-token"})
	if err != nil {
		t.Fatal(err)
	}
	if total := viewerSearch.(map[string]any)["total"]; total != int64(0) {
		t.Fatalf("viewer command keyword total = %v", total)
	}

	adminSearch, err := svc.executionsList(ctx, admin, map[string]any{"keyword": "secret-token"})
	if err != nil {
		t.Fatal(err)
	}
	if total := adminSearch.(map[string]any)["total"]; total != int64(1) {
		t.Fatalf("admin command keyword total = %v", total)
	}
	if body := mustJSON(t, adminSearch); !strings.Contains(body, "secret-token") {
		t.Fatalf("admin did not see command: %s", body)
	}
}

func TestEveryToolHasAgentGuide(t *testing.T) {
	svc, _, _, _ := newMCPTestService(t)
	defs := svc.toolDefs()
	if len(defs) != len(toolGuides) {
		t.Fatalf("tool guides = %d, tools = %d", len(toolGuides), len(defs))
	}
	seen := map[string]bool{}
	for _, def := range defs {
		if seen[def.Name] {
			t.Fatalf("duplicate tool %s", def.Name)
		}
		seen[def.Name] = true
		guide, ok := toolGuides[def.Name]
		if !ok {
			t.Fatalf("tool %s has no agent guide", def.Name)
		}
		if len([]rune(def.Description)) < 30 {
			t.Fatalf("tool %s description is too short: %q", def.Name, def.Description)
		}
		props, _ := def.InputSchema["properties"].(map[string]any)
		for name := range guide.Params {
			prop, ok := props[name].(map[string]any)
			if !ok {
				t.Fatalf("tool %s guide documents unknown param %s", def.Name, name)
			}
			if prop["description"] != guide.Params[name] {
				t.Fatalf("tool %s param %s guide was not applied", def.Name, name)
			}
		}
		required, _ := def.InputSchema["required"].([]string)
		for _, name := range required {
			prop, _ := props[name].(map[string]any)
			if strings.TrimSpace(fmt.Sprint(prop["description"])) == "" {
				t.Fatalf("tool %s required param %s has no description", def.Name, name)
			}
		}
	}
}

package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func mcpManageOK(t *testing.T, e *testEnv, token, name string, args map[string]any) map[string]any {
	t.Helper()
	call := mcpToolCall(t, e, token, name, args)
	if call.Result.IsError || call.Error != nil {
		t.Fatalf("%s failed: %+v", name, call)
	}
	return call.Result.StructuredContent
}

func TestMCPManagementTools(t *testing.T) {
	e := newTestEnv(t)
	admin := adminCookie(t, e)
	token := createMCPToken(t, e, admin, "manager", []string{"read", "execute", "admin"})

	cred := mcpManageOK(t, e, token, "credentials_create", map[string]any{
		"name": "mcp-cred", "auth_type": "password", "username": "root",
		"secret": "topsecret123", "description": "created via mcp",
	})
	credID := cred["id"].(string)
	raw, _ := json.Marshal(cred)
	if strings.Contains(string(raw), "topsecret123") {
		t.Fatalf("credential secret leaked: %s", raw)
	}

	updatedCred := mcpManageOK(t, e, token, "credentials_update", map[string]any{
		"id": credID, "name": "mcp-cred-2", "auth_type": "password", "username": "root",
	})
	if updatedCred["name"] != "mcp-cred-2" {
		t.Fatalf("credentials_update = %+v", updatedCred)
	}

	group := mcpManageOK(t, e, token, "host_groups_create", map[string]any{
		"name": "mcp-group", "description": "group",
	})
	groupID := group["id"].(string)
	mcpManageOK(t, e, token, "host_groups_update", map[string]any{
		"id": groupID, "name": "mcp-group-2", "description": "group2",
	})

	host := mcpManageOK(t, e, token, "hosts_create", map[string]any{
		"name": "mcp-host", "address": "10.9.9.9", "port": 22, "group_id": groupID,
		"credential_id": credID, "enabled": true, "tags": []string{"mcp"},
	})
	hostID := host["id"].(string)
	updatedHost := mcpManageOK(t, e, token, "hosts_update", map[string]any{
		"id": hostID, "name": "mcp-host-2", "address": "10.9.9.10", "port": 2222,
		"group_id": groupID, "credential_id": credID, "enabled": false,
		"tags": []string{"mcp", "updated"}, "note": "edited",
	})
	if updatedHost["name"] != "mcp-host-2" || updatedHost["enabled"] != false {
		t.Fatalf("hosts_update = %+v", updatedHost)
	}
	partialHost := mcpManageOK(t, e, token, "hosts_update", map[string]any{
		"id": hostID, "name": "mcp-host-2", "address": "10.9.9.10", "credential_id": credID,
	})
	if partialHost["port"] != float64(2222) || partialHost["enabled"] != false || partialHost["note"] != "edited" {
		t.Fatalf("hosts_update should preserve omitted fields: %+v", partialHost)
	}
	fp := mcpManageOK(t, e, token, "hosts_fingerprint_update", map[string]any{
		"id": hostID, "fingerprint": "SHA256:abc", "key_type": "ssh-ed25519",
	})
	if fp["fingerprint"] != "SHA256:abc" {
		t.Fatalf("hosts_fingerprint_update = %+v", fp)
	}

	imported := mcpManageOK(t, e, token, "hosts_import", map[string]any{
		"rows": []map[string]any{
			{"name": "mcp-import-1", "address": "10.9.9.11", "credential_id": credID, "enabled": true},
			{"name": "mcp-host-2", "address": "10.9.9.12", "credential_id": credID, "enabled": true},
		},
	})
	if imported["created_count"] != float64(1) || imported["failed_count"] != float64(1) {
		t.Fatalf("hosts_import = %+v", imported)
	}
	importID := imported["created"].([]any)[0].(map[string]any)["id"].(string)

	tool := mcpManageOK(t, e, token, "tools_create", map[string]any{
		"name": "mcp-tool", "category": "运维/MCP", "description": "d",
		"type": "shell", "content": "echo mcp", "timeout_sec": 30,
		"host_param": map[string]any{"default_host_ids": []string{hostID}},
	})
	toolID := tool["id"].(string)
	toolV2 := mcpManageOK(t, e, token, "tools_update", map[string]any{
		"id": toolID, "name": "mcp-tool", "category": "运维/MCP", "description": "v2",
		"type": "shell", "content": "echo mcp v2", "timeout_sec": 30, "change_note": "v2",
		"host_param": map[string]any{"default_host_ids": []string{hostID}},
	})
	if toolV2["version_no"] != float64(2) {
		t.Fatalf("tools_update = %+v", toolV2)
	}
	toolV3 := mcpManageOK(t, e, token, "tools_rollback", map[string]any{
		"id": toolID, "version_no": 1, "change_note": "rollback",
	})
	if toolV3["version_no"] != float64(3) {
		t.Fatalf("tools_rollback = %+v", toolV3)
	}
	mcpManageOK(t, e, token, "tools_version_delete", map[string]any{"id": toolID, "version_no": 2})

	toolCopy := mcpManageOK(t, e, token, "tools_copy", map[string]any{"id": toolID})
	copyID := toolCopy["id"].(string)
	mcpManageOK(t, e, token, "tools_enable", map[string]any{"id": copyID, "enabled": false})
	mcpManageOK(t, e, token, "tools_delete", map[string]any{"id": copyID})

	flow := mcpManageOK(t, e, token, "flows_create", map[string]any{
		"name": "mcp-flow", "category": "运维/MCP", "description": "flow", "max_duration_sec": 600,
		"nodes": []map[string]any{
			{"id": "start", "type": "start", "name": "开始", "x": 0, "y": 0},
			{"id": "gw", "type": "gateway", "name": "全部完成", "join_mode": "all", "x": 220, "y": 0},
			{"id": "step1", "type": "tool", "name": "step1", "tool_id": toolID, "timeout_sec": 10, "x": 440, "y": 0},
		},
		"edges": []map[string]any{
			{"from": "start", "to": "gw", "condition": "always"},
			{"from": "gw", "to": "step1", "condition": "always"},
		},
	})
	flowID := flow["id"].(string)
	flowDetail := mcpManageOK(t, e, token, "flows_get", map[string]any{"id": flowID})
	for _, item := range flowDetail["nodes"].([]any) {
		node := item.(map[string]any)
		if node["id"] == "gw" && (node["type"] != "gateway" || node["join_mode"] != "all") {
			t.Fatalf("flows_get gateway = %+v", node)
		}
	}
	flowV2 := mcpManageOK(t, e, token, "flows_update", map[string]any{
		"id": flowID, "name": "mcp-flow-2", "category": "运维/MCP", "description": "flow2", "max_duration_sec": 600,
		"nodes": []map[string]any{
			{"id": "start", "type": "start", "name": "开始", "x": 0, "y": 0},
			{"id": "gw", "type": "gateway", "name": "全部完成", "join_mode": "all", "x": 220, "y": 0},
			{"id": "step1", "type": "tool", "name": "step1", "tool_id": toolID, "timeout_sec": 10, "x": 440, "y": 0},
		},
		"edges": []map[string]any{
			{"from": "start", "to": "gw", "condition": "always"},
			{"from": "gw", "to": "step1", "condition": "always"},
		},
	})
	if flowV2["name"] != "mcp-flow-2" {
		t.Fatalf("flows_update = %+v", flowV2)
	}
	flowCopy := mcpManageOK(t, e, token, "flows_copy", map[string]any{"id": flowID})
	flowCopyID := flowCopy["id"].(string)
	mcpManageOK(t, e, token, "flows_enable", map[string]any{"id": flowCopyID, "enabled": false})

	schedule := mcpManageOK(t, e, token, "schedules_create", map[string]any{
		"name": "mcp-schedule", "category": "运维/MCP", "target_kind": "tool", "target_ref_id": toolID,
		"params": map[string]string{}, "host_ids": []string{hostID},
		"cron_expr": "0 2 * * *", "concurrency_policy": "skip", "notify_events": "failure", "enabled": true,
	})
	scheduleID := schedule["id"].(string)
	scheduleV2 := mcpManageOK(t, e, token, "schedules_update", map[string]any{
		"id": scheduleID, "name": "mcp-schedule-2", "category": "运维/MCP", "target_kind": "tool",
		"target_ref_id": toolID, "params": map[string]string{}, "host_ids": []string{hostID},
		"cron_expr": "0 3 * * *", "concurrency_policy": "queue", "notify_events": "always", "enabled": true,
	})
	if scheduleV2["name"] != "mcp-schedule-2" || scheduleV2["cron_expr"] != "0 3 * * *" {
		t.Fatalf("schedules_update = %+v", scheduleV2)
	}
	partialSchedule := mcpManageOK(t, e, token, "schedules_update", map[string]any{
		"id": scheduleID, "name": "mcp-schedule-2", "target_kind": "tool",
		"target_ref_id": toolID, "cron_expr": "0 3 * * *",
	})
	if partialSchedule["category"] != "运维/MCP" || partialSchedule["enabled"] != true ||
		partialSchedule["concurrency_policy"] != "queue" {
		t.Fatalf("schedules_update should preserve omitted fields: %+v", partialSchedule)
	}
	preview := mcpManageOK(t, e, token, "schedules_preview", map[string]any{"cron_expr": "*/5 * * * *", "count": 3})
	if preview["total"] != float64(3) {
		t.Fatalf("schedules_preview = %+v", preview)
	}
	mcpManageOK(t, e, token, "schedules_enable", map[string]any{"id": scheduleID, "enabled": false})
	mcpManageOK(t, e, token, "schedules_delete", map[string]any{"id": scheduleID})

	mcpManageOK(t, e, token, "flows_delete", map[string]any{"id": flowCopyID})
	mcpManageOK(t, e, token, "flows_delete", map[string]any{"id": flowID})
	mcpManageOK(t, e, token, "hosts_delete", map[string]any{"id": importID})
	mcpManageOK(t, e, token, "hosts_delete", map[string]any{"id": hostID})
	mcpManageOK(t, e, token, "host_groups_delete", map[string]any{"id": groupID})
	mcpManageOK(t, e, token, "credentials_delete", map[string]any{"id": credID})
	mcpManageOK(t, e, token, "tools_delete", map[string]any{"id": toolID})

	w := e.do(t, http.MethodPost, "/api/v1/notify-channels", map[string]any{
		"name": "mcp-mail", "type": "email", "enabled": true,
		"email": map[string]any{"host": "smtp.example.com", "port": 465, "from": "spool@example.com", "tls": "ssl"},
	}, admin)
	if w.Code != http.StatusCreated {
		t.Fatalf("create channel: %d %s", w.Code, w.Body.String())
	}
	channels := mcpManageOK(t, e, token, "notify_channels_list", map[string]any{})
	chRaw, _ := json.Marshal(channels)
	if !strings.Contains(string(chRaw), "mcp-mail") || strings.Contains(string(chRaw), "smtp.example.com") {
		t.Fatalf("notify_channels_list = %s", chRaw)
	}

	readToken := createMCPToken(t, e, admin, "reader-only", []string{"read"})
	w = mcpRequest(t, e, readToken, map[string]any{
		"jsonrpc": "2.0", "id": 9, "method": "tools/call",
		"params": map[string]any{"name": "hosts_create", "arguments": map[string]any{
			"name": "nope", "address": "1.1.1.1", "credential_id": "x",
		}},
	})
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"code":-32003`) {
		t.Fatalf("read token management call = %d %s", w.Code, w.Body.String())
	}
}

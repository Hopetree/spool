package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Hopetree/spool/internal/auth"
)

func TestFeedbackToolAcceptsReadOnlyTokenAndCapturesMeta(t *testing.T) {
	svc, _, _, viewerID := newMCPTestService(t)
	info := &AuthInfo{
		User:    auth.User{ID: viewerID, Username: "viewer", DisplayName: "只读用户", Role: "viewer"},
		TokenID: "tok-1", TokenName: "desktop", Scopes: map[string]bool{"read": true},
	}
	args, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "tools/call",
		"params": map[string]any{"name": "mcp_feedback_submit", "arguments": map[string]any{
			"category": "ambiguous_params", "severity": "high", "tool_name": "flows_create",
			"title": "参数格式不明确", "detail": "描述没有说明 mapping 的嵌套结构",
			"suggestion": "补充完整示例",
		}},
	})
	resp, has := svc.HandleRPC(context.Background(), info, args, CallMeta{IP: "10.0.0.8", Client: "Cursor/1.2"})
	if !has || resp.Error != nil {
		t.Fatalf("resp = %+v", resp)
	}
	call, ok := resp.Result.(toolCallResult)
	if !ok || call.IsError {
		t.Fatalf("result = %#v", resp.Result)
	}
	result := call.StructuredContent.(map[string]any)
	if result["status"] != "open" || result["id"] == "" {
		t.Fatalf("result = %+v", result)
	}
	item, err := svc.GetFeedback(context.Background(), result["id"].(string))
	if err != nil {
		t.Fatal(err)
	}
	if item.Category != "ambiguous_params" || item.Severity != "high" || item.ToolName != "flows_create" ||
		item.Title != "参数格式不明确" || item.Detail != "描述没有说明 mapping 的嵌套结构" ||
		item.Suggestion != "补充完整示例" {
		t.Fatalf("item = %+v", item)
	}
	if item.SubmitterID != viewerID || item.SubmitterUsername != "viewer" || item.SubmitterName != "只读用户" ||
		item.SubmitterRole != "viewer" || item.TokenID != "tok-1" || item.TokenName != "desktop" ||
		item.Client != "Cursor/1.2" || item.ClientIP != "10.0.0.8" || item.PlatformVersion != "test" {
		t.Fatalf("meta = %+v", item)
	}
	if len(item.TokenScopes) != 1 || item.TokenScopes[0] != "read" {
		t.Fatalf("scopes = %+v", item.TokenScopes)
	}
}

func TestFeedbackToolValidationError(t *testing.T) {
	svc, _, _, viewerID := newMCPTestService(t)
	info := &AuthInfo{
		User:   auth.User{ID: viewerID, Username: "viewer", Role: "viewer"},
		Scopes: map[string]bool{"read": true},
	}
	body := `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"mcp_feedback_submit","arguments":{"category":"other","title":"标题"}}}`
	resp, _ := svc.HandleRPC(context.Background(), info, []byte(body), CallMeta{})
	call := resp.Result.(toolCallResult)
	if !call.IsError {
		t.Fatalf("expected validation error: %+v", call)
	}
	payload := call.StructuredContent.(map[string]any)
	if payload["code"] != "validation_error" || !strings.Contains(payload["message"].(string), "detail") {
		t.Fatalf("payload = %+v", payload)
	}
}

func TestFeedbackListToolSupportsSearchAndSameToken(t *testing.T) {
	svc, _, _, viewerID := newMCPTestService(t)
	ctx := context.Background()
	info := &AuthInfo{
		User:    auth.User{ID: viewerID, Username: "viewer", DisplayName: "只读用户", Role: "viewer"},
		TokenID: "tok-a", TokenName: "agent-a", Scopes: map[string]bool{"read": true},
	}
	if _, err := svc.CreateFeedback(ctx, info, CallMeta{IP: "10.0.0.1", Client: "secret-client"}, FeedbackInput{
		Category: "ambiguous_params", ToolName: "flows_create", Title: "mapping 参数不清", Detail: "source=node 缺少示例",
	}); err != nil {
		t.Fatal(err)
	}
	sameUserOtherToken := &AuthInfo{
		User:    auth.User{ID: viewerID, Username: "viewer", DisplayName: "只读用户", Role: "viewer"},
		TokenID: "tok-b", TokenName: "agent-b", Scopes: map[string]bool{"read": true},
	}
	if _, err := svc.CreateFeedback(ctx, sameUserOtherToken, CallMeta{}, FeedbackInput{
		Category: "unclear_error", ToolName: "flows_get", Title: "同用户不同 Token 的反馈", Detail: "按 Token 区分 Agent",
	}); err != nil {
		t.Fatal(err)
	}
	other := &AuthInfo{
		User:    auth.User{ID: "other-user", Username: "other", Role: "operator"},
		TokenID: "tok-c", Scopes: map[string]bool{"read": true, "execute": true},
	}
	if _, err := svc.CreateFeedback(ctx, other, CallMeta{}, FeedbackInput{
		Category: "description_mismatch", ToolName: "tools_get", Title: "tools_get 描述不符", Detail: "返回字段不同",
	}); err != nil {
		t.Fatal(err)
	}
	body := `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"mcp_feedback_list","arguments":{"keyword":"mapping","tool_name":"flows_create"}}}`
	resp, _ := svc.HandleRPC(ctx, info, []byte(body), CallMeta{})
	call := resp.Result.(toolCallResult)
	if call.IsError {
		t.Fatalf("mcp_feedback_list failed: %+v", call)
	}
	payload := call.StructuredContent.(map[string]any)
	if payload["total"] != int64(1) {
		t.Fatalf("filtered total = %+v", payload)
	}
	item := payload["items"].([]map[string]any)[0]
	if item["same_token"] != true || item["title"] != "mapping 参数不清" || item["status"] != "open" {
		t.Fatalf("item = %+v", item)
	}
	if _, leaked := item["client_ip"]; leaked {
		t.Fatalf("agent view leaked client_ip: %+v", item)
	}
	if _, leaked := item["token_id"]; leaked {
		t.Fatalf("agent view leaked token_id: %+v", item)
	}
	body = `{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"mcp_feedback_list","arguments":{"same_token":true}}}`
	resp, _ = svc.HandleRPC(ctx, info, []byte(body), CallMeta{})
	payload = resp.Result.(toolCallResult).StructuredContent.(map[string]any)
	if payload["total"] != int64(1) || payload["status_counts"].(map[string]int64)["open"] != 3 {
		t.Fatalf("same_token result = %+v", payload)
	}
	items := payload["items"].([]map[string]any)
	if items[0]["title"] != "mapping 参数不清" {
		t.Fatalf("same_token returned other token's feedback: %+v", items)
	}
}

func TestFeedbackDiscoveryMechanisms(t *testing.T) {
	svc, _, _, viewerID := newMCPTestService(t)
	ctx := context.Background()
	info := &AuthInfo{
		User:    auth.User{ID: viewerID, Username: "viewer", Role: "viewer"},
		TokenID: "tok-discover", Scopes: map[string]bool{"read": true},
	}
	resp, _ := svc.HandleRPC(ctx, info, []byte(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`), CallMeta{})
	result := resp.Result.(map[string]any)
	instructions, _ := result["instructions"].(string)
	for _, want := range []string{"【问题反馈】", "mcp_feedback_list", "mcp_feedback_submit", "mcp_feedback_update", "不要重复提交", "【工具目录刷新】", "tools/list_changed"} {
		if !strings.Contains(instructions, want) {
			t.Fatalf("initialize instructions missing %q: %s", want, instructions)
		}
	}
	overviewBody := `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"spool_overview","arguments":{}}}`
	resp, _ = svc.HandleRPC(ctx, info, []byte(overviewBody), CallMeta{})
	overview := resp.Result.(toolCallResult)
	if overview.IsError {
		t.Fatalf("spool_overview failed: %+v", overview)
	}
	payload := overview.StructuredContent.(map[string]any)
	catalog, ok := payload["catalog"].(map[string]any)
	if !ok || catalog["tool_count"].(int) == 0 || !strings.Contains(catalog["refresh_hint"].(string), "tools/list") {
		t.Fatalf("overview catalog hint = %+v", payload["catalog"])
	}
	feedback, ok := payload["feedback"].(map[string]any)
	if !ok || feedback["list_tool"] != "mcp_feedback_list" || feedback["submit_tool"] != "mcp_feedback_submit" ||
		!strings.Contains(feedback["hint"].(string), "查重") {
		t.Fatalf("overview feedback hint = %+v", payload["feedback"])
	}
	// Normal tool errors carry a contextual feedback hint.
	errBody := `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"hosts_get","arguments":{}}}`
	resp, _ = svc.HandleRPC(ctx, info, []byte(errBody), CallMeta{})
	errCall := resp.Result.(toolCallResult)
	if !errCall.IsError {
		t.Fatalf("expected error: %+v", errCall)
	}
	errPayload := errCall.StructuredContent.(map[string]any)
	if !strings.Contains(errPayload["feedback_hint"].(string), "mcp_feedback_list") {
		t.Fatalf("missing feedback_hint: %+v", errPayload)
	}
	if len(errCall.Content) == 0 || !strings.Contains(errCall.Content[0].Text, "mcp_feedback_list") {
		t.Fatalf("feedback hint missing from error text: %+v", errCall.Content)
	}
	// Feedback tools themselves should not recurse into feedback hints.
	badFeedback := `{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"mcp_feedback_submit","arguments":{"category":"other","title":"t"}}}`
	resp, _ = svc.HandleRPC(ctx, info, []byte(badFeedback), CallMeta{})
	badPayload := resp.Result.(toolCallResult).StructuredContent.(map[string]any)
	if _, has := badPayload["feedback_hint"]; has {
		t.Fatalf("feedback tool error should not include feedback_hint: %+v", badPayload)
	}
}

func TestFeedbackUpdateToolRequiresAdminAndUpdatesRecord(t *testing.T) {
	svc, _, adminID, viewerID := newMCPTestService(t)
	ctx := context.Background()
	viewer := &AuthInfo{
		User:    auth.User{ID: viewerID, Username: "viewer", Role: "viewer"},
		TokenID: "tok-viewer", Scopes: map[string]bool{"read": true},
	}
	item, err := svc.CreateFeedback(ctx, viewer, CallMeta{}, FeedbackInput{
		Category: "description_mismatch", ToolName: "tools_get", Title: "描述不符", Detail: "返回字段与描述不同",
	})
	if err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "tools/call",
		"params": map[string]any{"name": "mcp_feedback_update", "arguments": map[string]any{
			"id": item.ID, "status": "resolved", "resolution_note": "不应该被 viewer 修改",
		}},
	})
	resp, _ := svc.HandleRPC(ctx, viewer, body, CallMeta{})
	if resp.Error == nil || resp.Error.Code != -32003 {
		t.Fatalf("viewer update should be denied: %+v", resp)
	}
	admin := &AuthInfo{
		User:    auth.User{ID: adminID, Username: "admin", Role: "admin"},
		TokenID: "tok-admin", Scopes: map[string]bool{"admin": true},
	}
	body = []byte(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"mcp_feedback_update","arguments":{"id":"` +
		item.ID + `","status":"resolved","resolution_note":"已修复并发布 v1.10.0"}}}`)
	resp, _ = svc.HandleRPC(ctx, admin, body, CallMeta{})
	call := resp.Result.(toolCallResult)
	if call.IsError {
		t.Fatalf("admin update failed: %+v", call)
	}
	payload := call.StructuredContent.(map[string]any)
	if payload["status"] != "resolved" || payload["resolution_note"] != "已修复并发布 v1.10.0" ||
		payload["updated_by_name"] != "admin" {
		t.Fatalf("update payload = %+v", payload)
	}
	// Omitted fields are preserved (partial update of resolution_note).
	body = []byte(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"mcp_feedback_update","arguments":{"id":"` +
		item.ID + `","resolution_note":"补充说明"}}}`)
	resp, _ = svc.HandleRPC(ctx, admin, body, CallMeta{})
	payload = resp.Result.(toolCallResult).StructuredContent.(map[string]any)
	if payload["status"] != "resolved" || payload["resolution_note"] != "补充说明" {
		t.Fatalf("partial update payload = %+v", payload)
	}
	body = []byte(`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"mcp_feedback_update","arguments":{"id":"missing","status":"resolved"}}}`)
	resp, _ = svc.HandleRPC(ctx, admin, body, CallMeta{})
	payload = resp.Result.(toolCallResult).StructuredContent.(map[string]any)
	if payload["code"] != "not_found" {
		t.Fatalf("missing update payload = %+v", payload)
	}
	body = []byte(`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"mcp_feedback_update","arguments":{"id":"` +
		item.ID + `","status":"bad"}}}`)
	resp, _ = svc.HandleRPC(ctx, admin, body, CallMeta{})
	payload = resp.Result.(toolCallResult).StructuredContent.(map[string]any)
	if payload["code"] != "validation_error" {
		t.Fatalf("invalid status payload = %+v", payload)
	}
}

func TestFeedbackDeleteAndBatchDelete(t *testing.T) {
	svc, _, _, viewerID := newMCPTestService(t)
	ctx := context.Background()
	info := &AuthInfo{User: auth.User{ID: viewerID, Username: "viewer", Role: "viewer"}, Scopes: map[string]bool{"read": true}}
	items := make([]*Feedback, 0, 3)
	for i := 0; i < 3; i++ {
		item, err := svc.CreateFeedback(ctx, info, CallMeta{}, FeedbackInput{
			Category: "other", Title: "反馈" + string(rune('A'+i)), Detail: "详情",
		})
		if err != nil {
			t.Fatal(err)
		}
		items = append(items, item)
	}
	deleted, err := svc.DeleteFeedback(ctx, items[0].ID)
	if err != nil || deleted.ID != items[0].ID {
		t.Fatalf("DeleteFeedback = %+v err=%v", deleted, err)
	}
	if _, err := svc.GetFeedback(ctx, items[0].ID); !errors.Is(err, ErrFeedbackNotFound) {
		t.Fatalf("deleted feedback should be gone, err=%v", err)
	}
	if _, err := svc.DeleteFeedback(ctx, "missing"); !errors.Is(err, ErrFeedbackNotFound) {
		t.Fatalf("missing delete err=%v", err)
	}
	deletedBatch, err := svc.DeleteFeedbackBatch(ctx, []string{" ", items[1].ID, items[2].ID, items[1].ID, "missing"})
	if err != nil || len(deletedBatch) != 2 {
		t.Fatalf("DeleteFeedbackBatch len=%d err=%v", len(deletedBatch), err)
	}
	_, total, _, err := svc.ListFeedback(ctx, FeedbackFilter{})
	if err != nil || total != 0 {
		t.Fatalf("remaining total=%d err=%v", total, err)
	}
	if _, err := svc.DeleteFeedbackBatch(ctx, []string{" ", ""}); err == nil {
		t.Fatal("empty ids should fail validation")
	} else {
		var ve *ValidationError
		if !errors.As(err, &ve) {
			t.Fatalf("err = %v", err)
		}
	}
}

func TestFeedbackListFilterAndUpdate(t *testing.T) {
	svc, _, _, viewerID := newMCPTestService(t)
	ctx := context.Background()
	now := time.UnixMilli(1766000000000)
	svc.SetNowForTest(func() time.Time { return now })
	info := &AuthInfo{User: auth.User{ID: viewerID, Username: "viewer", Role: "viewer"}, Scopes: map[string]bool{"read": true}}
	a, err := svc.CreateFeedback(ctx, info, CallMeta{Client: "client-a"}, FeedbackInput{
		Category: "description_mismatch", Title: "描述不符", Detail: "实际返回字段与描述不同", ToolName: "tools_get",
	})
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Minute)
	b, err := svc.CreateFeedback(ctx, info, CallMeta{Client: "client-b"}, FeedbackInput{
		Category: "unclear_error", Title: "报错不清", Detail: "错误信息过于笼统", ToolName: "flows_create",
	})
	if err != nil {
		t.Fatal(err)
	}
	items, total, counts, err := svc.ListFeedback(ctx, FeedbackFilter{Page: 1, PageSize: 10})
	if err != nil || total != 2 || len(items) != 2 || counts["open"] != 2 {
		t.Fatalf("list total=%d items=%d counts=%v err=%v", total, len(items), counts, err)
	}
	if items[0].ID != b.ID {
		t.Fatalf("expected newest first, got %+v", items)
	}
	items, total, _, err = svc.ListFeedback(ctx, FeedbackFilter{Severity: "medium", Page: 1, PageSize: 10})
	if err != nil || total != 2 || len(items) != 2 {
		t.Fatalf("severity filter total=%d items=%+v err=%v", total, items, err)
	}
	runtimeItem, err := svc.CreateFeedback(ctx, info, CallMeta{}, FeedbackInput{
		Category: "runtime_error", Severity: "high", Title: "调用异常", Detail: "工具调用返回非预期错误",
	})
	if err != nil || runtimeItem.Severity != "high" {
		t.Fatalf("runtime_error create = %+v err=%v", runtimeItem, err)
	}
	items, total, _, err = svc.ListFeedback(ctx, FeedbackFilter{Severity: "high", Category: "runtime_error"})
	if err != nil || total != 1 || len(items) != 1 || items[0].ID != runtimeItem.ID {
		t.Fatalf("combined filter total=%d items=%+v err=%v", total, items, err)
	}
	items, total, _, err = svc.ListFeedback(ctx, FeedbackFilter{Category: "description_mismatch", Keyword: "tools_get"})
	if err != nil || total != 1 || len(items) != 1 || items[0].ID != a.ID {
		t.Fatalf("filter total=%d items=%+v err=%v", total, items, err)
	}
	updated, err := svc.UpdateFeedback(ctx, a.ID, FeedbackUpdateInput{Status: "resolved", ResolutionNote: "已补充示例"}, "admin-id", "admin")
	if err != nil {
		t.Fatal(err)
	}
	if updated.Status != "resolved" || updated.ResolutionNote != "已补充示例" ||
		updated.UpdatedBy != "admin-id" || updated.UpdatedByName != "admin" {
		t.Fatalf("updated = %+v", updated)
	}
	if _, err := svc.UpdateFeedback(ctx, a.ID, FeedbackUpdateInput{Status: "bad"}, "admin", "admin"); err == nil {
		t.Fatal("expected invalid status error")
	} else {
		var ve *ValidationError
		if !errors.As(err, &ve) {
			t.Fatalf("err = %v", err)
		}
	}
	if _, err := svc.UpdateFeedback(ctx, "missing", FeedbackUpdateInput{Status: "ignored"}, "admin", "admin"); !errors.Is(err, ErrFeedbackNotFound) {
		t.Fatalf("missing err = %v", err)
	}
}

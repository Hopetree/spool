package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestMCPFeedbackDeleteAndBulkDelete(t *testing.T) {
	e := newTestEnv(t)
	admin := adminCookie(t, e)
	viewer := ensureUser(t, e, "feedback-delete-viewer", "viewer")
	token := createMCPTokenForUser(t, e, admin, "feedback-delete-read", "feedback-delete-viewer", []string{"read"})
	ids := make([]string, 0, 3)
	for i := 0; i < 3; i++ {
		call := mcpToolCall(t, e, token, "mcp_feedback_submit", map[string]any{
			"category": "other", "title": "待删除反馈", "detail": "批量删除测试",
		})
		if call.Result.IsError {
			t.Fatalf("submit feedback %d = %+v", i, call)
		}
		ids = append(ids, call.Result.StructuredContent["id"].(string))
	}
	if w := e.do(t, http.MethodDelete, "/api/v1/mcp/feedback/"+ids[0], nil, viewer); w.Code != http.StatusForbidden {
		t.Fatalf("viewer single delete status = %d", w.Code)
	}
	if w := e.do(t, http.MethodPost, "/api/v1/mcp/feedback/bulk-delete", map[string]any{"ids": ids}, viewer); w.Code != http.StatusForbidden {
		t.Fatalf("viewer bulk delete status = %d", w.Code)
	}
	if w := e.do(t, http.MethodDelete, "/api/v1/mcp/feedback/"+ids[0], nil, admin); w.Code != http.StatusNoContent {
		t.Fatalf("single delete = %d %s", w.Code, w.Body.String())
	}
	if w := e.do(t, http.MethodDelete, "/api/v1/mcp/feedback/"+ids[0], nil, admin); w.Code != http.StatusNotFound {
		t.Fatalf("delete deleted feedback = %d %s", w.Code, w.Body.String())
	}
	w := e.do(t, http.MethodPost, "/api/v1/mcp/feedback/bulk-delete", map[string]any{
		"ids": []string{ids[1], ids[2], ids[1], "missing"},
	}, admin)
	if w.Code != http.StatusOK {
		t.Fatalf("bulk delete = %d %s", w.Code, w.Body.String())
	}
	var body struct {
		Deleted int      `json:"deleted"`
		IDs     []string `json:"ids"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Deleted != 2 || len(body.IDs) != 2 {
		t.Fatalf("bulk delete body = %+v", body)
	}
	if w := e.do(t, http.MethodPost, "/api/v1/mcp/feedback/bulk-delete", map[string]any{"ids": []string{}}, admin); w.Code != http.StatusBadRequest {
		t.Fatalf("empty bulk delete = %d %s", w.Code, w.Body.String())
	}
	w = e.do(t, http.MethodGet, "/api/v1/mcp/feedback", nil, admin)
	var page struct {
		Total int64 `json:"total"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if page.Total != 0 {
		t.Fatalf("remaining feedback total = %d", page.Total)
	}
	if n := e.auditCount(t, "mcp.feedback.delete"); n != 3 {
		t.Fatalf("mcp.feedback.delete audit = %d, want 3", n)
	}
}

func TestMCPFeedbackSubmitAndAdminTriage(t *testing.T) {
	e := newTestEnv(t)
	admin := adminCookie(t, e)
	viewer := ensureUser(t, e, "feedback-viewer", "viewer")
	token := createMCPTokenForUser(t, e, admin, "feedback-read", "feedback-viewer", []string{"read"})

	call := mcpToolCall(t, e, token, "mcp_feedback_submit", map[string]any{
		"category": "ambiguous_params", "severity": "high", "tool_name": "flows_create",
		"title": "参数结构不清晰", "detail": "flows_create 没有说明 mapping.source=node 的字段",
		"suggestion": "在示例中补全 ref_node_id 和 ref_param",
	})
	if call.Result.IsError || call.Result.StructuredContent["status"] != "open" {
		t.Fatalf("feedback submit = %+v", call)
	}
	feedbackID, _ := call.Result.StructuredContent["id"].(string)
	if feedbackID == "" {
		t.Fatalf("missing feedback id: %+v", call)
	}

	bad := mcpToolCall(t, e, token, "mcp_feedback_submit", map[string]any{
		"category": "other", "title": "缺少详情",
	})
	if !bad.Result.IsError || bad.Result.StructuredContent["code"] != "validation_error" {
		t.Fatalf("invalid feedback call = %+v", bad)
	}

	w := e.do(t, http.MethodGet, "/api/v1/mcp/feedback", nil, admin)
	if w.Code != http.StatusOK {
		t.Fatalf("admin list feedback: %d %s", w.Code, w.Body.String())
	}
	var page struct {
		Items        []map[string]any `json:"items"`
		Total        int64            `json:"total"`
		StatusCounts map[string]int64 `json:"status_counts"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if page.Total != 1 || len(page.Items) != 1 || page.StatusCounts["open"] != 1 {
		t.Fatalf("feedback page = %+v", page)
	}
	item := page.Items[0]
	if item["id"] != feedbackID || item["submitter_username"] != "feedback-viewer" ||
		item["token_name"] != "feedback-read" || item["category"] != "ambiguous_params" ||
		item["tool_name"] != "flows_create" {
		t.Fatalf("feedback item = %+v", item)
	}
	if scopes, _ := item["token_scopes"].([]any); len(scopes) != 1 || scopes[0] != "read" {
		t.Fatalf("feedback token scopes = %+v", item["token_scopes"])
	}

	w = e.do(t, http.MethodGet, "/api/v1/mcp/feedback?status=resolved", nil, admin)
	if w.Code != http.StatusOK || strings.Contains(w.Body.String(), feedbackID) {
		t.Fatalf("status filter should hide open feedback: %d %s", w.Code, w.Body.String())
	}
	w = e.do(t, http.MethodGet, "/api/v1/mcp/feedback?keyword=flows_create", nil, admin)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), feedbackID) {
		t.Fatalf("keyword filter = %d %s", w.Code, w.Body.String())
	}
	w = e.do(t, http.MethodGet, "/api/v1/mcp/feedback?severity=high&category=ambiguous_params", nil, admin)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), feedbackID) {
		t.Fatalf("severity filter = %d %s", w.Code, w.Body.String())
	}
	w = e.do(t, http.MethodGet, "/api/v1/mcp/feedback?severity=low", nil, admin)
	if w.Code != http.StatusOK || strings.Contains(w.Body.String(), feedbackID) {
		t.Fatalf("low severity filter should hide high item = %d %s", w.Code, w.Body.String())
	}

	if w := e.do(t, http.MethodGet, "/api/v1/mcp/feedback", nil, viewer); w.Code != http.StatusForbidden {
		t.Fatalf("viewer list feedback status = %d", w.Code)
	}

	w = e.do(t, http.MethodPut, "/api/v1/mcp/feedback/"+feedbackID, map[string]any{
		"status": "resolved", "resolution_note": "已补充参数示例",
	}, admin)
	if w.Code != http.StatusOK {
		t.Fatalf("update feedback: %d %s", w.Code, w.Body.String())
	}
	var updated map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &updated)
	if updated["status"] != "resolved" || updated["resolution_note"] != "已补充参数示例" ||
		updated["updated_by_name"] != "admin" {
		t.Fatalf("updated feedback = %+v", updated)
	}
	if n := e.auditCount(t, "mcp.feedback.update"); n != 1 {
		t.Fatalf("mcp.feedback.update audit = %d", n)
	}
	if n := e.auditCount(t, "mcp.call"); n != 2 {
		t.Fatalf("mcp.call audit = %d, want 2 (success + validation failure)", n)
	}

	if w := e.do(t, http.MethodPut, "/api/v1/mcp/feedback/"+feedbackID, map[string]any{
		"status": "invalid",
	}, admin); w.Code != http.StatusBadRequest {
		t.Fatalf("invalid status update = %d %s", w.Code, w.Body.String())
	}
	if w := e.do(t, http.MethodPut, "/api/v1/mcp/feedback/missing", map[string]any{
		"status": "ignored",
	}, admin); w.Code != http.StatusNotFound {
		t.Fatalf("missing feedback update = %d %s", w.Code, w.Body.String())
	}
}

package api

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/Hopetree/spool/internal/audit"
	"github.com/Hopetree/spool/internal/mcp"
)

type mcpFeedbackUpdateInput struct {
	Status         string `json:"status"`
	ResolutionNote string `json:"resolution_note"`
}

func listMCPFeedbackHandler(d Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		page, _ := strconv.Atoi(c.Query("page"))
		pageSize, _ := strconv.Atoi(c.Query("page_size"))
		items, total, counts, err := d.MCP.ListFeedback(c.Request.Context(), mcp.FeedbackFilter{
			Status:   strings.TrimSpace(c.Query("status")),
			Category: strings.TrimSpace(c.Query("category")),
			Severity: strings.TrimSpace(c.Query("severity")),
			ToolName: strings.TrimSpace(c.Query("tool_name")),
			Keyword:  strings.TrimSpace(c.Query("keyword")),
			Page:     page, PageSize: pageSize,
		})
		if err != nil {
			writeMCPError(c, err)
			return
		}
		if page < 1 {
			page = 1
		}
		if pageSize < 1 || pageSize > 100 {
			pageSize = 20
		}
		ok(c, gin.H{
			"items": items, "total": total, "page": page, "page_size": pageSize,
			"status_counts": counts,
		})
	}
}

func updateMCPFeedbackHandler(d Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		var in mcpFeedbackUpdateInput
		if err := c.ShouldBindJSON(&in); err != nil {
			fail(c, http.StatusBadRequest, "validation_failed", "请求格式不正确", nil)
			return
		}
		u := currentUser(c)
		updated, err := d.MCP.UpdateFeedback(c.Request.Context(), c.Param("id"),
			mcp.FeedbackUpdateInput{Status: in.Status, ResolutionNote: in.ResolutionNote}, u.ID, u.Username)
		if err != nil {
			writeMCPError(c, err)
			return
		}
		writeAudit(c, d, audit.Entry{
			ActorID: u.ID, ActorName: u.Username, Action: "mcp.feedback.update",
			ResourceType: "mcp_feedback", ResourceID: updated.ID, ResourceName: updated.Title,
			Summary: map[string]any{"status": updated.Status, "resolution_note": updated.ResolutionNote},
		})
		ok(c, updated)
	}
}

package api

import (
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/Hopetree/spool/internal/audit"
	"github.com/Hopetree/spool/internal/mcp"
)

type mcpTokenInput struct {
	Name          string   `json:"name"`
	UserID        string   `json:"user_id"`
	Scopes        []string `json:"scopes"`
	ExpiresInDays int      `json:"expires_in_days"`
}

func writeMCPError(c *gin.Context, err error) {
	var ve *mcp.ValidationError
	switch {
	case errors.As(err, &ve):
		fail(c, http.StatusBadRequest, "validation_failed", ve.Message, nil)
	case errors.Is(err, mcp.ErrTokenNotFound):
		fail(c, http.StatusNotFound, "not_found", "MCP Token 不存在", nil)
	default:
		fail(c, http.StatusInternalServerError, "internal_error", "操作失败，请稍后重试", nil)
	}
}

func listMCPTokensHandler(d Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		items, err := d.MCP.ListTokens(c.Request.Context())
		if err != nil {
			fail(c, http.StatusInternalServerError, "internal_error", "查询 MCP Token 失败", nil)
			return
		}
		ok(c, gin.H{"items": items, "total": len(items)})
	}
}

func createMCPTokenHandler(d Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		var in mcpTokenInput
		if err := c.ShouldBindJSON(&in); err != nil {
			fail(c, http.StatusBadRequest, "validation_failed", "请求格式不正确", nil)
			return
		}
		u := currentUser(c)
		token, plaintext, err := d.MCP.CreateToken(c.Request.Context(), mcp.TokenInput{
			Name: in.Name, UserID: in.UserID, Scopes: in.Scopes, ExpiresInDays: in.ExpiresInDays,
		}, u.ID)
		if err != nil {
			writeMCPError(c, err)
			return
		}
		writeAudit(c, d, audit.Entry{
			ActorID: u.ID, ActorName: u.Username, Action: "mcp.token.create",
			ResourceType: "mcp_token", ResourceID: token.ID, ResourceName: token.Name,
			Summary: map[string]any{"user": token.Username, "scopes": token.Scopes},
		})
		c.JSON(http.StatusCreated, gin.H{"token": plaintext, "item": token})
	}
}

func revokeMCPTokenHandler(d Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.Param("id")
		if err := d.MCP.RevokeToken(c.Request.Context(), id); err != nil {
			writeMCPError(c, err)
			return
		}
		u := currentUser(c)
		writeAudit(c, d, audit.Entry{
			ActorID: u.ID, ActorName: u.Username, Action: "mcp.token.revoke",
			ResourceType: "mcp_token", ResourceID: id,
		})
		c.Status(http.StatusNoContent)
	}
}

func mcpCapabilitiesHandler(d Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		ok(c, gin.H{
			"protocol_version": mcp.ProtocolVersion,
			"tools":            d.MCP.Catalog(),
		})
	}
}

func mcpEndpointHandler(d Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := strings.TrimSpace(c.GetHeader("Authorization"))
		if len(authHeader) < 7 || !strings.EqualFold(authHeader[:7], "bearer ") {
			c.Header("WWW-Authenticate", `Bearer realm="spool"`)
			c.JSON(http.StatusUnauthorized, gin.H{
				"jsonrpc": "2.0", "id": nil,
				"error": gin.H{"code": -32001, "message": "missing bearer token"},
			})
			return
		}
		info, err := d.MCP.Authenticate(c.Request.Context(), strings.TrimSpace(authHeader[7:]),
			clientIP(c), c.Request.UserAgent())
		if err != nil {
			c.Header("WWW-Authenticate", `Bearer realm="spool"`)
			c.JSON(http.StatusUnauthorized, gin.H{
				"jsonrpc": "2.0", "id": nil,
				"error": gin.H{"code": -32001, "message": "invalid or expired token"},
			})
			return
		}
		body, err := io.ReadAll(io.LimitReader(c.Request.Body, 1<<20))
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{
				"jsonrpc": "2.0", "id": nil,
				"error": gin.H{"code": -32700, "message": "cannot read request body"},
			})
			return
		}
		resp, hasResponse := d.MCP.HandleRPC(c.Request.Context(), info, body, mcp.CallMeta{
			IP: clientIP(c), Client: c.Request.UserAgent(),
		})
		if !hasResponse {
			c.Status(http.StatusAccepted)
			return
		}
		c.JSON(http.StatusOK, resp)
	}
}

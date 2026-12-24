package api

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/Hopetree/spool/internal/audit"
	"github.com/Hopetree/spool/internal/auth"
	"github.com/Hopetree/spool/internal/config"
	"github.com/Hopetree/spool/internal/credential"
	"github.com/Hopetree/spool/internal/envars"
	"github.com/Hopetree/spool/internal/exec"
	"github.com/Hopetree/spool/internal/flow"
	"github.com/Hopetree/spool/internal/host"
	"github.com/Hopetree/spool/internal/mcp"
	"github.com/Hopetree/spool/internal/notify"
	"github.com/Hopetree/spool/internal/schedule"
	"github.com/Hopetree/spool/internal/store"
	"github.com/Hopetree/spool/internal/tool"
	"github.com/Hopetree/spool/internal/transfer"
)

// Deps carries the services the HTTP layer needs.
type Deps struct {
	Cfg         *config.Config
	Store       *store.Store
	Auth        *auth.Service
	Audit       *audit.Service
	Credentials *credential.Service
	Envars      *envars.Service
	Hosts       *host.Service
	Tools       *tool.Service
	Flows       *flow.Service
	Engine      *exec.Engine
	Schedules   *schedule.Service
	MCP         *mcp.Service
	Notify      *notify.Service
	Transfers   *transfer.Service
	Version     string
	StartedAt   time.Time
	WebHandler  http.Handler
}

// NewRouter builds the API router and SPA fallback.
func NewRouter(d Deps) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	_ = r.SetTrustedProxies(d.Cfg.Server.TrustedProxies)
	r.Use(gin.Recovery(), SecurityHeaders(d.Cfg), OriginCheck(d.Cfg), requestLog())

	r.POST("/mcp", mcpEndpointHandler(d))
	r.GET("/mcp", func(c *gin.Context) {
		// The SPA uses /mcp as its access page while MCP clients POST JSON-RPC
		// to the same path. Browsers get HTML; protocol clients get 405.
		if strings.Contains(c.GetHeader("Accept"), "text/html") && d.WebHandler != nil {
			d.WebHandler.ServeHTTP(c.Writer, c.Request)
			return
		}
		c.Header("Allow", http.MethodPost)
		c.Status(http.StatusMethodNotAllowed)
	})

	v1 := r.Group("/api/v1")
	v1.Use(BodyLimit(1 << 20))
	v1.GET("/version", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		ok(c, gin.H{"version": d.Version})
	})

	limiter := newLoginLimiter(d.Cfg.Security.LoginMaxFailures,
		time.Duration(d.Cfg.Security.LoginLockoutMinutes)*time.Minute, time.Now)
	v1.POST("/auth/login", loginHandler(d, limiter))

	authed := v1.Group("")
	authed.Use(RequireAuth(d.Auth), ForcePasswordChange())
	authed.GET("/auth/me", meHandler())
	authed.POST("/auth/logout", logoutHandler(d))
	authed.PUT("/auth/password", changePasswordHandler(d))
	authed.PUT("/auth/profile", updateProfileHandler(d))
	authed.GET("/notify-recipients", listNotifyRecipientsHandler(d))
	authed.GET("/overview", overviewHandler(d))

	admin := authed.Group("")
	admin.Use(RequireRole("admin"))
	admin.GET("/envars", listEnvarsHandler(d))
	admin.POST("/envars", createEnvarHandler(d))
	admin.POST("/envars/import", importEnvarsHandler(d))
	admin.PUT("/envars/:id", updateEnvarHandler(d))
	admin.GET("/envars/:id/value", revealEnvarHandler(d))
	admin.DELETE("/envars/:id", deleteEnvarHandler(d))
	admin.POST("/notify-channels", createChannelHandler(d))
	admin.PUT("/notify-channels/:id", updateChannelHandler(d))
	admin.DELETE("/notify-channels/:id", deleteChannelHandler(d))
	admin.POST("/notify-channels/:id/test", testChannelHandler(d))
	admin.GET("/users", listUsersHandler(d))
	admin.POST("/users", createUserHandler(d))
	admin.PUT("/users/:id", updateUserHandler(d))
	admin.DELETE("/users/:id", deleteUserHandler(d))
	admin.POST("/users/:id/reset-password", resetUserPasswordHandler(d))
	admin.POST("/users/:id/logout-all", logoutAllSessionsHandler(d))
	admin.GET("/audit", listAuditHandler(d))
	admin.GET("/mcp/tokens", listMCPTokensHandler(d))
	admin.POST("/mcp/tokens", createMCPTokenHandler(d))
	admin.PUT("/mcp/tokens/:id", updateMCPTokenHandler(d))
	admin.POST("/mcp/tokens/:id/rotate", rotateMCPTokenHandler(d))
	admin.DELETE("/mcp/tokens/:id", deleteMCPTokenHandler(d))
	admin.POST("/mcp/tokens/:id/revoke", revokeMCPTokenHandler(d))
	admin.GET("/mcp/capabilities", mcpCapabilitiesHandler(d))
	admin.GET("/mcp/feedback", listMCPFeedbackHandler(d))
	admin.POST("/mcp/feedback/bulk-delete", bulkDeleteMCPFeedbackHandler(d))
	admin.PUT("/mcp/feedback/:id", updateMCPFeedbackHandler(d))
	admin.DELETE("/mcp/feedback/:id", deleteMCPFeedbackHandler(d))
	admin.POST("/credentials", createCredentialHandler(d))
	admin.PUT("/credentials/:id", updateCredentialHandler(d))
	admin.DELETE("/credentials/:id", deleteCredentialHandler(d))
	admin.POST("/hosts", createHostHandler(d))
	admin.POST("/hosts/import", importHostsHandler(d))
	admin.PUT("/hosts/:id", updateHostHandler(d))
	admin.DELETE("/hosts/:id", deleteHostHandler(d))
	admin.PUT("/hosts/:id/fingerprint", setFingerprintHandler(d))
	admin.POST("/hosts/:id/test", testHostHandler(d))
	admin.POST("/host-groups", createGroupHandler(d))
	admin.PUT("/host-groups/:id", updateGroupHandler(d))
	admin.DELETE("/host-groups/:id", deleteGroupHandler(d))

	authed.GET("/hosts", listHostsHandler(d))
	authed.GET("/hosts/:id", getHostHandler(d))
	authed.GET("/host-groups", listGroupsHandler(d))
	authed.GET("/tool-categories", toolCategoriesHandler(d))
	authed.GET("/tools", listToolsHandler(d))
	authed.GET("/tools/:id", getToolHandler(d))
	authed.GET("/tools/:id/export", exportToolHandler(d))
	authed.GET("/tools/:id/versions", toolVersionsHandler(d))
	authed.GET("/tools/:id/versions/:no", toolVersionHandler(d))
	authed.GET("/tools/:id/references", toolReferencesHandler(d))
	authed.GET("/flows", listFlowsHandler(d))
	authed.GET("/flows/categories", flowCategoriesHandler(d))
	authed.GET("/flows/:id", getFlowHandler(d))
	authed.GET("/schedules", listSchedulesHandler(d))
	authed.GET("/schedules/categories", scheduleCategoriesHandler(d))
	authed.GET("/schedules/targets", listScheduleTargetsHandler(d))
	authed.GET("/schedules/:id", getScheduleHandler(d))
	authed.GET("/schedules/:id/next-runs", nextRunsHandler(d))
	authed.GET("/transfers", listTransfersHandler(d))
	authed.GET("/transfers/:id", getTransferHandler(d))
	authed.GET("/executions", listExecutionsHandler(d))
	authed.GET("/executions/:id", getExecutionHandler(d))
	authed.GET("/executions/:id/events", executionEventsHandler(d))
	authed.GET("/executions/:id/stream", streamExecutionHandler(d))
	authed.GET("/executions/:id/logs/download", downloadExecutionLogHandler(d))

	ops := authed.Group("")
	ops.Use(RequireRole("operator"))
	// Operators may view credential metadata but cannot manage hosts or credentials.
	ops.GET("/credentials", listCredentialsHandler(d))
	ops.POST("/tools", createToolHandler(d))
	ops.POST("/tools/import/preview", previewToolImportHandler(d))
	ops.POST("/tools/import", importToolHandler(d))
	ops.PUT("/tools/:id", updateToolHandler(d))
	ops.DELETE("/tools/:id", deleteToolHandler(d))
	ops.DELETE("/tools/:id/versions/:no", deleteToolVersionHandler(d))
	ops.POST("/tools/:id/enabled", setToolEnabledHandler(d))
	ops.POST("/tools/:id/rollback", rollbackToolHandler(d))
	ops.POST("/tools/:id/copy", copyToolHandler(d))
	ops.POST("/flows", createFlowHandler(d))
	ops.PUT("/flows/:id", updateFlowHandler(d))
	ops.DELETE("/flows/:id", deleteFlowHandler(d))
	ops.POST("/flows/:id/enabled", setFlowEnabledHandler(d))
	ops.POST("/flows/:id/copy", copyFlowHandler(d))
	ops.POST("/schedules", createScheduleHandler(d))
	ops.PUT("/schedules/:id", updateScheduleHandler(d))
	ops.DELETE("/schedules/:id", deleteScheduleHandler(d))
	ops.POST("/schedules/:id/enabled", setScheduleEnabledHandler(d))
	ops.GET("/notify-channels", listChannelsHandler(d))
	ops.POST("/executions", createExecutionHandler(d))
	ops.POST("/executions/:id/cancel", cancelExecutionHandler(d))
	ops.POST("/executions/:id/rerun", rerunExecutionHandler(d))
	ops.POST("/executions/:id/retry", retryExecutionHandler(d))
	ops.POST("/executions/:id/host-runs/:hostRunId/cancel", cancelHostRunHandler(d))
	ops.POST("/schedules/preview", previewCronHandler(d))
	ops.POST("/schedules/:id/run", runScheduleHandler(d))
	ops.POST("/transfers/upload", uploadTransferHandler(d))
	ops.POST("/transfers/download/prepare", prepareDownloadHandler(d))
	ops.POST("/transfers/:id/cancel", cancelTransferHandler(d))
	ops.GET("/transfers/:id/download", downloadPreparedTransferHandler(d))
	ops.HEAD("/transfers/:id/download", headPreparedTransferHandler(d))
	ops.GET("/transfers/download", downloadTransferHandler(d))

	if d.WebHandler != nil {
		r.NoRoute(gin.WrapH(d.WebHandler))
	} else {
		r.NoRoute(func(c *gin.Context) {
			fail(c, http.StatusNotFound, "not_found", "资源不存在", nil)
		})
	}
	return r
}

package mcp

import (
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/Hopetree/spool/internal/audit"
	"github.com/Hopetree/spool/internal/auth"
	"github.com/Hopetree/spool/internal/credential"
	"github.com/Hopetree/spool/internal/envars"
	"github.com/Hopetree/spool/internal/exec"
	"github.com/Hopetree/spool/internal/flow"
	"github.com/Hopetree/spool/internal/host"
	"github.com/Hopetree/spool/internal/notify"
	"github.com/Hopetree/spool/internal/runner"
	"github.com/Hopetree/spool/internal/schedule"
	"github.com/Hopetree/spool/internal/tool"
	"github.com/Hopetree/spool/internal/transfer"
)

// Service owns MCP tokens, protocol handling and the read-only tool registry.
type Service struct {
	db      *sqlx.DB
	nowFn   func() time.Time
	version string
	baseURL string

	auth      *auth.Service
	audit     *audit.Service
	hosts     *host.Service
	tools     *tool.Service
	flows     *flow.Service
	schedules *schedule.Service
	engine    *exec.Engine
	runner    *runner.Service
	transfers *transfer.Service
	creds     *credential.Service
	envars    *envars.Service
	notifier  *notify.Service
}

// NewService builds the MCP service.
func NewService(
	db *sqlx.DB,
	authSvc *auth.Service,
	auditSvc *audit.Service,
	hosts *host.Service,
	tools *tool.Service,
	flows *flow.Service,
	schedules *schedule.Service,
	engine *exec.Engine,
	runnerSvc *runner.Service,
	transfers *transfer.Service,
	creds *credential.Service,
	envSvc *envars.Service,
	notifier *notify.Service,
	version string,
	baseURL string,
) *Service {
	return &Service{
		db: db, version: version, baseURL: baseURL,
		auth: authSvc, audit: auditSvc, hosts: hosts, tools: tools, flows: flows,
		schedules: schedules, engine: engine, runner: runnerSvc, transfers: transfers, creds: creds,
		envars: envSvc, notifier: notifier,
	}
}

func (s *Service) now() time.Time {
	if s.nowFn != nil {
		return s.nowFn()
	}
	return time.Now()
}

// SetNowForTest replaces the clock. Test-only.
func (s *Service) SetNowForTest(now func() time.Time) { s.nowFn = now }

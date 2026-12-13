// Command seed resets the development database and creates a multi-scenario
// demo dataset: users, hosts, tools, flows, schedules, executions, transfers,
// environment variables, notification channels and audit records.
//
// It is a development-only utility. Run from the repository root:
//
//	go run ./cmd/seed -reset
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Hopetree/spool/internal/auth"
	"github.com/Hopetree/spool/internal/config"
	"github.com/Hopetree/spool/internal/credential"
	"github.com/Hopetree/spool/internal/envars"
	"github.com/Hopetree/spool/internal/exec"
	"github.com/Hopetree/spool/internal/flow"
	"github.com/Hopetree/spool/internal/host"
	"github.com/Hopetree/spool/internal/lockfile"
	"github.com/Hopetree/spool/internal/notify"
	"github.com/Hopetree/spool/internal/schedule"
	"github.com/Hopetree/spool/internal/sshx"
	"github.com/Hopetree/spool/internal/store"
	"github.com/Hopetree/spool/internal/tool"
)

func main() {
	if err := run(); err != nil {
		slog.Error("seed failed", "err", err)
		os.Exit(1)
	}
}

func run() error {
	configPath := flag.String("config", "config.yaml", "path to config file")
	reset := flag.Bool("reset", false, "delete the existing database, master key, logs and temporary files")
	skipExecutions := flag.Bool("skip-executions", false, "create resources but do not run demo executions")
	sshPassword := flag.String("ssh-password", envOr("SPOOL_SEED_SSH_PASSWORD", "demo"), "password for demo-password credential")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		return err
	}
	// Development seeding starts with unknown host keys and records them on the
	// first connectivity test; production defaults to strict.
	cfg.Security.HostKeyPolicy = "tofu"
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return fmt.Errorf("create data dir: %w", err)
	}
	release, err := lockfile.Acquire(filepath.Join(cfg.DataDir, "spool.lock"))
	if err != nil {
		return fmt.Errorf("another spool process is using %s: %w", cfg.DataDir, err)
	}
	defer release()

	dbPath := filepath.Join(cfg.DataDir, "spool.db")
	if *reset {
		if err := resetData(cfg.DataDir); err != nil {
			return err
		}
	} else if _, err := os.Stat(dbPath); err == nil {
		return errors.New("database already exists; rerun with -reset to wipe and reseed")
	}

	for _, dir := range []string{cfg.DataDir, filepath.Join(cfg.DataDir, "logs"), filepath.Join(cfg.DataDir, "tmp")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create dir %s: %w", dir, err)
		}
	}

	st, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer func() { _ = st.Close() }()
	if err := st.Migrate(); err != nil {
		return err
	}

	masterKey, err := credential.LoadOrCreateMasterKey(filepath.Join(cfg.DataDir, "master.key"))
	if err != nil {
		return err
	}
	cipher, err := credential.NewCipher(masterKey)
	if err != nil {
		return err
	}
	if err := credential.CheckMasterKey(context.Background(), st.DB, cipher); err != nil {
		return err
	}

	ctx := context.Background()
	authSvc := auth.NewService(st.DB, time.Duration(cfg.Security.SessionTTLHours)*time.Hour)
	credSvc := credential.NewService(st.DB, cipher)
	envSvc := envars.NewService(st.DB, cipher)
	hostSvc := host.NewService(st.DB, credSvc, sshx.NewProber(), cfg.Security.HostKeyPolicy)
	toolSvc := tool.NewService(st.DB)
	flowSvc := flow.NewService(st.DB, toolSvc)
	engine := exec.New(st.DB, credSvc, exec.NewSSHFactory(credSvc, cfg.Security.HostKeyPolicy), exec.Config{
		MaxConcurrentSteps:    cfg.Execution.MaxConcurrentSteps,
		MaxConcurrentHostRuns: cfg.Execution.MaxConcurrentHostRuns,
		DefaultStepTimeoutSec: cfg.Execution.DefaultStepTimeoutSec,
		OutputLimitBytes:      int64(cfg.Execution.StepOutputLimitMB) * 1024 * 1024,
		RemoteBaseDir:         cfg.Execution.RemoteBaseDir,
		LogsDir:               filepath.Join(cfg.DataDir, "logs"),
	})
	engine.SetEnvProvider(envSvc.Values)
	if err := engine.Start(ctx); err != nil {
		return err
	}
	defer engine.Stop()
	notifySvc := notify.NewService(st.DB, credSvc, cfg.Server.BaseURL)
	loc, err := cfg.Location()
	if err != nil {
		return err
	}
	scheduleSvc := schedule.NewService(st.DB, toolSvc, flowSvc, credSvc, engine, notifySvc, loc)

	s := &seeder{
		ctx: ctx, store: st, auth: authSvc, creds: credSvc, envars: envSvc,
		hosts: hostSvc, tools: toolSvc, flows: flowSvc, engine: engine, notify: notifySvc,
		schedules: scheduleSvc, adminName: "admin",
		hostByName: map[string]*host.Host{}, toolByName: map[string]*tool.Detail{},
		flowByName: map[string]*flow.Detail{}, scheduleByName: map[string]*schedule.Schedule{},
	}
	if err := s.seed(*skipExecutions, *sshPassword); err != nil {
		return err
	}
	return s.printSummary()
}

func envOr(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func resetData(dir string) error {
	for _, name := range []string{"spool.db", "spool.db-shm", "spool.db-wal", "master.key"} {
		if err := os.Remove(filepath.Join(dir, name)); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("remove %s: %w", name, err)
		}
	}
	for _, sub := range []string{"logs", "tmp"} {
		path := filepath.Join(dir, sub)
		if err := os.RemoveAll(path); err != nil {
			return fmt.Errorf("clear %s: %w", path, err)
		}
		if err := os.MkdirAll(path, 0o755); err != nil {
			return fmt.Errorf("create %s: %w", path, err)
		}
	}
	return nil
}

type seeder struct {
	ctx       context.Context
	store     *store.Store
	auth      *auth.Service
	creds     *credential.Service
	envars    *envars.Service
	hosts     *host.Service
	tools     *tool.Service
	flows     *flow.Service
	engine    *exec.Engine
	notify    *notify.Service
	schedules *schedule.Service

	adminID   string
	adminName string
	channel   *notify.Channel

	hostByName     map[string]*host.Host
	toolByName     map[string]*tool.Detail
	flowByName     map[string]*flow.Detail
	scheduleByName map[string]*schedule.Schedule

	runs []runRecord
}

type runRecord struct {
	Label string
	Ex    *exec.Execution
}

func (s *seeder) seed(skipExecutions bool, sshPassword string) error {
	steps := []struct {
		name string
		fn   func() error
	}{
		{"users", s.seedUsers},
		{"credentials", func() error { return s.seedCredentials(sshPassword) }},
		{"environment variables", s.seedEnvars},
		{"notification channels", s.seedNotify},
		{"hosts", s.seedHosts},
		{"tools", s.seedTools},
		{"flows", s.seedFlows},
		{"schedules", s.seedSchedules},
		{"transfers", s.seedTransfers},
	}
	for _, step := range steps {
		if err := step.fn(); err != nil {
			return fmt.Errorf("seed %s: %w", step.name, err)
		}
		slog.Info("seeded", "section", step.name)
	}
	if !skipExecutions {
		if err := s.seedExecutions(); err != nil {
			return fmt.Errorf("seed executions: %w", err)
		}
		slog.Info("seeded", "section", "executions", "runs", len(s.runs))
	}
	if err := s.seedAudit(); err != nil {
		return fmt.Errorf("seed audit: %w", err)
	}
	slog.Info("seeded", "section", "audit")
	return nil
}

func (s *seeder) seedUsers() error {
	type spec struct {
		username, display, role, password, email string
		enabled                                  bool
		age                                      time.Duration
	}
	specs := []spec{
		{"admin", "系统管理员", "admin", "Admin@1234", "admin@example.com", true, 20 * 24 * time.Hour},
		{"ops", "运维操作员", "operator", "Ops@12345", "ops@example.com", true, 12 * 24 * time.Hour},
		{"viewer", "只读审计员", "viewer", "Viewer@123", "viewer@example.com", true, 8 * 24 * time.Hour},
		{"temp", "临时账号", "operator", "Temp@12345", "", false, 6 * 24 * time.Hour},
	}
	for _, item := range specs {
		hash, err := s.auth.HashPassword(item.password)
		if err != nil {
			return err
		}
		id := store.NewULID()
		now := time.Now().Add(-item.age).UnixMilli()
		_, err = s.store.DB.Exec(`INSERT INTO users
			(id, username, display_name, email, password_hash, role, enabled, must_change_password, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, 0, ?, ?)`,
			id, item.username, item.display, item.email, hash, item.role, item.enabled, now, now)
		if err != nil {
			return err
		}
		if item.username == "admin" {
			s.adminID = id
		}
	}
	return nil
}

func (s *seeder) seedCredentials(sshPassword string) error {
	cred, err := s.creds.Create(s.ctx, credential.Input{
		Name: "demo-password", AuthType: "password", Username: "root",
		Secret: sshPassword, Description: "本地演示 SSH 账号",
	}, s.adminID)
	if err != nil {
		return err
	}
	slog.Info("seeded credential", "name", cred.Name)
	return nil
}

func (s *seeder) seedEnvars() error {
	items := []envars.Input{
		{Name: "SP_DEMO_URL", Value: "https://demo.internal/api", Description: "演示环境 API 地址"},
		{Name: "SP_DEMO_TOKEN", Value: "demo-token-5f8c2d", Description: "演示访问令牌", Sensitive: true},
		{Name: "SP_DEPLOY_ENV", Value: "staging", Description: "默认发布环境"},
	}
	for _, item := range items {
		if _, err := s.envars.Create(s.ctx, item, s.adminID); err != nil {
			return err
		}
	}
	return nil
}

func (s *seeder) seedNotify() error {
	ch, err := s.notify.Create(s.ctx, notify.Input{
		Name: "demo-smtp", Type: "email", Enabled: true,
		Email: notify.EmailConfig{
			Host: "127.0.0.1", Port: 1025, From: "spool@example.com",
			FromName: "Spool Demo", TLS: "none",
		},
	})
	if err != nil {
		return err
	}
	s.channel = ch
	return nil
}

func (s *seeder) seedHosts() error {
	credList, err := s.creds.List(s.ctx)
	if err != nil {
		return err
	}
	if len(credList) == 0 {
		return errors.New("credential missing")
	}
	credID := credList[0].ID
	localGroup, err := s.hosts.CreateGroup(s.ctx, host.GroupInput{Name: "本地环境", Description: "本机 SSH 沙箱"})
	if err != nil {
		return err
	}
	prodGroup, err := s.hosts.CreateGroup(s.ctx, host.GroupInput{Name: "生产模拟", Description: "演示用生产分组"})
	if err != nil {
		return err
	}
	type spec struct {
		name, address string
		port          int
		group         string
		enabled       bool
		tags          []string
		note          string
	}
	specs := []spec{
		{"demo-local-1", "127.0.0.1", 2222, localGroup.ID, true, []string{"local", "demo"}, "本地 SSH 沙箱 1"},
		{"demo-local-2", "127.0.0.1", 2222, localGroup.ID, true, []string{"local", "demo"}, "本地 SSH 沙箱 2"},
		{"demo-local-3", "127.0.0.1", 2222, localGroup.ID, true, []string{"local", "batch"}, "本地 SSH 沙箱 3"},
		{"demo-local-4", "127.0.0.1", 2222, localGroup.ID, true, []string{"local", "batch"}, "本地 SSH 沙箱 4"},
		{"demo-unreachable", "127.0.0.1", 2299, localGroup.ID, true, []string{"local", "fault"}, "故意不可达，用于失败场景"},
		{"demo-disabled", "127.0.0.1", 2222, prodGroup.ID, false, []string{"prod", "disabled"}, "停用主机示例"},
	}
	for _, item := range specs {
		h, err := s.hosts.Create(s.ctx, host.Input{
			Name: item.name, Address: item.address, Port: item.port, GroupID: item.group,
			CredentialID: credID, Enabled: item.enabled, Note: item.note, Tags: item.tags,
		})
		if err != nil {
			return err
		}
		s.hostByName[item.name] = h
		if item.enabled && item.name != "demo-unreachable" {
			if _, err := s.hosts.Test(s.ctx, h.ID); err != nil {
				slog.Warn("host test failed", "host", item.name, "err", err)
			}
		}
	}
	if h := s.hostByName["demo-unreachable"]; h != nil {
		now := time.Now().Add(-2 * time.Hour).UnixMilli()
		_, _ = s.store.DB.Exec(`UPDATE hosts SET last_test_at = ?, last_test_ok = 0 WHERE id = ?`, now, h.ID)
	}
	return nil
}

func (s *seeder) hostID(name string) string {
	if h := s.hostByName[name]; h != nil {
		return h.ID
	}
	return ""
}

type toolSpec struct {
	Name        string
	Category    string
	Description string
	Type        string
	Interpreter string
	Content     string
	Params      []tool.Param
	HostDefault []string
	TimeoutSec  int
	Sudo        bool
	ChangeNote  string
}

func (s *seeder) seedTools() error {
	specs := []toolSpec{
		{
			Name: "系统巡检", Category: "测试/巡检", Description: "输出主机名、系统、时间与负载",
			Type: "shell", Interpreter: "/bin/bash", TimeoutSec: 120,
			HostDefault: []string{s.hostID("demo-local-1"), s.hostID("demo-local-2"), s.hostID("demo-local-3")},
			Content: `set -e
echo "host=$(hostname)"
echo "time=$(date '+%F %T')"
echo "kernel=$(uname -s) $(uname -r)"
echo "arch=$(uname -m)"
echo "uptime=$(uptime | sed 's/^ *//')"
echo "load=$(sysctl -n vm.loadavg 2>/dev/null || uptime)"
`,
		},
		{
			Name: "服务健康检查", Category: "测试/巡检", Description: "按 FAIL_MODE 输出健康或异常并返回退出码",
			Type: "shell", Interpreter: "/bin/bash", TimeoutSec: 60,
			HostDefault: []string{s.hostID("demo-local-1"), s.hostID("demo-local-2")},
			Params: []tool.Param{
				{Name: "SERVICE", Label: "服务名", Type: "string", Default: "spool", Options: []string{}},
				{Name: "FAIL_MODE", Label: "失败模式", Type: "select", Default: "ok", Options: []string{"ok", "fail", "flaky"}},
				{Name: "THRESHOLD", Label: "告警阈值", Type: "int", Default: "80", Options: []string{}},
			},
			Content: `set -e
echo "checking service: ${SERVICE}"
echo "threshold: ${THRESHOLD}%"
if [ "${FAIL_MODE}" = "fail" ]; then
  echo "service ${SERVICE} unhealthy: connection refused"
  exit 1
fi
if [ "${FAIL_MODE}" = "flaky" ] && [ $((RANDOM % 2)) -eq 0 ]; then
  echo "service ${SERVICE} unhealthy: intermittent timeout"
  exit 1
fi
echo "service ${SERVICE} healthy on $(hostname)"
`,
		},
		{
			Name: "应用发布", Category: "测试/发布", Description: "模拟应用发布，敏感令牌只打印长度",
			Type: "shell", Interpreter: "/bin/bash", TimeoutSec: 300,
			HostDefault: []string{s.hostID("demo-local-1")},
			Params: []tool.Param{
				{Name: "PKG_PATH", Label: "安装包路径", Type: "string", Required: true, Options: []string{}},
				{Name: "MODE", Label: "发布模式", Type: "select", Default: "safe", Options: []string{"safe", "fast", "rollback"}},
				{Name: "TOKEN", Label: "发布令牌", Type: "string", Required: true, Sensitive: true, Options: []string{}},
				{Name: "VERSION", Label: "版本号", Type: "string", Default: "1.0.0", Options: []string{}},
			},
			Content: `set -e
echo "deploying ${PKG_PATH}"
echo "version: ${VERSION}, mode: ${MODE}"
echo "token length: ${#TOKEN}"
echo "step 1/3: stop old process"
sleep 1
echo "step 2/3: unpack package"
sleep 1
echo "step 3/3: start service"
echo "deploy finished on $(hostname)"
`,
		},
		{
			Name: "发布前检查", Category: "测试/发布", Description: "检查安装包路径与校验和",
			Type: "shell", Interpreter: "/bin/bash", TimeoutSec: 120,
			HostDefault: []string{s.hostID("demo-local-1")},
			Params: []tool.Param{
				{Name: "PKG_PATH", Label: "安装包路径", Type: "string", Required: true, Options: []string{}},
				{Name: "CHECKSUM", Label: "校验和", Type: "string", Options: []string{}},
			},
			Content: `set -e
echo "package: ${PKG_PATH}"
echo "checksum: ${CHECKSUM:-not provided}"
echo "disk space:"
df -h / | tail -n 1
echo "preflight check passed"
`,
		},
		{
			Name: "数据处理", Category: "测试/处理", Description: "逐行输出处理进度，便于观察实时日志",
			Type: "shell", Interpreter: "/bin/bash", TimeoutSec: 300,
			HostDefault: []string{s.hostID("demo-local-1"), s.hostID("demo-local-2")},
			Params: []tool.Param{
				{Name: "ROWS", Label: "数据行数", Type: "int", Default: "50", Options: []string{}},
			},
			Content: `set -e
total=${ROWS:-50}
echo "processing ${total} rows on $(hostname)"
i=1
while [ "$i" -le "$total" ]; do
  if [ $((i % 10)) -eq 0 ] || [ "$i" -eq 1 ]; then
    echo "progress ${i}/${total}"
  fi
  i=$((i + 1))
done
echo "processing complete"
`,
		},
		{
			Name: "长输出", Category: "测试/处理", Description: "输出 120 行日志，用于验证日志查看器",
			Type: "shell", Interpreter: "/bin/bash", TimeoutSec: 120,
			HostDefault: []string{s.hostID("demo-local-1")},
			Content: `set -e
echo "start long output on $(hostname)"
i=1
while [ "$i" -le 120 ]; do
  echo "line ${i}: simulated log entry for demo"
  i=$((i + 1))
done
echo "long output complete"
`,
		},
		{
			Name: "慢任务", Category: "测试/处理", Description: "可配置睡眠时间，用于并行/超时场景",
			Type: "shell", Interpreter: "/bin/bash", TimeoutSec: 60,
			HostDefault: []string{s.hostID("demo-local-1")},
			Params: []tool.Param{
				{Name: "SLEEP_SEC", Label: "睡眠秒数", Type: "int", Default: "3", Options: []string{}},
			},
			Content: `set -e
echo "slow task started on $(hostname)"
echo "sleeping ${SLEEP_SEC}s"
sleep "${SLEEP_SEC}"
echo "slow task finished"
`,
		},
		{
			Name: "模拟故障", Category: "测试/故障", Description: "按指定退出码失败，用于条件分支与失败场景",
			Type: "shell", Interpreter: "/bin/bash", TimeoutSec: 60,
			HostDefault: []string{s.hostID("demo-local-1")},
			Params: []tool.Param{
				{Name: "FAIL_CODE", Label: "退出码", Type: "int", Default: "2", Options: []string{}},
			},
			Content: `set -e
echo "about to fail with code ${FAIL_CODE}"
echo "simulated error on $(hostname)" >&2
exit "${FAIL_CODE}"
`,
		},
		{
			Name: "Python 采集", Category: "测试/采集", Description: "Python 采集示例，输出解释器与目标信息",
			Type: "python", Interpreter: "python3", TimeoutSec: 120,
			HostDefault: []string{s.hostID("demo-local-1")},
			Params: []tool.Param{
				{Name: "TARGET", Label: "采集目标", Type: "string", Default: "system", Options: []string{}},
			},
			Content: `import platform
import socket
import time

target = "system"
print("python", platform.python_version())
print("host", socket.gethostname())
print("target", target)
for i in range(1, 6):
    print("sample", i)
    time.sleep(0.2)
print("collection complete")
`,
		},
		{
			Name: "清理临时文件", Category: "", Description: "清理指定目录下的 spool 临时文件",
			Type: "shell", Interpreter: "/bin/bash", TimeoutSec: 60,
			HostDefault: []string{s.hostID("demo-local-1"), s.hostID("demo-local-2")},
			Params: []tool.Param{
				{Name: "WORK_DIR", Label: "工作目录", Type: "string", Default: "/tmp", Options: []string{}},
			},
			Content: `set -e
dir=${WORK_DIR:-/tmp}
echo "cleanup directory: ${dir}"
find "${dir}" -maxdepth 1 -name 'spool-*' -type d 2>/dev/null | head -n 5 || true
echo "cleanup finished on $(hostname)"
`,
		},
		{
			Name: "端口检查", Category: "测试/巡检", Description: "检查目标地址端口是否可连接",
			Type: "shell", Interpreter: "/bin/bash", TimeoutSec: 60,
			HostDefault: []string{s.hostID("demo-local-1"), s.hostID("demo-local-2")},
			Params: []tool.Param{
				{Name: "HOST", Label: "探测地址", Type: "string", Required: true, Options: []string{}},
				{Name: "PORT", Label: "探测端口", Type: "int", Default: "22", Options: []string{}},
			},
			Content: `set -e
echo "probing ${HOST}:${PORT} from $(hostname)"
if command -v nc >/dev/null 2>&1; then
  nc -z -w 2 "${HOST}" "${PORT}"
else
  timeout 2 bash -c "echo > /dev/tcp/${HOST}/${PORT}"
fi
echo "port ${PORT} is reachable"
`,
		},
		{
			Name: "打印平台变量", Category: "测试/配置", Description: "打印平台环境变量，验证自动注入",
			Type: "shell", Interpreter: "/bin/bash", TimeoutSec: 60,
			HostDefault: []string{s.hostID("demo-local-1")},
			Content: `set -e
echo "SP_DEMO_URL=${SP_DEMO_URL:-<unset>}"
echo "SP_DEPLOY_ENV=${SP_DEPLOY_ENV:-<unset>}"
if [ -n "${SP_DEMO_TOKEN:-}" ]; then
  echo "SP_DEMO_TOKEN length=${#SP_DEMO_TOKEN}"
else
  echo "SP_DEMO_TOKEN=<unset>"
fi
echo "platform variables injected on $(hostname)"
`,
		},
	}
	for _, spec := range specs {
		detail, err := s.tools.Create(s.ctx, spec.input(), s.adminID)
		if err != nil {
			return fmt.Errorf("%s: %w", spec.Name, err)
		}
		s.toolByName[spec.Name] = detail
	}
	if err := s.addToolVersions(); err != nil {
		return err
	}
	return nil
}

func (spec toolSpec) input() tool.Input {
	return tool.Input{
		Name: spec.Name, Category: spec.Category, Description: spec.Description,
		Type: spec.Type, Interpreter: spec.Interpreter, Content: spec.Content,
		Params: spec.Params, HostParam: tool.HostParam{DefaultHostIDs: spec.HostDefault},
		TimeoutSec: spec.TimeoutSec, Sudo: spec.Sudo, ChangeNote: spec.ChangeNote,
	}
}

func (s *seeder) addToolVersions() error {
	health := s.toolByName["服务健康检查"]
	if health != nil {
		spec := toolSpec{
			Name: "服务健康检查", Category: "测试/巡检", Description: "按 FAIL_MODE 输出健康或异常并返回退出码",
			Type: "shell", Interpreter: "/bin/bash", TimeoutSec: 60,
			HostDefault: health.HostParam.DefaultHostIDs,
			Params: []tool.Param{
				{Name: "SERVICE", Label: "服务名", Type: "string", Default: "spool", Options: []string{}},
				{Name: "FAIL_MODE", Label: "失败模式", Type: "select", Default: "ok", Options: []string{"ok", "fail", "flaky"}},
				{Name: "THRESHOLD", Label: "告警阈值", Type: "int", Default: "80", Options: []string{}},
				{Name: "WARN_ONLY", Label: "仅告警", Type: "bool", Default: "false", Options: []string{}},
			},
			Content: `set -e
echo "checking service: ${SERVICE}"
echo "threshold: ${THRESHOLD}%, warn_only: ${WARN_ONLY}"
if [ "${FAIL_MODE}" = "fail" ] && [ "${WARN_ONLY}" != "true" ]; then
  echo "service ${SERVICE} unhealthy: connection refused"
  exit 1
fi
if [ "${FAIL_MODE}" = "flaky" ] && [ $((RANDOM % 2)) -eq 0 ]; then
  echo "service ${SERVICE} unhealthy: intermittent timeout"
  exit 1
fi
echo "service ${SERVICE} healthy on $(hostname)"
`,
			ChangeNote: "增加仅告警模式",
		}
		updated, err := s.tools.Update(s.ctx, health.ID, spec.input(), s.adminID)
		if err != nil {
			return err
		}
		s.toolByName["服务健康检查"] = updated
	}

	deploy := s.toolByName["应用发布"]
	if deploy == nil {
		return nil
	}
	for i, note := range []string{"增加回滚模式", "补充发布版本号"} {
		updated, err := s.tools.Update(s.ctx, deploy.ID, tool.Input{
			Name: "应用发布", Category: "测试/发布", Description: "模拟应用发布，敏感令牌只打印长度",
			Type: "shell", Interpreter: "/bin/bash", TimeoutSec: 300,
			HostParam: tool.HostParam{DefaultHostIDs: deploy.HostParam.DefaultHostIDs},
			Params: []tool.Param{
				{Name: "PKG_PATH", Label: "安装包路径", Type: "string", Required: true, Options: []string{}},
				{Name: "MODE", Label: "发布模式", Type: "select", Default: "safe", Options: []string{"safe", "fast", "rollback"}},
				{Name: "TOKEN", Label: "发布令牌", Type: "string", Required: true, Sensitive: true, Options: []string{}},
				{Name: "VERSION", Label: "版本号", Type: "string", Default: fmt.Sprintf("1.%d.0", i+1), Options: []string{}},
			},
			Content: fmt.Sprintf(`set -e
echo "deploying ${PKG_PATH}"
echo "version: ${VERSION}, mode: ${MODE}"
echo "token length: ${#TOKEN}"
echo "release channel: %d"
echo "step 1/3: stop old process"
sleep 1
echo "step 2/3: unpack package"
sleep 1
echo "step 3/3: start service"
echo "deploy finished on $(hostname)"
`, i+1),
			ChangeNote: note,
		}, s.adminID)
		if err != nil {
			return err
		}
		deploy = updated
	}
	s.toolByName["应用发布"] = deploy
	return nil
}

type flowNodeSpec struct {
	ID            string
	Name          string
	Tool          string
	X             float64
	Y             float64
	TimeoutSec    int
	RetryCount    int
	RetryDelaySec int
	Mapping       map[string]flow.Mapping
}

type flowEdgeSpec struct {
	From      string
	To        string
	Condition string
	Value     string
}

func literal(value string) flow.Mapping {
	return flow.Mapping{Source: "literal", Value: value}
}

func inputBinding(name, label string) flow.Mapping {
	return flow.Mapping{Source: "input", InputName: name, InputLabel: label}
}

func upstream(node, param string) flow.Mapping {
	return flow.Mapping{Source: "node", RefNodeID: node, RefParam: param}
}

func hostLiteral(ids ...string) flow.Mapping {
	b, _ := json.Marshal(ids)
	return literal(string(b))
}

func (s *seeder) toolID(name string) string {
	if d := s.toolByName[name]; d != nil {
		return d.ID
	}
	return ""
}

func (s *seeder) createFlow(name, category, description string, maxDuration int, nodes []flowNodeSpec, edges []flowEdgeSpec) (*flow.Detail, error) {
	input := flow.Input{
		Name: name, Category: category, Description: description, MaxDurationSec: maxDuration,
	}
	for _, node := range nodes {
		nodeType := flow.NodeTool
		toolID := ""
		if node.Tool == "" {
			nodeType = flow.NodeStart
		} else {
			toolID = s.toolID(node.Tool)
			if toolID == "" {
				return nil, fmt.Errorf("node %s references unknown tool %s", node.ID, node.Tool)
			}
		}
		input.Nodes = append(input.Nodes, flow.NodeInput{
			ID: node.ID, Type: nodeType, Name: node.Name, ToolID: toolID, Mapping: node.Mapping,
			TimeoutSec: node.TimeoutSec, RetryCount: node.RetryCount, RetryDelaySec: node.RetryDelaySec,
			X: node.X, Y: node.Y,
		})
	}
	for _, edge := range edges {
		input.Edges = append(input.Edges, flow.EdgeInput{
			From: edge.From, To: edge.To, Condition: edge.Condition, Value: edge.Value,
		})
	}
	detail, err := s.flows.Create(s.ctx, input, s.adminID)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return detail, nil
}

func (s *seeder) seedFlows() error {
	h1, h2, h3 := s.hostID("demo-local-1"), s.hostID("demo-local-2"), s.hostID("demo-local-3")
	flows := []struct {
		name, category, description string
		maxDuration                 int
		nodes                       []flowNodeSpec
		edges                       []flowEdgeSpec
	}{
		{
			name: "每日串行发布", category: "测试/发布", description: "检查 → 发布 → 清理的串行发布流程", maxDuration: 1200,
			nodes: []flowNodeSpec{
				{ID: "start", Name: "开始", X: 0, Y: 40},
				{ID: "check", Name: "发布前检查", Tool: "发布前检查", X: 240, Y: 40, Mapping: map[string]flow.Mapping{
					"SPOOL_HOST": hostLiteral(h1),
					"PKG_PATH":   inputBinding("pkg_path", "安装包路径"),
					"CHECKSUM":   inputBinding("checksum", "校验和"),
				}},
				{ID: "deploy", Name: "应用发布", Tool: "应用发布", X: 480, Y: 40, Mapping: map[string]flow.Mapping{
					"SPOOL_HOST": hostLiteral(h1),
					"PKG_PATH":   upstream("check", "PKG_PATH"),
					"MODE":       inputBinding("deploy_mode", "发布模式"),
					"TOKEN":      inputBinding("deploy_token", "发布令牌"),
					"VERSION":    literal("2.4.1"),
				}},
				{ID: "cleanup", Name: "清理临时文件", Tool: "清理临时文件", X: 720, Y: 40, Mapping: map[string]flow.Mapping{
					"SPOOL_HOST": hostLiteral(h1),
					"WORK_DIR":   literal("/tmp/spool-demo"),
				}},
			},
			edges: []flowEdgeSpec{
				{From: "start", To: "check", Condition: flow.CondAlways},
				{From: "check", To: "deploy", Condition: flow.CondSuccess},
				{From: "deploy", To: "cleanup", Condition: flow.CondAlways},
			},
		},
		{
			name: "健康检查与自动修复", category: "测试/巡检", description: "健康检查失败时走修复分支，成功分支跳过", maxDuration: 900,
			nodes: []flowNodeSpec{
				{ID: "start", Name: "开始", X: 0, Y: 80},
				{ID: "health", Name: "健康检查", Tool: "服务健康检查", X: 240, Y: 80, Mapping: map[string]flow.Mapping{
					"SPOOL_HOST": hostLiteral(h1, h2),
					"SERVICE":    literal("spool"),
					"FAIL_MODE":  literal("fail"),
					"THRESHOLD":  literal("80"),
				}},
				{ID: "repair", Name: "自动修复", Tool: "清理临时文件", X: 480, Y: 180, Mapping: map[string]flow.Mapping{
					"SPOOL_HOST": hostLiteral(h1, h2),
					"WORK_DIR":   literal("/tmp/spool-repair"),
				}},
				{ID: "summary", Name: "巡检汇总", Tool: "系统巡检", X: 720, Y: 80, Mapping: map[string]flow.Mapping{
					"SPOOL_HOST": hostLiteral(h1, h2),
				}},
			},
			edges: []flowEdgeSpec{
				{From: "start", To: "health", Condition: flow.CondAlways},
				{From: "health", To: "summary", Condition: flow.CondSuccess},
				{From: "health", To: "repair", Condition: flow.CondFailure},
				{From: "repair", To: "summary", Condition: flow.CondAlways},
			},
		},
		{
			name: "并行数据处理", category: "测试/处理", description: "两个主机并行处理数据，各自输出结果", maxDuration: 900,
			nodes: []flowNodeSpec{
				{ID: "start", Name: "开始", X: 0, Y: 100},
				{ID: "data1", Name: "处理批次 A", Tool: "数据处理", X: 240, Y: 20, Mapping: map[string]flow.Mapping{
					"SPOOL_HOST": hostLiteral(h1), "ROWS": literal("30"),
				}},
				{ID: "data2", Name: "处理批次 B", Tool: "数据处理", X: 240, Y: 180, Mapping: map[string]flow.Mapping{
					"SPOOL_HOST": hostLiteral(h2), "ROWS": literal("60"),
				}},
				{ID: "done1", Name: "批次 A 输出", Tool: "长输出", X: 500, Y: 20, Mapping: map[string]flow.Mapping{
					"SPOOL_HOST": hostLiteral(h1),
				}},
				{ID: "done2", Name: "批次 B 输出", Tool: "长输出", X: 500, Y: 180, Mapping: map[string]flow.Mapping{
					"SPOOL_HOST": hostLiteral(h2),
				}},
			},
			edges: []flowEdgeSpec{
				{From: "start", To: "data1", Condition: flow.CondAlways},
				{From: "start", To: "data2", Condition: flow.CondAlways},
				{From: "data1", To: "done1", Condition: flow.CondSuccess},
				{From: "data2", To: "done2", Condition: flow.CondSuccess},
			},
		},
		{
			name: "跨主机编排", category: "测试/跨主机", description: "每个节点在各自的主机上执行", maxDuration: 600,
			nodes: []flowNodeSpec{
				{ID: "start", Name: "开始", X: 0, Y: 40},
				{ID: "n1", Name: "主机一巡检", Tool: "系统巡检", X: 240, Y: 40, Mapping: map[string]flow.Mapping{"SPOOL_HOST": hostLiteral(h1)}},
				{ID: "n2", Name: "主机二巡检", Tool: "系统巡检", X: 480, Y: 40, Mapping: map[string]flow.Mapping{"SPOOL_HOST": hostLiteral(h2)}},
				{ID: "n3", Name: "主机三巡检", Tool: "系统巡检", X: 720, Y: 40, Mapping: map[string]flow.Mapping{"SPOOL_HOST": hostLiteral(h3)}},
			},
			edges: []flowEdgeSpec{
				{From: "start", To: "n1", Condition: flow.CondAlways},
				{From: "n1", To: "n2", Condition: flow.CondSuccess},
				{From: "n2", To: "n3", Condition: flow.CondSuccess},
			},
		},
		{
			name: "未处理故障", category: "测试/故障", description: "故障节点没有失败分支，流程整体失败", maxDuration: 600,
			nodes: []flowNodeSpec{
				{ID: "start", Name: "开始", X: 0, Y: 40},
				{ID: "fail", Name: "模拟故障", Tool: "模拟故障", X: 240, Y: 40, Mapping: map[string]flow.Mapping{
					"SPOOL_HOST": hostLiteral(h1), "FAIL_CODE": literal("3"),
				}},
				{ID: "after", Name: "后续巡检", Tool: "系统巡检", X: 480, Y: 40, Mapping: map[string]flow.Mapping{"SPOOL_HOST": hostLiteral(h1)}},
			},
			edges: []flowEdgeSpec{
				{From: "start", To: "fail", Condition: flow.CondAlways},
				{From: "fail", To: "after", Condition: flow.CondSuccess},
			},
		},
		{
			name: "执行超时", category: "测试/故障", description: "节点超时 1 秒，验证超时失败与日志", maxDuration: 600,
			nodes: []flowNodeSpec{
				{ID: "start", Name: "开始", X: 0, Y: 40},
				{ID: "slow", Name: "慢任务", Tool: "慢任务", X: 240, Y: 40, TimeoutSec: 1, Mapping: map[string]flow.Mapping{
					"SPOOL_HOST": hostLiteral(h1), "SLEEP_SEC": literal("5"),
				}},
			},
			edges: []flowEdgeSpec{{From: "start", To: "slow", Condition: flow.CondAlways}},
		},
		{
			name: "执行时选择主机", category: "测试/参数", description: "执行主机和探测参数都由执行时输入", maxDuration: 600,
			nodes: []flowNodeSpec{
				{ID: "start", Name: "开始", X: 0, Y: 40},
				{ID: "probe", Name: "端口检查", Tool: "端口检查", X: 240, Y: 40, Mapping: map[string]flow.Mapping{
					"SPOOL_HOST": inputBinding("target_hosts", "目标主机"),
					"HOST":       inputBinding("probe_host", "探测地址"),
					"PORT":       inputBinding("probe_port", "探测端口"),
				}},
			},
			edges: []flowEdgeSpec{{From: "start", To: "probe", Condition: flow.CondAlways}},
		},
		{
			name: "输出条件分支", category: "测试/巡检", description: "根据输出内容选择成功或异常分支", maxDuration: 600,
			nodes: []flowNodeSpec{
				{ID: "start", Name: "开始", X: 0, Y: 80},
				{ID: "check", Name: "健康检查", Tool: "服务健康检查", X: 240, Y: 80, Mapping: map[string]flow.Mapping{
					"SPOOL_HOST": hostLiteral(h1), "SERVICE": literal("spool"),
					"FAIL_MODE": literal("ok"), "THRESHOLD": literal("80"),
				}},
				{ID: "ok", Name: "正常巡检", Tool: "系统巡检", X: 500, Y: 20, Mapping: map[string]flow.Mapping{"SPOOL_HOST": hostLiteral(h1)}},
				{ID: "bad", Name: "异常处理", Tool: "模拟故障", X: 500, Y: 160, Mapping: map[string]flow.Mapping{
					"SPOOL_HOST": hostLiteral(h1), "FAIL_CODE": literal("4"),
				}},
			},
			edges: []flowEdgeSpec{
				{From: "start", To: "check", Condition: flow.CondAlways},
				{From: "check", To: "ok", Condition: flow.CondOutputContains, Value: "healthy"},
				{From: "check", To: "bad", Condition: flow.CondOutputContains, Value: "unhealthy"},
			},
		},
	}
	for _, item := range flows {
		detail, err := s.createFlow(item.name, item.category, item.description, item.maxDuration, item.nodes, item.edges)
		if err != nil {
			return err
		}
		s.flowByName[item.name] = detail
	}
	return nil
}

func (s *seeder) flowID(name string) string {
	if d := s.flowByName[name]; d != nil {
		return d.ID
	}
	return ""
}

func (s *seeder) seedSchedules() error {
	type spec struct {
		name, category, kind, target string
		params                       map[string]string
		hostIDs                      []string
		cron                         string
		enabled                      bool
		channels                     []string
		users                        []string
		events                       string
	}
	h1, h2 := s.hostID("demo-local-1"), s.hostID("demo-local-2")
	specs := []spec{
		{
			name: "每日发布", category: "运维/发布", kind: "flow", target: s.flowID("每日串行发布"),
			params: map[string]string{
				"pkg_path": "/opt/demo/releases/app-2.4.1.tar.gz", "checksum": "sha256:demo",
				"deploy_mode": "safe", "deploy_token": "demo-deploy-token",
			},
			cron: "0 2 * * *", enabled: true,
		},
		{
			name: "每半小时巡检", category: "运维/巡检", kind: "tool", target: s.toolID("系统巡检"),
			hostIDs: []string{h1, h2}, cron: "*/30 * * * *", enabled: true,
		},
		{
			name: "工作日修复", category: "运维/巡检", kind: "flow", target: s.flowID("健康检查与自动修复"),
			cron: "0 4 * * 1-5", enabled: true,
		},
		{
			name: "发布前检查", category: "运维/发布", kind: "tool", target: s.toolID("发布前检查"),
			hostIDs: []string{h1}, params: map[string]string{
				"PKG_PATH": "/opt/demo/releases/app-2.4.1.tar.gz", "CHECKSUM": "sha256:demo",
			},
			cron: "0 1 * * *", enabled: true,
		},
		{
			name: "跨主机流程", category: "测试/跨主机", kind: "flow", target: s.flowID("跨主机编排"),
			cron: "0 3 * * *", enabled: true,
		},
		{
			name: "参数来源演示", category: "测试/参数", kind: "flow", target: s.flowID("执行时选择主机"),
			params: map[string]string{
				"target_hosts": fmt.Sprintf(`["%s"]`, h1), "probe_host": "127.0.0.1", "probe_port": "2222",
			},
			cron: "0 5 * * *", enabled: true,
		},
		{
			name: "停用任务", category: "测试/维护", kind: "flow", target: s.flowID("并行数据处理"),
			cron: "0 6 * * *", enabled: false,
		},
		{
			name: "通知演示", category: "测试/通知", kind: "tool", target: s.toolID("服务健康检查"),
			hostIDs: []string{h1}, params: map[string]string{
				"SERVICE": "spool", "FAIL_MODE": "ok", "THRESHOLD": "80",
			},
			cron: "*/10 * * * *", enabled: true, channels: []string{s.channel.ID},
			users: []string{s.adminID}, events: "always",
		},
	}
	for _, item := range specs {
		if item.target == "" {
			return fmt.Errorf("schedule %s target missing", item.name)
		}
		created, err := s.schedules.Create(s.ctx, schedule.Input{
			Name: item.name, Category: item.category, TargetKind: item.kind, TargetRefID: item.target,
			Params: item.params, HostIDs: item.hostIDs, CronExpr: item.cron,
			ConcurrencyPolicy: "skip", NotifyChannelIDs: item.channels, NotifyUserIDs: item.users,
			NotifyEvents: item.events, Enabled: item.enabled,
		}, s.adminID)
		if err != nil {
			return fmt.Errorf("%s: %w", item.name, err)
		}
		s.scheduleByName[item.name] = created
	}
	return nil
}

func (s *seeder) seedExecutions() error {
	run := func(label string, fn func() (*exec.Execution, error)) error {
		ex, err := fn()
		if err != nil {
			return fmt.Errorf("%s: %w", label, err)
		}
		s.runs = append(s.runs, runRecord{Label: label, Ex: ex})
		slog.Info("execution finished", "label", label, "id", ex.ID, "status", ex.Status, "hosts", ex.HostTotal)
		return nil
	}

	h1, h2, h3 := s.hostID("demo-local-1"), s.hostID("demo-local-2"), s.hostID("demo-local-3")
	unreachable := s.hostID("demo-unreachable")

	steps := []struct {
		label string
		fn    func() (*exec.Execution, error)
	}{
		{"tool-inspect-batch", func() (*exec.Execution, error) {
			return s.runTool("系统巡检", []string{h1, h2, h3}, nil, s.adminID)
		}},
		{"tool-health-ok", func() (*exec.Execution, error) {
			return s.runTool("服务健康检查", []string{h1, h2}, map[string]string{"SERVICE": "spool", "FAIL_MODE": "ok", "THRESHOLD": "80"}, s.adminID)
		}},
		{"tool-health-fail", func() (*exec.Execution, error) {
			return s.runTool("服务健康检查", []string{h1}, map[string]string{"SERVICE": "spool", "FAIL_MODE": "fail", "THRESHOLD": "80"}, s.adminID)
		}},
		{"tool-deploy", func() (*exec.Execution, error) {
			return s.runTool("应用发布", []string{h1}, map[string]string{
				"PKG_PATH": "/opt/demo/releases/app-2.4.1.tar.gz", "MODE": "safe",
				"TOKEN": "demo-release-token", "VERSION": "2.4.1",
			}, s.adminID)
		}},
		{"tool-long-output", func() (*exec.Execution, error) {
			return s.runTool("长输出", []string{h1}, nil, s.adminID)
		}},
		{"tool-failure", func() (*exec.Execution, error) {
			return s.runTool("模拟故障", []string{h1}, map[string]string{"FAIL_CODE": "2"}, s.adminID)
		}},
		{"tool-host-unreachable", func() (*exec.Execution, error) {
			return s.runTool("系统巡检", []string{unreachable}, nil, s.adminID)
		}},
		{"adhoc-success", func() (*exec.Execution, error) {
			return s.runAdhoc("echo \"hello from adhoc\"; hostname; date '+%F %T'", []string{h1, h2}, 60, s.adminID)
		}},
		{"adhoc-failure", func() (*exec.Execution, error) {
			return s.runAdhoc("echo 'checking disk'; df -h /; echo 'ending with exit 7'; exit 7", []string{h1}, 60, s.adminID)
		}},
		{"flow-release", func() (*exec.Execution, error) {
			return s.runFlow("每日串行发布", map[string]string{
				"pkg_path": "/opt/demo/releases/app-2.4.1.tar.gz", "checksum": "sha256:demo",
				"deploy_mode": "safe", "deploy_token": "demo-deploy-token",
			}, s.adminID)
		}},
		{"flow-repair", func() (*exec.Execution, error) {
			return s.runFlow("健康检查与自动修复", nil, s.adminID)
		}},
		{"flow-parallel", func() (*exec.Execution, error) {
			return s.runFlow("并行数据处理", nil, s.adminID)
		}},
		{"flow-cross-host", func() (*exec.Execution, error) {
			return s.runFlow("跨主机编排", nil, s.adminID)
		}},
		{"flow-unhandled-failure", func() (*exec.Execution, error) {
			return s.runFlow("未处理故障", nil, s.adminID)
		}},
		{"flow-timeout", func() (*exec.Execution, error) {
			return s.runFlow("执行超时", nil, s.adminID)
		}},
		{"flow-host-input", func() (*exec.Execution, error) {
			return s.runFlow("执行时选择主机", map[string]string{
				"target_hosts": fmt.Sprintf(`["%s","%s"]`, h1, h2),
				"probe_host":   "127.0.0.1", "probe_port": "2222",
			}, s.adminID)
		}},
		{"flow-output-branch", func() (*exec.Execution, error) {
			return s.runFlow("输出条件分支", nil, s.adminID)
		}},
	}
	for _, step := range steps {
		if err := run(step.label, step.fn); err != nil {
			return err
		}
	}

	for _, name := range []string{"每日发布", "每半小时巡检", "工作日修复"} {
		sch := s.scheduleByName[name]
		if sch == nil {
			continue
		}
		ex, err := s.schedules.RunNow(s.ctx, sch.ID, s.adminID)
		if err != nil {
			return fmt.Errorf("schedule %s: %w", name, err)
		}
		final, err := s.wait(ex.ID)
		if err != nil {
			return err
		}
		s.runs = append(s.runs, runRecord{Label: "schedule-" + name, Ex: final})
		slog.Info("schedule execution finished", "schedule", name, "id", final.ID, "status", final.Status)
	}

	if err := s.spreadRuns(); err != nil {
		return err
	}
	for _, name := range []string{"每日发布", "每半小时巡检", "工作日修复"} {
		if sch := s.scheduleByName[name]; sch != nil {
			_, _ = s.store.DB.Exec(`UPDATE schedules SET last_run_at =
				(SELECT max(created_at) FROM executions WHERE schedule_id = ?) WHERE id = ?`, sch.ID, sch.ID)
		}
	}
	return nil
}

func splitToolParams(params []tool.Param, values map[string]string) (plain, sensitive map[string]string) {
	plain = map[string]string{}
	sensitive = map[string]string{}
	for _, p := range params {
		v, ok := values[p.Name]
		if !ok {
			continue
		}
		if p.Sensitive {
			sensitive[p.Name] = v
		} else {
			plain[p.Name] = v
		}
	}
	return plain, sensitive
}

func toolSnapshot(detail *tool.Detail) exec.ToolVersionSnapshot {
	return exec.ToolVersionSnapshot{
		ToolID: detail.ID, VersionID: detail.Version.ID, VersionNo: detail.Version.VersionNo,
		ContentHash: detail.Version.ContentHash, Type: detail.Version.Type,
		Interpreter: detail.Version.Interpreter, Content: detail.Version.Content,
		Sudo: detail.Version.Sudo, TimeoutSec: detail.Version.TimeoutSec,
	}
}

func (s *seeder) runTool(name string, hostIDs []string, params map[string]string, actorID string) (*exec.Execution, error) {
	detail := s.toolByName[name]
	if detail == nil {
		return nil, fmt.Errorf("tool %s not found", name)
	}
	values, err := tool.ValidateValues(detail.Version.Params, params)
	if err != nil {
		return nil, err
	}
	plain, sensitive := splitToolParams(detail.Version.Params, values)
	refs := make(map[string]string, len(sensitive))
	for key := range sensitive {
		refs[key] = key
	}
	plan := exec.BuildToolPlan(detail.Name, toolSnapshot(detail), plain, refs)
	ex, err := s.engine.Submit(s.ctx, exec.SubmitRequest{
		Kind: "tool", Source: "manual", RefID: detail.ID, Name: detail.Name,
		Plan: plan, Params: plain, Sensitive: sensitive, HostIDs: hostIDs, ActorID: actorID,
	})
	if err != nil {
		return nil, err
	}
	return s.wait(ex.ID)
}

func (s *seeder) runAdhoc(command string, hostIDs []string, timeoutSec int, actorID string) (*exec.Execution, error) {
	plan := exec.BuildAdhocPlan(command, timeoutSec, false)
	ex, err := s.engine.Submit(s.ctx, exec.SubmitRequest{
		Kind: "adhoc", Source: "manual", Name: "临时命令",
		Plan: plan, Params: map[string]string{
			"command": command, "timeout_sec": fmt.Sprint(timeoutSec), "sudo": "false",
		},
		Sensitive: map[string]string{}, HostIDs: hostIDs, ActorID: actorID,
	})
	if err != nil {
		return nil, err
	}
	return s.wait(ex.ID)
}

func (s *seeder) runFlow(name string, params map[string]string, actorID string) (*exec.Execution, error) {
	detail := s.flowByName[name]
	if detail == nil {
		return nil, fmt.Errorf("flow %s not found", name)
	}
	res, err := s.flows.Compile(s.ctx, detail.ID, params)
	if err != nil {
		return nil, err
	}
	ex, err := s.engine.Submit(s.ctx, exec.SubmitRequest{
		Kind: "flow", Source: "manual", RefID: detail.ID, Name: detail.Name,
		Plan: res.Plan, Params: res.Plain, Sensitive: res.Sensitive, ActorID: actorID,
	})
	if err != nil {
		return nil, err
	}
	return s.wait(ex.ID)
}

func (s *seeder) wait(id string) (*exec.Execution, error) {
	deadline := time.Now().Add(90 * time.Second)
	for time.Now().Before(deadline) {
		ex, err := s.engine.GetExecution(s.ctx, id)
		if err != nil {
			return nil, err
		}
		switch ex.Status {
		case "success", "partial", "failed", "cancelled", "interrupted":
			return ex, nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return nil, fmt.Errorf("execution %s did not finish", id)
}

func (s *seeder) spreadRuns() error {
	now := time.Now()
	total := len(s.runs)
	for i, record := range s.runs {
		age := time.Duration(total-1-i) * 6 * time.Hour
		target := now.Add(-age).UnixMilli()
		delta := target - record.Ex.CreatedAt
		if _, err := s.store.DB.Exec(`UPDATE executions SET created_at = ?, started_at = started_at + ?,
			finished_at = finished_at + ? WHERE id = ?`, target, delta, delta, record.Ex.ID); err != nil {
			return err
		}
		if _, err := s.store.DB.Exec(`UPDATE host_runs SET started_at = started_at + ?,
			finished_at = finished_at + ? WHERE execution_id = ?`, delta, delta, record.Ex.ID); err != nil {
			return err
		}
		if _, err := s.store.DB.Exec(`UPDATE step_runs SET started_at = started_at + ?,
			finished_at = finished_at + ? WHERE host_run_id IN (SELECT id FROM host_runs WHERE execution_id = ?)`,
			delta, delta, record.Ex.ID); err != nil {
			return err
		}
	}
	return nil
}

func (s *seeder) seedTransfers() error {
	type targetSpec struct {
		host, path, status, errText string
		bytes                       int64
	}
	type transferSpec struct {
		direction, fileName, status string
		size                        int64
		age                         time.Duration
		targets                     []targetSpec
	}
	h1, h2, h3, h4 := s.hostID("demo-local-1"), s.hostID("demo-local-2"), s.hostID("demo-local-3"), s.hostID("demo-local-4")
	specs := []transferSpec{
		{
			direction: "upload", fileName: "app-2.4.1.tar.gz", status: "success", size: 48 * 1024 * 1024,
			age: 2 * time.Hour,
			targets: []targetSpec{
				{h1, "/opt/demo/releases/app-2.4.1.tar.gz", "success", "", 48 * 1024 * 1024},
				{h2, "/opt/demo/releases/app-2.4.1.tar.gz", "success", "", 48 * 1024 * 1024},
				{h3, "/opt/demo/releases/app-2.4.1.tar.gz", "success", "", 48 * 1024 * 1024},
				{h4, "/opt/demo/releases/app-2.4.1.tar.gz", "success", "", 48 * 1024 * 1024},
			},
		},
		{
			direction: "download", fileName: "app.log", status: "success", size: 2 * 1024 * 1024,
			age:     5 * time.Hour,
			targets: []targetSpec{{h1, "/var/log/spool/app.log", "success", "", 2 * 1024 * 1024}},
		},
		{
			direction: "upload", fileName: "config.tar.gz", status: "partial", size: 12 * 1024,
			age: 26 * time.Hour,
			targets: []targetSpec{
				{h1, "/etc/spool/config.tar.gz", "success", "", 12 * 1024},
				{h2, "/etc/spool/config.tar.gz", "failed", "权限不足", 0},
				{h3, "/etc/spool/config.tar.gz", "success", "", 12 * 1024},
				{h4, "/etc/spool/config.tar.gz", "success", "", 12 * 1024},
			},
		},
		{
			direction: "upload", fileName: "health-check.sh", status: "failed", size: 4 * 1024,
			age: 30 * time.Hour,
			targets: []targetSpec{
				{h1, "/usr/local/bin/health-check.sh", "failed", "连接超时", 0},
				{h2, "/usr/local/bin/health-check.sh", "failed", "连接超时", 0},
			},
		},
		{
			direction: "download", fileName: "nginx.conf", status: "success", size: 8 * 1024,
			age:     50 * time.Hour,
			targets: []targetSpec{{h1, "/etc/nginx/nginx.conf", "success", "", 8 * 1024}},
		},
		{
			direction: "upload", fileName: "backup.tar.gz", status: "success", size: 120 * 1024 * 1024,
			age: 54 * time.Hour,
			targets: []targetSpec{
				{h1, "/data/backup/backup.tar.gz", "success", "", 120 * 1024 * 1024},
				{h2, "/data/backup/backup.tar.gz", "success", "", 120 * 1024 * 1024},
				{h3, "/data/backup/backup.tar.gz", "success", "", 120 * 1024 * 1024},
			},
		},
		{
			direction: "upload", fileName: "release-notes.txt", status: "success", size: 3 * 1024,
			age:     74 * time.Hour,
			targets: []targetSpec{{h1, "/opt/demo/release-notes.txt", "success", "", 3 * 1024}},
		},
		{
			direction: "download", fileName: "syslog.txt", status: "success", size: 64 * 1024,
			age: 78 * time.Hour,
			targets: []targetSpec{
				{h1, "/var/log/syslog", "success", "", 64 * 1024},
				{h2, "/var/log/syslog", "success", "", 64 * 1024},
			},
		},
		{
			direction: "upload", fileName: "app-2.3.0.tar.gz", status: "cancelled", size: 46 * 1024 * 1024,
			age: 100 * time.Hour,
			targets: []targetSpec{
				{h1, "/opt/demo/releases/app-2.3.0.tar.gz", "success", "", 46 * 1024 * 1024},
				{h2, "/opt/demo/releases/app-2.3.0.tar.gz", "cancelled", "用户取消", 0},
			},
		},
		{
			direction: "download", fileName: "hosts", status: "success", size: 1024,
			age:     120 * time.Hour,
			targets: []targetSpec{{h1, "/etc/hosts", "success", "", 1024}},
		},
		{
			direction: "upload", fileName: "metrics.json", status: "running", size: 900 * 1024,
			age: 10 * time.Minute,
			targets: []targetSpec{
				{h1, "/var/lib/spool/metrics.json", "running", "", 450 * 1024},
				{h2, "/var/lib/spool/metrics.json", "running", "", 300 * 1024},
			},
		},
		{
			direction: "upload", fileName: "demo.sql", status: "failed", size: 800 * 1024 * 1024,
			age:     144 * time.Hour,
			targets: []targetSpec{{h1, "/data/demo.sql", "failed", "文件过大，超过限制", 0}},
		},
	}
	for _, spec := range specs {
		created := time.Now().Add(-spec.age).UnixMilli()
		var finished any
		if spec.status != "running" {
			finished = created + int64(45*time.Second/time.Millisecond)
		}
		id := store.NewULID()
		if _, err := s.store.DB.Exec(`INSERT INTO transfers
			(id, direction, file_name, size_bytes, target_total, status, created_by, created_at, finished_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			id, spec.direction, spec.fileName, spec.size, len(spec.targets), spec.status,
			s.adminID, created, finished); err != nil {
			return err
		}
		for _, target := range spec.targets {
			started := created + int64(2*time.Second/time.Millisecond)
			var targetFinished any
			if target.status != "running" {
				targetFinished = created + int64(30*time.Second/time.Millisecond)
			}
			if _, err := s.store.DB.Exec(`INSERT INTO transfer_targets
				(id, transfer_id, host_id, host_name_snapshot, remote_path, status, bytes_done, error, started_at, finished_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				store.NewULID(), id, target.host, s.hostName(target.host), target.path,
				target.status, target.bytes, target.errText, started, targetFinished); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *seeder) hostName(id string) string {
	for name, h := range s.hostByName {
		if h.ID == id {
			return name
		}
	}
	return id
}

func (s *seeder) seedAudit() error {
	type entry struct {
		age    time.Duration
		action string
		rtype  string
		rid    string
		rname  string
		extra  map[string]any
	}
	h1 := s.hostByName["demo-local-1"]
	entries := []entry{
		{48 * time.Hour, "credential.create", "credential", "", "demo-password", map[string]any{"auth_type": "password"}},
		{47 * time.Hour, "group.create", "host_group", "", "本地环境", nil},
		{46 * time.Hour, "host.create", "host", h1.ID, h1.Name, map[string]any{"address": h1.Address, "port": h1.Port}},
		{45 * time.Hour, "host.test", "host", h1.ID, h1.Name, map[string]any{"ok": true}},
		{44 * time.Hour, "tool.create", "tool", s.toolID("系统巡检"), "系统巡检", map[string]any{"type": "shell", "version": 1}},
		{43 * time.Hour, "tool.update", "tool", s.toolID("服务健康检查"), "服务健康检查", map[string]any{"version": 2}},
		{42 * time.Hour, "flow.create", "flow", s.flowID("每日串行发布"), "每日串行发布", map[string]any{"nodes": 4, "edges": 3}},
		{41 * time.Hour, "schedule.create", "schedule", s.scheduleID("每日发布"), "每日发布", map[string]any{"cron": "0 2 * * *", "target_kind": "flow"}},
		{40 * time.Hour, "envar.create", "platform_env", "", "SP_DEMO_TOKEN", map[string]any{"sensitive": true}},
		{30 * time.Hour, "user.create", "user", "", "ops", map[string]any{"role": "operator"}},
		{24 * time.Hour, "transfer.upload", "transfer", "", "app-2.4.1.tar.gz", map[string]any{"hosts": 4, "size": 48 * 1024 * 1024}},
		{18 * time.Hour, "flow.create", "flow", s.flowID("健康检查与自动修复"), "健康检查与自动修复", map[string]any{"nodes": 4, "edges": 4}},
		{12 * time.Hour, "schedule.trigger", "schedule", s.scheduleID("每日发布"), "每日发布", map[string]any{"execution_id": s.runID("schedule-每日发布")}},
		{8 * time.Hour, "execution.start", "execution", s.runID("tool-inspect-batch"), "系统巡检", map[string]any{"kind": "tool", "hosts": 3}},
		{6 * time.Hour, "execution.start", "execution", s.runID("flow-release"), "每日串行发布", map[string]any{"kind": "flow", "hosts": 1}},
		{4 * time.Hour, "execution.start", "execution", s.runID("adhoc-failure"), "临时命令", map[string]any{"kind": "adhoc", "hosts": 1}},
		{2 * time.Hour, "envar.reveal", "platform_env", "", "SP_DEMO_TOKEN", nil},
	}
	for _, item := range entries {
		summary := item.extra
		if summary == nil {
			summary = map[string]any{}
		}
		b, _ := json.Marshal(summary)
		_, err := s.store.DB.Exec(`INSERT INTO audit_logs
			(id, ts, user_id, username_snapshot, action, resource_type, resource_id, resource_name,
			 summary_json, ip, user_agent)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, '127.0.0.1', 'spool-seed')`,
			store.NewULID(), time.Now().Add(-item.age).UnixMilli(), s.adminID, s.adminName,
			item.action, item.rtype, item.rid, item.rname, string(b))
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *seeder) scheduleID(name string) string {
	if sch := s.scheduleByName[name]; sch != nil {
		return sch.ID
	}
	return ""
}

func (s *seeder) runID(label string) string {
	for _, record := range s.runs {
		if record.Label == label {
			return record.Ex.ID
		}
	}
	return ""
}

func (s *seeder) printSummary() error {
	var users, hosts, tools, flows, schedules, executions, transfers, auditCount int
	queries := []struct {
		name string
		dest *int
		sql  string
	}{
		{"users", &users, `SELECT count(*) FROM users`},
		{"hosts", &hosts, `SELECT count(*) FROM hosts`},
		{"tools", &tools, `SELECT count(*) FROM tools`},
		{"flows", &flows, `SELECT count(*) FROM flows`},
		{"schedules", &schedules, `SELECT count(*) FROM schedules`},
		{"executions", &executions, `SELECT count(*) FROM executions`},
		{"transfers", &transfers, `SELECT count(*) FROM transfers`},
		{"audit", &auditCount, `SELECT count(*) FROM audit_logs`},
	}
	for _, q := range queries {
		if err := s.store.DB.Get(q.dest, q.sql); err != nil {
			return err
		}
	}
	fmt.Printf("\nSeed complete\n")
	fmt.Printf("  users=%d hosts=%d tools=%d flows=%d schedules=%d executions=%d transfers=%d audit=%d\n",
		users, hosts, tools, flows, schedules, executions, transfers, auditCount)
	fmt.Printf("  admin / Admin@1234\n")
	fmt.Printf("  ops   / Ops@12345\n")
	fmt.Printf("  viewer/ Viewer@123\n")
	return nil
}

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/Hopetree/spool/internal/api"
	"github.com/Hopetree/spool/internal/audit"
	"github.com/Hopetree/spool/internal/auth"
	"github.com/Hopetree/spool/internal/config"
	"github.com/Hopetree/spool/internal/credential"
	"github.com/Hopetree/spool/internal/envars"
	"github.com/Hopetree/spool/internal/exec"
	"github.com/Hopetree/spool/internal/flow"
	"github.com/Hopetree/spool/internal/host"
	"github.com/Hopetree/spool/internal/lockfile"
	"github.com/Hopetree/spool/internal/mcp"
	"github.com/Hopetree/spool/internal/notify"
	"github.com/Hopetree/spool/internal/runner"
	"github.com/Hopetree/spool/internal/schedule"
	"github.com/Hopetree/spool/internal/sshx"
	"github.com/Hopetree/spool/internal/store"
	"github.com/Hopetree/spool/internal/tool"
	"github.com/Hopetree/spool/internal/transfer"
	"github.com/Hopetree/spool/internal/web"
)

var version = "dev"

func main() {
	if err := run(); err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run() error {
	configPath := flag.String("config", "config.yaml", "path to config file")
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()
	if *showVersion {
		fmt.Println(version)
		return nil
	}

	cfg, err := config.Load(*configPath)
	if err != nil {
		return err
	}
	setupLogger(cfg.Logging.Level)
	syscall.Umask(0o077)

	for _, dir := range []string{cfg.DataDir, filepath.Join(cfg.DataDir, "logs"), filepath.Join(cfg.DataDir, "tmp")} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return fmt.Errorf("create dir %s: %w", dir, err)
		}
		if err := os.Chmod(dir, 0o700); err != nil {
			return fmt.Errorf("chmod dir %s: %w", dir, err)
		}
	}

	release, err := lockfile.Acquire(filepath.Join(cfg.DataDir, "spool.lock"))
	if err != nil {
		return err
	}
	defer release()

	st, err := store.Open(filepath.Join(cfg.DataDir, "spool.db"))
	if err != nil {
		return err
	}
	defer func() { _ = st.Close() }()
	if err := os.Chmod(filepath.Join(cfg.DataDir, "spool.db"), 0o600); err != nil {
		return fmt.Errorf("chmod database: %w", err)
	}
	if err := st.Migrate(); err != nil {
		return err
	}

	authSvc := auth.NewService(st.DB, time.Duration(cfg.Security.SessionTTLHours)*time.Hour)
	auditSvc := audit.NewService(st.DB)

	masterKey, err := credential.LoadOrCreateMasterKey(filepath.Join(cfg.DataDir, "master.key"))
	if err != nil {
		return err
	}
	cipher, err := credential.NewCipher(masterKey)
	if err != nil {
		return err
	}
	if err := credential.CheckMasterKey(context.Background(), st.DB, cipher); err != nil {
		return fmt.Errorf("master key check failed (was data_dir/master.key replaced or lost?): %w", err)
	}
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
	if err := engine.Start(context.Background()); err != nil {
		return err
	}
	defer engine.Stop()
	notifySvc := notify.NewService(st.DB, credSvc, cfg.Server.BaseURL)
	transferSvc := transfer.NewService(st.DB, credSvc, cfg.Security.HostKeyPolicy, transfer.Config{
		TempDir:          filepath.Join(cfg.DataDir, "tmp"),
		MaxUploadBytes:   int64(cfg.Transfer.MaxUploadMB) * 1024 * 1024,
		MaxDownloadBytes: int64(cfg.Transfer.MaxDownloadMB) * 1024 * 1024,
		Concurrency:      cfg.Transfer.Concurrency,
	})
	loc, err := cfg.Location()
	if err != nil {
		return err
	}
	cleanupCtx, stopCleanup := context.WithCancel(context.Background())
	defer stopCleanup()
	go engine.RunCleanupLoop(cleanupCtx, cfg.Execution.RetentionDays, loc)
	scheduleSvc := schedule.NewService(st.DB, toolSvc, flowSvc, credSvc, engine, notifySvc, loc)
	runnerSvc := runner.New(toolSvc, flowSvc, engine)
	mcpSvc := mcp.NewService(st.DB, authSvc, auditSvc, hostSvc, toolSvc, flowSvc, scheduleSvc,
		engine, runnerSvc, transferSvc, credSvc, envSvc, notifySvc, version, cfg.Server.BaseURL)
	engine.SetOnFinish(func(id string) { scheduleSvc.HandleExecutionFinished(context.Background(), id) })
	if err := scheduleSvc.Start(context.Background()); err != nil {
		return err
	}
	defer scheduleSvc.Stop()

	initialPassword, created, err := authSvc.BootstrapAdmin(context.Background())
	if err != nil {
		return err
	}
	if created {
		fmt.Printf("\n========================================\n Initial admin account: admin\n Initial password: %s\n Change it immediately after login.\n========================================\n\n", initialPassword)
	}

	router := api.NewRouter(api.Deps{
		Cfg:         cfg,
		Store:       st,
		Auth:        authSvc,
		Audit:       auditSvc,
		Credentials: credSvc,
		Envars:      envSvc,
		Hosts:       hostSvc,
		Tools:       toolSvc,
		Flows:       flowSvc,
		Engine:      engine,
		Schedules:   scheduleSvc,
		MCP:         mcpSvc,
		Notify:      notifySvc,
		Transfers:   transferSvc,
		Version:     version,
		StartedAt:   time.Now(),
		WebHandler:  web.Handler(),
	})

	srv := &http.Server{
		Addr:              cfg.Server.Listen,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		slog.Info("spool listening", "addr", cfg.Server.Listen, "version", version)
		var err error
		if cfg.Server.TLS.Cert != "" && cfg.Server.TLS.Key != "" {
			err = srv.ListenAndServeTLS(cfg.Server.TLS.Cert, cfg.Server.TLS.Key)
		} else {
			err = srv.ListenAndServe()
		}
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	select {
	case err := <-errCh:
		return fmt.Errorf("http server: %w", err)
	case <-ctx.Done():
		slog.Info("shutting down")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	return nil
}

func setupLogger(levelName string) {
	var level slog.Level
	switch levelName {
	case "debug":
		level = slog.LevelDebug
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	default:
		level = slog.LevelInfo
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: level})))
}

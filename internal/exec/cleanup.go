package exec

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"time"
)

const cleanupBatchSize = 500

// CleanupStats summarizes one retention cleanup pass.
type CleanupStats struct {
	Executions int
	LogFiles   int
	LogErrors  int
}

// CleanupExpired removes terminal executions created before retentionDays and
// their host/step, notification, idempotency and JSONL log data.
func (e *Engine) CleanupExpired(ctx context.Context, retentionDays int, now time.Time) (CleanupStats, error) {
	stats := CleanupStats{}
	if retentionDays <= 0 {
		return stats, fmt.Errorf("retention days must be > 0")
	}
	cutoff := now.AddDate(0, 0, -retentionDays).UnixMilli()
	for {
		ids, err := e.expiredExecutionIDs(ctx, cutoff)
		if err != nil {
			return stats, err
		}
		if len(ids) == 0 {
			return stats, nil
		}
		deleted, err := e.deleteExpiredBatch(ctx, ids)
		if err != nil {
			return stats, err
		}
		stats.Executions += len(deleted)
		for _, id := range deleted {
			err := os.Remove(e.LogPath(id))
			switch {
			case err == nil:
				stats.LogFiles++
			case os.IsNotExist(err):
			default:
				stats.LogErrors++
				slog.Warn("remove expired execution log failed", "execution_id", id, "err", err)
			}
		}
		if len(ids) < cleanupBatchSize {
			return stats, nil
		}
	}
}

func (e *Engine) expiredExecutionIDs(ctx context.Context, cutoff int64) ([]string, error) {
	ids := []string{}
	err := e.db.SelectContext(ctx, &ids, `SELECT id FROM executions
		WHERE created_at < ? AND status NOT IN ('queued', 'running')
		ORDER BY created_at LIMIT ?`, cutoff, cleanupBatchSize)
	if err != nil {
		return nil, fmt.Errorf("list expired executions: %w", err)
	}
	return ids, nil
}

func (e *Engine) deleteExpiredBatch(ctx context.Context, ids []string) ([]string, error) {
	tx, err := e.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin cleanup: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	deleted := make([]string, 0, len(ids))
	for _, id := range ids {
		res, err := tx.ExecContext(ctx, `DELETE FROM executions
			WHERE id = ? AND status NOT IN ('queued', 'running')`, id)
		if err != nil {
			return nil, fmt.Errorf("delete execution %s: %w", id, err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			continue
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM notify_deliveries WHERE execution_id = ?`, id); err != nil {
			return nil, fmt.Errorf("delete notifications for %s: %w", id, err)
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM mcp_idempotency WHERE execution_id = ?`, id); err != nil {
			return nil, fmt.Errorf("delete idempotency for %s: %w", id, err)
		}
		deleted = append(deleted, id)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit cleanup: %w", err)
	}
	return deleted, nil
}

// RunCleanupLoop runs retention cleanup immediately and then daily at 03:00
// in loc. The context stops the loop during shutdown.
func (e *Engine) RunCleanupLoop(ctx context.Context, retentionDays int, loc *time.Location) {
	if retentionDays <= 0 {
		slog.Error("execution cleanup disabled: retention_days must be > 0")
		return
	}
	if loc == nil {
		loc = time.Local
	}
	for {
		stats, err := e.CleanupExpired(ctx, retentionDays, time.Now())
		switch {
		case err != nil && ctx.Err() == nil:
			slog.Error("execution cleanup failed", "err", err)
		case stats.Executions > 0 || stats.LogErrors > 0:
			slog.Info("execution cleanup finished", "executions", stats.Executions,
				"log_files", stats.LogFiles, "log_errors", stats.LogErrors, "retention_days", retentionDays)
		}
		next := nextCleanupAt(time.Now().In(loc), 3)
		timer := time.NewTimer(time.Until(next))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func nextCleanupAt(now time.Time, hour int) time.Time {
	next := time.Date(now.Year(), now.Month(), now.Day(), hour, 0, 0, 0, now.Location())
	if !next.After(now) {
		next = next.AddDate(0, 0, 1)
	}
	return next
}

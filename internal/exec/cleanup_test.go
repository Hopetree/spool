package exec

import (
	"context"
	"os"
	"testing"
	"time"
)

func TestCleanupExpiredExecutions(t *testing.T) {
	fx := newEngineFixture(t, Config{}, &fakeRunnerWrapper{r: &fakeRunner{}})
	now := time.Now()
	old := "exec-old"
	recent := "exec-recent"
	queued := "exec-queued"
	running := "exec-running"
	insert := func(id, status string, created time.Time) {
		t.Helper()
		_, err := fx.store.DB.Exec(`INSERT INTO executions
			(id, kind, name_snapshot, status, created_by, created_at, finished_at)
			VALUES (?, 'tool', 'demo', ?, 'admin', ?, ?)`,
			id, status, created.UnixMilli(), created.UnixMilli())
		if err != nil {
			t.Fatal(err)
		}
	}
	insert(old, "success", now.AddDate(0, 0, -100))
	insert(recent, "success", now.AddDate(0, 0, -1))
	insert(queued, "queued", now.AddDate(0, 0, -100))
	insert(running, "running", now.AddDate(0, 0, -100))

	_, err := fx.store.DB.Exec(`INSERT INTO host_runs
		(id, execution_id, host_id, host_name_snapshot, status, started_at, finished_at)
		VALUES ('hr-old', ?, ?, 'h1', 'success', ?, ?)`,
		old, fx.hostID, now.AddDate(0, 0, -100).UnixMilli(), now.AddDate(0, 0, -100).UnixMilli())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fx.store.DB.Exec(`INSERT INTO step_runs
		(id, host_run_id, node_id, name_snapshot, status) VALUES ('sr-old', 'hr-old', 'n1', 'demo', 'success')`); err != nil {
		t.Fatal(err)
	}
	if _, err := fx.store.DB.Exec(`INSERT INTO notify_deliveries
		(id, execution_id, channel_id, status, created_at) VALUES ('nd-old', ?, 'ch', 'success', ?)`,
		old, now.UnixMilli()); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{old, recent} {
		if err := os.WriteFile(fx.engine.LogPath(id), []byte("{}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	stats, err := fx.engine.CleanupExpired(context.Background(), 90, now)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Executions != 1 || stats.LogFiles != 1 || stats.LogErrors != 0 {
		t.Fatalf("stats = %+v", stats)
	}
	for _, id := range []string{old, queued, running} {
		var n int
		if err := fx.store.DB.Get(&n, `SELECT count(*) FROM executions WHERE id = ?`, id); err != nil {
			t.Fatal(err)
		}
		want := 0
		if id != old {
			want = 1
		}
		if n != want {
			t.Fatalf("%s count = %d, want %d", id, n, want)
		}
	}
	var n int
	if err := fx.store.DB.Get(&n, `SELECT count(*) FROM host_runs WHERE id = 'hr-old'`); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatal("host run not cascaded")
	}
	if err := fx.store.DB.Get(&n, `SELECT count(*) FROM step_runs WHERE id = 'sr-old'`); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatal("step run not cascaded")
	}
	if err := fx.store.DB.Get(&n, `SELECT count(*) FROM notify_deliveries WHERE id = 'nd-old'`); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatal("notification delivery not cleaned")
	}
	if _, err := os.Stat(fx.engine.LogPath(old)); !os.IsNotExist(err) {
		t.Fatalf("old log file should be removed: %v", err)
	}
	if _, err := os.Stat(fx.engine.LogPath(recent)); err != nil {
		t.Fatalf("recent log file should remain: %v", err)
	}
}

func TestCleanupRejectsInvalidRetention(t *testing.T) {
	fx := newEngineFixture(t, Config{}, &fakeRunnerWrapper{r: &fakeRunner{}})
	if _, err := fx.engine.CleanupExpired(context.Background(), 0, time.Now()); err == nil {
		t.Fatal("expected error")
	}
}

func TestNextCleanupAt(t *testing.T) {
	loc := time.FixedZone("test", 8*3600)
	before := time.Date(2026, 12, 4, 2, 30, 0, 0, loc)
	if got := nextCleanupAt(before, 3); !got.Equal(time.Date(2026, 12, 4, 3, 0, 0, 0, loc)) {
		t.Fatalf("before 03:00 = %v", got)
	}
	after := time.Date(2026, 12, 4, 3, 30, 0, 0, loc)
	if got := nextCleanupAt(after, 3); !got.Equal(time.Date(2026, 12, 5, 3, 0, 0, 0, loc)) {
		t.Fatalf("after 03:00 = %v", got)
	}
}

package api

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/Hopetree/spool/internal/config"
	"github.com/Hopetree/spool/internal/store"
)

type overviewAssetCounts struct {
	Total   int `db:"total"`
	Enabled int `db:"enabled"`
}

func TestOverviewStats(t *testing.T) {
	e := newTestEnv(t)
	admin := adminCookie(t, e)
	cfg := config.Default()
	loc, err := cfg.Location()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().In(loc)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	first := today.AddDate(0, 0, -6)
	insert := func(id, status string, at time.Time) {
		if _, err := e.store.DB.Exec(`INSERT INTO executions (id, kind, status, name_snapshot, created_at)
			VALUES (?, 'flow', ?, 'overview', ?)`, id, status, at.UnixMilli()); err != nil {
			t.Fatal(err)
		}
	}
	insert(store.NewULID(), "success", first.Add(10*time.Hour))
	insert(store.NewULID(), "success", today.Add(9*time.Hour))
	insert(store.NewULID(), "success", today.Add(10*time.Hour))
	insert(store.NewULID(), "failed", today.Add(11*time.Hour))
	insert(store.NewULID(), "partial", today.Add(12*time.Hour))

	w := e.do(t, http.MethodGet, "/api/v1/overview", nil, admin)
	if w.Code != http.StatusOK {
		t.Fatalf("overview = %d %s", w.Code, w.Body.String())
	}
	var body struct {
		Assets struct {
			Hosts     struct{ Total, Enabled int } `json:"hosts"`
			Tools     struct{ Total, Enabled int } `json:"tools"`
			Flows     struct{ Total, Enabled int } `json:"flows"`
			Schedules struct{ Total, Enabled int } `json:"schedules"`
		} `json:"assets"`
		Trend struct {
			Timezone string `json:"timezone"`
			Total    int    `json:"total"`
			Success  int    `json:"success"`
			Failed   int    `json:"failed"`
			Other    int    `json:"other"`
			Days     []struct {
				Date    string `json:"date"`
				Success int    `json:"success"`
				Failed  int    `json:"failed"`
				Other   int    `json:"other"`
			} `json:"days"`
		} `json:"trend"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Trend.Timezone != "Asia/Shanghai" || len(body.Trend.Days) != 7 {
		t.Fatalf("trend = %+v", body.Trend)
	}
	if body.Trend.Total != 5 || body.Trend.Success != 3 || body.Trend.Failed != 1 || body.Trend.Other != 1 {
		t.Fatalf("trend totals = %+v", body.Trend)
	}
	if body.Trend.Days[0].Date != first.Format("2006-01-02") || body.Trend.Days[0].Success != 1 {
		t.Fatalf("first day = %+v", body.Trend.Days[0])
	}
	last := body.Trend.Days[6]
	if last.Date != today.Format("2006-01-02") || last.Success != 2 || last.Failed != 1 || last.Other != 1 {
		t.Fatalf("last day = %+v", last)
	}

	for name, want := range map[string]overviewAssetCounts{
		"hosts":     countTable(t, e, "hosts"),
		"tools":     countTable(t, e, "tools"),
		"flows":     countTable(t, e, "flows"),
		"schedules": countTable(t, e, "schedules"),
	} {
		got := map[string]overviewAssetCounts{
			"hosts": {
				Total: body.Assets.Hosts.Total, Enabled: body.Assets.Hosts.Enabled,
			},
			"tools": {
				Total: body.Assets.Tools.Total, Enabled: body.Assets.Tools.Enabled,
			},
			"flows": {
				Total: body.Assets.Flows.Total, Enabled: body.Assets.Flows.Enabled,
			},
			"schedules": {
				Total: body.Assets.Schedules.Total, Enabled: body.Assets.Schedules.Enabled,
			},
		}[name]
		if got != want {
			t.Fatalf("%s assets = %+v, want %+v", name, got, want)
		}
	}
}

func TestOverviewTrendIsNotTruncated(t *testing.T) {
	e := newTestEnv(t)
	admin := adminCookie(t, e)
	cfg := config.Default()
	loc, err := cfg.Location()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().In(loc)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	tx, err := e.store.DB.Begin()
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 150; i++ {
		if _, err := tx.Exec(`INSERT INTO executions (id, kind, status, name_snapshot, created_at)
			VALUES (?, 'tool', 'success', 'bulk', ?)`, store.NewULID(), today.Add(10*time.Hour).UnixMilli()+int64(i)); err != nil {
			_ = tx.Rollback()
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	w := e.do(t, http.MethodGet, "/api/v1/overview", nil, admin)
	if w.Code != http.StatusOK {
		t.Fatalf("overview = %d %s", w.Code, w.Body.String())
	}
	var body struct {
		Trend struct {
			Total int `json:"total"`
			Days  []struct {
				Success int `json:"success"`
			} `json:"days"`
		} `json:"trend"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Trend.Total != 150 || body.Trend.Days[6].Success != 150 {
		t.Fatalf("trend = %+v", body.Trend)
	}
}

func countTable(t *testing.T, e *testEnv, table string) overviewAssetCounts {
	t.Helper()
	var out overviewAssetCounts
	if err := e.store.DB.Get(&out, `SELECT count(*) AS total,
		COALESCE(SUM(CASE WHEN enabled = 1 THEN 1 ELSE 0 END), 0) AS enabled FROM `+table); err != nil {
		t.Fatal(err)
	}
	return out
}

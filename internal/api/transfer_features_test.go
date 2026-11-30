package api

import (
	"net/http"
	"strings"
	"testing"
)

func TestTransferHistoryFiltersApi(t *testing.T) {
	e := newTestEnv(t)
	admin := adminCookie(t, e)
	now := int64(1800000000000)
	rows := []struct {
		id, direction, name, status string
		createdAt                   int64
	}{
		{"tr-upload", "upload", "deploy.tar.gz", "success", now - 2000},
		{"tr-download", "download", "access.log", "failed", now - 1000},
	}
	for _, row := range rows {
		if _, err := e.store.DB.Exec(`INSERT INTO transfers
			(id, direction, file_name, size_bytes, target_total, status, created_by, created_at)
			VALUES (?, ?, ?, 100, 1, ?, 'admin', ?)`,
			row.id, row.direction, row.name, row.status, row.createdAt); err != nil {
			t.Fatal(err)
		}
	}
	targets := []struct{ id, transferID, host, path string }{
		{"trt-upload", "tr-upload", "web-01", "/opt/releases/deploy.tar.gz"},
		{"trt-download", "tr-download", "db-01", "/var/log/nginx/access.log"},
	}
	for _, target := range targets {
		if _, err := e.store.DB.Exec(`INSERT INTO transfer_targets
			(id, transfer_id, host_id, host_name_snapshot, remote_path, status, bytes_done, error)
			VALUES (?, ?, '', ?, ?, 'success', 100, '')`,
			target.id, target.transferID, target.host, target.path); err != nil {
			t.Fatal(err)
		}
	}

	cases := []struct {
		name  string
		query string
		want  string
		not   string
	}{
		{"path keyword", "keyword=nginx", "access.log", "deploy.tar.gz"},
		{"host keyword", "keyword=web-01", "deploy.tar.gz", "access.log"},
		{"direction", "direction=download", "access.log", "deploy.tar.gz"},
		{"status", "status=success", "deploy.tar.gz", "access.log"},
	}
	for _, tc := range cases {
		w := e.do(t, http.MethodGet, "/api/v1/transfers?"+tc.query, nil, admin)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), tc.want) || strings.Contains(w.Body.String(), tc.not) {
			t.Fatalf("%s: status=%d body=%s", tc.name, w.Code, w.Body.String())
		}
	}
	w := e.do(t, http.MethodGet, "/api/v1/transfers?page=1&page_size=1", nil, admin)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"total":2`) {
		t.Fatalf("pagination: status=%d body=%s", w.Code, w.Body.String())
	}
}

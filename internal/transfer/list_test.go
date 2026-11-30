package transfer

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/Hopetree/spool/internal/credential"
	"github.com/Hopetree/spool/internal/store"
)

func TestListFilters(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(); err != nil {
		t.Fatal(err)
	}
	cipher, err := credential.NewCipher(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	svc := NewService(st.DB, credential.NewService(st.DB, cipher), "tofu", Config{})

	now := int64(1_800_000_000_000)
	rows := []struct {
		id, direction, name, status, actor string
		createdAt                          int64
	}{
		{"t1", "upload", "deploy.tar.gz", "success", "alice", now - 3000},
		{"t2", "download", "access.log", "failed", "bob", now - 2000},
		{"t3", "upload", "app.conf", "running", "alice", now - 1000},
	}
	for _, row := range rows {
		_, err := st.DB.Exec(`INSERT INTO transfers
			(id, direction, file_name, size_bytes, target_total, status, created_by, created_at)
			VALUES (?, ?, ?, 100, 1, ?, ?, ?)`,
			row.id, row.direction, row.name, row.status, row.actor, row.createdAt)
		if err != nil {
			t.Fatal(err)
		}
	}
	targets := []struct{ id, transferID, host, path string }{
		{"tt1", "t1", "web-01", "/opt/releases/deploy.tar.gz"},
		{"tt2", "t2", "db-01", "/var/log/nginx/access.log"},
		{"tt3", "t3", "web-02", "/etc/app.conf"},
	}
	for _, target := range targets {
		_, err := st.DB.Exec(`INSERT INTO transfer_targets
			(id, transfer_id, host_id, host_name_snapshot, remote_path, status, bytes_done, error)
			VALUES (?, ?, '', ?, ?, 'success', 100, '')`,
			target.id, target.transferID, target.host, target.path)
		if err != nil {
			t.Fatal(err)
		}
	}

	ctx := context.Background()
	cases := []struct {
		name   string
		filter ListFilter
		total  int64
		first  string
	}{
		{"file keyword", ListFilter{Keyword: "deploy", Page: 1, PageSize: 10}, 1, "deploy.tar.gz"},
		{"path keyword", ListFilter{Keyword: "nginx", Page: 1, PageSize: 10}, 1, "access.log"},
		{"host keyword", ListFilter{Keyword: "web-01", Page: 1, PageSize: 10}, 1, "deploy.tar.gz"},
		{"direction", ListFilter{Direction: "download", Page: 1, PageSize: 10}, 1, "access.log"},
		{"status", ListFilter{Status: "running", Page: 1, PageSize: 10}, 1, "app.conf"},
		{"time range", ListFilter{From: now - 2500, To: now, Page: 1, PageSize: 10}, 2, "app.conf"},
		{"all", ListFilter{Page: 1, PageSize: 2}, 3, "app.conf"},
	}
	for _, tc := range cases {
		items, total, err := svc.List(ctx, tc.filter)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if total != tc.total || len(items) == 0 || items[0].FileName != tc.first {
			t.Fatalf("%s: total=%d items=%+v", tc.name, total, items)
		}
	}
}

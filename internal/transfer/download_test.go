package transfer

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/Hopetree/spool/internal/credential"
	"github.com/Hopetree/spool/internal/store"
)

func TestPrepareDownloadAndPreparedOwnership(t *testing.T) {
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
	svc := NewService(st.DB, credential.NewService(st.DB, cipher), "strict", Config{})
	ctx := context.Background()

	var ve *ValidationError
	if _, err := svc.PrepareDownload(ctx, "h1", "relative/path", "u1"); !errors.As(err, &ve) {
		t.Fatalf("relative path err = %v, want ValidationError", err)
	}
	if _, err := svc.OpenPreparedDownload(ctx, "missing", "u1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing transfer err = %v, want ErrNotFound", err)
	}

	if _, err := st.DB.Exec(`INSERT INTO transfers
		(id, direction, file_name, size_bytes, target_total, status, created_by, created_at)
		VALUES ('d1', 'download', 'big.bin', 1024, 1, 'queued', 'u1', 1)`); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.Exec(`INSERT INTO transfer_targets
		(id, transfer_id, host_id, host_name_snapshot, remote_path, status)
		VALUES ('dt1', 'd1', 'missing-host', 'missing', '/tmp/big.bin', 'queued')`); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.OpenPreparedDownload(ctx, "d1", "other-user"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("other user err = %v, want ErrNotFound", err)
	}
	if _, err := svc.OpenPreparedDownload(ctx, "d1", "u1"); err == nil {
		t.Fatal("expected open failure for missing host")
	}
	var status string
	if err := st.DB.Get(&status, `SELECT status FROM transfers WHERE id = 'd1'`); err != nil {
		t.Fatal(err)
	}
	if status != "failed" {
		t.Fatalf("transfer status = %q, want failed", status)
	}
	if err := st.DB.Get(&status, `SELECT status FROM transfer_targets WHERE id = 'dt1'`); err != nil {
		t.Fatal(err)
	}
	if status != "failed" {
		t.Fatalf("target status = %q, want failed", status)
	}
}

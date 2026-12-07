package tool

import (
	"bytes"
	"context"
	"testing"

	"github.com/Hopetree/spool/internal/store"
)

func TestManualVersionNumber(t *testing.T) {
	svc, _ := newTestToolService(t)
	ctx := context.Background()
	created, err := svc.Create(ctx, baseToolInput(), "admin")
	if err != nil {
		t.Fatal(err)
	}
	in := baseToolInput()
	in.Content = "echo v5"
	in.VersionNo = 5
	updated, err := svc.Update(ctx, created.ID, in, "admin")
	if err != nil {
		t.Fatal(err)
	}
	if updated.VersionNo != 5 {
		t.Fatalf("version = %d, want 5", updated.VersionNo)
	}
	in.Content = "echo v3"
	in.VersionNo = 3
	if _, err := svc.Update(ctx, created.ID, in, "admin"); err == nil {
		t.Fatal("lower manual version should fail")
	}
	in.Content = "echo v6"
	in.VersionNo = 0
	updated, err = svc.Update(ctx, created.ID, in, "admin")
	if err != nil || updated.VersionNo != 6 {
		t.Fatalf("auto version = %+v err=%v", updated, err)
	}
}

func TestImportCreatesAndUpdates(t *testing.T) {
	svc, _ := newTestToolService(t)
	ctx := context.Background()
	created, err := svc.Create(ctx, baseToolInput(), "admin")
	if err != nil {
		t.Fatal(err)
	}
	data, _, err := BuildPackage(*created, nil, "test")
	if err != nil {
		t.Fatal(err)
	}
	pkg, err := ParsePackage(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Delete(ctx, created.ID); err != nil {
		t.Fatal(err)
	}
	preview, err := svc.PreviewImport(ctx, pkg, nil, nil)
	if err != nil || preview.Action != "create" || len(preview.Conflicts) != 0 {
		t.Fatalf("preview = %+v err=%v", preview, err)
	}
	imported, wasCreated, err := svc.Import(ctx, pkg, nil, "admin")
	if err != nil {
		t.Fatal(err)
	}
	if !wasCreated || imported.ID != pkg.ToolID || imported.VersionNo != 1 || imported.Name != created.Name {
		t.Fatalf("imported = %+v created=%v", imported, wasCreated)
	}

	// Importing the same version into the now-existing tool conflicts.
	preview, err = svc.PreviewImport(ctx, pkg, nil, nil)
	if err != nil || preview.Action != "update" || len(preview.Conflicts) == 0 {
		t.Fatalf("same-version preview = %+v err=%v", preview, err)
	}
	if _, _, err := svc.Import(ctx, pkg, nil, "admin"); err == nil {
		t.Fatal("same-version import should fail")
	}

	// A higher manual version creates a new current version.
	current, err := svc.Get(ctx, pkg.ToolID)
	if err != nil {
		t.Fatal(err)
	}
	next := *current
	next.VersionNo = 5
	next.Version.VersionNo = 5
	next.Version.Content = "echo imported v5"
	next.Version.ContentHash = HashContent(next.Version.Content)
	data, _, err = BuildPackage(next, nil, "test")
	if err != nil {
		t.Fatal(err)
	}
	pkg5, err := ParsePackage(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	updated, wasCreated, err := svc.Import(ctx, pkg5, nil, "admin")
	if err != nil || wasCreated || updated.VersionNo != 5 || updated.Version.Content != "echo imported v5" {
		t.Fatalf("update import = %+v created=%v err=%v", updated, wasCreated, err)
	}
}

func TestImportNameConflict(t *testing.T) {
	svc, _ := newTestToolService(t)
	ctx := context.Background()
	if _, err := svc.Create(ctx, baseToolInput(), "admin"); err != nil {
		t.Fatal(err)
	}
	pkg := &Package{
		ToolID: store.NewULID(), Name: baseToolInput().Name, Enabled: true, VersionNo: 1,
		Type: "shell", Interpreter: "/bin/bash", Content: "echo x",
		TimeoutSec: 30, ContentHash: HashContent("echo x"), Params: []Param{},
	}
	preview, err := svc.PreviewImport(ctx, pkg, nil, nil)
	if err != nil || len(preview.Conflicts) == 0 {
		t.Fatalf("preview = %+v err=%v", preview, err)
	}
	if _, _, err := svc.Import(ctx, pkg, nil, "admin"); err == nil {
		t.Fatal("name conflict should fail")
	}
}

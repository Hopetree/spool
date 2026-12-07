package tool

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"strings"
	"testing"

	"github.com/Hopetree/spool/internal/store"
)

func sampleDetail(name string) Detail {
	content := "echo hello"
	id := store.NewULID()
	return Detail{
		Tool: Tool{
			ID: id, Name: name, Category: "运维/巡检", Description: "demo",
			Enabled: true, VersionNo: 3,
			HostParam: HostParam{DefaultHostIDs: []string{"host-1"}},
		},
		Version: Version{
			ID: "version-1", ToolID: id, VersionNo: 3, Type: "shell", Interpreter: "/bin/bash",
			Content: content, Params: []Param{{Name: "ENV", Type: "string", Default: "prod"}},
			TimeoutSec: 60, ChangeNote: "demo note", ContentHash: HashContent(content),
		},
	}
}

func TestPackageRoundTrip(t *testing.T) {
	detail := sampleDetail("数据同步")
	data, filename, err := BuildPackage(detail, map[string]string{"host-1": "demo-1"}, "1.4.1")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(filename, "-v3.tar.gz") {
		t.Fatalf("filename = %q", filename)
	}
	pkg, err := ParsePackage(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if pkg.ToolID != detail.ID || pkg.Name != detail.Name || pkg.VersionNo != 3 ||
		pkg.Type != "shell" || pkg.Content != detail.Version.Content ||
		len(pkg.Params) != 1 || pkg.DefaultHosts[0].Name != "demo-1" {
		t.Fatalf("package = %+v", pkg)
	}
}

func buildTestArchive(t *testing.T, meta packageMetadata, files map[string]string) []byte {
	t.Helper()
	metadata, err := json.Marshal(meta)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	write := func(name string, data []byte) {
		if err := writeTarEntry(tw, name, data); err != nil {
			t.Fatal(err)
		}
	}
	write("tool.json", metadata)
	for name, data := range files {
		write(name, []byte(data))
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func validMetadata(t *testing.T, content string) packageMetadata {
	t.Helper()
	var meta packageMetadata
	meta.Format = PackageFormat
	meta.FormatVersion = PackageFormatVersion
	meta.Tool.ID = store.NewULID()
	meta.Tool.Name = "demo"
	meta.Tool.Enabled = true
	meta.Version.VersionNo = 1
	meta.Version.Type = "shell"
	meta.Version.ScriptFile = "script.sh"
	meta.Version.ContentHash = HashContent(content)
	return meta
}

func TestPackageRejectsHashMismatch(t *testing.T) {
	meta := validMetadata(t, "echo good")
	meta.Version.ContentHash = HashContent("echo other")
	data := buildTestArchive(t, meta, map[string]string{"script.sh": "echo good"})
	if _, err := ParsePackage(bytes.NewReader(data)); err == nil {
		t.Fatal("hash mismatch should fail")
	}
}

func TestPackageRejectsUnknownFiles(t *testing.T) {
	meta := validMetadata(t, "echo good")
	data := buildTestArchive(t, meta, map[string]string{
		"script.sh": "echo good",
		"extra.txt": "nope",
	})
	if _, err := ParsePackage(bytes.NewReader(data)); err == nil {
		t.Fatal("unknown file should fail")
	}
}

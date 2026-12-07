package api

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Hopetree/spool/internal/tool"
)

func uploadToolPackage(t *testing.T, e *testEnv, path string, cookie *http.Cookie, data []byte) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	part, err := writer.CreateFormFile("file", "tool.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, path, &buf)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.AddCookie(cookie)
	w := httptest.NewRecorder()
	e.router.ServeHTTP(w, req)
	return w
}

func TestToolPackageExportImportApi(t *testing.T) {
	e := newTestEnv(t)
	admin := adminCookie(t, e)
	created := createTestTool(t, e, admin, nil)
	toolID := created["id"].(string)

	w := e.do(t, http.MethodGet, "/api/v1/tools/"+toolID+"/export", nil, admin)
	if w.Code != http.StatusOK {
		t.Fatalf("export status = %d, body = %s", w.Code, w.Body.String())
	}
	packageData := append([]byte(nil), w.Body.Bytes()...)
	pkg, err := tool.ParsePackage(bytes.NewReader(packageData))
	if err != nil {
		t.Fatalf("parse exported package: %v", err)
	}
	if pkg.ToolID != toolID || pkg.Name != created["name"].(string) || pkg.VersionNo != 1 {
		t.Fatalf("exported package = %+v", pkg)
	}
	if n := e.auditCount(t, "tool.export"); n != 1 {
		t.Fatalf("tool.export audit = %d", n)
	}

	if w := e.do(t, http.MethodDelete, "/api/v1/tools/"+toolID, nil, admin); w.Code != http.StatusNoContent {
		t.Fatalf("delete tool status = %d", w.Code)
	}

	w = uploadToolPackage(t, e, "/api/v1/tools/import/preview", admin, packageData)
	if w.Code != http.StatusOK {
		t.Fatalf("preview status = %d, body = %s", w.Code, w.Body.String())
	}
	var preview struct {
		Action    string   `json:"action"`
		ToolID    string   `json:"tool_id"`
		Conflicts []string `json:"conflicts"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &preview); err != nil {
		t.Fatal(err)
	}
	if preview.Action != "create" || preview.ToolID != toolID || len(preview.Conflicts) != 0 {
		t.Fatalf("preview = %+v", preview)
	}

	w = uploadToolPackage(t, e, "/api/v1/tools/import", admin, packageData)
	if w.Code != http.StatusOK {
		t.Fatalf("import status = %d, body = %s", w.Code, w.Body.String())
	}
	var result struct {
		Action  string `json:"action"`
		ToolID  string `json:"tool_id"`
		Version int    `json:"version_no"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Action != "created" || result.ToolID != toolID || result.Version != 1 {
		t.Fatalf("import result = %+v", result)
	}
	if n := e.auditCount(t, "tool.import"); n != 1 {
		t.Fatalf("tool.import audit = %d", n)
	}

	// Re-importing the same package into the now-existing tool conflicts.
	w = uploadToolPackage(t, e, "/api/v1/tools/import/preview", admin, packageData)
	if w.Code != http.StatusOK {
		t.Fatalf("second preview status = %d", w.Code)
	}
	preview.Conflicts = nil
	if err := json.Unmarshal(w.Body.Bytes(), &preview); err != nil {
		t.Fatal(err)
	}
	if preview.Action != "update" || len(preview.Conflicts) == 0 {
		t.Fatalf("second preview = %+v", preview)
	}
}

package api

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestAuditListFilters(t *testing.T) {
	e := newTestEnv(t)
	cookie := adminCookie(t, e)

	rows := []struct {
		id, action, resourceType, resourceName, summary, ip string
		ts                                                  int64
	}{
		{"a1", "host.create", "host", "web-1", `{"address":"10.0.0.1"}`, "10.0.0.1", 1000},
		{"a2", "tool.update", "tool", "deploy", `{}`, "10.0.0.2", 2000},
	}
	for _, row := range rows {
		if _, err := e.store.DB.Exec(`INSERT INTO audit_logs
			(id, ts, user_id, username_snapshot, action, resource_type, resource_id, resource_name, summary_json, ip, user_agent)
			VALUES (?, ?, 'u1', 'admin', ?, ?, '', ?, ?, ?, '')`,
			row.id, row.ts, row.action, row.resourceType, row.resourceName, row.summary, row.ip); err != nil {
			t.Fatal(err)
		}
	}

	cases := []struct {
		query string
		want  int64
	}{
		{"resource_type=host", 1},
		{"keyword=deploy", 1},
		{"keyword=10.0.0.1", 1},
		{"resource_type=tool&keyword=web", 0},
		{"from=1500&to=2500", 1},
	}
	for _, tc := range cases {
		w := e.do(t, http.MethodGet, "/api/v1/audit?"+tc.query, nil, cookie)
		if w.Code != http.StatusOK {
			t.Fatalf("%s: status=%d body=%s", tc.query, w.Code, w.Body.String())
		}
		var resp struct {
			Items []map[string]any `json:"items"`
			Total int64            `json:"total"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("%s: %v", tc.query, err)
		}
		if resp.Total != tc.want || int64(len(resp.Items)) != tc.want {
			t.Fatalf("%s: total=%d items=%d, want %d", tc.query, resp.Total, len(resp.Items), tc.want)
		}
	}
}

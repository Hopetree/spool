package schedule

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/Hopetree/spool/internal/credential"
	"github.com/Hopetree/spool/internal/flow"
	"github.com/Hopetree/spool/internal/store"
	"github.com/Hopetree/spool/internal/tool"
)

type fixture struct {
	svc    *Service
	tools  *tool.Service
	flows  *flow.Service
	store  *store.Store
	hostID string
	toolID string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(); err != nil {
		t.Fatal(err)
	}
	cipher, _ := credential.NewCipher(make([]byte, 32))
	creds := credential.NewService(st.DB, cipher)
	tools := tool.NewService(st.DB)
	flows := flow.NewService(st.DB, tools)
	svc := NewService(st.DB, tools, flows, creds, nil, nil, time.UTC)

	cred, err := creds.Create(context.Background(), credential.Input{
		Name: "c", AuthType: "password", Username: "root", Secret: "pw",
	}, "admin")
	if err != nil {
		t.Fatal(err)
	}
	hostID := store.NewULID()
	_, err = st.DB.Exec(`INSERT INTO hosts (id, name, address, port, credential_id, enabled, created_at, updated_at)
		VALUES (?, 'h1', '127.0.0.1', 22, ?, 1, 1, 1)`, hostID, cred.ID)
	if err != nil {
		t.Fatal(err)
	}
	detail, err := tools.Create(context.Background(), tool.Input{
		Name: "t1", Type: "shell", Content: "echo hi", TimeoutSec: 30,
		HostParam: tool.HostParam{DefaultHostIDs: []string{hostID}},
		Params: []tool.Param{
			{Name: "ENV", Type: "string", Default: "prod"},
			{Name: "TOKEN", Type: "string", Sensitive: true},
		},
	}, "admin")
	if err != nil {
		t.Fatal(err)
	}
	return &fixture{svc: svc, tools: tools, flows: flows, store: st, hostID: hostID, toolID: detail.ID}
}

func baseInput(f *fixture) Input {
	return Input{
		Name: "nightly", TargetKind: "tool", TargetRefID: f.toolID,
		Params: map[string]string{"TOKEN": "s3cr3t"}, HostIDs: []string{f.hostID},
		CronExpr: "0 0 1 1 *", ConcurrencyPolicy: "skip", NotifyEvents: "failure", Enabled: true,
	}
}

func TestNotifyRecipientsValidation(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	channelID, userID := store.NewULID(), store.NewULID()
	now := time.Now().UnixMilli()
	if _, err := f.store.DB.Exec(`INSERT INTO notify_channels
		(id, name, type, config_json, enabled, created_at, updated_at)
		VALUES (?, 'mail', 'email', '{}', 1, ?, ?)`, channelID, now, now); err != nil {
		t.Fatal(err)
	}
	if _, err := f.store.DB.Exec(`INSERT INTO users
		(id, username, display_name, email, password_hash, role, enabled, must_change_password, created_at, updated_at)
		VALUES (?, 'rcpt', 'Rcpt', 'rcpt@example.com', 'x', 'operator', 1, 0, ?, ?)`, userID, now, now); err != nil {
		t.Fatal(err)
	}

	in := baseInput(f)
	in.NotifyChannelIDs = []string{channelID}
	if _, err := f.svc.Create(ctx, in, "admin"); err == nil {
		t.Fatal("channel without recipients should fail")
	}

	in.NotifyUserIDs = []string{userID}
	created, err := f.svc.Create(ctx, in, "admin")
	if err != nil {
		t.Fatal(err)
	}
	if len(created.NotifyUserIDs) != 1 || created.NotifyUserIDs[0] != userID {
		t.Fatalf("notify users = %v", created.NotifyUserIDs)
	}

	in.Name = "bad-recipient"
	in.NotifyUserIDs = []string{"missing"}
	if _, err := f.svc.Create(ctx, in, "admin"); err == nil {
		t.Fatal("unknown recipient should fail")
	}
}

func TestCreateGetUpdateAndSensitive(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	created, err := f.svc.Create(ctx, baseInput(f), "admin")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if created.TargetName != "t1" || created.CronExpr != "0 0 1 1 *" {
		t.Fatalf("created = %+v", created)
	}
	if _, ok := created.Params["TOKEN"]; ok {
		t.Fatalf("sensitive param leaked: %v", created.Params)
	}
	if created.Params["ENV"] != "prod" {
		t.Fatalf("params = %v", created.Params)
	}
	if created.NextRunAt == nil {
		t.Fatal("next_run_at should be set")
	}
	secret, err := f.svc.decryptSensitive(created)
	if err != nil || secret["TOKEN"] != "s3cr3t" {
		t.Fatalf("secret = %v err=%v", secret, err)
	}

	in := baseInput(f)
	in.Name = "nightly-v2"
	in.Params = map[string]string{"TOKEN": ""} // keep existing secret
	updated, err := f.svc.Update(ctx, created.ID, in)
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if updated.Name != "nightly-v2" {
		t.Fatalf("name = %q", updated.Name)
	}
	secret, _ = f.svc.decryptSensitive(updated)
	if secret["TOKEN"] != "s3cr3t" {
		t.Fatalf("secret lost on update: %v", secret)
	}

	times, err := f.svc.Preview(in.CronExpr, 3)
	if err != nil || len(times) != 3 {
		t.Fatalf("preview = %v err=%v", times, err)
	}
	list, total, err := f.svc.List(ctx, ListFilter{Page: 1, PageSize: 10})
	if err != nil || total != 1 || len(list) != 1 {
		t.Fatalf("list: %v total=%d", err, total)
	}
	if err := f.svc.Delete(ctx, created.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Get(ctx, created.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("get deleted = %v", err)
	}
}

func TestValidation(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	disabled, _ := f.tools.Create(ctx, tool.Input{Name: "off", Type: "shell", Content: "true"}, "admin")
	_ = f.tools.SetEnabled(ctx, disabled.ID, false)

	cases := map[string]func(*Input){
		"empty name":     func(in *Input) { in.Name = "" },
		"bad kind":       func(in *Input) { in.TargetKind = "x" },
		"missing target": func(in *Input) { in.TargetRefID = "nope" },
		"disabled tool":  func(in *Input) { in.TargetRefID = disabled.ID },
		"bad cron":       func(in *Input) { in.CronExpr = "not a cron" },
		"no hosts":       func(in *Input) { in.HostIDs = nil },
		"missing host":   func(in *Input) { in.HostIDs = []string{"nope"} },
		"bad policy":     func(in *Input) { in.ConcurrencyPolicy = "parallel" },
		"bad events":     func(in *Input) { in.NotifyEvents = "sometimes" },
		"missing channel": func(in *Input) {
			in.NotifyChannelIDs = []string{"nope"}
			in.NotifyEvents = "always"
		},
	}
	for name, mutate := range cases {
		in := baseInput(f)
		in.Name = "case-" + name
		mutate(&in)
		if _, err := f.svc.Create(ctx, in, "admin"); err == nil {
			t.Fatalf("%s: expected error", name)
		}
	}
}

func TestListFiltersAndTargetRefs(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	flow, err := f.flows.Create(ctx, flow.Input{
		Name: "flow-target", MaxDurationSec: 600,
		Nodes: []flow.NodeInput{
			{ID: "start", Type: "start", Name: "开始"},
			{ID: "n1", Type: "tool", Name: "run", ToolID: f.toolID},
		},
		Edges: []flow.EdgeInput{{From: "start", To: "n1", Condition: flow.CondAlways}},
	}, "admin")
	if err != nil {
		t.Fatal(err)
	}
	toolIn := baseInput(f)
	toolIn.Name = "tool-schedule"
	if _, err := f.svc.Create(ctx, toolIn, "admin"); err != nil {
		t.Fatal(err)
	}
	flowIn := baseInput(f)
	flowIn.Name = "flow-schedule"
	flowIn.TargetKind = "flow"
	flowIn.TargetRefID = flow.ID
	flowIn.Params = nil
	if _, err := f.svc.Create(ctx, flowIn, "admin"); err != nil {
		t.Fatal(err)
	}

	refs, err := f.svc.TargetRefs(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(refs) != 2 {
		t.Fatalf("refs = %+v", refs)
	}

	items, total, err := f.svc.List(ctx, ListFilter{TargetKind: "flow", Page: 1, PageSize: 10})
	if err != nil || total != 1 || len(items) != 1 || items[0].TargetName != "flow-target" {
		t.Fatalf("kind list = %+v total=%d err=%v", items, total, err)
	}
	items, total, err = f.svc.List(ctx, ListFilter{TargetName: "t1", Page: 1, PageSize: 10})
	if err != nil || total != 1 || len(items) != 1 || items[0].Name != "tool-schedule" {
		t.Fatalf("name list = %+v total=%d err=%v", items, total, err)
	}
}

func TestCategoryValidationListAndCounts(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	first := baseInput(f)
	first.Name = "category-deploy"
	first.Category = " 运维 / 发布 / 日常 "
	created, err := f.svc.Create(ctx, first, "admin")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if created.Category != "运维/发布/日常" {
		t.Fatalf("category = %q", created.Category)
	}
	second := baseInput(f)
	second.Name = "category-monitor"
	second.Category = "运维/监控"
	if _, err := f.svc.Create(ctx, second, "admin"); err != nil {
		t.Fatal(err)
	}
	uncategorized := baseInput(f)
	uncategorized.Name = "category-default"
	if _, err := f.svc.Create(ctx, uncategorized, "admin"); err != nil {
		t.Fatal(err)
	}

	categories, err := f.svc.Categories(ctx)
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for _, category := range categories {
		counts[category.Path] = category.Count
	}
	if counts[""] != 1 || counts["运维/发布/日常"] != 1 || counts["运维/监控"] != 1 {
		t.Fatalf("counts = %v", counts)
	}

	items, total, err := f.svc.List(ctx, ListFilter{Category: "运维", Page: 1, PageSize: 10})
	if err != nil || total != 2 || len(items) != 2 {
		t.Fatalf("prefix list: total=%d items=%v err=%v", total, items, err)
	}
	items, total, err = f.svc.List(ctx, ListFilter{Uncategorized: true, Page: 1, PageSize: 10})
	if err != nil || total != 1 || len(items) != 1 || items[0].Name != "category-default" {
		t.Fatalf("uncategorized list: total=%d items=%v err=%v", total, items, err)
	}

	bad := "a//b"
	invalidInput := baseInput(f)
	invalidInput.Name = "bad-category"
	invalidInput.Category = bad
	if _, err := f.svc.Create(ctx, invalidInput, "admin"); err == nil {
		t.Fatalf("category %q should be rejected", bad)
	}
}

func TestFlowScheduleHostParams(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	flowInput := func(mapping map[string]flow.Mapping) flow.Input {
		return flow.Input{
			Name: "host-params", MaxDurationSec: 600,
			Nodes: []flow.NodeInput{
				{ID: "start", Type: "start", Name: "开始"},
				{ID: "n1", Type: "tool", Name: "run", ToolID: f.toolID, Mapping: mapping},
			},
			Edges: []flow.EdgeInput{{From: "start", To: "n1", Condition: flow.CondAlways}},
		}
	}
	// The tool host default satisfies the required host parameter.
	configured, err := f.flows.Create(ctx, flowInput(nil), "admin")
	if err != nil {
		t.Fatal(err)
	}
	in := baseInput(f)
	in.Name = "flow-configured"
	in.TargetKind = "flow"
	in.TargetRefID = configured.ID
	in.Params = nil
	in.HostIDs = nil
	if _, err := f.svc.Create(ctx, in, "admin"); err != nil {
		t.Fatalf("flow with tool host default should allow empty default hosts: %v", err)
	}

	// A runtime host parameter is stored as a normal schedule parameter.
	runtimeInput := flowInput(map[string]flow.Mapping{
		"SPOOL_HOST": {Source: "input", InputName: "flow_hosts", InputLabel: "执行主机"},
	})
	runtimeInput.Name = "host-runtime-params"
	runtimeFlow, err := f.flows.Create(ctx, runtimeInput, "admin")
	if err != nil {
		t.Fatalf("create runtime host flow: %v", err)
	}
	in = baseInput(f)
	in.Name = "flow-runtime-hosts"
	in.TargetKind = "flow"
	in.TargetRefID = runtimeFlow.ID
	in.HostIDs = nil
	in.Params = nil
	if _, err := f.svc.Create(ctx, in, "admin"); err == nil {
		t.Fatal("expected missing host parameter to fail")
	}
	in.Params = map[string]string{"flow_hosts": fmt.Sprintf(`["%s"]`, f.hostID)}
	created, err := f.svc.Create(ctx, in, "admin")
	if err != nil {
		t.Fatalf("create flow schedule with host parameter: %v", err)
	}
	if created.Params["flow_hosts"] != in.Params["flow_hosts"] {
		t.Fatalf("params = %+v", created.Params)
	}

	in = baseInput(f)
	in.Name = "tool-no-host"
	in.HostIDs = nil
	if _, err := f.svc.Create(ctx, in, "admin"); err == nil {
		t.Fatal("tool schedule without hosts should fail")
	}
}

func TestFlowScheduleRejectsRemovedParameters(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	flowInput := func(mapping map[string]flow.Mapping) flow.Input {
		return flow.Input{
			Name: "flow-params", MaxDurationSec: 600,
			Nodes: []flow.NodeInput{
				{ID: "start", Type: "start", Name: "开始"},
				{ID: "n1", Type: "tool", Name: "run", ToolID: f.toolID, Mapping: mapping},
			},
			Edges: []flow.EdgeInput{{From: "start", To: "n1", Condition: flow.CondAlways}},
		}
	}
	d, err := f.flows.Create(ctx, flowInput(map[string]flow.Mapping{
		"ENV": {Source: "input", InputName: "ENV", InputLabel: "环境"},
	}), "admin")
	if err != nil {
		t.Fatal(err)
	}
	in := baseInput(f)
	in.Name = "flow-param-schedule"
	in.TargetKind = "flow"
	in.TargetRefID = d.ID
	in.Params = map[string]string{"ENV": "prod"}
	created, err := f.svc.Create(ctx, in, "admin")
	if err != nil {
		t.Fatal(err)
	}

	// Remove the only input from the flow.
	if _, err := f.flows.Update(ctx, d.ID, flowInput(nil)); err != nil {
		t.Fatal(err)
	}
	in.Params = map[string]string{"ENV": "stale"}
	if _, err := f.svc.Update(ctx, created.ID, in); err == nil {
		t.Fatal("expected removed flow parameter to be rejected")
	}
	in.Params = nil
	updated, err := f.svc.Update(ctx, created.ID, in)
	if err != nil {
		t.Fatalf("update schedule without removed parameter: %v", err)
	}
	if len(updated.Params) != 0 {
		t.Fatalf("params = %v", updated.Params)
	}
}

func TestSkipPolicyRecordsSkippedExecution(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	created, err := f.svc.Create(ctx, baseInput(f), "admin")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UnixMilli()
	_, err = f.store.DB.Exec(`INSERT INTO executions (id, kind, source, ref_id, schedule_id, name_snapshot, plan_json, host_total, status, created_at)
		VALUES ('running-1', 'tool', 'schedule', ?, ?, 't1', '{}', 1, 'running', ?)`, f.toolID, created.ID, now)
	if err != nil {
		t.Fatal(err)
	}
	f.svc.fire(created.ID)
	var skipped int
	if err := f.store.DB.Get(&skipped, `SELECT count(*) FROM executions WHERE schedule_id = ? AND status = 'skipped'`, created.ID); err != nil {
		t.Fatal(err)
	}
	if skipped != 1 {
		t.Fatalf("skipped executions = %d", skipped)
	}
}

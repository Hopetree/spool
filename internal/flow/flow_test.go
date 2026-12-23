package flow

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Hopetree/spool/internal/store"
	"github.com/Hopetree/spool/internal/tool"
)

func newFlowFixture(t *testing.T) (*Service, *tool.Service, *store.Store) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(); err != nil {
		t.Fatal(err)
	}
	tools := tool.NewService(st.DB)
	return NewService(st.DB, tools), tools, st
}

func createTool(t *testing.T, tools *tool.Service, name string, params []tool.Param) *tool.Detail {
	t.Helper()
	d, err := tools.Create(context.Background(), tool.Input{
		Name: name, Type: "shell", Interpreter: "/bin/bash", Content: "echo " + name,
		HostParam: tool.HostParam{DefaultHostIDs: []string{"h1"}},
		Params:    params, TimeoutSec: 30,
	}, "admin")
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func baseFlowInput(toolA, toolB string) Input {
	return Input{
		Name: "deploy", Description: "deploy flow", MaxDurationSec: 600,
		Nodes: []NodeInput{
			{ID: "start", Type: "start", Name: "开始"},
			{
				ID: "n1", Type: "tool", Name: "deploy", ToolID: toolA,
				Mapping: map[string]Mapping{
					"SPOOL_HOST": {Source: "literal", Value: `["h1","h2"]`},
					"ENV":        {Source: "input", InputName: "ENV", InputLabel: "环境"},
					"TOKEN":      {Source: "input", InputName: "SECRET", InputLabel: "令牌"},
				},
				TimeoutSec: 60, RetryCount: 1, RetryDelaySec: 2, X: 260, Y: 40,
			},
			{ID: "n2", Type: "tool", Name: "cleanup", ToolID: toolB, Mapping: map[string]Mapping{
				"SPOOL_HOST": {Source: "literal", Value: `["h2"]`},
			}, X: 520, Y: 40},
		},
		Edges: []EdgeInput{
			{From: "start", To: "n1", Condition: CondAlways},
			{From: "n1", To: "n2", Condition: CondAlways},
		},
	}
}

func TestFlowDescriptionLimitUsesUnicodeCharacters(t *testing.T) {
	svc, tools, _ := newFlowFixture(t)
	ctx := context.Background()
	a := createTool(t, tools, "t1", []tool.Param{
		{Name: "ENV", Type: "string", Default: "prod"},
		{Name: "SECRET", Type: "string", Sensitive: true},
		{Name: "TOKEN", Type: "string", Sensitive: true},
	})
	in := baseFlowInput(a.ID, "")
	in.Nodes = in.Nodes[:2]
	in.Edges = in.Edges[:1]
	in.Description = strings.Repeat("中", 500)
	if _, err := svc.Create(ctx, in, "admin"); err != nil {
		t.Fatalf("500 Chinese characters should be accepted: %v", err)
	}
	in.Name = "deploy-too-long"
	in.Description = strings.Repeat("中", 501)
	if _, err := svc.Create(ctx, in, "admin"); err == nil || !strings.Contains(err.Error(), "500 个字符") {
		t.Fatalf("501 Chinese characters should fail with character limit, got %v", err)
	}
}

func TestCreateGetUpdateCopyDelete(t *testing.T) {
	svc, tools, _ := newFlowFixture(t)
	ctx := context.Background()
	a := createTool(t, tools, "t1", []tool.Param{
		{Name: "ENV", Type: "string", Default: "prod"},
		{Name: "TOKEN", Type: "string", Sensitive: true},
	})
	b := createTool(t, tools, "t2", nil)

	created, err := svc.Create(ctx, baseFlowInput(a.ID, b.ID), "admin")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if created.NodeCount != 2 || created.EdgeCount != 2 || len(created.Nodes) != 3 || len(created.Edges) != 2 {
		t.Fatalf("created = %+v", created)
	}
	if created.Nodes[0].Type != NodeStart || created.Nodes[0].ID != "start" {
		t.Fatalf("start node = %+v", created.Nodes[0])
	}
	list, total, err := svc.List(ctx, ListFilter{Page: 1, PageSize: 10})
	if err != nil || total != 1 || len(list) != 1 || list[0].NodeCount != 2 {
		t.Fatalf("list: %v total=%d", err, total)
	}

	in := baseFlowInput(a.ID, b.ID)
	in.Name = "deploy-v2"
	in.Edges[1].Condition = CondFailure
	in.Nodes = append(in.Nodes, NodeInput{ID: "n3", Type: "tool", Name: "notify", ToolID: b.ID, X: 780, Y: 40})
	in.Edges = append(in.Edges, EdgeInput{From: "n1", To: "n3", Condition: CondSuccess})
	updated, err := svc.Update(ctx, created.ID, in)
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if updated.Name != "deploy-v2" || len(updated.Nodes) != 4 || len(updated.Edges) != 3 {
		t.Fatalf("updated = %+v", updated)
	}

	copied, err := svc.Copy(ctx, created.ID, "admin")
	if err != nil {
		t.Fatalf("copy: %v", err)
	}
	if copied.Name != "deploy-v2-copy" || len(copied.Nodes) != 4 {
		t.Fatalf("copied = %+v", copied)
	}
	if err := svc.Delete(ctx, copied.ID); err != nil {
		t.Fatal(err)
	}
}

func TestListOrdersByUpdatedAtDesc(t *testing.T) {
	svc, tools, _ := newFlowFixture(t)
	ctx := context.Background()
	aTool := createTool(t, tools, "t1", []tool.Param{
		{Name: "ENV", Type: "string", Default: "prod"},
		{Name: "TOKEN", Type: "string", Sensitive: true},
	})
	bTool := createTool(t, tools, "t2", nil)
	base := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

	first := baseFlowInput(aTool.ID, bTool.ID)
	first.Name = "alpha"
	svc.now = func() time.Time { return base }
	a, err := svc.Create(ctx, first, "admin")
	if err != nil {
		t.Fatal(err)
	}

	second := baseFlowInput(aTool.ID, bTool.ID)
	second.Name = "beta"
	svc.now = func() time.Time { return base.Add(time.Hour) }
	b, err := svc.Create(ctx, second, "admin")
	if err != nil {
		t.Fatal(err)
	}

	svc.now = func() time.Time { return base.Add(2 * time.Hour) }
	first.Description = "updated"
	if _, err := svc.Update(ctx, a.ID, first); err != nil {
		t.Fatal(err)
	}

	items, total, err := svc.List(ctx, ListFilter{Page: 1, PageSize: 10})
	if err != nil {
		t.Fatal(err)
	}
	if total != 2 || len(items) != 2 {
		t.Fatalf("total=%d items=%d", total, len(items))
	}
	if items[0].ID != a.ID || items[1].ID != b.ID {
		t.Fatalf("order = %s, %s; want %s, %s", items[0].Name, items[1].Name, a.Name, b.Name)
	}
}

func TestValidation(t *testing.T) {
	svc, tools, _ := newFlowFixture(t)
	ctx := context.Background()
	a := createTool(t, tools, "t1", []tool.Param{
		{Name: "ENV", Type: "string", Default: "prod"},
		{Name: "TOKEN", Type: "string", Sensitive: true},
		{Name: "REQ", Type: "string", Required: true},
	})
	b := createTool(t, tools, "t2", nil)
	disabled, _ := tools.Create(ctx, tool.Input{Name: "disabled", Type: "shell", Content: "true"}, "admin")
	_ = tools.SetEnabled(ctx, disabled.ID, false)

	cases := map[string]func(*Input){
		"empty name":      func(in *Input) { in.Name = "" },
		"no nodes":        func(in *Input) { in.Nodes = nil; in.Edges = nil },
		"missing start":   func(in *Input) { in.Nodes = in.Nodes[1:]; in.Edges = in.Edges[1:] },
		"two starts":      func(in *Input) { in.Nodes = append(in.Nodes, NodeInput{ID: "start2", Type: NodeStart}) },
		"missing tool":    func(in *Input) { in.Nodes[1].ToolID = "nope" },
		"disabled tool":   func(in *Input) { in.Nodes[1].ToolID = disabled.ID },
		"unknown mapping": func(in *Input) { in.Nodes[1].Mapping["NOPE"] = Mapping{Source: "literal", Value: "x"} },
		"missing upstream": func(in *Input) {
			in.Nodes[1].Mapping["ENV"] = Mapping{Source: "node", RefNodeID: "missing", RefParam: "ENV"}
		},
		"sensitive literal": func(in *Input) { in.Nodes[1].Mapping["TOKEN"] = Mapping{Source: "literal", Value: "x"} },
		"required unmapped": func(in *Input) { delete(in.Nodes[1].Mapping, "REQ") },
		"bad condition":     func(in *Input) { in.Edges[0].Condition = "sometimes" },
		"bad join mode":     func(in *Input) { in.Nodes[1].JoinMode = "sometimes" },
		"output no value":   func(in *Input) { in.Edges[0].Condition = CondOutputContains },
		"duplicate edge":    func(in *Input) { in.Edges = append(in.Edges, in.Edges[0]) },
		"self edge":         func(in *Input) { in.Edges = append(in.Edges, EdgeInput{From: "n1", To: "n1", Condition: CondAlways}) },
		"unreachable node": func(in *Input) {
			in.Nodes = append(in.Nodes, NodeInput{ID: "lonely", Type: NodeTool, Name: "lonely", ToolID: b.ID})
		},
		"start no outgoing": func(in *Input) { in.Edges = in.Edges[1:] },
		"cycle": func(in *Input) {
			in.Edges = append(in.Edges, EdgeInput{From: "n2", To: "n1", Condition: CondAlways})
		},
	}
	for name, mutate := range cases {
		in := baseFlowInput(a.ID, b.ID)
		in.Name = "case-" + name
		mutate(&in)
		if _, err := svc.Create(ctx, in, "admin"); err == nil {
			t.Fatalf("%s: expected validation error", name)
		}
	}
}

func TestCompileBuildsGraph(t *testing.T) {
	svc, tools, _ := newFlowFixture(t)
	ctx := context.Background()
	a := createTool(t, tools, "t1", []tool.Param{
		{Name: "ENV", Type: "string", Default: "prod"},
		{Name: "TOKEN", Type: "string", Sensitive: true},
	})
	b := createTool(t, tools, "t2", nil)
	created, err := svc.Create(ctx, baseFlowInput(a.ID, b.ID), "admin")
	if err != nil {
		t.Fatal(err)
	}
	res, err := svc.Compile(ctx, created.ID, map[string]string{"ENV": "prod", "SECRET": "s3cr3t"})
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	if res.Plan.Graph == nil || len(res.Plan.Graph.Nodes) != 3 || len(res.Plan.Graph.Edges) != 2 {
		t.Fatalf("plan = %+v", res.Plan)
	}
	if res.Plain["ENV"] != "prod" {
		t.Fatalf("plain = %v", res.Plain)
	}
	if _, ok := res.Plain["SECRET"]; ok {
		t.Fatal("sensitive flow param leaked into plain")
	}
	var n1 *struct{ Params, Sensitive map[string]string }
	var params, sens map[string]string
	for _, node := range res.Plan.Graph.Nodes {
		if node.ID == "n1" {
			params, sens = node.Params, node.SensitiveParams
			if len(node.HostIDs) != 2 || node.HostIDs[0] != "h1" || node.HostIDs[1] != "h2" {
				t.Fatalf("compiled n1 hosts = %v", node.HostIDs)
			}
		}
	}
	_ = n1
	if params["ENV"] != "prod" || params["TOKEN"] != "" {
		t.Fatalf("node params = %v", params)
	}
	key := sens["TOKEN"]
	if key == "" || res.Sensitive[key] != "s3cr3t" {
		t.Fatalf("sensitive = %v key=%q", sens, key)
	}
}

func TestCompileDisabledFlowAndTool(t *testing.T) {
	svc, tools, _ := newFlowFixture(t)
	ctx := context.Background()
	a := createTool(t, tools, "t1", []tool.Param{
		{Name: "ENV", Type: "string", Default: "prod"},
		{Name: "TOKEN", Type: "string", Sensitive: true},
	})
	b := createTool(t, tools, "t2", nil)
	created, err := svc.Create(ctx, baseFlowInput(a.ID, b.ID), "admin")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.SetEnabled(ctx, created.ID, false); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Compile(ctx, created.ID, map[string]string{"SECRET": "x"}); !errors.Is(err, ErrDisabled) {
		t.Fatalf("err = %v, want ErrDisabled", err)
	}
	if err := svc.SetEnabled(ctx, created.ID, true); err != nil {
		t.Fatal(err)
	}
	if err := tools.SetEnabled(ctx, a.ID, false); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Compile(ctx, created.ID, map[string]string{"SECRET": "x"}); err == nil {
		t.Fatal("expected disabled tool error")
	}
}

func TestJoinModePersistence(t *testing.T) {
	svc, tools, _ := newFlowFixture(t)
	ctx := context.Background()
	a := createTool(t, tools, "t1", []tool.Param{
		{Name: "ENV", Type: "string", Default: "prod"},
		{Name: "TOKEN", Type: "string", Sensitive: true},
	})
	b := createTool(t, tools, "t2", nil)
	in := baseFlowInput(a.ID, b.ID)
	in.Nodes[1].JoinMode = JoinAll
	created, err := svc.Create(ctx, in, "admin")
	if err != nil {
		t.Fatal(err)
	}
	got, err := svc.Get(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	modes := map[string]string{}
	for _, node := range got.Nodes {
		modes[node.ID] = node.JoinMode
	}
	if modes["n1"] != JoinAll || modes["n2"] != JoinAny {
		t.Fatalf("join modes = %+v", modes)
	}
}

func TestGatewayNodeAndJoinMode(t *testing.T) {
	svc, tools, _ := newFlowFixture(t)
	ctx := context.Background()
	a := createTool(t, tools, "ga", nil)
	b := createTool(t, tools, "gb", nil)
	c := createTool(t, tools, "gc", nil)
	in := Input{
		Name: "gateway-flow", MaxDurationSec: 600,
		Nodes: []NodeInput{
			{ID: "start", Type: NodeStart, Name: "开始"},
			{ID: "a", Type: NodeTool, Name: "a", ToolID: a.ID},
			{ID: "b", Type: NodeTool, Name: "b", ToolID: b.ID},
			{ID: "gw", Type: NodeGateway, Name: "合流", JoinMode: JoinAll, X: 500, Y: 0},
			{ID: "c", Type: NodeTool, Name: "c", ToolID: c.ID},
		},
		Edges: []EdgeInput{
			{From: "start", To: "a", Condition: CondAlways},
			{From: "start", To: "b", Condition: CondAlways},
			{From: "a", To: "gw", Condition: CondSuccess},
			{From: "b", To: "gw", Condition: CondSuccess},
			{From: "gw", To: "c", Condition: CondAlways},
		},
	}
	created, err := svc.Create(ctx, in, "admin")
	if err != nil {
		t.Fatal(err)
	}
	got, err := svc.Get(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, node := range got.Nodes {
		if node.ID == "gw" {
			found = true
			if node.Type != NodeGateway || node.JoinMode != JoinAll || node.ToolID != "" {
				t.Fatalf("gateway = %+v", node)
			}
		}
	}
	if !found {
		t.Fatal("gateway node missing")
	}

	in.Name = "gateway-bad-edge"
	for i := range in.Edges {
		if in.Edges[i].From == "gw" {
			in.Edges[i].Condition = CondFailure
		}
	}
	if _, err := svc.Create(ctx, in, "admin"); err == nil {
		t.Fatal("gateway failure edge should be rejected")
	}
}

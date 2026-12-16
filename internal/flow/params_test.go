package flow

import (
	"context"
	"strings"
	"testing"

	"github.com/Hopetree/spool/internal/tool"
)

func paramFlowInput(a, b string, mapA, mapB map[string]Mapping) Input {
	return Input{
		Name: "参数流程", MaxDurationSec: 600,
		Nodes: []NodeInput{
			{ID: "start", Type: NodeStart, Name: "开始"},
			{ID: "a", Type: NodeTool, Name: "A", ToolID: a, Mapping: mapA, X: 240, Y: 40},
			{ID: "b", Type: NodeTool, Name: "B", ToolID: b, Mapping: mapB, X: 500, Y: 40},
		},
		Edges: []EdgeInput{
			{From: "start", To: "a", Condition: CondAlways},
			{From: "a", To: "b", Condition: CondAlways},
		},
	}
}

func TestParameterSourcesAndReferences(t *testing.T) {
	svc, tools, _ := newFlowFixture(t)
	ctx := context.Background()
	a := createTool(t, tools, "source", []tool.Param{
		{Name: "pkg_path", Type: "string", Required: true},
		{Name: "work_dir", Type: "string", Default: "/tmp"},
		{Name: "mode", Type: "select", Options: []string{"fast", "safe"}},
	})
	b := createTool(t, tools, "target", []tool.Param{
		{Name: "pkg_path", Type: "string", Required: true},
		{Name: "work_dir", Type: "string", Default: "/tmp"},
		{Name: "mode", Type: "select", Options: []string{"fast", "safe", "debug"}},
	})
	in := paramFlowInput(a.ID, b.ID,
		map[string]Mapping{
			"pkg_path": {Source: "input", InputName: "pkg_path", InputLabel: "巡检包路径"},
			"work_dir": {Source: "literal", Value: "/data"},
			"mode":     {Source: "input", InputName: "mode", InputLabel: "执行模式"},
		},
		map[string]Mapping{
			"pkg_path": {Source: "node", RefNodeID: "a", RefParam: "pkg_path"},
			"work_dir": {Source: "node", RefNodeID: "a", RefParam: "work_dir"},
			"mode":     {Source: "node", RefNodeID: "a", RefParam: "mode"},
		},
	)
	created, err := svc.Create(ctx, in, "admin")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if len(created.Params) != 2 {
		t.Fatalf("params = %+v", created.Params)
	}
	byName := map[string]tool.Param{}
	for _, p := range created.Params {
		byName[p.Name] = p
	}
	if p := byName["pkg_path"]; !p.Required || p.Label != "巡检包路径" || p.Type != "string" {
		t.Fatalf("pkg_path input = %+v", p)
	}
	if p := byName["mode"]; p.Required || p.Label != "执行模式" || len(p.Options) != 2 {
		t.Fatalf("mode input = %+v", p)
	}
	for _, node := range created.Nodes {
		if node.ID == "b" && node.Mapping["pkg_path"].Source != "node" {
			t.Fatalf("b mapping = %+v", node.Mapping)
		}
	}

	res, err := svc.Compile(ctx, created.ID, map[string]string{
		"pkg_path": "/opt/pkg.tar.gz", "mode": "safe",
	})
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	if res.Plain["pkg_path"] != "/opt/pkg.tar.gz" || res.Plain["mode"] != "safe" {
		t.Fatalf("plain = %+v", res.Plain)
	}
	for _, node := range res.Plan.Graph.Nodes {
		if node.Type != NodeTool {
			continue
		}
		if node.Params["pkg_path"] != "/opt/pkg.tar.gz" || node.Params["work_dir"] != "/data" || node.Params["mode"] != "safe" {
			t.Fatalf("node %s params = %+v", node.Name, node.Params)
		}
	}
}

func TestMultilineFlowInputPreservesRowsAndValue(t *testing.T) {
	svc, tools, _ := newFlowFixture(t)
	ctx := context.Background()
	a := createTool(t, tools, "source", []tool.Param{
		{Name: "NOTES", Type: "multiline", Rows: 4, Required: true},
	})
	b := createTool(t, tools, "target", []tool.Param{
		{Name: "NOTES", Type: "multiline", Rows: 4},
	})
	in := paramFlowInput(a.ID, b.ID,
		map[string]Mapping{"NOTES": {Source: "input", InputName: "NOTES", InputLabel: "发布说明"}},
		map[string]Mapping{"NOTES": {Source: "node", RefNodeID: "a", RefParam: "NOTES"}},
	)
	created, err := svc.Create(ctx, in, "admin")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if len(created.Params) != 1 || created.Params[0].Type != "multiline" || created.Params[0].Rows != 4 {
		t.Fatalf("flow params = %+v", created.Params)
	}
	value := "第一行\n  第二行保留缩进\n第三行"
	res, err := svc.Compile(ctx, created.ID, map[string]string{"NOTES": value})
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	if res.Plain["NOTES"] != value {
		t.Fatalf("plain notes = %q", res.Plain["NOTES"])
	}
	for _, node := range res.Plan.Graph.Nodes {
		if node.Type == NodeTool && node.Params["NOTES"] != value {
			t.Fatalf("node %s notes = %q", node.Name, node.Params["NOTES"])
		}
	}
}

func TestParameterValidation(t *testing.T) {
	cases := []struct {
		name   string
		aParam []tool.Param
		bParam []tool.Param
		mapA   map[string]Mapping
		mapB   map[string]Mapping
	}{
		{
			name: "type mismatch", aParam: []tool.Param{{Name: "count", Type: "int"}},
			bParam: []tool.Param{{Name: "count", Type: "string"}},
			mapA:   map[string]Mapping{"count": {Source: "literal", Value: "1"}},
			mapB:   map[string]Mapping{"count": {Source: "node", RefNodeID: "a", RefParam: "count"}},
		},
		{
			name: "downstream reference", aParam: []tool.Param{{Name: "x", Type: "string"}},
			bParam: []tool.Param{{Name: "x", Type: "string"}},
			mapA:   map[string]Mapping{"x": {Source: "node", RefNodeID: "b", RefParam: "x"}},
			mapB:   map[string]Mapping{"x": {Source: "literal", Value: "v"}},
		},
		{
			name: "sensitive literal", aParam: []tool.Param{{Name: "token", Type: "string", Sensitive: true}},
			mapA: map[string]Mapping{"token": {Source: "literal", Value: "secret"}},
		},
		{
			name: "required unmapped", aParam: []tool.Param{{Name: "req", Type: "string", Required: true}},
		},
		{
			name: "sensitive reference to literal", aParam: []tool.Param{{Name: "plain", Type: "string"}},
			bParam: []tool.Param{{Name: "secret", Type: "string", Sensitive: true}},
			mapA:   map[string]Mapping{"plain": {Source: "literal", Value: "v"}},
			mapB:   map[string]Mapping{"secret": {Source: "node", RefNodeID: "a", RefParam: "plain"}},
		},
		{
			name: "sensitive reference to plain default", aParam: []tool.Param{{Name: "plain", Type: "string", Default: "v"}},
			bParam: []tool.Param{{Name: "secret", Type: "string", Sensitive: true}},
			mapB:   map[string]Mapping{"secret": {Source: "node", RefNodeID: "a", RefParam: "plain"}},
		},
		{
			name: "select options not covered", aParam: []tool.Param{{Name: "mode", Type: "select", Options: []string{"fast", "safe"}}},
			bParam: []tool.Param{{Name: "mode", Type: "select", Options: []string{"fast"}}},
			mapA:   map[string]Mapping{"mode": {Source: "literal", Value: "fast"}},
			mapB:   map[string]Mapping{"mode": {Source: "node", RefNodeID: "a", RefParam: "mode"}},
		},
		{
			name: "duplicate input type", aParam: []tool.Param{{Name: "x", Type: "string"}},
			bParam: []tool.Param{{Name: "y", Type: "int"}},
			mapA:   map[string]Mapping{"x": {Source: "input", InputName: "shared"}},
			mapB:   map[string]Mapping{"y": {Source: "input", InputName: "shared"}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, tools, _ := newFlowFixture(t)
			a := createTool(t, tools, "a", tc.aParam)
			b := createTool(t, tools, "b", tc.bParam)
			in := paramFlowInput(a.ID, b.ID, tc.mapA, tc.mapB)
			in.Name = "case-" + tc.name
			if _, err := svc.Create(context.Background(), in, "admin"); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func TestSiblingReferenceRejected(t *testing.T) {
	svc, tools, _ := newFlowFixture(t)
	a := createTool(t, tools, "a", []tool.Param{{Name: "x", Type: "string"}})
	b := createTool(t, tools, "b", []tool.Param{{Name: "x", Type: "string"}})
	in := Input{
		Name: "siblings", MaxDurationSec: 600,
		Nodes: []NodeInput{
			{ID: "start", Type: NodeStart, Name: "开始"},
			{ID: "a", Type: NodeTool, Name: "A", ToolID: a.ID, Mapping: map[string]Mapping{"x": {Source: "literal", Value: "v"}}},
			{ID: "b", Type: NodeTool, Name: "B", ToolID: b.ID, Mapping: map[string]Mapping{"x": {Source: "node", RefNodeID: "a", RefParam: "x"}}},
		},
		Edges: []EdgeInput{
			{From: "start", To: "a", Condition: CondAlways},
			{From: "start", To: "b", Condition: CondAlways},
		},
	}
	if _, err := svc.Create(context.Background(), in, "admin"); err == nil {
		t.Fatal("expected sibling reference to fail")
	}
}

func TestSensitiveAndRequiredPropagation(t *testing.T) {
	svc, tools, _ := newFlowFixture(t)
	ctx := context.Background()
	a := createTool(t, tools, "a", []tool.Param{{Name: "seed", Type: "string"}})
	b := createTool(t, tools, "b", []tool.Param{{Name: "seed", Type: "string", Required: true, Sensitive: true}})
	in := paramFlowInput(a.ID, b.ID,
		map[string]Mapping{"seed": {Source: "input", InputName: "shared_seed", InputLabel: "共享种子"}},
		map[string]Mapping{"seed": {Source: "node", RefNodeID: "a", RefParam: "seed"}},
	)
	in.Name = "sensitive-propagation"
	created, err := svc.Create(ctx, in, "admin")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if len(created.Params) != 1 {
		t.Fatalf("params = %+v", created.Params)
	}
	p := created.Params[0]
	if !p.Sensitive || !p.Required || p.Label != "共享种子" {
		t.Fatalf("derived input = %+v", p)
	}
	if _, err := svc.Compile(ctx, created.ID, nil); err == nil {
		t.Fatal("expected missing required input to fail")
	}
	res, err := svc.Compile(ctx, created.ID, map[string]string{"shared_seed": "s3cr3t"})
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	if res.Sensitive["shared_seed"] != "s3cr3t" {
		t.Fatalf("sensitive = %+v", res.Sensitive)
	}
	for _, node := range res.Plan.Graph.Nodes {
		if node.Type != NodeTool {
			continue
		}
		if _, ok := node.Params["seed"]; ok {
			t.Fatalf("node %s leaked sensitive seed into plain params", node.Name)
		}
		key := node.SensitiveParams["seed"]
		if key == "" || res.Sensitive[key] != "s3cr3t" {
			t.Fatalf("node %s sensitive params = %+v", node.Name, node.SensitiveParams)
		}
	}
}

func TestDuplicateInputNamesAndLabelsRejected(t *testing.T) {
	svc, tools, _ := newFlowFixture(t)
	ctx := context.Background()
	a := createTool(t, tools, "a", []tool.Param{{Name: "x", Type: "string"}})
	b := createTool(t, tools, "b", []tool.Param{{Name: "y", Type: "string"}})
	in := paramFlowInput(a.ID, b.ID,
		map[string]Mapping{"x": {Source: "input", InputName: "shared", InputLabel: "共享值"}},
		map[string]Mapping{"y": {Source: "input", InputName: "shared", InputLabel: "另一个标题"}},
	)
	in.Name = "duplicate-input-name"
	if _, err := svc.Create(ctx, in, "admin"); err == nil {
		t.Fatal("expected duplicate input name to fail")
	} else if !strings.Contains(err.Error(), "输入名") || !strings.Contains(err.Error(), "重复") {
		t.Fatalf("unexpected error: %v", err)
	}

	in = paramFlowInput(a.ID, b.ID,
		map[string]Mapping{"x": {Source: "input", InputName: "first", InputLabel: "同名标题"}},
		map[string]Mapping{"y": {Source: "input", InputName: "second", InputLabel: "同名标题"}},
	)
	in.Name = "duplicate-input-label"
	if _, err := svc.Create(ctx, in, "admin"); err == nil {
		t.Fatal("expected duplicate input label to fail")
	} else if !strings.Contains(err.Error(), "显示标题") || !strings.Contains(err.Error(), "重复") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRejectsObsoleteFlowMappingSource(t *testing.T) {
	svc, tools, _ := newFlowFixture(t)
	a := createTool(t, tools, "a", []tool.Param{{Name: "ENV", Type: "string"}})
	in := Input{
		Name: "obsolete-mapping", MaxDurationSec: 600,
		Nodes: []NodeInput{
			{ID: "start", Type: NodeStart, Name: "开始"},
			{ID: "a", Type: NodeTool, Name: "A", ToolID: a.ID, Mapping: map[string]Mapping{
				"ENV": {Source: "flow", Value: "ENV"},
			}},
		},
		Edges: []EdgeInput{{From: "start", To: "a", Condition: CondAlways}},
	}
	if _, err := svc.Create(context.Background(), in, "admin"); err == nil {
		t.Fatal("expected obsolete flow mapping source to be rejected")
	} else if !strings.Contains(err.Error(), "来源必须是") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestCompileRejectsUndeclaredValues(t *testing.T) {
	svc, tools, _ := newFlowFixture(t)
	ctx := context.Background()
	a := createTool(t, tools, "a", []tool.Param{{Name: "ENV", Type: "string"}})
	in := Input{
		Name: "strict-inputs", MaxDurationSec: 600,
		Nodes: []NodeInput{
			{ID: "start", Type: NodeStart, Name: "开始"},
			{ID: "a", Type: NodeTool, Name: "A", ToolID: a.ID, Mapping: map[string]Mapping{
				"ENV": {Source: "input", InputName: "ENV", InputLabel: "环境"},
			}},
		},
		Edges: []EdgeInput{{From: "start", To: "a", Condition: CondAlways}},
	}
	created, err := svc.Create(ctx, in, "admin")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Compile(ctx, created.ID, map[string]string{"ENV": "prod", "STALE": "x"}); err == nil {
		t.Fatal("expected undeclared value to be rejected")
	}
}

func TestExecutionInputDoesNotInheritToolDefault(t *testing.T) {
	svc, tools, _ := newFlowFixture(t)
	ctx := context.Background()
	a := createTool(t, tools, "a", []tool.Param{{Name: "service", Type: "string", Default: "spool"}})
	in := Input{
		Name: "blank-input", MaxDurationSec: 600,
		Nodes: []NodeInput{
			{ID: "start", Type: NodeStart, Name: "开始"},
			{ID: "a", Type: NodeTool, Name: "A", ToolID: a.ID, Mapping: map[string]Mapping{
				"service": {Source: "input", InputName: "service", InputLabel: "服务名"},
			}},
		},
		Edges: []EdgeInput{{From: "start", To: "a", Condition: CondAlways}},
	}
	created, err := svc.Create(ctx, in, "admin")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if len(created.Params) != 1 || created.Params[0].Default != "" {
		t.Fatalf("params = %+v", created.Params)
	}
	res, err := svc.Compile(ctx, created.ID, nil)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	if got := res.Plan.Graph.Nodes[1].Params["service"]; got != "" {
		t.Fatalf("execution input fell back to tool default: %q", got)
	}
}

package exec

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func insertToolVersion(t *testing.T, fx *engineFixture, toolID, versionID string, versionNo int,
	content, paramsJSON string, current bool) {
	t.Helper()
	_, err := fx.store.DB.Exec(`INSERT INTO tool_versions
		(id, tool_id, version_no, type, interpreter, content, params_json, host_default_ids_json,
		 default_timeout_sec, sudo, content_hash, created_at)
		VALUES (?, ?, ?, 'shell', '/bin/bash', ?, ?, '[]', 5, 0, ?, 1)`,
		versionID, toolID, versionNo, content, paramsJSON, "hash-"+versionID)
	if err != nil {
		t.Fatal(err)
	}
	if current {
		if _, err := fx.store.DB.Exec(`UPDATE tools SET current_version_id = ? WHERE id = ?`, versionID, toolID); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRetryFlowResumesFailedNode(t *testing.T) {
	runner := &fakeRunner{responses: []fakeResponse{
		{code: 0, stdout: "first ok\n"},
		{code: 1, stdout: "second failed\n"},
		{code: 0, stdout: "second fixed\n"},
	}}
	fx := newEngineFixture(t, Config{}, &fakeRunnerWrapper{runner})
	n1 := graphNode("n1", "first", "first")
	n2 := graphNode("n2", "second", "second")
	ex := submitGraph(t, fx, []GraphNode{{ID: "start", Type: "start", Name: "开始"}, n1, n2}, []GraphEdge{
		{From: "start", To: "n1", Condition: "always"},
		{From: "n1", To: "n2", Condition: "success"},
	})
	initial := waitTerminal(t, fx.engine, ex.ID)
	if initial.Status != "failed" {
		t.Fatalf("initial status = %q", initial.Status)
	}
	before, _ := fx.engine.StepRuns(context.Background(), ex.ID)
	var firstBefore *StepRun
	for i := range before {
		if before[i].NodeID == "n1" {
			firstBefore = &before[i]
		}
	}
	if firstBefore == nil {
		t.Fatal("n1 step missing")
	}

	retried, nodes, err := fx.engine.RetryFlow(context.Background(), ex.ID)
	if err != nil {
		t.Fatalf("retry: %v", err)
	}
	if len(nodes) != 1 || nodes[0] != "n2" {
		t.Fatalf("retried nodes = %v", nodes)
	}
	if retried.Status != "queued" && retried.Status != "running" && retried.Status != "success" {
		t.Fatalf("retry response status = %q", retried.Status)
	}
	final := waitTerminal(t, fx.engine, ex.ID)
	if final.Status != "success" {
		t.Fatalf("final status = %q, summary=%s", final.Status, final.ErrorSummary)
	}
	after, _ := fx.engine.StepRuns(context.Background(), ex.ID)
	for _, step := range after {
		switch step.NodeID {
		case "n1":
			if step.Status != "success" || step.StartedAt == nil || firstBefore.StartedAt == nil ||
				*step.StartedAt != *firstBefore.StartedAt || step.Attempt != firstBefore.Attempt {
				t.Fatalf("successful node reran: before=%+v after=%+v", firstBefore, step)
			}
		case "n2":
			if step.Status != "success" {
				t.Fatalf("retried node = %+v", step)
			}
		}
	}
	if len(runner.runCmds) != 3 {
		t.Fatalf("runner ran %d commands, want 3: %v", len(runner.runCmds), runner.runCmds)
	}
}

func TestRetryFlowUsesLatestToolVersion(t *testing.T) {
	runner := &fakeRunner{responses: []fakeResponse{
		{code: 1, stdout: "v1 failed\n"},
		{code: 0, stdout: "v2 ok\n"},
	}}
	fx := newEngineFixture(t, Config{}, &fakeRunnerWrapper{runner})
	fx.engine.SetEnvProvider(func(ctx context.Context) (map[string]string, error) {
		return map[string]string{"SP_RETRY_ENV": "present"}, nil
	})
	now := int64(1)
	if _, err := fx.store.DB.Exec(`INSERT INTO tools (id, name, enabled, current_version_id, created_at, updated_at)
		VALUES ('tool-v', '版本演示', 1, 'ver-v1', ?, ?)`, now, now); err != nil {
		t.Fatal(err)
	}
	insertToolVersion(t, fx, "tool-v", "ver-v1", 1, "echo v1", "[]", true)
	node := graphNode("n1", "版本演示", "echo v1")
	node.ToolID = "tool-v"
	node.ToolVersionID = "ver-v1"
	node.ToolVersionNo = 1
	ex := submitGraph(t, fx, []GraphNode{{ID: "start", Type: "start", Name: "开始"}, node}, []GraphEdge{
		{From: "start", To: "n1", Condition: "always"},
	})
	if initial := waitTerminal(t, fx.engine, ex.ID); initial.Status != "failed" {
		t.Fatalf("initial status = %q", initial.Status)
	}

	insertToolVersion(t, fx, "tool-v", "ver-v2", 2, "echo v2", "[]", true)
	runner.mu.Lock()
	runner.uploads = nil
	runner.mu.Unlock()
	retried, nodes, err := fx.engine.RetryFlow(context.Background(), ex.ID)
	if err != nil {
		t.Fatalf("retry: %v", err)
	}
	if retried == nil || len(nodes) != 1 || nodes[0] != "n1" {
		t.Fatalf("retried execution/nodes = %+v / %v", retried, nodes)
	}
	final := waitTerminal(t, fx.engine, ex.ID)
	if final.Status != "success" {
		t.Fatalf("final status = %q (%s)", final.Status, final.ErrorSummary)
	}

	var plan Plan
	if err := json.Unmarshal([]byte(final.PlanJSON), &plan); err != nil {
		t.Fatal(err)
	}
	var versionNo int
	var content string
	for _, n := range plan.Graph.Nodes {
		if n.ID == "n1" {
			versionNo, content = n.ToolVersionNo, n.Content
		}
	}
	if versionNo != 2 || content != "echo v2" {
		t.Fatalf("plan node = v%d %q", versionNo, content)
	}
	steps, _ := fx.engine.StepRuns(context.Background(), ex.ID)
	if len(steps) != 1 || steps[0].ToolVersionNo != 2 {
		t.Fatalf("step runs = %+v", steps)
	}
	found := false
	envFound := false
	for _, uploaded := range runner.uploads {
		if strings.Contains(uploaded, "echo v2") {
			found = true
		}
		if strings.Contains(uploaded, "SP_RETRY_ENV") && strings.Contains(uploaded, "present") {
			envFound = true
		}
	}
	if !found {
		t.Fatalf("latest script not uploaded: %v", runner.uploads)
	}
	if !envFound {
		t.Fatalf("platform env missing from retried step: %v", runner.uploads)
	}
}

func TestRetryFlowDoesNotRerunHandledBranchAfterUpstreamRecovers(t *testing.T) {
	runner := &fakeRunner{responses: []fakeResponse{
		{code: 1, stdout: "a failed\n"},
		{code: 1, stdout: "b failed\n"},
		{code: 0, stdout: "a fixed\n"},
	}}
	fx := newEngineFixture(t, Config{}, &fakeRunnerWrapper{runner})
	a := graphNode("a", "a", "a")
	b := graphNode("b", "b", "b")
	ex := submitGraph(t, fx, []GraphNode{{ID: "start", Type: "start", Name: "开始"}, a, b}, []GraphEdge{
		{From: "start", To: "a", Condition: "always"},
		{From: "a", To: "b", Condition: "failure"},
	})
	if initial := waitTerminal(t, fx.engine, ex.ID); initial.Status != "failed" {
		t.Fatalf("initial status = %q", initial.Status)
	}
	if _, nodes, err := fx.engine.RetryFlow(context.Background(), ex.ID); err != nil {
		t.Fatalf("retry: %v", err)
	} else if len(nodes) != 2 {
		t.Fatalf("failed nodes = %v", nodes)
	}
	final := waitTerminal(t, fx.engine, ex.ID)
	if final.Status != "success" {
		t.Fatalf("final status = %q", final.Status)
	}
	if len(runner.runCmds) != 3 {
		t.Fatalf("runner ran %d commands, want 3: %v", len(runner.runCmds), runner.runCmds)
	}
	steps, _ := fx.engine.StepRuns(context.Background(), ex.ID)
	for _, step := range steps {
		if step.NodeID == "b" && step.Status != "skipped" {
			t.Fatalf("handled branch should not rerun: %+v", step)
		}
	}
}

func TestRetryFlowRestoresCompletedNodeOutputForJoin(t *testing.T) {
	runner := &fakeRunner{responses: []fakeResponse{
		{code: 0, stdout: "check ok\n"},
		{code: 1, stdout: "c failed\n"},
		{code: 0, stdout: "c fixed\n"},
		{code: 0, stdout: "join ran\n"},
	}}
	fx := newEngineFixture(t, Config{}, &fakeRunnerWrapper{runner})
	a := graphNode("a", "a", "a")
	c := graphNode("c", "c", "c")
	d := graphNode("d", "d", "d")
	d.JoinMode = "all"
	ex := submitGraph(t, fx, []GraphNode{{ID: "start", Type: "start", Name: "开始"}, a, c, d}, []GraphEdge{
		{From: "start", To: "a", Condition: "always"},
		{From: "a", To: "c", Condition: "success"},
		{From: "a", To: "d", Condition: "output_contains", Value: "ok"},
		{From: "c", To: "d", Condition: "success"},
	})
	if initial := waitTerminal(t, fx.engine, ex.ID); initial.Status != "failed" {
		t.Fatalf("initial status = %q", initial.Status)
	}
	if _, _, err := fx.engine.RetryFlow(context.Background(), ex.ID); err != nil {
		t.Fatalf("retry: %v", err)
	}
	final := waitTerminal(t, fx.engine, ex.ID)
	if final.Status != "success" {
		t.Fatalf("final status = %q", final.Status)
	}
	steps, _ := fx.engine.StepRuns(context.Background(), ex.ID)
	for _, step := range steps {
		if step.NodeID == "d" && step.Status != "success" {
			t.Fatalf("join node did not run: %+v", step)
		}
	}
}

func TestRetryFlowRejectsIncompatibleLatestToolVersion(t *testing.T) {
	runner := &fakeRunner{responses: []fakeResponse{{code: 1}}}
	fx := newEngineFixture(t, Config{}, &fakeRunnerWrapper{runner})
	if _, err := fx.store.DB.Exec(`INSERT INTO tools (id, name, enabled, current_version_id, created_at, updated_at)
		VALUES ('tool-p', '参数演示', 1, 'ver-p1', 1, 1)`); err != nil {
		t.Fatal(err)
	}
	insertToolVersion(t, fx, "tool-p", "ver-p1", 1, "echo v1", "[]", true)
	node := graphNode("n1", "参数演示", "echo v1")
	node.ToolID = "tool-p"
	node.ToolVersionID = "ver-p1"
	node.ToolVersionNo = 1
	ex := submitGraph(t, fx, []GraphNode{{ID: "start", Type: "start", Name: "开始"}, node}, []GraphEdge{
		{From: "start", To: "n1", Condition: "always"},
	})
	if initial := waitTerminal(t, fx.engine, ex.ID); initial.Status != "failed" {
		t.Fatalf("initial status = %q", initial.Status)
	}
	insertToolVersion(t, fx, "tool-p", "ver-p2", 2, "echo v2",
		`[{"name":"NEW_REQUIRED","type":"string","required":true,"options":[],"sensitive":false}]`, true)
	if _, _, err := fx.engine.RetryFlow(context.Background(), ex.ID); err == nil {
		t.Fatal("retry should fail on incompatible tool params")
	} else {
		var retryErr *RetryError
		if !errors.As(err, &retryErr) || !strings.Contains(retryErr.Message, "NEW_REQUIRED") {
			t.Fatalf("err = %v", err)
		}
	}
	exNow, _ := fx.engine.GetExecution(context.Background(), ex.ID)
	if exNow.Status != "failed" {
		t.Fatalf("status changed after rejected retry: %q", exNow.Status)
	}
}

// Package runner builds and submits executions from tool, flow and ad-hoc
// requests. MCP execution tools use it so validation, parameter splitting and
// execution snapshots stay in one place; the HTTP layer can migrate to it later.
package runner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/Hopetree/spool/internal/exec"
	"github.com/Hopetree/spool/internal/flow"
	"github.com/Hopetree/spool/internal/tool"
)

var (
	ErrToolDisabled    = errors.New("tool is disabled")
	ErrFlowDisabled    = errors.New("flow is disabled")
	ErrUnsupportedKind = errors.New("unsupported execution kind")
	ErrInvalidCommand  = errors.New("command is required")
)

// Service submits tool, flow and ad-hoc executions.
type Service struct {
	tools  *tool.Service
	flows  *flow.Service
	engine *exec.Engine
}

// New builds a runner Service.
func New(tools *tool.Service, flows *flow.Service, engine *exec.Engine) *Service {
	return &Service{tools: tools, flows: flows, engine: engine}
}

// SubmitRequest carries one resolved execution request.
type SubmitRequest struct {
	Kind       string
	RefID      string
	Params     map[string]string
	HostIDs    []string
	Command    string
	TimeoutSec int
	Sudo       bool
	ActorID    string
	Source     string
	ScheduleID string
}

// Submit validates the target and submits an execution.
func (s *Service) Submit(ctx context.Context, req SubmitRequest) (*exec.Execution, error) {
	var (
		name      string
		refID     string
		plan      exec.Plan
		plain     map[string]string
		sensitive map[string]string
	)
	switch req.Kind {
	case "tool":
		detail, err := s.tools.Get(ctx, req.RefID)
		if err != nil {
			return nil, err
		}
		if !detail.Enabled {
			return nil, ErrToolDisabled
		}
		values, err := tool.ValidateValues(detail.Version.Params, req.Params)
		if err != nil {
			return nil, err
		}
		plain, sensitive = splitSensitive(detail.Version.Params, values)
		refs := make(map[string]string, len(sensitive))
		for key := range sensitive {
			refs[key] = key
		}
		plan = exec.BuildToolPlan(detail.Name, toolSnapshot(detail), plain, refs)
		name, refID = detail.Name, detail.ID
	case "flow":
		detail, err := s.flows.Get(ctx, req.RefID)
		if err != nil {
			return nil, err
		}
		if !detail.Enabled {
			return nil, ErrFlowDisabled
		}
		res, err := s.flows.Compile(ctx, req.RefID, req.Params)
		if err != nil {
			return nil, err
		}
		plan, plain, sensitive = res.Plan, res.Plain, res.Sensitive
		name, refID = detail.Name, detail.ID
	case "adhoc":
		command := strings.TrimSpace(req.Command)
		if command == "" {
			return nil, ErrInvalidCommand
		}
		if len(command) > 20000 {
			return nil, fmt.Errorf("命令不能超过 20000 个字符")
		}
		timeout := req.TimeoutSec
		if timeout == 0 {
			timeout = 300
		}
		if timeout < 1 || timeout > 86400 {
			return nil, fmt.Errorf("超时必须在 1-86400 秒之间")
		}
		plan = exec.BuildAdhocPlan(command, timeout, req.Sudo)
		plain = map[string]string{
			"command": command, "timeout_sec": strconv.Itoa(timeout), "sudo": strconv.FormatBool(req.Sudo),
		}
		sensitive = map[string]string{}
		name = "临时命令"
	default:
		return nil, ErrUnsupportedKind
	}
	source := req.Source
	if source == "" {
		source = "manual"
	}
	return s.engine.Submit(ctx, exec.SubmitRequest{
		Kind: req.Kind, Source: source, RefID: refID, ScheduleID: req.ScheduleID, Name: name,
		Plan: plan, Params: plain, Sensitive: sensitive, HostIDs: req.HostIDs, ActorID: req.ActorID,
	})
}

// Rerun submits a new execution from a historical one using current tool/flow
// versions and the original hosts.
func (s *Service) Rerun(ctx context.Context, oldID, actorID string) (*exec.Execution, error) {
	old, err := s.engine.GetExecution(ctx, oldID)
	if err != nil {
		return nil, err
	}
	stored := map[string]string{}
	_ = json.Unmarshal([]byte(old.ParamsJSON), &stored)
	sensitiveOld, err := s.engine.DecryptSensitive(old)
	if err != nil {
		return nil, err
	}
	var (
		name      string
		refID     string
		plan      exec.Plan
		plain     map[string]string
		sensitive map[string]string
	)
	switch old.Kind {
	case "tool":
		detail, err := s.tools.Get(ctx, old.RefID)
		if err != nil {
			return nil, err
		}
		if !detail.Enabled {
			return nil, ErrToolDisabled
		}
		for k, v := range sensitiveOld {
			stored[k] = v
		}
		values, err := tool.ValidateValues(detail.Version.Params, stored)
		if err != nil {
			return nil, err
		}
		plain, sensitive = splitSensitive(detail.Version.Params, values)
		refs := make(map[string]string, len(sensitive))
		for key := range sensitive {
			refs[key] = key
		}
		plan = exec.BuildToolPlan(detail.Name, toolSnapshot(detail), plain, refs)
		name, refID = detail.Name, detail.ID
	case "adhoc":
		command := stored["command"]
		if command == "" {
			return nil, ErrInvalidCommand
		}
		timeout, _ := strconv.Atoi(stored["timeout_sec"])
		sudo := stored["sudo"] == "true"
		plan = exec.BuildAdhocPlan(command, timeout, sudo)
		plain = map[string]string{
			"command": command, "timeout_sec": strconv.Itoa(timeout), "sudo": strconv.FormatBool(sudo),
		}
		sensitive = map[string]string{}
		name = "临时命令"
	case "flow":
		detail, err := s.flows.Get(ctx, old.RefID)
		if err != nil {
			return nil, err
		}
		if !detail.Enabled {
			return nil, ErrFlowDisabled
		}
		allowed := map[string]bool{}
		for _, p := range detail.Params {
			allowed[p.Name] = true
		}
		for k, v := range sensitiveOld {
			if allowed[k] {
				stored[k] = v
			}
		}
		res, err := s.flows.Compile(ctx, detail.ID, stored)
		if err != nil {
			return nil, err
		}
		plan, plain, sensitive = res.Plan, res.Plain, res.Sensitive
		name, refID = detail.Name, detail.ID
	default:
		return nil, ErrUnsupportedKind
	}
	hosts, _ := s.engine.HostRuns(ctx, old.ID)
	hostIDs := make([]string, 0, len(hosts))
	for _, h := range hosts {
		if h.HostID != "" {
			hostIDs = append(hostIDs, h.HostID)
		}
	}
	return s.engine.Submit(ctx, exec.SubmitRequest{
		Kind: old.Kind, Source: "manual", RefID: refID, Name: name,
		Plan: plan, Params: plain, Sensitive: sensitive, HostIDs: hostIDs, ActorID: actorID,
	})
}

func splitSensitive(params []tool.Param, values map[string]string) (plain, sensitive map[string]string) {
	plain = map[string]string{}
	sensitive = map[string]string{}
	for _, p := range params {
		v, ok := values[p.Name]
		if !ok {
			continue
		}
		if p.Sensitive {
			sensitive[p.Name] = v
			continue
		}
		plain[p.Name] = v
	}
	return plain, sensitive
}

func toolSnapshot(detail *tool.Detail) exec.ToolVersionSnapshot {
	return exec.ToolVersionSnapshot{
		ToolID: detail.ID, VersionID: detail.Version.ID, VersionNo: detail.Version.VersionNo,
		ContentHash: detail.Version.ContentHash, Type: detail.Version.Type,
		Interpreter: detail.Version.Interpreter, Content: detail.Version.Content,
		Sudo: detail.Version.Sudo, TimeoutSec: detail.Version.TimeoutSec,
	}
}

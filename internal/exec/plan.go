package exec

// Plan is the immutable execution snapshot compiled at submit time.
//
// A flow plan carries a Graph. Tool and ad-hoc plans carry a single Step that
// runs once on every selected host.
type Plan struct {
	Kind           string     `json:"kind"`
	Name           string     `json:"name"`
	MaxDurationSec int        `json:"max_duration_sec,omitempty"`
	Graph          *GraphPlan `json:"graph,omitempty"`
	Step           *Step      `json:"step,omitempty"`
}

// GraphPlan is a DAG execution plan: nodes run at most once per host, edges
// activate target nodes when their condition matches.
type GraphPlan struct {
	Nodes []GraphNode `json:"nodes"`
	Edges []GraphEdge `json:"edges"`
}

// GraphNode is one start marker or tool invocation in a graph plan.
type GraphNode struct {
	ID              string            `json:"id"`
	Type            string            `json:"type"` // start | tool
	Name            string            `json:"name"`
	ToolID          string            `json:"tool_id,omitempty"`
	ToolName        string            `json:"tool_name,omitempty"`
	ToolVersionID   string            `json:"tool_version_id,omitempty"`
	ToolVersionNo   int               `json:"tool_version_no,omitempty"`
	HostIDs         []string          `json:"host_ids"`
	ContentHash     string            `json:"content_hash,omitempty"`
	ToolType        string            `json:"tool_type,omitempty"`
	Interpreter     string            `json:"interpreter,omitempty"`
	Content         string            `json:"content,omitempty"`
	Sudo            bool              `json:"sudo,omitempty"`
	TimeoutSec      int               `json:"timeout_sec,omitempty"`
	RetryCount      int               `json:"retry_count,omitempty"`
	RetryDelaySec   int               `json:"retry_delay_sec,omitempty"`
	JoinMode        string            `json:"join_mode,omitempty"`
	Params          map[string]string `json:"params,omitempty"`
	SensitiveParams map[string]string `json:"sensitive_params,omitempty"`
	// X and Y keep the editor layout so execution history can be drawn.
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// GraphEdge activates To when From's result matches Condition.
type GraphEdge struct {
	From      string `json:"from"`
	To        string `json:"to"`
	Condition string `json:"condition"`
	Value     string `json:"value,omitempty"`
}

// Step is one script execution on one host.
type Step struct {
	Name          string            `json:"name"`
	ToolID        string            `json:"tool_id,omitempty"`
	ToolVersionID string            `json:"tool_version_id,omitempty"`
	ToolVersionNo int               `json:"tool_version_no,omitempty"`
	ContentHash   string            `json:"content_hash,omitempty"`
	Type          string            `json:"type"`
	Interpreter   string            `json:"interpreter"`
	Content       string            `json:"content"`
	Sudo          bool              `json:"sudo"`
	TimeoutSec    int               `json:"timeout_sec"`
	RetryCount    int               `json:"retry_count,omitempty"`
	RetryDelaySec int               `json:"retry_delay_sec,omitempty"`
	Params        map[string]string `json:"params,omitempty"`
	// SensitiveParams maps env var names to keys in the execution's encrypted
	// sensitive value map. Plan JSON never contains the secret values.
	SensitiveParams map[string]string `json:"sensitive_params,omitempty"`
}

// BuildToolPlan turns one tool version into a single-step plan.
func BuildToolPlan(name string, v ToolVersionSnapshot, params, sensitiveParams map[string]string) Plan {
	return Plan{
		Kind: "tool",
		Name: name,
		Step: &Step{
			Name:            name,
			ToolID:          v.ToolID,
			ToolVersionID:   v.VersionID,
			ToolVersionNo:   v.VersionNo,
			ContentHash:     v.ContentHash,
			Type:            v.Type,
			Interpreter:     v.Interpreter,
			Content:         v.Content,
			Sudo:            v.Sudo,
			TimeoutSec:      v.TimeoutSec,
			Params:          params,
			SensitiveParams: sensitiveParams,
		},
	}
}

// BuildAdhocPlan wraps an inline shell command as a single-step plan.
func BuildAdhocPlan(command string, timeoutSec int, sudo bool) Plan {
	if timeoutSec <= 0 {
		timeoutSec = 300
	}
	return Plan{
		Kind: "adhoc", Name: "临时命令",
		Step: &Step{
			Name: "临时命令", Type: "shell", Interpreter: "/bin/bash",
			Content: command, TimeoutSec: timeoutSec, Sudo: sudo,
		},
	}
}

// ToolVersionSnapshot is the subset of a tool version needed to build a plan.
type ToolVersionSnapshot struct {
	ToolID      string
	VersionID   string
	VersionNo   int
	ContentHash string
	Type        string
	Interpreter string
	Content     string
	Sudo        bool
	TimeoutSec  int
}

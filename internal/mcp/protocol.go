package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/Hopetree/spool/internal/audit"
)

// ProtocolVersion is the default MCP protocol version.
const ProtocolVersion = "2025-03-26"

var supportedProtocolVersions = map[string]bool{
	"2024-11-05": true,
	"2025-03-26": true,
	"2025-06-18": true,
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

// CallMeta carries transport metadata used for token usage and audit.
type CallMeta struct {
	IP     string
	Client string
}

// HandleRPC processes one JSON-RPC request. The bool is false for
// notifications, which must not receive a JSON-RPC response.
func (s *Service) HandleRPC(ctx context.Context, info *AuthInfo, body []byte, meta CallMeta) (*rpcResponse, bool) {
	var req rpcRequest
	if err := json.Unmarshal(body, &req); err != nil {
		return errorResponse(nil, -32700, "解析 JSON-RPC 请求失败", nil), true
	}
	if req.JSONRPC != "2.0" || req.Method == "" {
		return errorResponse(req.ID, -32600, "无效的 JSON-RPC 请求", nil), true
	}
	if len(req.ID) == 0 {
		// MCP notifications never receive a response.
		return nil, false
	}
	switch req.Method {
	case "initialize":
		return successResponse(req.ID, s.initialize(req.Params)), true
	case "ping":
		return successResponse(req.ID, map[string]any{}), true
	case "tools/list":
		if !canList(info) {
			return errorResponse(req.ID, -32003, "Token 缺少 read 或 execute 权限", nil), true
		}
		defs := s.toolDefs()
		tools := make([]toolDefinition, 0, len(defs))
		for _, def := range defs {
			if canAccess(info, def) {
				tools = append(tools, def.public())
			}
		}
		return successResponse(req.ID, map[string]any{"tools": tools}), true
	case "tools/call":
		return s.handleToolCall(ctx, info, req, meta), true
	default:
		return errorResponse(req.ID, -32601, fmt.Sprintf("不支持的方法 %q", req.Method), nil), true
	}
}

func successResponse(id json.RawMessage, result any) *rpcResponse {
	return &rpcResponse{JSONRPC: "2.0", ID: id, Result: result}
}

func errorResponse(id json.RawMessage, code int, message string, data any) *rpcResponse {
	if len(id) == 0 {
		id = json.RawMessage("null")
	}
	return &rpcResponse{JSONRPC: "2.0", ID: id, Error: &rpcError{Code: code, Message: message, Data: data}}
}

func (s *Service) initialize(params json.RawMessage) map[string]any {
	requested := ""
	if len(params) > 0 {
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(params, &p)
		requested = p.ProtocolVersion
	}
	version := ProtocolVersion
	if supportedProtocolVersions[requested] {
		version = requested
	}
	return map[string]any{
		"protocolVersion": version,
		"capabilities": map[string]any{
			"tools": map[string]any{"listChanged": false},
		},
		"serverInfo": map[string]any{
			"name":    "spool",
			"title":   "Spool 内网运维平台",
			"version": s.version,
		},
		"instructions": "Spool 是内网 Linux 运维平台。当前 MCP 阶段开放只读查询：主机与分组、凭据元数据、工具与版本、流程、定时任务、执行历史与日志、传输记录；管理员还可查询审计和用户。先调用 tools/list 查看可用工具；所有调用按真实用户写入审计。",
	}
}

func (s *Service) handleToolCall(ctx context.Context, info *AuthInfo, req rpcRequest, meta CallMeta) *rpcResponse {
	var params struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(req.Params, &params); err != nil || strings.TrimSpace(params.Name) == "" {
		return errorResponse(req.ID, -32602, "tools/call 需要 name 和 arguments", nil)
	}
	defs := s.toolDefs()
	var def *toolDefinition
	for i := range defs {
		if defs[i].Name == params.Name {
			def = &defs[i]
			break
		}
	}
	if def == nil {
		return errorResponse(req.ID, -32602, "未知工具 "+params.Name, nil)
	}
	if !canAccess(info, *def) {
		s.auditCall(ctx, info, params.Name, meta, false, "")
		return errorResponse(req.ID, -32003, "Token 或用户权限不足", nil)
	}
	args := map[string]any{}
	if len(params.Arguments) > 0 && string(params.Arguments) != "null" {
		if err := json.Unmarshal(params.Arguments, &args); err != nil {
			return errorResponse(req.ID, -32602, "arguments 必须是 JSON 对象", nil)
		}
	}
	result, err := def.handler(ctx, info, args)
	s.auditCall(ctx, info, params.Name, meta, err == nil, executionIDOf(result))
	if err != nil {
		return successResponse(req.ID, toolErrorResult(err))
	}
	return successResponse(req.ID, toolSuccessResult(result))
}

func (s *Service) auditCall(ctx context.Context, info *AuthInfo, toolName string, meta CallMeta, ok bool, executionID string) {
	if s.audit == nil || info == nil {
		return
	}
	summary := map[string]any{
		"source": "mcp", "tool": toolName, "client": meta.Client, "ok": ok,
	}
	if executionID != "" {
		summary["execution_id"] = executionID
	}
	_ = s.audit.Write(ctx, audit.Entry{
		ActorID: info.User.ID, ActorName: info.User.Username,
		Action: "mcp.call", ResourceType: "mcp", ResourceName: toolName,
		Summary: summary, IP: meta.IP,
	})
}

func executionIDOf(result any) string {
	if m, ok := result.(map[string]any); ok {
		if id, ok := m["id"].(string); ok {
			return id
		}
	}
	return ""
}

type toolContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type toolCallResult struct {
	Content           []toolContent `json:"content"`
	StructuredContent any           `json:"structuredContent,omitempty"`
	IsError           bool          `json:"isError,omitempty"`
}

const maxToolTextBytes = 200 * 1024

func toolSuccessResult(value any) toolCallResult {
	text := ""
	if value != nil {
		if b, err := json.MarshalIndent(value, "", "  "); err == nil {
			text = string(b)
		}
	}
	if len(text) > maxToolTextBytes {
		text = text[:maxToolTextBytes] + "\n... [输出已截断]"
	}
	return toolCallResult{
		Content:           []toolContent{{Type: "text", Text: text}},
		StructuredContent: value,
	}
}

func toolErrorResult(err error) toolCallResult {
	msg := err.Error()
	value := map[string]any{"error": msg}
	return toolCallResult{
		Content:           []toolContent{{Type: "text", Text: msg}},
		StructuredContent: value,
		IsError:           true,
	}
}

func canRead(info *AuthInfo) bool {
	return info != nil && (info.Scopes["read"] || info.Scopes["admin"])
}

func canExecute(info *AuthInfo) bool {
	if info == nil || (info.User.Role != "admin" && info.User.Role != "operator") {
		return false
	}
	return info.Scopes["execute"] || info.Scopes["admin"]
}

func canList(info *AuthInfo) bool {
	return canRead(info) || canExecute(info)
}

func canAccess(info *AuthInfo, def toolDefinition) bool {
	if info == nil {
		return false
	}
	switch def.scope {
	case "admin":
		return info.User.Role == "admin" && info.Scopes["admin"]
	case "execute":
		return canExecute(info)
	default:
		if !canRead(info) {
			return false
		}
		if def.role == "operator" {
			return info.User.Role == "admin" || info.User.Role == "operator"
		}
		return true
	}
}

func argString(args map[string]any, key string) string {
	v, ok := args[key]
	if !ok || v == nil {
		return ""
	}
	s, _ := v.(string)
	return strings.TrimSpace(s)
}

func argInt(args map[string]any, key string, fallback int) int {
	v, ok := args[key]
	if !ok || v == nil {
		return fallback
	}
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	case json.Number:
		i, _ := n.Int64()
		return int(i)
	}
	return fallback
}

func argInt64(args map[string]any, key string, fallback int64) int64 {
	v, ok := args[key]
	if !ok || v == nil {
		return fallback
	}
	switch n := v.(type) {
	case float64:
		return int64(n)
	case int64:
		return n
	case int:
		return int64(n)
	case json.Number:
		i, _ := n.Int64()
		return i
	}
	return fallback
}

func argStrings(args map[string]any, key string) []string {
	v, ok := args[key]
	if !ok || v == nil {
		return nil
	}
	raw, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
			out = append(out, strings.TrimSpace(s))
		}
	}
	return out
}

func argStringMap(args map[string]any, key string) map[string]string {
	v, ok := args[key]
	if !ok || v == nil {
		return map[string]string{}
	}
	raw, ok := v.(map[string]any)
	if !ok {
		return map[string]string{}
	}
	out := make(map[string]string, len(raw))
	for k, value := range raw {
		if value == nil {
			out[k] = ""
			continue
		}
		if s, ok := value.(string); ok {
			out[k] = s
			continue
		}
		out[k] = fmt.Sprint(value)
	}
	return out
}

func argBool(args map[string]any, key string) (bool, bool) {
	v, ok := args[key]
	if !ok || v == nil {
		return false, false
	}
	b, ok := v.(bool)
	return b, ok
}

func pageArgs(args map[string]any) (int, int) {
	page := argInt(args, "page", 1)
	size := argInt(args, "page_size", 20)
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 20
	}
	return page, size
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

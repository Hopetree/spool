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

type callMetaKey struct{}

func withCallMeta(ctx context.Context, meta CallMeta) context.Context {
	return context.WithValue(ctx, callMetaKey{}, meta)
}

func callMetaFromContext(ctx context.Context) CallMeta {
	meta, _ := ctx.Value(callMetaKey{}).(CallMeta)
	return meta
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
			// Stateless HTTP has no server-initiated notification channel; tools
			// only change with a server upgrade, which requires client refresh.
			"tools": map[string]any{"listChanged": false},
		},
		"serverInfo": map[string]any{
			"name":    "spool",
			"title":   "Spool 内网运维平台",
			"version": s.version,
		},
		"instructions": "Spool 是内网 Linux 运维平台，工具按平台功能分类（工具管理、流程管理、定时任务、执行管理等）。\n\n【推荐工作流】\n1) 先调用 spool_overview 确认当前用户/角色、资源规模和可用工具；2) 用 *_list 按名称或关键字查找目标 id：主机 hosts_list、工具 tools_list、流程 flows_list、定时任务 schedules_list、执行历史 executions_list；3) 用 *_get 读取详情、参数定义和默认主机，不要猜测 id 或参数名；4) 执行类工具 tools_run、flows_run、adhoc_run、schedules_run 返回 execution_id（同时返回同值 id 字段），随后用 executions_wait 等待终态，用 executions_get/events/log 查看结果；wait/get/events/log/cancel/rerun/retry 均同时接受 execution_id 或 id 参数（二者等价，推荐 execution_id）。\n\n【工具目录刷新】\n服务端升级可能新增或变更 MCP 工具；若 spool_overview.tools 中包含当前客户端工具列表没有的工具，请重新拉取 tools/list 或重连 MCP 客户端后再调用。本服务为无状态 HTTP，不会发送 tools/list_changed 推送通知。\n\n【权限与安全】\n操作员可管理工具、流程、定时任务并执行；主机/凭据写操作和主机测试仅管理员；平台环境变量可用 envars_list/envars_get 查询（敏感值不返回明文），增删改与批量导入仅管理员；通知渠道可用 notify_channels_list/notify_channels_get 查询（仅邮件，不返回 SMTP 地址或密码），增删改与测试发送仅管理员；通知对象用 notify_recipients_list 查询用户，测试和定时任务通知都发送到用户个人资料中的邮箱；定时任务的 notify_channel_ids 与 notify_user_ids 必须成对配置；文件传输 MCP 只读，仅 transfers_list/transfers_get，上传/下载/取消请使用 Web 控制台。params 的 key 必须与工具/流程参数名一致；敏感值可以传入，服务端加密保存且不写入审计。流程执行输入由节点 mapping.source=\"input\" 推导，input_name/input_label 必须唯一且推导出的 default 为空。平台 SP_ 环境变量自动注入工具、流程工具节点和临时命令执行（工具/流程显式同名参数优先）。cron 按服务器 SPOOL_TIMEZONE 解释。\n\n【问题反馈】\n使用过程中若发现工具描述与实际行为不符、参数说明有歧义、错误信息不清或返回结构异常，可向平台开发者反馈：\n1) 先调用 mcp_feedback_list 按 tool_name 或 keyword 搜索是否已有相似反馈，不要重复提交（传 same_token=true 可只看当前 Token 的反馈）；\n2) 确认是新问题后调用 mcp_feedback_submit 提交（所有有效 Token 可用，不要包含密码、Token、私钥等敏感值）；\n3) 管理员修复后可用 mcp_feedback_update 更新处理状态与处理备注（仅 admin scope + 管理员角色）。\n所有调用按真实用户写入审计。",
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
	result, err := def.handler(withCallMeta(ctx, meta), info, args)
	s.auditCall(ctx, info, params.Name, meta, err == nil, executionIDOf(params.Name, result))
	if err != nil {
		return successResponse(req.ID, toolErrorResultFor(params.Name, err))
	}
	return successResponse(req.ID, toolSuccessResult(result))
}

func (s *Service) auditCall(ctx context.Context, info *AuthInfo, toolName string, meta CallMeta, ok bool, executionID string) {
	if s.audit == nil || info == nil {
		return
	}
	summary := map[string]any{
		"source": "mcp", "tool": toolName, "client": meta.Client, "ok": ok,
		"token_id": info.TokenID, "token_name": info.TokenName,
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

func executionIDOf(toolName string, result any) string {
	switch toolName {
	case "tools_run", "flows_run", "adhoc_run", "schedules_run", "executions_rerun", "executions_retry":
	default:
		return ""
	}
	if m, ok := result.(map[string]any); ok {
		if id, ok := m["execution_id"].(string); ok {
			return id
		}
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

const feedbackErrorHint = "如果本次失败源于工具描述、参数说明或错误信息不清，请先调用 mcp_feedback_list 搜索相似反馈（不要重复提交），确认是新问题后用 mcp_feedback_submit 反馈。"

func shouldAddFeedbackHint(toolName, code string) bool {
	if strings.HasPrefix(toolName, "mcp_feedback_") {
		return false
	}
	switch code {
	case "validation_error", "error", "conflict", "not_found":
		return true
	}
	return false
}

func toolErrorResult(err error) toolCallResult {
	return toolErrorResultFor("", err)
}

func toolErrorResultFor(toolName string, err error) toolCallResult {
	info := classifyToolError(err)
	value := map[string]any{
		"error":   info.Message, // kept for clients that read the original string field
		"code":    info.Code,
		"message": info.Message,
	}
	if info.Hint != "" {
		value["hint"] = info.Hint
	}
	if len(info.Details) > 0 {
		value["details"] = info.Details
		for key, detail := range info.Details {
			value[key] = detail
		}
	}
	text := info.Message
	if shouldAddFeedbackHint(toolName, info.Code) {
		value["feedback_hint"] = feedbackErrorHint
		text += "\n\n提示：" + feedbackErrorHint
	}
	return toolCallResult{
		Content:           []toolContent{{Type: "text", Text: text}},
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
	case "any":
		return true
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

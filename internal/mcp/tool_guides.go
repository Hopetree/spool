package mcp

// toolGuides is the agent-facing documentation layer. It intentionally keeps
// the tool handlers small while giving every tool a consistent explanation of
// when to use it, what it returns, and where each parameter comes from.
type toolGuide struct {
	Description string
	Params      map[string]string
	Examples    []any
}

var toolGuides = map[string]toolGuide{
	"mcp_feedback_list": {
		Description: "用途：查询已上报的 MCP 问题反馈，用于上报前查重和查看处理进度。场景：准备调用 mcp_feedback_submit 前，先用 keyword、tool_name 或 category 搜索是否已有相似问题；已被标记 resolved 的问题说明已处理，ignored 通常无需重复提交；也可传 same_token=true 查看当前 Token 提交过的记录及处理备注（按 Token 而非用户区分 Agent）。所有有效 Token 均可调用。返回：反馈 id、分类、优先级、工具名、标题、详情、建议、状态、处理备注、same_token、创建/更新时间，以及按状态统计 status_counts。下一步：确认没有相似反馈后再调用 mcp_feedback_submit；已有相似问题时不要重复提交。",
		Params: map[string]string{
			"keyword":    "按标题、详情、建议、工具名或处理备注模糊搜索相似问题。",
			"tool_name":  "按相关 MCP 工具名精确过滤，例如 flows_create。",
			"category":   "问题分类：description_mismatch（描述/返回与实际不符）、ambiguous_params（参数或用法说明有歧义）、unclear_error（报错信息不清）、missing_capability（缺少工具/参数/能力）、runtime_error（工具调用异常或结果异常）、other（其他）。",
			"severity":   "优先级：low（低：仅文案/示例/易用性优化，不阻断任务）、medium（中：额外试错或绕路，但能完成）、high（高：阻断任务、频繁失败或可能造成错误结果）。",
			"status":     "处理状态：open（待处理）、in_progress（处理中）、resolved（已解决）、ignored（已忽略）。",
			"same_token": "true 只看当前 Token 提交的反馈，默认 false 查看全部；按 Token 而非用户区分 Agent。",
			"page":       "页码，从 1 开始；默认 1。",
			"page_size":  "每页数量，1-100，默认 20。",
		},
		Examples: []any{map[string]any{"tool_name": "flows_create", "keyword": "mapping", "page_size": 10}},
	},
	"mcp_feedback_submit": {
		Description: "用途：向平台开发者上报使用 Spool MCP 时发现的问题，例如工具描述与实际行为不符、参数含义/格式/取值有歧义、错误信息或返回结构不清、缺少必要说明或能力、工具调用或结果异常。提交前必须先调用 mcp_feedback_list 按 tool_name 或 keyword 搜索是否已有相似反馈，不要重复提交相同问题；如已有相似记录，可关注其状态和处理备注。所有有效 Token（含只读）均可调用；提交后记录到平台，由管理员在 Web 控制台“MCP 反馈”页查看处理。场景：你因工具描述或参数 schema 不清晰而频繁试错、收到难以理解的报错、或确认文档与实际不一致时。注意：每次聚焦一个问题；不要提交密码、Token、私钥或其他敏感值；本工具只记录反馈，不会触发执行或修改资源。返回：反馈 id、初始状态 open、创建时间和确认说明。",
		Params: map[string]string{
			"category":   "问题分类（按优先级顺序判断）：description_mismatch 描述/返回与实际不符；ambiguous_params 参数名/类型/格式/必填性/来源或用法说明有歧义、不清晰；unclear_error 报错信息/错误码/校验提示不清，无法判断如何修正；missing_capability 缺少工具/参数/批量或查询能力；runtime_error 工具调用异常、超时、权限或返回结果异常；other 以上都不符合（需在 detail 说明）。",
			"severity":   "优先级：low 低=仅文案/示例/易用性优化，不影响正确调用；medium 中=容易误解、需要额外试错或绕路，但仍能完成任务（省略默认）；high 高=阻断任务、频繁失败、无可靠绕过方式，或可能造成错误执行/结果。",
			"tool_name":  "相关 MCP 工具名，例如 flows_create、tools_run；对整体 MCP 使用的反馈可省略。",
			"title":      "问题标题，简明概括，最多 120 字。",
			"detail":     "问题详情：你当时想做什么、实际发生了什么、与工具描述或预期的差异；最多 4000 字。",
			"suggestion": "可选：你希望工具描述、参数 schema 或返回结果如何改进；最多 2000 字。",
		},
		Examples: []any{
			map[string]any{
				"category": "ambiguous_params", "severity": "medium", "tool_name": "flows_create",
				"title":      "mapping.source=node 的参数格式不明确",
				"detail":     "flows_get 返回 mapping 使用 ref_node_id/ref_param，但 create 示例没有展示嵌套结构，我连续两次猜错字段。",
				"suggestion": "在 inputSchema.examples 中补充 source=node 的完整 mapping 示例。",
			},
			map[string]any{
				"category": "unclear_error", "severity": "high", "tool_name": "schedules_create",
				"title":      "通知配置校验失败但未指出缺失字段",
				"detail":     "配置 notify_channel_ids 后调用 schedules_create 返回「参数错误」，没有说明必须同时传 notify_user_ids，导致反复重试仍无法完成创建。",
				"suggestion": "在错误信息中明确缺失 notify_user_ids，并附 notify_recipients_list 提示。",
			},
		},
	},
	"mcp_feedback_update": {
		Description: "用途：更新 MCP 问题反馈的处理状态与处理备注，供平台开发者/管理员在修复工具描述、参数 schema、错误信息或能力后关闭反馈。权限：仅 admin scope + 管理员角色可用；操作员和只读 Token 看不到本工具。场景：先用 mcp_feedback_list 定位反馈 id（建议按 tool_name、category 或 status=open/in_progress 过滤），修复后调用本工具将状态改为 resolved 或 ignored，并在 resolution_note 记录修复版本/变更内容。注意：省略的字段保留原值；status 只能是 open、in_progress、resolved、ignored；resolution_note 传空字符串表示清空。返回：反馈 id、标题、工具名、分类、优先级、最新状态、处理备注、更新时间与处理人。",
		Params: map[string]string{
			"id":              "反馈 ID，来自 mcp_feedback_list 返回的 items[].id。",
			"status":          "处理状态：open（待处理）、in_progress（处理中）、resolved（已解决）、ignored（已忽略）；省略保留当前状态。",
			"resolution_note": "处理备注，记录修复内容、发布版本或忽略原因；省略保留原备注，传空字符串清空；最多 2000 字。",
		},
		Examples: []any{map[string]any{
			"id": "<mcp_feedback_list 返回的 id>", "status": "resolved",
			"resolution_note": "已在 v1.10.0 补充 mapping source=node 的完整示例。",
		}},
	},
	"spool_overview": {
		Description: "用途：首次接入或不确定平台有哪些资源时先调用。返回：平台版本、当前用户与角色、主机/工具/流程/定时任务/环境变量/执行数量、当前 Token 可调用的工具名、catalog 字段（tool_count 与 refresh_hint，提示客户端工具清单过期时需重新拉取 tools/list 或重连）以及 feedback 字段（说明如何通过 mcp_feedback_list / mcp_feedback_submit 上报 MCP 使用问题）。平台 SP_ 环境变量会在工具执行、流程工具节点和临时命令中自动注入，工具/流程显式同名参数优先。下一步：根据结果选择列表工具；需要确认权限时看 user.role 和 tools；若 tools 中出现客户端没有的工具，先重连或刷新 tools/list；使用中发现问题时按 feedback 指引先查重再反馈。",
	},
	"hosts_list": {
		Description: "用途：查询主机并获取执行目标。场景：执行工具、流程或临时命令前需要 host_ids，或用户按名称/标签/分组找主机。返回：主机 id、名称、地址、端口、分组、标签、启用状态和能力探测结果；不含凭据密钥。下一步：用 hosts_get 看详情。",
		Params: map[string]string{
			"keyword":   "按主机名称或地址模糊搜索；不知道主机 ID 时先用名称搜索。",
			"group_id":  "主机分组 ID，来自 host_groups_list；只返回该分组主机。",
			"tag":       "按标签精确过滤，例如 prod、web。",
			"enabled":   "true 只看启用主机，false 只看停用主机；省略返回全部。",
			"page":      "页码，从 1 开始；默认 1。",
			"page_size": "每页数量，1-100，默认 20；需要全部主机时可设为 100。",
		},
	},
	"hosts_get": {
		Description: "用途：按主机 ID 查看一台主机的完整信息。场景：执行前确认地址、分组、标签、启用状态或最近测试结果。返回：主机详情、环境能力、最近测试时间和指纹状态。",
		Params:      map[string]string{"id": "主机 ID，来自 hosts_list 的 id 字段。"},
	},
	"host_groups_list": {
		Description: "用途：查询主机分组及每组主机数量。场景：需要筛选主机、创建主机或解释分组结构时。返回：分组 id、名称、说明、主机数；分组 id 可作为 hosts_list.group_id。",
	},
	"credentials_list": {
		Description: "用途：查询凭据元数据，供创建主机或理解主机认证方式时引用。返回：凭据 id、名称、认证类型、登录用户名、说明；绝不返回密码、私钥或口令。权限：操作员及以上可查看，写操作仅管理员。",
	},
	"tools_list": {
		Description: "用途：查找工具并获取工具 ID。场景：用户说“执行某个工具/备份/巡检”但不知道 ID，或需要按分类、Shell/Python、启用状态筛选。返回：工具 id、名称、分类、类型、参数数量、默认执行主机、当前版本；默认不返回完整参数定义（列表更轻量），需要时传 include_params=true 或调用 tools_get。下一步：tools_get 查看脚本和完整参数，tools_run 执行。",
		Params: map[string]string{
			"keyword":        "按工具名称、描述或脚本内容模糊搜索；优先用用户提到的工具名搜索。",
			"category":       "分类路径，例如 运维/巡检；前缀匹配由后端处理。",
			"uncategorized":  "true 只看默认分类（未分类）工具。",
			"type":           "脚本类型：shell 或 python。",
			"enabled":        "true 只看启用工具，false 只看停用工具。",
			"include_params": "true 时返回完整参数定义；默认 false，列表更轻量。执行前需要参数名时建议用 tools_get。",
			"page":           "页码，从 1 开始；默认 1。",
			"page_size":      "每页数量，1-100，默认 20。",
		},
		Examples: []any{map[string]any{"keyword": "备份", "page_size": 20}},
	},
	"tools_get": {
		Description: "用途：读取工具当前版本的完整定义。场景：执行前确认参数名、必填项、默认主机和超时；修改工具前读取完整脚本。返回：工具基本信息、当前版本脚本、参数定义、默认执行主机、超时和 sudo 设置。下一步：tools_run 执行，tools_update 修改。",
		Params:      map[string]string{"id": "工具 ID，来自 tools_list 的 id 字段。"},
	},
	"tools_versions_list": {
		Description: "用途：查询工具的全部不可变版本。场景：版本对比、选择回滚版本、查看历史脚本或变更说明。返回：版本号、脚本、参数、默认主机、变更说明、创建人和时间。下一步：tools_rollback 回滚到指定版本。",
		Params:      map[string]string{"tool_id": "工具 ID，来自 tools_list；不是版本 ID。"},
	},
	"tools_references": {
		Description: "用途：查询工具被哪些流程节点和定时任务引用。场景：删除工具前检查影响面，或修改工具前评估受影响流程。返回：引用该工具的流程和定时任务列表。删除工具前应先调用本工具。",
		Params:      map[string]string{"id": "工具 ID，来自 tools_list 的 id 字段。"},
	},
	"flows_list": {
		Description: "用途：查找流程并获取流程 ID。场景：用户说“执行某个流程/发布/备份流程”但不知道 ID。返回：流程 id、名称、分类、描述、工具节点数 node_count（仅 type=tool，不含 start/gateway）、全部节点数 total_node_count、连线数、执行输入、启用状态。下一步：flows_get 查看图结构，flows_run 执行。",
		Params: map[string]string{
			"keyword":       "按流程名称、描述或节点工具名模糊搜索。",
			"category":      "分类路径，例如 运维/发布。",
			"uncategorized": "true 只看默认分类流程。",
			"enabled":       "true 只看启用流程，false 只看停用流程。",
			"page":          "页码，从 1 开始；默认 1。",
			"page_size":     "每页数量，1-100，默认 20。",
		},
		Examples: []any{map[string]any{"keyword": "发布", "page_size": 20}},
	},
	"flows_get": {
		Description: "用途：读取流程完整图定义。场景：执行前确认流程输入；修改前获取 nodes/edges/mapping；排查节点参数来源。返回：start/tool/gateway 节点、各节点 join_mode、连线、节点工具、参数映射、流程执行输入、param_sources（每个执行输入绑定到哪个节点的哪个工具参数）、最大执行时长。流程输入由节点 mapping.source=\"input\" 推导，没有独立 params 入参。下一步：flows_run 执行，flows_update 修改。",
		Params:      map[string]string{"id": "流程 ID，来自 flows_list 的 id 字段。"},
	},
	"schedules_list": {
		Description: "用途：查找定时任务并获取任务 ID。场景：用户说“某个定时任务/每天几点跑的任务”但不知道 ID，或需要看下次运行时间。返回：任务 id、名称、分类、cron、执行对象、参数、启用状态、下次运行时间（Unix 毫秒）。cron 按服务器 SPOOL_TIMEZONE 解释。下一步：schedules_get 看详情，schedules_run 立即执行。",
		Params: map[string]string{
			"keyword":     "按任务名称模糊搜索。",
			"category":    "分类路径，例如 运维/发布/日常。",
			"target_kind": "执行对象类型：tool 或 flow。",
			"target_name": "执行对象名称，例如工具名或流程名；用于按资产筛选任务。",
			"enabled":     "true 只看启用任务，false 只看停用任务。",
			"page":        "页码，从 1 开始；默认 1。",
			"page_size":   "每页数量，1-100，默认 20。",
		},
	},
	"schedules_get": {
		Description: "用途：按 ID 查看定时任务完整配置。场景：修改任务前读取当前值，或解释任务为什么没有触发。返回：cron、执行对象、参数、主机、并发策略、通知渠道、通知对象、启用状态、上次/下次运行时间（Unix 毫秒）。cron 按服务器 SPOOL_TIMEZONE 解释。",
		Params:      map[string]string{"id": "定时任务 ID，来自 schedules_list 的 id 字段。"},
	},
	"schedules_next_runs": {
		Description: "用途：预览某个定时任务未来的运行时间。场景：确认 cron 的实际触发时间。返回：Unix 毫秒 items、同序 ISO 字符串 iso_items 和时区 timezone。下一步：如果不满意，用 schedules_get 查看配置后 schedules_update。",
		Params: map[string]string{
			"id":    "定时任务 ID，来自 schedules_list。",
			"count": "预览数量，1-20，默认 5。",
		},
	},
	"notify_channels_list": {
		Description: "用途：查询可用于定时任务通知的邮件渠道元数据。场景：创建/更新定时任务需要 notify_channel_ids 时。返回：渠道 id、名称、类型（email）、启用状态、是否有 SMTP 密码；不返回 SMTP 地址或密码。通知对象是用户，不在渠道里配置。权限：只读及以上。下一步：把渠道 id 放入 schedules_create/schedules_update 的 notify_channel_ids，并在 notify_user_ids 选择用户；管理员可用 notify_channels_create/update/delete/test 管理渠道。",
	},
	"notify_recipients_list": {
		Description: "用途：查询可作为定时任务通知对象的平台用户。场景：创建/更新定时任务需要 notify_user_ids 时；确认哪些用户已配置接收邮箱。返回：用户 id、用户名、显示名、启用状态、是否已配置邮箱；不返回邮箱地址。权限：只读及以上。下一步：把用户 id 放入 schedules_create/schedules_update 的 notify_user_ids。",
	},
	"notify_channels_get": {
		Description: "用途：按 ID 查看单个通知渠道的元数据。场景：确认渠道名称和启用状态，或执行更新前读取 ID。返回：渠道 id、名称、类型、启用状态、是否有 SMTP 密码；不返回 SMTP 地址或密码。权限：只读及以上。",
		Params:      map[string]string{"id": "通知渠道 ID，来自 notify_channels_list。"},
	},
	"notify_channels_create": {
		Description: "用途：新增邮件通知渠道（仅管理员）。场景：为定时任务准备 SMTP 发信配置。返回：新渠道 id、名称、类型、启用状态。注意：secret 只写入不返回；收件人由定时任务选择用户，不在渠道中配置。",
		Params: map[string]string{
			"name":    "渠道名称，平台内唯一。",
			"type":    "渠道类型，目前仅支持 email。",
			"enabled": "是否启用，默认 true。",
			"secret":  "SMTP 密码或授权码；只写入，不会在响应中返回，留空表示不使用认证。",
			"email":   "SMTP 配置对象：host、port、username、from、from_name、tls（ssl/starttls/none）；不含收件人。",
		},
	},
	"notify_channels_update": {
		Description: "用途：更新邮件通知渠道（仅管理员）。场景：改名、调整 SMTP 配置、轮换密码、启停渠道。返回：更新后的渠道元数据。注意：省略字段保留原值；secret 留空表示不修改。",
		Params: map[string]string{
			"id":      "通知渠道 ID，来自 notify_channels_list。",
			"name":    "新名称；省略保留原值。",
			"type":    "新类型；目前仅支持 email，省略保留原类型。",
			"enabled": "是否启用；省略保留原状态。",
			"secret":  "新 SMTP 密码；留空保持原值。",
			"email":   "完整 SMTP 配置对象；省略保留原配置。",
		},
	},
	"notify_channels_delete": {
		Description: "用途：删除通知渠道（仅管理员）。场景：渠道废弃或 SMTP 配置失效。返回：deleted=true。注意：引用该渠道的定时任务之后不会再收到通知；删除不可恢复。",
		Params:      map[string]string{"id": "通知渠道 ID，来自 notify_channels_list。"},
	},
	"notify_channels_test": {
		Description: "用途：向指定通知渠道发送一条测试邮件（仅管理员）。场景：新增或修改渠道后验证 SMTP 配置是否可用。必须提供 user_id，测试邮件会发送到该用户个人资料中的邮箱。返回：ok=true 和响应摘要。",
		Params: map[string]string{
			"id":      "通知渠道 ID，来自 notify_channels_list。",
			"user_id": "测试接收用户 ID，来自 notify_recipients_list；该用户必须启用且已配置邮箱。",
		},
	},
	"executions_list": {
		Description: "用途：查询执行历史并获取 execution_id。场景：用户问“刚才执行成功了吗”“某工具/流程/定时任务的历史”“最近的临时命令”。返回：执行 id（与 execution_id 为同一 ID）、类型、状态、名称、主机数、创建人、时间；可按资产和状态筛选。权限：只读用户（viewer）不返回临时命令内容，keyword 也不匹配命令内容。下一步：executions_get 看结果，executions_events/log 看输出；这些工具同时接受 execution_id 或 id 参数。",
		Params: map[string]string{
			"kind":        "执行类型：tool、flow 或 adhoc。查工具历史用 tool，流程用 flow，临时命令用 adhoc。",
			"status":      "状态：queued、running、success、partial、failed、cancelled、interrupted。",
			"ref_id":      "工具或流程 ID；只查某个资产的历史。工具 ID 来自 tools_list，流程 ID 来自 flows_list。",
			"schedule_id": "定时任务 ID；只查某个定时任务触发的历史。",
			"scheduled":   "true 只看定时任务触发，false 排除定时任务触发。",
			"created_by":  "创建用户 ID，来自 users_list 或执行记录。",
			"keyword":     "按执行名称或临时命令内容模糊搜索；只读用户仅匹配执行名称。",
			"from":        "开始时间，Unix 毫秒，包含边界。",
			"to":          "结束时间，Unix 毫秒，包含边界。",
			"page":        "页码，从 1 开始；默认 1。",
			"page_size":   "每页数量，1-100，默认 20。",
		},
		Examples: []any{map[string]any{"kind": "tool", "status": "failed", "page_size": 10}},
	},
	"executions_get": {
		Description: "用途：按执行 ID 查看一次执行的完整结果。参数 execution_id 与 id 等价，二选一即可。场景：确认成功/失败、查看每台主机退出码、查看节点/步骤结果。返回：执行摘要（含 execution_id 与同值 id）、主机结果、节点/步骤结果、step_summary（按状态计数）、failed_nodes（失败节点摘要）、普通参数；敏感参数值不会返回，只读用户不返回临时命令内容。下一步：需要输出时用 executions_log 或 executions_events。",
		Params: map[string]string{
			"execution_id": "执行 ID（推荐；与 id 等价，二选一），来自执行类工具返回的 execution_id/id 或 executions_list 的 id 字段。",
			"id":           "执行 ID 的旧参数名（与 execution_id 等价，兼容保留）。",
		},
	},
	"executions_events": {
		Description: "用途：增量读取执行事件，适合跟踪运行过程和实时输出。参数 execution_id 与 id 等价，二选一即可。场景：执行还在 running 时轮询新事件，或按主机/节点定位输出。返回：事件序号、类型、主机/节点、stdout/stderr 片段。下一步：用 after_seq 继续读取；结束后可用 executions_log 取完整文本。",
		Params: map[string]string{
			"execution_id": "执行 ID（推荐；与 id 等价，二选一），来自执行类工具返回的 execution_id/id 或 executions_list。",
			"id":           "执行 ID 的旧参数名（与 execution_id 等价，兼容保留）。",
			"after_seq":    "只返回序号大于该值的事件；首次传 0，后续传上一批的最大 seq。",
			"limit":        "最多返回事件数，默认 500，最大 2000。",
			"host_run":     "可选：只看某台主机的输出；ID 来自 executions_get 的 host_runs[].id。",
			"step_run":     "可选：只看某个流程节点的输出；ID 来自 executions_get 的 step_runs[].id。",
		},
	},
	"executions_log": {
		Description: "用途：读取执行的文本日志。参数 execution_id 与 id 等价，二选一即可。场景：查看完整 stdout/stderr、排查失败原因、下载日志内容。返回：日志文本和是否截断。比 executions_events 更适合一次性查看最终输出。",
		Params: map[string]string{
			"execution_id": "执行 ID（推荐；与 id 等价，二选一），来自执行类工具返回的 execution_id/id 或 executions_list。",
			"id":           "执行 ID 的旧参数名（与 execution_id 等价，兼容保留）。",
			"host_run":     "可选：只看某台主机的日志；ID 来自 executions_get 的 host_runs[].id。",
			"step_run":     "可选：只看某个流程节点的日志；ID 来自 executions_get 的 step_runs[].id。",
			"max_bytes":    "最大返回字节数，默认 200000，最大 1000000；日志过大时会被截断。",
		},
	},
	"transfers_list": {
		Description: "用途：查询文件上传/下载历史。场景：用户问“文件传成功了吗”“最近的传输记录”。返回：传输 id、方向、文件名、大小、目标数、状态、创建人和时间。注意：MCP 文件传输只读，不提供上传、下载或取消；需要传输文件请使用 Web 控制台。",
		Params: map[string]string{
			"keyword":   "按文件名、远端路径、主机名或操作人模糊搜索。",
			"direction": "方向：upload 或 download。",
			"status":    "状态：success、partial、failed、running、cancelled。",
			"from":      "开始时间，Unix 毫秒。",
			"to":        "结束时间，Unix 毫秒。",
			"page":      "页码，从 1 开始；默认 1。",
			"page_size": "每页数量，1-100，默认 20。",
		},
	},
	"transfers_get": {
		Description: "用途：按 ID 查看一次文件传输的结果。场景：确认每台主机是否成功、失败原因和进度。返回：传输摘要和每台主机的进度/错误。",
		Params:      map[string]string{"id": "传输 ID，来自 transfers_list 的 id 字段。"},
	},
	"audit_list": {
		Description: "用途：查询人为操作审计记录。场景：管理员排查谁在什么时候修改了资源、执行了什么操作。返回：审计 id、时间、操作人、动作、资源、摘要、IP。仅 admin 角色且 Token 具备 admin scope 可用。",
		Params: map[string]string{
			"actor_id":      "操作人用户 ID，来自 users_list。",
			"action":        "动作名，例如 login、tool.update、execution.start、transfer.upload。",
			"resource_type": "资源类型，例如 host、tool、flow、execution、schedule、mcp_token。",
			"keyword":       "关键字，匹配操作人、资源名、动作、摘要或 IP。",
			"from":          "开始时间，Unix 毫秒。",
			"to":            "结束时间，Unix 毫秒。",
			"page":          "页码，从 1 开始；默认 1。",
			"page_size":     "每页数量，1-100，默认 20。",
		},
	},
	"users_list": {
		Description: "用途：查询平台用户及角色/启用状态。场景：管理员需要用户 ID 做审计筛选，或确认账号状态。返回：用户 id、用户名、显示名、角色、启用状态；不含邮箱地址、密码哈希或会话。仅 admin 角色且 Token 具备 admin scope 可用。",
	},
	"hosts_test": {
		Description: "用途：测试主机 SSH 连通性并刷新环境能力/指纹。场景：执行前确认主机可达，或指纹变化后需要重新信任。返回：连通结果、延迟、用户、OS、SFTP 能力、指纹；平台默认 strict，未知或变化的指纹会返回 code=host_key_mismatch，并在 structuredContent.details/actual/key_type 中给出实际指纹。权限：仅管理员。下一步：确认指纹可信后调用 hosts_fingerprint_update，再重新测试。",
		Params:      map[string]string{"id": "主机 ID，来自 hosts_list 的 id 字段。"},
	},
	"tools_run": {
		Description: "用途：执行工具当前版本。场景：用户明确要运行某个工具，并且已经知道工具 ID。返回：execution_id、状态、目标主机数；随后用 executions_wait 等待，或 executions_get/events/log 查看结果。注意：先用 tools_get 确认参数名；params 的 key 必须与工具参数名一致；敏感值可以传，会加密保存且不写入审计。执行时会自动注入平台 SP_ 环境变量，params 中显式同名参数优先。",
		Params: map[string]string{
			"tool_id":         "工具 ID，来自 tools_list 的 id 字段；不要用工具名称代替。",
			"host_ids":        "目标主机 ID 数组，来自 hosts_list；省略或为空时使用工具当前版本的默认执行主机。",
			"params":          "工具参数键值对，key 必须与 tools_get 返回的 version.params[].name 一致；未传的参数使用默认值；敏感参数可传，服务端加密保存。",
			"idempotency_key": "可选幂等键，最长 128 字符；同一 Token 用相同 key 重试会返回第一次的 execution_id，避免重复执行。",
		},
		Examples: []any{map[string]any{"tool_id": "<tools_list 返回的 id>", "host_ids": []string{"<hosts_list 返回的 id>"}, "params": map[string]string{"ENV": "prod"}}},
	},
	"flows_run": {
		Description: "用途：执行流程。场景：用户明确要运行某个流程，并且已经知道流程 ID。返回：execution_id、状态、主机数；后续用 executions_wait 等待，executions_get/events/log 查看节点结果。注意：先用 flows_get 确认执行输入名；host_ids 由流程节点配置决定，本工具不接收主机。敏感输入可传，会加密保存且不写入审计。流程工具节点会自动注入平台 SP_ 环境变量，节点显式参数优先。",
		Params: map[string]string{
			"flow_id":         "流程 ID，来自 flows_list 的 id 字段；不要用流程名称代替。",
			"params":          "流程执行输入键值对，key 必须与 flows_get 返回的流程输入名一致；未传的输入按流程定义处理；敏感输入可传并加密保存。",
			"idempotency_key": "可选幂等键，最长 128 字符；同一 Token 用相同 key 重试会返回第一次的 execution_id。",
		},
		Examples: []any{map[string]any{"flow_id": "<flows_list 返回的 id>", "params": map[string]string{"ENV": "prod"}}},
	},
	"adhoc_run": {
		Description: "用途：在一批主机上执行临时 shell 命令，不创建工具。场景：一次性排查、查看系统状态、执行简单命令。返回：execution_id、状态、主机数；随后用 executions_wait 等待，executions_get/events/log 查看输出。注意：执行时自动注入平台 SP_ 环境变量；命令会写入执行记录；需要复用或需要参数化时应先创建工具再 tools_run。",
		Params: map[string]string{
			"command":         "要执行的 shell 命令，最长 20000 字符；不要包含交互式命令。",
			"host_ids":        "目标主机 ID 数组，来自 hosts_list；必填且至少一台。",
			"timeout_sec":     "超时秒数，1-86400，默认 300。",
			"sudo":            "是否用 sudo -n 执行，默认 false。",
			"idempotency_key": "可选幂等键；同一 Token 用相同 key 重试会返回第一次的 execution_id。",
		},
	},
	"executions_cancel": {
		Description: "用途：取消整个执行，或只取消某台主机的执行。参数 execution_id 与 id 等价，二选一即可。场景：执行卡住、误触发或不再需要。返回：cancel_requested 状态；取消是异步的，下一步用 executions_wait 等待终态，用 executions_get 确认结果。",
		Params: map[string]string{
			"execution_id": "执行 ID（推荐；与 id 等价，二选一），来自执行类工具返回值或 executions_list。",
			"id":           "执行 ID 的旧参数名（与 execution_id 等价，兼容保留）。",
			"host_run_id":  "可选：只取消该主机；ID 来自 executions_get 的 host_runs[].id，省略则取消整个执行。",
		},
	},
	"executions_rerun": {
		Description: "用途：基于历史执行重新提交一次。参数 execution_id 与 id 等价，二选一即可。场景：失败后重试，或按原目标和参数再跑一次。工具/流程使用当前版本，临时命令复用原命令。返回：新的 execution_id（同时含同值 id）；下一步用 executions_wait 等待。",
		Params: map[string]string{
			"execution_id":    "要重跑的历史执行 ID（推荐；与 id 等价，二选一），来自 executions_list。",
			"id":              "要重跑的历史执行 ID 的旧参数名（与 execution_id 等价，兼容保留）。",
			"idempotency_key": "可选幂等键；避免重复重跑。",
		},
	},
	"executions_retry": {
		Description: "用途：从失败节点继续执行一个失败的流程（kind=flow，状态 failed/partial）。参数 execution_id 与 id 等价，二选一即可。场景：流程中某个工具节点失败，更新工具或外部条件恢复后只想重跑失败部分。返回：原 execution_id（同时含同值 id）、当前状态和 retried_nodes（失败节点 ID）。行为：沿用原执行快照；失败节点在其全部目标主机上重跑，已成功节点不会重新执行；本次可能运行的节点使用工具当前最新版本，并重新注入当前平台 SP_ 环境变量；重试在同一个执行记录中继续，可用 executions_wait/events/log 观察。注意：仅流程支持；普通工具请用 executions_rerun。",
		Params: map[string]string{
			"execution_id": "失败的流程执行 ID（推荐；与 id 等价，二选一），来自 executions_list，先确认 kind=flow 且 status=failed/partial。",
			"id":           "失败的流程执行 ID 的旧参数名（与 execution_id 等价，兼容保留）。",
		},
	},
	"executions_wait": {
		Description: "用途：等待执行进入终态，避免 Agent 自己高频轮询。参数 execution_id 与 id 等价，二选一即可；timeout_sec 必须在 1-120 之间，越界返回 validation_error 而不会静默回退默认值。场景：刚调用 tools_run/flows_run/adhoc_run/schedules_run 后需要结果。返回：执行摘要（含 execution_id 与同值 id）和最终状态；超时返回当前状态并带 timed_out=true。下一步：用 executions_get/events/log 查看详细输出。",
		Params: map[string]string{
			"execution_id": "执行 ID（推荐；与 id 等价，二选一），来自执行类工具返回值或 executions_list。",
			"id":           "执行 ID 的旧参数名（与 execution_id 等价，兼容保留）。",
			"timeout_sec":  "最长等待秒数，必须在 1-120 之间，默认 30；越界返回 validation_error；超时不会取消执行。",
		},
	},
	"schedules_run": {
		Description: "用途：立即触发一个已存在的定时任务。场景：用户要求“现在跑一次这个定时任务”，但不修改 cron。返回：execution_id；不会修改任务的 cron 或上次运行时间。下一步：executions_wait 等待结果。",
		Params: map[string]string{
			"schedule_id":     "定时任务 ID，来自 schedules_list 的 id 字段。",
			"idempotency_key": "可选幂等键；避免重复触发。",
		},
	},
	"hosts_create": {
		Description: "用途：新增一台主机（仅管理员）。场景：接入新的 SSH 主机。返回：新主机 id 和主机信息。下一步：hosts_test 测试连通性；平台默认 strict，首次测试会返回实际指纹，确认可信后用 hosts_fingerprint_update 记录，再重新测试；hosts_update 修改；创建工具/流程时引用主机 id。",
		Params: map[string]string{
			"name":          "主机名称，平台内唯一，建议用业务可识别的名称。",
			"address":       "主机 IP 或域名。",
			"port":          "SSH 端口，1-65535，默认 22。",
			"group_id":      "可选：主机分组 ID，来自 host_groups_list；省略表示未分组。",
			"credential_id": "必填：凭据 ID，来自 credentials_list；凭据决定登录用户名和密码/私钥。",
			"enabled":       "是否启用，默认 true；停用主机不能被选择执行。",
			"note":          "备注，最多 500 字。",
			"tags":          "标签数组，例如 [\"prod\",\"web\"]；用于 hosts_list 过滤。",
		},
	},
	"hosts_update": {
		Description: "用途：更新主机信息（仅管理员）。场景：改名、换地址/端口、换凭据、调整分组/标签或启停。返回：更新后的主机。注意：先 hosts_get 读取当前值；name/address/credential_id 必填；省略 port/enabled/group_id/note/tags 时保留原值；修改 address 或 port 会清除已记录的主机指纹，必须重新 hosts_test 并确认新指纹。",
		Params: map[string]string{
			"id":            "要更新的主机 ID，来自 hosts_list。",
			"name":          "主机名称，平台内唯一。",
			"address":       "主机 IP 或域名；修改后会清除已记录的指纹，需要重新测试并确认。",
			"port":          "SSH 端口；省略或 0 时保留原端口；修改后会清除已记录的指纹，需要重新测试并确认。",
			"group_id":      "主机分组 ID；省略保留原分组，传空字符串表示移到未分组。",
			"credential_id": "登录凭据 ID，来自 credentials_list。",
			"enabled":       "是否启用；省略保留原状态。",
			"note":          "备注；省略保留原备注。",
			"tags":          "标签数组；省略保留原标签，传空数组表示清空。",
		},
	},
	"hosts_delete": {
		Description: "用途：删除主机（仅管理员）。场景：主机下线且不再使用。返回：deleted=true。注意：执行历史中的主机快照会保留；删除前确认没有运行中的执行。",
		Params:      map[string]string{"id": "主机 ID，来自 hosts_list；删除不可恢复。"},
	},
	"hosts_import": {
		Description: "用途：批量创建主机（仅管理员）。场景：一次性导入多台主机。返回：created 成功列表、failures 失败列表（含行号和错误），逐行处理不会因单行失败中断；单次最多 500 行。",
		Params: map[string]string{
			"rows": "主机数组，最多 500 行；每项字段同 hosts_create：name、address、credential_id 必填，可选 port/group_id/enabled/note/tags。",
		},
	},
	"hosts_fingerprint_update": {
		Description: "用途：在确认指纹变化后更新主机可信指纹（仅管理员）。场景：hosts_test 返回 host_key_mismatch，且用户确认新指纹可信。返回：更新后的主机。不要在不确认来源的情况下信任新指纹。",
		Params: map[string]string{
			"id":          "主机 ID，来自 hosts_list。",
			"fingerprint": "新的主机指纹，来自 hosts_test 错误详情中的 actual 字段。",
			"key_type":    "密钥类型，来自 hosts_test 错误详情中的 key_type 字段，例如 ssh-ed25519。",
		},
	},
	"host_groups_create": {
		Description: "用途：新增主机分组（仅管理员）。场景：按业务/环境组织主机。返回：新分组 id、名称、说明。下一步：hosts_create/hosts_update 使用 group_id。",
		Params:      map[string]string{"name": "分组名称，平台内唯一。", "description": "可选说明。"},
	},
	"host_groups_update": {
		Description: "用途：更新主机分组名称或说明（仅管理员）。场景：分组改名或补充说明。返回：更新后的分组。",
		Params: map[string]string{
			"id":          "分组 ID，来自 host_groups_list。",
			"name":        "新分组名称，平台内唯一。",
			"description": "新说明；省略会清空说明。",
		},
	},
	"host_groups_delete": {
		Description: "用途：删除主机分组（仅管理员）。场景：分组不再使用。返回：deleted=true。注意：组内主机会变为未分组，不会被删除。",
		Params:      map[string]string{"id": "分组 ID，来自 host_groups_list。"},
	},
	"credentials_create": {
		Description: "用途：新增密码或私钥凭据（仅管理员）。场景：新增主机前准备登录凭据。返回：凭据 id 和元数据；secret/passphrase 只写入，不会在响应中返回。下一步：hosts_create/hosts_update 引用该 id。",
		Params: map[string]string{
			"name":        "凭据名称，平台内唯一。",
			"auth_type":   "认证方式：password（密码）或 private_key（私钥）。",
			"username":    "SSH 登录用户名，例如 root。",
			"secret":      "密码或私钥正文；只写入，不返回。",
			"passphrase":  "可选：私钥口令；仅 private_key 使用。",
			"description": "可选说明。",
		},
	},
	"credentials_update": {
		Description: "用途：更新凭据元数据或密钥（仅管理员）。场景：轮换密码/私钥、改名或改说明。返回：更新后的凭据元数据，不含密钥。注意：secret/passphrase 留空表示保持原值；切换 auth_type 时必须提供新 secret。",
		Params: map[string]string{
			"id":          "凭据 ID，来自 credentials_list。",
			"name":        "凭据名称，平台内唯一。",
			"auth_type":   "认证方式：password 或 private_key。",
			"username":    "SSH 登录用户名。",
			"secret":      "新密码或私钥；留空保持原值。",
			"passphrase":  "新私钥口令；留空保持原值。",
			"description": "说明；省略会清空说明。",
		},
	},
	"credentials_delete": {
		Description: "用途：删除未被主机引用的凭据（仅管理员）。场景：凭据废弃。返回：deleted=true。注意：仍被主机引用时会报错，需先修改或删除相关主机。",
		Params:      map[string]string{"id": "凭据 ID，来自 credentials_list。"},
	},
	"tools_create": {
		Description: "用途：创建工具 v1，把可复用脚本沉淀为平台工具。场景：用户要把命令固化为可执行、可参数化、可审计的工具。返回：工具 id、version_no=1、参数数量。下一步：tools_run 执行，flows_create 引用。",
		Params: map[string]string{
			"name":        "工具名称，平台内唯一。",
			"category":    "可选分类路径，例如 运维/巡检；留空归入默认分类。",
			"description": "工具用途说明，便于其他 Agent 搜索；最多 500 个字符（Unicode 字符数，中文按 1 个字符计）。",
			"type":        "脚本类型：shell 或 python。",
			"interpreter": "可选解释器，必须是单个可执行文件名或绝对路径，例如 python3、/bin/bash；留空按类型使用默认解释器。",
			"content":     "脚本正文；执行时自动注入平台环境变量和工具参数。",
			"params":      "参数定义数组，最多 50 个。每项字段：name（环境变量名，必填，≤64 字符，不能以 SP_ 或 SPOOL_ 开头）、label（显示名）、type（string/int/bool/select/multiline）、required（是否必填）、default（默认值，≤4096 字符）、options（select 选项，最多 100 项、每项 ≤256 字符）、rows（multiline 输入框行数，1-20，默认 3）、sensitive（是否敏感）、description（说明，≤200 个字符）。sensitive=true 时 default 必须为空；执行主机使用 host_param，不要放进 params。",
			"host_param":  "默认执行主机配置：{\"default_host_ids\":[\"<hosts_list 的 id>\"]}；可留空。",
			"timeout_sec": "默认超时秒数，默认 300，最大 86400。",
			"sudo":        "是否使用 sudo -n 执行，默认 false。",
			"change_note": "变更说明，例如“初始版本”。",
		},
		Examples: []any{map[string]any{
			"name": "磁盘使用率检查", "category": "运维/巡检", "type": "shell",
			"content": "df -h", "params": []any{map[string]any{"name": "THRESHOLD", "label": "阈值", "type": "string", "default": "80"}},
			"host_param": map[string]any{"default_host_ids": []string{"<hosts_list 返回的 id>"}},
		}},
	},
	"tools_update": {
		Description: "用途：保存工具新版本（不可变版本，不覆盖旧版本）。场景：修改脚本、参数、默认主机或超时；需要跳号时手动指定新版本号。返回：新的 version_no。注意：必须传完整字段；先 tools_get 读取当前版本再修改；version_no 必须大于当前版本，留空自动递增；可用 tools_rollback 回滚；敏感参数不能设置默认值；非管理员不能把原敏感参数改为非敏感，只有管理员可以降敏。",
		Params: map[string]string{
			"id":          "工具 ID，来自 tools_list。",
			"name":        "工具名称，平台内唯一。",
			"category":    "分类路径。",
			"description": "工具用途说明；最多 500 个字符（Unicode 字符数，中文按 1 个字符计）。",
			"type":        "脚本类型：shell 或 python。",
			"interpreter": "解释器路径；留空按类型默认。",
			"content":     "完整脚本正文。",
			"params":      "完整参数定义数组，字段同 tools_create.params。",
			"host_param":  "默认执行主机配置 {\"default_host_ids\":[...]}。",
			"timeout_sec": "默认超时秒数。",
			"sudo":        "是否 sudo -n 执行。",
			"change_note": "本次变更说明，建议写明改了什么。",
			"version_no":  "可选新版本号；必须大于当前版本，留空自动递增。",
		},
	},
	"tools_copy": {
		Description: "用途：克隆工具当前版本为新工具。场景：基于现有工具快速创建相似工具。返回：新工具 id，名称自动加 -copy 后缀。下一步：tools_update 修改新工具。",
		Params:      map[string]string{"id": "要克隆的工具 ID，来自 tools_list。"},
	},
	"tools_enable": {
		Description: "用途：启用或停用工具。场景：临时禁止执行某工具，但保留历史和引用。返回：id 和 enabled。注意：停用后 tools_run 会失败；删除前通常先停用观察。",
		Params: map[string]string{
			"id":      "工具 ID，来自 tools_list。",
			"enabled": "true 启用，false 停用；必填。",
		},
	},
	"tools_rollback": {
		Description: "用途：把历史版本内容复制为新的当前版本。场景：新版本有问题，需要恢复旧脚本。返回：新的当前版本（version_no 继续增加，不删除历史）。下一步：tools_run 验证。",
		Params: map[string]string{
			"id":          "工具 ID，来自 tools_list。",
			"version_no":  "要回滚的历史版本号，来自 tools_versions_list。",
			"change_note": "可选变更说明，例如“回滚到 v1”。",
		},
	},
	"tools_version_delete": {
		Description: "用途：删除某个工具版本。场景：清理不再需要的历史版本。返回：deleted=true。限制：不能删除当前版本；已有执行历史的版本不能删除。",
		Params: map[string]string{
			"id":         "工具 ID，来自 tools_list。",
			"version_no": "要删除的版本号，来自 tools_versions_list。",
		},
	},
	"tools_delete": {
		Description: "用途：删除工具。场景：工具确认不再使用。返回：deleted=true。限制：被流程引用或有执行历史时会失败，只能停用；删除前先 tools_references 检查。执行历史默认保留 90 天并自动清理，到期且无流程引用后可删除；MCP 不提供强制清理执行历史，以避免破坏审计记录。",
		Params:      map[string]string{"id": "工具 ID，来自 tools_list。"},
	},
	"flows_create": {
		Description: "用途：创建流程定义（DAG 节点图）。场景：把多个工具按顺序/条件编排，例如“先备份三台主机，再统一同步”。返回：流程 id、node_count（仅工具节点）、total_node_count（含 start/gateway）、edge_count。注意：本工具没有 params 入参，执行输入完全由节点 mapping.source=\"input\" 推导；每个 input_name 在流程内必须唯一，每个 input_label 也必须唯一；推导出的输入 default 恒为空，不继承工具参数默认值；显示标题优先 input_label，其次工具参数显示名，最后 input_name。复用上游节点的值请用 source:\"node\"，不要用第二个 input 绑定同一个 input_name。layout=auto 时按 DAG 层级自动生成 x/y，manual 使用传入坐标。下一步：flows_run 执行；结构不确定时先用 flows_get 参考。",
		Params: map[string]string{
			"name":             "流程名称，平台内唯一。",
			"category":         "分类路径，例如 运维/发布；留空归入默认分类。",
			"description":      "流程用途说明；最多 500 个字符（Unicode 字符数，中文按 1 个字符计）。",
			"max_duration_sec": "流程最大执行时长，秒；默认 3600。",
			"layout":           "manual（默认）使用传入的 x/y；auto 按 DAG 层级自动排布并忽略传入坐标。",
			"nodes":            "节点数组。start 节点：{id,type:\"start\",name,x,y}；tool 节点：{id,type:\"tool\",name,tool_id,timeout_sec,retry_count,retry_delay_sec,join_mode,x,y,mapping}；gateway 节点：{id,type:\"gateway\",name,join_mode,x,y}。网关不绑定工具、不执行脚本，只负责合流，出边条件只能是 always/success。join_mode 取 any（任一入边满足即触发）或 all（所有入边条件都满足才触发），默认 any。mapping 把工具参数名映射为 {source:\"literal\",value}、{source:\"input\",input_name,input_label} 或 {source:\"node\",ref_node_id,ref_param}；每个 input_name/input_label 只能出现一次，跨节点复用值请用 source:\"node\"。",
			"edges":            "连线数组：{from,to,condition,value}。condition 取 always、success、failure、output_contains、output_not_contains；后两者用 value 指定匹配文本。",
		},
		Examples: []any{
			map[string]any{
				"name": "巡检流程", "category": "运维/巡检",
				"nodes": []any{
					map[string]any{"id": "start", "type": "start", "name": "开始", "x": 0, "y": 0},
					map[string]any{"id": "step1", "type": "tool", "name": "巡检", "tool_id": "<tools_list 返回的 id>", "timeout_sec": 60, "x": 260, "y": 0},
				},
				"edges": []any{map[string]any{"from": "start", "to": "step1", "condition": "always"}},
			},
			map[string]any{
				"name": "并行合并流程", "category": "运维/处理",
				"nodes": []any{
					map[string]any{"id": "start", "type": "start", "name": "开始", "x": 0, "y": 80},
					map[string]any{"id": "a", "type": "tool", "name": "分支 A", "tool_id": "<tools_list 返回的 id>", "x": 220, "y": 0},
					map[string]any{"id": "b", "type": "tool", "name": "分支 B", "tool_id": "<tools_list 返回的 id>", "x": 220, "y": 160},
					map[string]any{"id": "gw", "type": "gateway", "name": "全部完成", "join_mode": "all", "x": 440, "y": 80},
					map[string]any{"id": "c", "type": "tool", "name": "后续处理", "tool_id": "<tools_list 返回的 id>", "x": 640, "y": 80},
				},
				"edges": []any{
					map[string]any{"from": "start", "to": "a", "condition": "always"},
					map[string]any{"from": "start", "to": "b", "condition": "always"},
					map[string]any{"from": "a", "to": "gw", "condition": "success"},
					map[string]any{"from": "b", "to": "gw", "condition": "success"},
					map[string]any{"from": "gw", "to": "c", "condition": "always"},
				},
			},
		},
	},
	"flows_update": {
		Description: "用途：整体替换流程定义。场景：调整节点、连线、参数映射或流程输入。返回：更新后的流程。注意：不新增流程版本；先 flows_get 获取完整 nodes/edges/mapping，修改后整体提交；启用状态不变。执行输入推导规则同 flows_create：没有 params 入参，input_name/input_label 必须唯一，推导出的输入 default 为空；layout 可选 manual 或 auto。",
		Params: map[string]string{
			"id":               "流程 ID，来自 flows_list。",
			"name":             "流程名称，平台内唯一。",
			"category":         "分类路径。",
			"description":      "流程用途说明；最多 500 个字符（Unicode 字符数，中文按 1 个字符计）。",
			"max_duration_sec": "最大执行时长，秒。",
			"layout":           "manual（默认）使用传入的 x/y；auto 按 DAG 层级自动排布。",
			"nodes":            "完整节点数组，结构同 flows_create.nodes。",
			"edges":            "完整连线数组，结构同 flows_create.edges。",
		},
	},
	"flows_copy": {
		Description: "用途：克隆流程。场景：基于现有流程创建相似流程。返回：新流程 id，名称自动加 -copy 后缀。下一步：flows_update 修改新流程。",
		Params:      map[string]string{"id": "要克隆的流程 ID，来自 flows_list。"},
	},
	"flows_enable": {
		Description: "用途：启用或停用流程。场景：临时禁止执行某流程，但保留历史和定义。返回：id 和 enabled。注意：停用后 flows_run 和定时任务触发会失败。",
		Params: map[string]string{
			"id":      "流程 ID，来自 flows_list。",
			"enabled": "true 启用，false 停用；必填。",
		},
	},
	"flows_delete": {
		Description: "用途：删除流程定义。场景：流程确认不再使用。返回：deleted=true。注意：历史执行快照保留；删除前确认没有运行中的执行，并检查是否有定时任务引用该流程。",
		Params:      map[string]string{"id": "流程 ID，来自 flows_list。"},
	},
	"schedules_create": {
		Description: "用途：创建定时任务。场景：按 cron 周期执行工具或流程。返回：任务 id、cron、下次运行时间。下一步：schedules_preview 校验时间，schedules_run 立即测试，schedules_enable 启停。通知为可选项：notify_channel_ids 与 notify_user_ids 必须成对提供；用户需已配置邮箱（notify_recipients_list 的 has_email=true），邮件发送到用户个人邮箱。",
		Params: map[string]string{
			"name":               "任务名称，平台内唯一。",
			"category":           "分类路径，例如 运维/发布/日常；留空归入默认分类。",
			"target_kind":        "执行对象类型：tool（工具）或 flow（流程）。",
			"target_ref_id":      "工具或流程 ID：target_kind=tool 时来自 tools_list，=flow 时来自 flows_list。",
			"params":             "执行参数键值对；工具任务 key 对应工具参数名，流程任务 key 对应流程输入名。敏感参数留空表示沿用原值。",
			"host_ids":           "工具任务必填：主机 ID 数组，来自 hosts_list；流程任务不需要，主机由流程节点决定。",
			"cron_expr":          "5 段 cron 表达式，例如 0 2 * * * 表示每天 02:00；不支持秒级。",
			"concurrency_policy": "并发策略：skip（上次未结束时跳过）或 queue（排队等待）；默认 skip。",
			"notify_channel_ids": "可选邮件通知渠道 ID 数组，来自 notify_channels_list。",
			"notify_user_ids":    "通知对象用户 ID 数组，来自 notify_recipients_list；配置渠道后必填，邮件发送到各用户个人邮箱。",
			"notify_events":      "通知时机：failure（仅失败）或 always（每次）；默认 failure。",
			"enabled":            "是否启用，默认 true；停用后不会自动触发。",
		},
		Examples: []any{
			map[string]any{
				"name": "每日备份", "target_kind": "tool", "target_ref_id": "<tools_list 返回的 id>",
				"host_ids": []string{"<hosts_list 返回的 id>"}, "cron_expr": "0 2 * * *",
				"concurrency_policy": "skip", "notify_events": "failure", "enabled": true,
			},
			map[string]any{
				"name": "每日备份（失败通知）", "target_kind": "tool", "target_ref_id": "<tools_list 返回的 id>",
				"host_ids": []string{"<hosts_list 返回的 id>"}, "cron_expr": "0 2 * * *",
				"notify_channel_ids": []string{"<notify_channels_list 返回的 id>"},
				"notify_user_ids":    []string{"<notify_recipients_list 中 has_email=true 的用户 id>"},
				"notify_events":      "failure", "enabled": true,
			},
		},
	},
	"schedules_update": {
		Description: "用途：更新定时任务配置。场景：改 cron、目标、参数、主机、通知或启停。返回：更新后的任务。注意：先 schedules_get 读取当前值；省略的字段保留原值；通知渠道与通知对象成对配置；不再通知时同时传入空数组清空 notify_channel_ids 和 notify_user_ids；cron 修改后用 schedules_next_runs 校验。",
		Params: map[string]string{
			"id":                 "定时任务 ID，来自 schedules_list。",
			"name":               "任务名称，平台内唯一。",
			"category":           "分类路径；省略保留原分类。",
			"target_kind":        "执行对象类型：tool 或 flow。",
			"target_ref_id":      "工具或流程 ID。",
			"params":             "执行参数；省略保留原参数，敏感参数留空沿用原值。",
			"host_ids":           "工具任务的主机 ID 数组；省略保留原主机。",
			"cron_expr":          "5 段 cron 表达式。",
			"concurrency_policy": "skip 或 queue；省略保留原策略。",
			"notify_channel_ids": "通知渠道 ID 数组；省略保留原渠道。",
			"notify_user_ids":    "通知对象用户 ID 数组；省略保留原对象；配置渠道时不能为空。",
			"notify_events":      "failure 或 always；省略保留原设置。",
			"enabled":            "是否启用；省略保留原状态。",
		},
	},
	"schedules_enable": {
		Description: "用途：启用或停用定时任务。场景：暂停自动触发或恢复调度。返回：id 和 enabled。注意：停用不会删除任务和历史，也不会影响已触发的执行。",
		Params: map[string]string{
			"id":      "定时任务 ID，来自 schedules_list。",
			"enabled": "true 启用，false 停用；必填。",
		},
	},
	"schedules_delete": {
		Description: "用途：删除定时任务并移除调度。场景：任务确认不再使用。返回：deleted=true。注意：不会删除历史执行记录；删除不可恢复。",
		Params:      map[string]string{"id": "定时任务 ID，来自 schedules_list。"},
	},
	"schedules_preview": {
		Description: "用途：预览任意 5 段 cron 表达式接下来的运行时间。场景：创建/修改定时任务前验证 cron 是否符合预期。返回：Unix 毫秒 items、同序 ISO 字符串 iso_items、时区 timezone；不创建任务。cron 按服务器 SPOOL_TIMEZONE 解释。",
		Params: map[string]string{
			"cron_expr": "5 段 cron 表达式，例如 */5 * * * *、0 2 * * *。",
			"count":     "预览数量，1-20，默认 5。",
		},
	},
	"envars_list": {
		Description: "用途：查询平台环境变量，供执行前确认注入配置或排查变量是否存在。返回：变量 id、名称、说明、敏感标记、更新人和时间；非敏感值直接返回，敏感值不返回明文。注入规则：工具执行、流程工具节点和临时命令 adhoc 都会自动注入 SP_ 变量；工具/流程中显式同名参数优先。敏感值有意不通过 MCP 返回；需要查看时由管理员在 Web 控制台查看（会写审计）。权限：只读及以上。下一步：envars_get 按 ID 或名称查看单个变量；管理员可用 envars_create/update/delete/import 管理。",
	},
	"envars_get": {
		Description: "用途：按 ID 或变量名查看单个平台环境变量。场景：确认某个 SP_ 变量是否存在、说明或非敏感值。返回：变量 id、名称、说明、敏感标记、更新人和时间；敏感值不返回明文（有意限制，需查看请由管理员使用 Web 控制台）。权限：只读及以上。",
		Params: map[string]string{
			"id":   "环境变量 ID，来自 envars_list；与 name 二选一。",
			"name": "环境变量名，如 SP_APP_URL；与 id 二选一。",
		},
	},
	"envars_create": {
		Description: "用途：新增平台环境变量（仅管理员）。场景：为工具、流程和临时命令执行准备统一的 SP_ 变量。返回：新变量 id、名称、说明、敏感标记。注意：变量名必须以 SP_ 开头且只含大写字母和下划线；敏感值写入后不会通过 MCP 返回。",
		Params: map[string]string{
			"name":        "变量名，必须以 SP_ 开头且只含大写字母和下划线，例如 SP_APP_URL。",
			"value":       "变量值；加密保存，敏感值不会在后续查询中返回。",
			"description": "可选说明，最多 200 个字符（Unicode 字符数）。",
			"sensitive":   "是否敏感，默认 false；敏感值不会通过 MCP 返回明文。",
		},
	},
	"envars_update": {
		Description: "用途：更新平台环境变量（仅管理员）。场景：轮换值、修改说明或调整敏感标记。返回：更新后的变量。注意：变量名不可修改；省略字段保留原值；value 留空保持原值，敏感值不会返回。",
		Params: map[string]string{
			"id":          "环境变量 ID，来自 envars_list。",
			"value":       "新变量值；留空保持原值，加密保存。",
			"description": "新说明；省略保留原说明，传空字符串表示清空。",
			"sensitive":   "新的敏感标记；省略保留原设置。",
		},
	},
	"envars_delete": {
		Description: "用途：删除平台环境变量（仅管理员）。场景：变量废弃且不再需要注入。返回：deleted=true。注意：历史执行快照保留，但后续执行不再注入该变量；删除不可恢复。",
		Params:      map[string]string{"id": "环境变量 ID，来自 envars_list。"},
	},
	"envars_import": {
		Description: "用途：批量创建平台环境变量（仅管理员）。场景：一次性初始化多个 SP_ 变量。返回：created 成功列表、failures 失败列表（含行号和错误），逐行处理不会因单行失败中断；单次最多 500 行。",
		Params: map[string]string{
			"rows": "环境变量数组，每项字段同 envars_create：name、value 必填，可选 description、sensitive。",
		},
	},
}

func applyToolGuides(defs []toolDefinition) []toolDefinition {
	for i := range defs {
		guide, ok := toolGuides[defs[i].Name]
		if !ok {
			continue
		}
		if guide.Description != "" {
			defs[i].Description = guide.Description
		}
		if len(guide.Examples) > 0 {
			defs[i].InputSchema["examples"] = guide.Examples
		}
		if len(guide.Params) == 0 {
			continue
		}
		props, _ := defs[i].InputSchema["properties"].(map[string]any)
		for name, description := range guide.Params {
			if prop, ok := props[name].(map[string]any); ok {
				prop["description"] = description
			}
		}
	}
	return defs
}

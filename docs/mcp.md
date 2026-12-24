# MCP 接入

Spool 提供 MCP（Model Context Protocol）接入，让 Claude Desktop、Cursor、Cline 等支持 MCP 的 Agent 在权限范围内查询、执行和管理平台资源。

## 端点与协议

- 端点：`POST /mcp`
- 传输：Streamable HTTP + JSON-RPC 2.0，无状态，不建立 MCP 会话
- 方法：`initialize`、`ping`、`tools/list`、`tools/call`、通知
- 认证：`Authorization: Bearer <MCP Token>`
- 浏览器扩展（`chrome-extension://`、`vscode-webview://` 等）可直接调用 `/mcp`；该端点用 Bearer Token 认证，不适用 Web API 的 Cookie CSRF Origin 校验
- 接入页：系统管理 → MCP 接入（`/mcp`），提供 Token 管理、端点、客户端配置片段和按分类查看的能力清单；Agent 上报的问题反馈在 系统管理 → MCP 反馈（`/mcp/feedback`）查看和处理

`initialize.instructions` 会返回推荐工作流：

1. `spool_overview` 确认当前用户、角色、资源规模和可用工具；
2. 用 `*_list` 按名称/关键字查找目标 ID；
3. 用 `*_get` 读取详情、参数定义和默认主机；
4. 用 `tools_run`、`flows_run`、`adhoc_run` 或 `schedules_run` 发起执行；
5. 用 `executions_wait` 等待终态，用 `executions_get` / `executions_events` / `executions_log` 查看结果。

每个工具的用途、适用场景、返回结果、下一步工具和参数来源都由 `internal/mcp/tool_guides.go` 统一维护，并随 `tools/list` 返回。

### 工具目录刷新

MCP 端点是无状态 Streamable HTTP，不建立会话，也不提供服务器主动推送通道，因此 `initialize` 中 `capabilities.tools.listChanged=false`，不会发送 `notifications/tools/list_changed` 通知。

- 服务端升级新增或变更工具后，客户端需要重新拉取 `tools/list` 或重连 MCP 客户端才能更新本地工具缓存；
- `initialize.instructions` 和 `spool_overview` 会提示该行为；`spool_overview` 返回 `catalog.tool_count`、`catalog.refresh_hint` 与当前可用 `tools` 列表，可用于判断客户端工具清单是否过期；
- `/mcp` 响应带有 `Cache-Control: no-store`，避免中间缓存工具列表；服务端 `tools/list` 每次都会返回最新目录。

## Token 与权限

MCP Token 绑定一个平台用户，最终权限 = **用户角色 ∩ Token scope**。

| scope | 效果 |
|---|---|
| `read` | 操作员/管理员可调用 25 个常规只读工具（包含凭据元数据、通知渠道与通知对象查询和环境变量查询）；只读用户可调用 24 个；此外所有 Token 均可使用 `mcp_feedback_list` 与 `mcp_feedback_submit` |
| `execute` | 操作员/管理员可调用 25 个执行与管理工具：工具/流程/定时任务增删改、克隆、启停、回滚、版本删除、cron 预览、发起执行、等待、取消、重跑、失败流程重试、立即触发定时任务 |
| `admin` | 管理员可调用全部 75 个工具，包括 12 个主机/分组/凭据管理与主机测试工具、4 个环境变量写工具、4 个通知渠道配置/测试工具、审计和用户查询，以及 `mcp_feedback_update` |
| 任意 scope（含 `read`） | 所有有效 Token 均可调用 `mcp_feedback_list` 查询反馈（用于查重和查看进度）与 `mcp_feedback_submit` 上报 MCP 使用问题；`mcp_feedback_submit` 只写入反馈记录，不会执行或修改平台资源 |
| `admin`（MCP 反馈） | 仅管理员角色且具备 admin scope 可调用 `mcp_feedback_update` 更新反馈状态与处理备注 |

- 主机、分组、凭据的写操作和主机测试仅管理员可用；操作员的 `execute` Token 不能修改主机或凭据。
- 平台默认使用 `strict` 主机密钥策略。新主机或指纹变化时，`hosts_test` 返回 `code=host_key_mismatch`，并在结构化结果中给出 `actual`、`key_type` 和 `changed`；确认指纹可信后用 `hosts_fingerprint_update` 更新，再重新测试。`hosts_update` 修改地址或端口会清除旧指纹。
- 平台环境变量查询对所有角色开放（敏感值不返回明文）；新增、编辑、删除和批量导入仅管理员，操作员的 `execute` Token 不能修改环境变量。
- 工具敏感参数不能设置默认值；非管理员不能把原敏感参数改为非敏感，只有管理员可以取消敏感标记。
- 只读用户（viewer）可以查询执行历史，但不会返回临时命令内容，`keyword` 也不会匹配临时命令内容。
- 通知渠道查询对所有角色开放（仅邮件，不返回 SMTP 地址或密码）；通知对象查询对所有角色开放（不返回邮箱地址）；新增、编辑、删除和测试发送仅管理员，测试必须指定接收用户。
- 文件传输 MCP 只提供 `transfers_list` / `transfers_get` 查询；上传、下载、取消在 Web 控制台。
- 用户和 MCP Token 的管理仍只在 Web 控制台；审计日志和用户列表在 MCP 中保持只读查询。
- 管理员可以创建、编辑名称/权限/有效期、轮换密钥、吊销和删除 Token；明文只在创建或轮换时显示一次。
- 每次 `tools/call` 按真实用户写审计（`mcp.call`），记录工具名、客户端、结果和执行 ID，不记录参数内容。

## 工具目录

当前共 75 个工具，按平台功能分类。

| 分类 | 数量 | 工具 |
|---|---:|---|
| 平台概览 | 1 | `spool_overview` |
| 主机与凭据 | 16 | `hosts_list`、`hosts_get`、`host_groups_list`、`credentials_list`、`hosts_test`、`hosts_create`、`hosts_update`、`hosts_delete`、`hosts_import`、`hosts_fingerprint_update`、`host_groups_create`、`host_groups_update`、`host_groups_delete`、`credentials_create`、`credentials_update`、`credentials_delete` |
| 工具管理 | 12 | `tools_list`、`tools_get`、`tools_versions_list`、`tools_references`、`tools_run`、`tools_create`、`tools_update`、`tools_delete`、`tools_copy`、`tools_enable`、`tools_rollback`、`tools_version_delete` |
| 流程管理 | 8 | `flows_list`、`flows_get`、`flows_run`、`flows_create`、`flows_update`、`flows_delete`、`flows_copy`、`flows_enable` |
| 定时任务 | 9 | `schedules_list`、`schedules_get`、`schedules_next_runs`、`schedules_run`、`schedules_create`、`schedules_update`、`schedules_delete`、`schedules_enable`、`schedules_preview` |
| 通知渠道 | 7 | `notify_channels_list`、`notify_channels_get`、`notify_recipients_list`（只读及以上）；`notify_channels_create`、`notify_channels_update`、`notify_channels_delete`、`notify_channels_test`（admin scope + 管理员角色） |
| 执行管理 | 9 | `executions_list`、`executions_get`、`executions_events`、`executions_log`、`adhoc_run`、`executions_cancel`、`executions_rerun`、`executions_retry`、`executions_wait` |
| 文件传输 | 2 | `transfers_list`、`transfers_get` |
| 系统管理 | 8 | `envars_list`、`envars_get`（只读及以上）、`envars_create`、`envars_update`、`envars_delete`、`envars_import`（admin scope + 管理员角色）、`audit_list`、`users_list`（admin scope + 管理员角色） |
| MCP 反馈 | 3 | `mcp_feedback_list`、`mcp_feedback_submit`（所有有效 Token）；`mcp_feedback_update`（admin scope + 管理员角色） |

### 操作员覆盖范围

| 模块 | 查询 | 写操作 | 执行/操作 |
|---|---|---|---|
| 工具 | 列表、详情、版本、引用 | 创建、更新、删除、克隆、启停、回滚、删除版本 | `tools_run`，可省略主机使用工具默认主机 |
| 流程 | 列表、详情 | 创建、更新、删除、克隆、启停 | `flows_run` |
| 定时任务 | 列表、详情、下次运行、通知渠道 | 创建、更新、删除、启停 | `schedules_preview`、`schedules_run` |
| 临时命令 | 执行历史、详情、事件、日志 | — | `adhoc_run`，取消/重跑/等待复用 `executions_*` |
| 平台环境变量 | 列表、详情（敏感值不返回明文） | — | —（增删改与批量导入仅管理员） |
| 通知渠道 | 列表、详情（不返回 SMTP 地址/密码）、通知对象（不返回邮箱） | — | —（增删改与测试发送仅管理员；测试需 user_id） |
| 文件传输 | 历史、详情 | — | — |
| 执行记录 | 历史、详情、事件、日志 | 取消、重跑、失败流程重试 | `executions_wait` |
| MCP 反馈 | 查询全部/当前 Token 反馈（用于查重与查看进度）、提交使用问题反馈（所有 Token） | — | 管理员可通过 `mcp_feedback_update` 或 Web 端更新状态与处理备注 |

分类不是独立资源，通过列表的 `category` 字段和过滤参数覆盖；执行历史通过 `kind`、`ref_id`、`schedule_id` 过滤。流程支持 `gateway` 网关节点：网关不执行脚本，只负责合流；`join_mode=any` 任一入边条件满足即触发，`all` 仅当所有入边条件都满足后才触发。

## 流程参数与自动布局

- `flows_create` / `flows_update` 没有 `params` 入参；流程执行输入由节点 `mapping.source="input"` 推导。
- 每个 `input_name` 在流程内必须唯一，每个 `input_label` 也必须唯一；同一输入不能绑定到多个节点。复用上游结果请用 `source:"node"`。
- 推导出的输入 `default` 恒为空，不继承工具参数默认值；`required`/`sensitive` 取绑定参数的并集，`select` 候选项取交集。
- 显示标题优先 `input_label`，其次工具参数显示名，最后 `input_name`。
- `node_count` 只统计 `tool` 节点，不含 `start`/`gateway`；`total_node_count` 是全部节点数。
- `layout:"auto"` 按 DAG 层级生成坐标；`manual` 使用传入的 `x`/`y`。`nodes`/`edges`/`mapping` 均有 JSON Schema 约束，`mapping` 用 `oneOf` 区分 literal/input/node。

## 工具版本

- `tools_update` 支持可选 `version_no`：必须大于当前版本，留空自动递增；用于跳号或为导入预留版本号。
- 工具版本 tar.gz 导入导出在 Web 控制台和 HTTP API 提供，MCP 不传输二进制包；导出仅当前版本。

## 通知

- 通知渠道目前仅支持邮件，只配置 SMTP（服务器、端口、加密方式、发件人、密码），不保存收件人。
- 定时任务通过 `notify_channel_ids` 选择发信渠道，通过 `notify_user_ids` 选择通知对象；配置渠道后必须同时提供通知对象。发送时读取各用户个人信息中的邮箱。
- 推荐流程：`notify_channels_list` 取启用渠道 → `notify_recipients_list` 取 `has_email=true` 的用户 → 在 `schedules_create` / `schedules_update` 同时传入两组 ID。只选未配置邮箱的用户时任务可以保存，但发送阶段会跳过该用户。
- `notify_recipients_list` 返回可选用户及 `has_email`，不返回邮箱地址；`notify_channels_test` 必须传入 `user_id`，测试邮件发送到该用户的邮箱。
- 不再需要通知时，`schedules_update` 同时传入 `notify_channel_ids: []` 和 `notify_user_ids: []`。

```json
{
  "name": "每日备份",
  "target_kind": "tool",
  "target_ref_id": "<tools_list 返回的 id>",
  "host_ids": ["<hosts_list 返回的 id>"],
  "cron_expr": "0 2 * * *",
  "notify_channel_ids": ["<notify_channels_list 返回的 id>"],
  "notify_user_ids": ["<notify_recipients_list 中 has_email=true 的用户 id>"],
  "notify_events": "failure"
}
```

## 环境变量注入

- 平台环境变量统一使用 `SP_` 前缀。
- 工具执行、流程工具节点和临时命令 `adhoc_run` 都会自动注入；工具/流程中显式同名参数优先于平台环境变量。
- `envars_list` / `envars_get` 返回元数据和非敏感值；敏感值有意不通过 MCP 返回，需要查看时由管理员在 Web 控制台查看（会写 `envar.reveal` 审计）。

## 问题反馈

- Agent 使用 MCP 时发现工具描述与实际不符、参数含义/格式有歧义、报错信息不清、返回结构与描述不一致、缺少必要说明或能力等问题，可调用 `mcp_feedback_submit` 上报；所有有效 Token（包括只读 Token）均可使用。
- **Agent 发现机制（不打断正常使用）**：
  - `initialize.instructions` 用分区段落说明推荐工作流、权限与【问题反馈】流程，Agent 建立连接时即可看到；
  - 首次推荐调用的 `spool_overview` 返回轻量 `feedback` 字段，给出 `mcp_feedback_list` / `mcp_feedback_submit` / `mcp_feedback_update` 入口与查重提示；
  - `tools/list` 中三个反馈工具归入「MCP 反馈」分类并带明确描述、分类与优先级选择说明和示例；
  - 普通工具调用出错时（反馈工具自身除外），错误结果仅在 `structuredContent.feedback_hint` 与错误文本末尾附一条简短反馈提示，成功响应与正常执行流程不加提示；`host_key_mismatch` 等安全类错误不附反馈提示。
- 所有有效 Token 也可调用 `mcp_feedback_list` 查询已有反馈，支持 `keyword`、`tool_name`、`category`、`severity`、`status` 和 `same_token`（只看当前 Token 提交，按 Token 而非用户区分 Agent）组合过滤与分页，返回反馈详情、处理状态、处理备注、`same_token` 和 `status_counts`；不返回提交人 ID、Token ID、IP 等内部上下文。
- 上报前应先调用 `mcp_feedback_list` 搜索是否已有相似反馈（`tools/list` 描述、工具 guide 与 `initialize.instructions` 均会提示 Agent 先查重），不要把相同问题重复提交；已 `resolved` 或 `ignored` 的相似问题无需再次提交，处理中的问题可关注其处理备注。
- 必填参数：`category`、`title`（≤120 字）、`detail`（≤4000 字）；可选：`severity`（默认 `medium`）、`tool_name`（相关工具名）、`suggestion`（改进建议，≤2000 字）。
- **问题分类（按顺序判断，选最贴合的一项）**：

| category | 含义 | 典型场景 |
|---|---|---|
| `description_mismatch` | 描述或返回与实际不符 | 字段不存在、声称可选实际必填、返回结构与描述不一致 |
| `ambiguous_params` | 参数或用法说明有歧义 | 参数格式/取值/必填性/默认值/来源不清晰，缺少示例导致反复猜错 |
| `unclear_error` | 报错信息不清 | 报错过于笼统、缺少缺失字段或修复提示，无法判断如何修正 |
| `missing_capability` | 缺少能力或工具 | 缺少某类查询/批量/管理能力、参数或业务场景支持 |
| `runtime_error` | 调用或结果异常 | 工具调用报错、超时、权限异常、幂等或返回结果异常 |
| `other` | 其他 | 以上都不符合，需在 `detail` 中说明建议分类 |

- **优先级（`severity`）定位**：

| severity | 定位 |
|---|---|
| `low` | 仅文案、示例或易用性优化，不影响正确调用，有明确绕过方式 |
| `medium` | 容易误解、需要额外试错或绕路，但最终仍能完成任务（未指定时默认） |
| `high` | 阻断任务、频繁失败、无可靠绕过方式，或可能造成错误执行/错误结果 |

- 反馈记录保存提交人、角色、Token 名称与 scope、客户端 User-Agent、IP、平台版本；不要提交密码、Token、私钥或其他敏感值。
- 管理员可在 Web 控制台「系统管理 → MCP 反馈」查看反馈列表，按状态、分类、优先级和关键字筛选并更新状态（`open` 待处理 / `in_progress` 处理中 / `resolved` 已解决 / `ignored` 已忽略）与处理备注，支持单条删除与勾选批量删除（不可恢复）；也可通过 MCP 工具 `mcp_feedback_update`（admin scope + 管理员角色）按反馈 id 更新状态与 `resolution_note`（省略字段保留原值），便于开发者在修复后直接闭环反馈。
- Web 端状态更新写 `mcp.feedback.update` 审计，单条/批量删除写 `mcp.feedback.delete` 审计（每条被删除反馈一条记录）；MCP 提交、查询与更新调用写 `mcp.call` 审计。

## 时间、分页与错误

- `schedules_*` 的 cron 按服务器 `SPOOL_TIMEZONE` 解释（通常为 `Asia/Shanghai`）；`next_run_at`/`last_run_at` 和列表时间为 Unix 毫秒。
- `schedules_preview` / `schedules_next_runs` 同时返回 `iso_items` 和 `timezone`。
- `tools_list` 默认不返回完整 `params`，需要时传 `include_params=true` 或调用 `tools_get`。
- `executions_get` 额外返回 `step_summary`（按状态计数）和 `failed_nodes`；`flows_get` 返回 `param_sources`（每个执行输入绑定的节点和工具参数）。
- `tools/call` 失败时 `isError=true`，`structuredContent` 包含 `code`（`validation_error`/`not_found`/`conflict`/`error`）、`message` 和可选 `hint`。
- `executions_wait` 的 `timeout_sec` 必须在 1-120 秒之间，越界返回 `validation_error`，不会静默回退默认值。
- 有流程引用或执行历史的工具只能停用；执行历史默认保留 90 天并自动清理，到期且无引用后可删除。MCP 不提供清理执行历史或强制删除，避免破坏审计记录；`tools_delete` 前先用 `tools_references` 检查。
- 描述类文本长度按 Unicode 字符数（rune）校验：工具/流程描述最多 500 字符、工具参数说明最多 200 字符、分组与凭据描述最多 255 字符、环境变量说明最多 200 字符、主机备注最多 500 字符。

## 执行与幂等

- `tools_run`、`flows_run`、`adhoc_run`、`schedules_run` 返回 `execution_id`（同时返回同值 `id` 字段），执行结果通过执行查询工具获取。
- `executions_get` / `executions_events` / `executions_log` / `executions_cancel` / `executions_rerun` / `executions_retry` / `executions_wait` 均同时接受 `execution_id` 与 `id` 参数（二者等价，推荐 `execution_id`，旧 `id` 参数兼容保留）。
- 失败流程用 `executions_retry`：在同一个执行记录中从失败节点继续，沿用原执行快照；失败节点在其全部目标主机上重跑，已成功节点不重跑；可能运行的节点使用工具最新版本并重新注入当前平台环境变量。仅支持 `kind=flow` 且状态为 `failed`/`partial`，普通工具重跑用 `executions_rerun`。
- 执行类工具支持可选 `idempotency_key`；同一 Token 使用相同 key 重试会返回第一次的 `execution_id`。
- 工具/流程的敏感参数可以传入，服务端加密保存，审计不记录参数内容。
- 文件上传/下载是二进制流，不适合作为 JSON-RPC 工具参数，因此文件传输未开放 MCP 写操作。

## 安全边界

- 凭据密码、私钥、平台敏感环境变量值、工具敏感参数值、通知渠道 SMTP 密码和用户邮箱地址不会通过 MCP 响应或审计摘要返回；非敏感环境变量值会在查询结果中返回，通知渠道与通知对象查询只返回元数据。
- 只读 Token 不能调用执行或管理工具；viewer 角色即使持有 `execute` scope 也不能执行。
- Token 使用 SHA-256 哈希存储，可设置过期时间，可随时吊销、轮换或删除。
- 管理员 Token 的 `admin` scope 仍受管理员角色限制，不能跨角色提权。

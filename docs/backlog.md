# 待办需求

本文件记录需求状态。MCP 接入的只读、执行与运维资产管理已实现；限流、客户端联调和工具版本导入导出仍作为待办。

## MCP 接入

**状态：M6-1 只读、M6-2 执行、M6-3 运维资产管理已完成（2026-12-02）；限流与客户端联调待补**

### 当前实现（M6-1 / M6-2 / M6-3）

- `mcp_tokens` 表：Token 绑定平台用户，scope 为 `read` / `execute` / `admin`，SHA-256 哈希存储；管理员可编辑名称/权限/有效期、轮换密钥、吊销或删除，记录最近使用时间/IP/客户端。
- `mcp_idempotency` 表：执行类工具可选传 `idempotency_key`，同一 Token 重复提交返回第一次的 `execution_id`。
- `POST /mcp`：Streamable HTTP + JSON-RPC 2.0，支持 `initialize`、`ping`、`tools/list`、`tools/call`、通知；无状态，不建立会话。
- Token 认证：`Authorization: Bearer <token>`；权限 = 用户角色 ∩ Token scope；admin scope 且用户为 admin 才能调用审计/用户工具以及主机/凭据管理工具。
- Agent 工具文档：`internal/mcp/tool_guides.go` 统一维护每个工具的用途、适用场景、返回结果、下一步工具和参数来源；`initialize.instructions` 提供从概览到查找、执行、等待、看日志的推荐工作流。
- 已实现 59 个工具，按平台功能分类。只读工具 23 个（21 个常规 + 2 个 admin 专用；凭据元数据、通知渠道列表需操作员及以上）：
  - 平台概览：`spool_overview`
  - 主机与凭据：`hosts_list`、`hosts_get`、`host_groups_list`、`credentials_list`
  - 工具：`tools_list`、`tools_get`、`tools_versions_list`、`tools_references`
  - 流程：`flows_list`、`flows_get`
  - 定时任务：`schedules_list`、`schedules_get`、`schedules_next_runs`、`notify_channels_list`
  - 执行：`executions_list`、`executions_get`、`executions_events`、`executions_log`
  - 传输：`transfers_list`、`transfers_get`
  - 管理只读：`audit_list`、`users_list`（需 admin 角色 + admin scope）
- 执行类工具（8 个，需 `execute` scope + operator/admin 角色；其中 `hosts_test` 需 admin scope + 管理员角色）：
  - `hosts_test`：主机连通性测试（仅管理员）
  - `tools_run`、`flows_run`、`adhoc_run`：发起工具/流程/临时命令执行
  - `executions_wait`：等待执行进入终态，超时返回当前状态
  - `executions_cancel`：取消整个执行或单台主机
  - `executions_rerun`：按历史执行重跑
  - `schedules_run`：立即触发定时任务
- 操作员资产管理工具（17 个，需 `execute` scope + operator/admin 角色）：
  - 工具管理：`tools_create`、`tools_update`、`tools_delete`、`tools_copy`、`tools_enable`、`tools_rollback`、`tools_version_delete`
  - 流程管理：`flows_create`、`flows_update`、`flows_delete`、`flows_copy`、`flows_enable`
  - 定时任务：`schedules_create`、`schedules_update`、`schedules_delete`、`schedules_enable`、`schedules_preview`
- 管理员主机与凭据工具（11 个，需 `admin` scope + 管理员角色）：
  - 主机：`hosts_create`、`hosts_update`、`hosts_delete`、`hosts_import`、`hosts_fingerprint_update`
  - 分组：`host_groups_create`、`host_groups_update`、`host_groups_delete`
  - 凭据：`credentials_create`、`credentials_update`、`credentials_delete`
- 执行类工具支持可选幂等键；敏感参数/输入按加密通道注入，审计不记录参数内容。
- 每次 `tools/call` 写审计：action `mcp.call`，记录真实用户、工具名、客户端、结果与执行 ID，不记录参数内容。
- 接入页 `/mcp`：Token 管理、接入地址、Claude Desktop/Cursor/Cline 配置片段、按分类查看的能力清单。
- 限流、客户端真实联调尚未实现。文件传输 MCP 只提供历史与详情查询，不开放上传、下载或取消，文件内容使用 Web 控制台。
- 系统配置（用户、平台环境变量、通知渠道、审计、MCP Token）仍仅管理员在 Web 控制台操作，不通过 MCP 暴露写能力。

### 操作员 MCP 覆盖矩阵

| 模块 | 查询 | 写操作 | 执行/操作 | 结论 |
|---|---|---|---|---|
| 工具 | `tools_list`、`tools_get`、`tools_versions_list`、`tools_references` | 创建、更新、删除、克隆、启停、回滚、删除版本 | `tools_run`（可省略主机用默认主机） | 完整覆盖 |
| 流程 | `flows_list`、`flows_get` | 创建、更新、删除、克隆、启停 | `flows_run` | 完整覆盖 |
| 定时任务 | `schedules_list`、`schedules_get`、`schedules_next_runs`、`notify_channels_list` | 创建、更新、删除、启停 | `schedules_preview`、`schedules_run` | 完整覆盖 |
| 临时命令 | `executions_list`（kind=adhoc）、`executions_get`、`executions_events`、`executions_log` | — | `adhoc_run`；取消/重跑/等待复用 `executions_*` | 完整覆盖 |
| 文件传输 | `transfers_list`、`transfers_get` | — | — | 按需求仅开放查询，上传/下载/取消在 Web 控制台 |
| 执行记录 | `executions_list`、`executions_get`、`executions_events`、`executions_log` | 取消、重跑 | `executions_wait` | 完整覆盖 |

工具/流程/定时任务的分类不是独立资源，通过列表的 `category` 字段和分类过滤参数覆盖；执行历史按 `kind`、`ref_id`、`schedule_id` 过滤即可查看对应模块的历史。

### 背景与目标

希望任意支持 MCP 的 Agent（Claude Desktop、Cursor、Cline、自研 Agent 等）接入 Spool 后，能够：

1. 自助理解 Spool 是什么、能做什么、如何调用；
2. 查询主机、工具、流程、定时任务与执行记录；
3. 发起工具/流程/临时命令执行，并跟踪状态、读取输出；
4. 在权限范围内完成日常运维操作，所有动作可审计、可追溯。

同时平台需要一个“MCP 接入”页面，展示接入配置与已实现能力，配置可直接复制，能力说明与 MCP Server 实际暴露的 `tools/list` 保持一致，相当于一份可交互的接入文档。

M6-1 只读接入、M6-2 核心执行与 M6-3 运维资产管理已实现；限流与客户端联调仍待后续阶段推进。

### 范围（暂定）

#### 读取类能力

| MCP 工具（暂定名） | 说明 | 最低角色 |
|---|---|---|
| `spool_overview` | 平台概览、当前用户、可用能力摘要 | viewer |
| `hosts_list` / `hosts_get` | 主机、分组、标签、状态、环境能力；不含凭据明文 | viewer |
| `host_groups_list` | 主机分组与数量 | viewer |
| `credentials_list` | 凭据元数据（名称、用户名、类型），绝不含密码/私钥 | operator |
| `tools_list` / `tools_get` | 工具、分类、参数定义、当前版本 | viewer |
| `tools_versions_list` | 版本列表与版本内容（敏感参数定义脱敏） | viewer |
| `tools_references` | 工具被哪些流程/定时任务引用 | viewer |
| `flows_list` / `flows_get` | 流程、分类、节点与连线、参数定义 | viewer |
| `schedules_list` / `schedules_get` | 定时任务、cron、目标、下次运行 | viewer |
| `schedules_next_runs` | 下次运行时间预览 | viewer |
| `executions_list` / `executions_get` | 按资产类型、状态、时间、关键字查询执行与主机结果 | viewer |
| `executions_events` | 分页读取执行事件/输出，支持按主机与节点过滤 | viewer |
| `executions_log` | 读取执行文本日志（受大小限制） | viewer |
| `transfers_list` / `transfers_get` | 文件分发记录与状态 | viewer |
| `audit_list` | 审计日志查询 | admin |
| `users_list` | 用户列表（不含密码哈希/会话） | admin |

#### 执行与操作类能力

| MCP 工具（暂定名） | 说明 | 最低角色 |
|---|---|---|
| `tools_run` | 选择工具、主机集合、参数并发起执行，返回 execution_id | operator |
| `flows_run` | 选择流程、主机集合、流程参数并发起执行，返回 execution_id | operator |
| `adhoc_run` | 对一批主机执行临时 shell 命令，返回 execution_id | operator |
| `executions_cancel` | 取消执行或单主机执行 | operator |
| `executions_rerun` | 重跑历史执行 | operator |
| `executions_wait` | 在限定时间内等待执行结束并返回摘要（可选，避免 Agent 自行轮询） | operator |
| `schedules_run` | 手动触发定时任务 | operator |
| `hosts_test` | SSH 连通性与环境探测 | admin |
| `tools_create` / `tools_update` / `tools_copy` | 创建/更新版本/克隆工具 | operator |
| `tools_enable` / `tools_delete` / `tools_rollback` / `tools_version_delete` | 启停/删除/回滚工具、删除版本 | operator |
| `flows_create` / `flows_update` / `flows_copy` / `flows_enable` / `flows_delete` | 流程管理 | operator |
| `schedules_create` / `schedules_update` / `schedules_enable` / `schedules_delete` / `schedules_preview` | 定时任务管理与 cron 预览 | operator |
| `hosts_create` / `hosts_update` / `hosts_delete` / `hosts_import` / `hosts_fingerprint_update` | 主机管理（凭据只引用 ID） | admin |
| `host_groups_create` / `host_groups_update` / `host_groups_delete` | 主机分组管理 | admin |
| `credentials_create` / `credentials_update` / `credentials_delete` | 凭据管理（密钥只写不读） | admin |


原则：只读、执行、管理类写操作均按用户角色与 Token scope 双重校验，全部写入审计。用户、凭据密钥、会话等安全敏感数据不通过 MCP 返回；系统配置写操作不通过 MCP 开放。文件传输仅提供 `transfers_list` / `transfers_get` 查询，不开放上传、下载或取消。

### MCP Server 设计要点

- 传输：Streamable HTTP + JSON-RPC 2.0，端点暂定 `/mcp`；请求无状态，便于测试和未来扩展。
- 发现：`initialize` 返回平台说明与使用指引；`tools/list` 提供完整 JSON Schema、中文描述、调用示例、权限要求与只读/破坏性注解；可用 MCP resources 提供快速上手、参数说明、错误码等文档。
- 结果：优先返回结构化 `structuredContent`；执行类工具统一返回 `execution_id`，状态与日志通过查询工具获取，避免长时间阻塞。
- 错误：机器可读错误码 + 可操作的中文提示（如权限不足、主机离线、参数缺失、执行不存在）。
- 幂等：创建/触发类工具接受 `idempotency_key`，避免 Agent 重试造成重复执行。
- 限流：按 Token 限制请求频率与并发执行数；大输出分页/截断，完整日志通过下载资源获取。
- 审计：每次 `tools/call` 记录真实用户、Token、客户端信息、工具名、参数摘要（敏感值脱敏）、结果状态；审计来源标记为 `mcp`。

### 认证与权限

- 使用独立 MCP Token（Bearer），不使用浏览器 Cookie；Token 绑定用户，只在创建时显示一次，数据库存哈希。
- Token 具备 scope：`read` / `execute` / `admin`，并与用户角色取交集；可设置过期时间、随时吊销。
- 记录 `last_used_at`、最近使用 IP/客户端，支持一键吊销全部 Token。
- 只读 Token 不能执行；viewer 角色即使持有 execute scope 也不能执行。
- 危险操作（删除、批量执行、文件分发）要求 admin 角色或显式高危 scope。
- 后续可在 service 层统一鉴权，避免只依赖 HTTP 中间件。

### 接入页面

位置：系统管理 → MCP 接入（`/mcp`）。M6-1 已提供端点、Token 管理、配置片段与能力清单；总开关、健康检查和全量吊销为后续优化。

内容：

1. **启用与端点**：MCP 开关、接入地址（`base_url` + `/mcp`）、协议版本、健康状态。
2. **Token 管理**：创建（名称/scope/过期时间）、一次性复制、吊销、最近使用。
3. **复制接入配置**：提供 Claude Desktop、Cursor、Cline 与通用 JSON 的配置片段，一键复制；含认证头示例。
4. **能力文档**：按读取/执行/管理分组展示工具名称、用途、所需角色、参数 JSON Schema、示例调用与返回示例；数据直接来自 MCP 工具注册表，保证与 `tools/list` 一致。
5. **快速验证**：展示 `initialize` / `tools/list` 的示例请求与响应，便于联调；可选“测试连接”。

### 当前开发需要遵守的约束

MCP 尚未实现，但后续接入不应重写业务逻辑。当前功能开发遵循：

1. **业务逻辑放 service 层**：HTTP handler 只做绑定、鉴权、响应；新增能力不依赖 `gin.Context`、Cookie、CSRF 等 Web 概念。
2. **输入校验放 service 层**：提供可复用的输入结构与 `Validate`，HTTP 与未来 MCP 共用同一套校验。
3. **稳定 DTO 与错误码**：返回稳定 ID、RFC3339 时间、明确枚举；错误包含机器可读 code，避免只返回展示文案。
4. **权限可复用**：明确每个操作所需角色；逐步将权限判断从纯 HTTP 中间件下沉到可复用的授权层。
5. **审计统一**：所有写操作通过统一审计入口，保留 actor、来源、资源与结果；未来增加 `source=web|mcp` 与客户端信息。
6. **敏感数据边界**：凭据/敏感参数永不回显；MCP 工具描述与返回中不得出现密钥；敏感参数传入时也要脱敏审计。
7. **长任务模式**：创建执行立即返回 ID，状态/事件/日志通过查询接口获取；保持现有 SSE + 事件表能力可供 MCP 轮询或订阅。
8. **能力清单同步**：新增平台能力时，在本文件的能力矩阵中补充“是否计划 MCP 暴露、所需权限、工具名”，避免上线时遗漏。

### 非目标（当前）

- 不做 MCP 的 UI 自动化/浏览器控制能力；
- 不通过 MCP 暴露监控能力（平台本身不含监控）；
- 不允许 MCP 读取凭据明文或会话 Token；
- 不在本期实现多租户或跨平台联邦。

### 分阶段实施

| 阶段 | 内容 | 验收 |
|---|---|---|
| M6-0（已完成） | 设计约束与 service 层可复用要求 | 新功能满足 service 层复用要求 |
| M6-1（已完成，2026-12-02） | Token、MCP Server 骨架、只读工具、审计、接入页文档 | Agent 可初始化、发现并查询主机/工具/流程/执行 |
| M6-2（核心已完成，2026-12-02） | 执行类工具、状态/日志跟踪、取消/重跑、幂等；限流待补 | Agent 可发起执行并获取完整结果，审计可追溯 |
| M6-3 | 管理类写工具、文件分发、危险操作注解与权限细化 | 权限矩阵测试通过 |
| M6-4 | 客户端兼容性、协议一致性测试、文档与示例完善 | Claude Desktop/Cursor/Cline 至少各完成一次真实联调 |

### 验收标准（整体）

- 任意标准 MCP 客户端凭 Token 可完成：初始化 → 查看能力 → 查询资源 → 发起执行 → 跟踪状态/读取输出。
- 无权限、过期/吊销 Token、越权角色均被明确拒绝，且不泄露资源是否存在等敏感信息。
- 所有 MCP 调用按真实用户写入审计，来源标记正确，敏感参数不落日志。
- 接入页复制出的配置可直接使用；页面能力清单与 `tools/list` 完全一致。
- 凭据明文、敏感参数、用户密码哈希在任何 MCP 响应中均不可见。

## 工具版本导入导出

**状态：待排期（暂时不做）**

### 目标

支持将一个工具版本导出为文件，并在其他环境或平台导入，用于备份、迁移、分享和离线归档。对象是单个工具版本，不是执行记录、执行历史或批量执行任务。

### 范围（待细化）

- **导出对象**：一个工具版本快照
  - 工具名称、分类、描述；
  - 版本号、类型、解释器、脚本内容；
  - 参数定义：名称、显示名、类型、必填、默认值、候选项、说明、敏感标记；
  - 执行主机默认值、超时、sudo、变更说明、内容哈希。
- **不导出**：执行历史、执行日志、主机、凭据、敏感参数值、平台环境变量值、用户信息。
- **格式**：JSON 为主，带格式版本字段；可评估是否同时支持 YAML。
- **导入**：
  - 新建工具并从导入版本创建 v1；
  - 或导入为已有工具的新版本；
  - 导入前解析、字段校验、脚本大小/解释器校验、参数校验与预览确认；
  - 同名工具、版本号、分类、执行主机默认值的处理策略待确认。
- **权限与审计**：仅 admin 可导入/导出；操作写审计；敏感参数只导入定义，不导入值。
- **页面入口**：工具详情版本列表/工具列表提供“导出”；工具列表或工具详情提供“导入工具版本”。
- **安全边界**：限制文件大小、脚本长度、参数数量、分类长度；拒绝未知字段和不合法类型；不执行导入内容。

### 待确认

- 导入默认新建工具，还是允许选择导入到已有工具的新版本？
- 导出是否包含工具名称/分类/描述，还是只包含版本内容？
- 文件格式只做 JSON，还是同时支持 YAML？
- 同名工具冲突策略：拒绝、自动重命名，还是其他方式？（不允许静默覆盖）
- 是否保留原版本号，还是导入时统一作为新版本递增？

### 当前不做

- 不做执行记录、执行历史、执行日志的导入导出；不新增接口、数据库结构或页面入口，等优先级确认后单独排期。

## 平台环境变量管理

**状态：已实现（2026-11-28）**

- 平台级全局环境变量，系统管理下维护；变量名统一 `SP_` 前缀，只能包含大写字母和下划线。
- 值使用 AES-256-GCM 加密存储；管理页可见，敏感值默认掩码并支持点击查看，查看动作写审计；编辑留空表示保持原值。
- 工具执行和流程工具节点自动注入；临时命令不注入。显式工具/流程参数优先于平台变量。
- 注入值通过执行加密敏感参数通道传递，执行计划 JSON 不保存变量值；每次提交时读取当前值，执行中不受后续修改影响。
- 暂不支持按主机分组/工具范围覆盖和外部配置系统同步。

## 项目减法与兼容代码清理

**状态：已完成（2026-12-01）**

### 结果

- 数据迁移收敛为单一基线 `0001_init.sql`，移除阶段流程、字段增删和回填等历史迁移。
- 移除旧版流程阶段模型与执行计划：`Stages` / `failure_policy` / `always_run` / `stage_idx` / `step_idx`。
- 移除旧参数来源 `flow`、`input_sensitive`、流程级 `params` 入参，流程输入只由节点绑定推导。
- 移除旧数据兜底：执行/传输操作人审计回溯、旧定时任务参数过滤、旧流程映射转换、旧路由重定向。
- 清理未使用表和字段：`settings`、`flow_nodes.enabled`、`tool_versions.host_label`。
- 开发数据已清空，并提供 `go run ./cmd/seed -reset` 重新生成多场景测试数据。

### 约束

- 新基线不兼容旧版本数据库；升级旧环境需备份后清空数据库重新初始化。
- 后续数据结构变更直接从当前模型演进，不再保留过渡字段和兼容回填。

## 平台主题切换

**状态：已完成（2026-12-02）**

### 实现

- 基于 AntD `defaultAlgorithm` / `darkAlgorithm` 提供亮色、暗色两套主题，菜单、卡片、表格、表单、弹窗、抽屉等同步生效。
- 入口位于侧边栏底部用户菜单：`切换到暗色主题` / `切换到亮色主题`，切换后立即生效。
- 主题偏好保存在浏览器 `localStorage`，刷新或下次访问时恢复。
- 自定义组件适配暗色：
  - 工作台统计与趋势图；
  - 工具/流程节点画布、React Flow 控件；
  - 状态标签、执行主机筛选与主机卡片；
  - 版本对比 diff；
  - 代码编辑器与执行日志保持深色底色，暗色主题下不割裂。
- 默认主题为亮色；不跟随系统设置。

### 不做

- 不做自定义主题色或主题编辑器；
- 不做按页面、按租户的主题差异。

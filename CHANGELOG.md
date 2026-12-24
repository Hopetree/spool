# 变更日志

本文件记录 Spool 的所有重要变更。

格式遵循 [Keep a Changelog 1.1.0](https://keepachangelog.com/zh-CN/1.1.0/)，
版本号遵循 [语义化版本 2.0.0](https://semver.org/lang/zh-CN/)。
版本号与 tag 管理规则见 [VERSIONING.md](VERSIONING.md)。

## [Unreleased]

<!-- 在此记录尚未发布的变更，按 Added / Changed / Deprecated / Removed / Fixed / Security 分类。发布时移动到对应版本小节并填写日期。 -->

## [1.11.0] - 2026-12-24

### Added

- MCP 反馈管理页支持单条删除与勾选批量删除（不可恢复），删除操作按每条反馈写入 `mcp.feedback.delete` 审计。

## [1.10.1] - 2026-12-23

### Changed

- 优化 MCP 工具目录刷新提示：`initialize.instructions` 与 `spool_overview` 增加客户端缓存过期说明和 `catalog` 字段，`/mcp` 响应添加 `Cache-Control: no-store`，并在文档中说明无状态 HTTP 不发送 `tools/list_changed` 推送、新增工具需重新拉取 `tools/list` 或重连客户端。
- 执行类 MCP 工具参数统一兼容 `execution_id` 与 `id`（二者等价，推荐 `execution_id`），执行摘要同时返回 `execution_id` 与同值 `id`，并同步工具描述与文档。
- `tools_delete` 相关文档与错误提示补充执行历史默认保留 90 天并自动清理的说明。

### Fixed

- 修复 `executions_wait` 的 `timeout_sec` 超出 1-120 范围时静默回退为 30 秒的问题，改为返回明确的 `validation_error`。
- 修复工具、流程、工具参数、环境变量、凭据、主机分组与主机备注等描述类文本长度按 UTF-8 字节校验、与“字符”文案不一致的问题，统一改为按 Unicode 字符数（rune）校验。

## [1.10.0] - 2026-12-23

### Added

- 新增 MCP 问题反馈能力：所有 MCP Token 可通过 `mcp_feedback_list` 查询全部/当前 Token 反馈（用于上报前查重和查看处理进度），并通过 `mcp_feedback_submit` 上报工具描述、参数说明、错误信息、调用异常等问题，支持明确的问题分类与低/中/高优先级定位；管理员可在“系统管理 → MCP 反馈”按状态、分类、优先级和关键字筛选并更新处理状态与处理备注，也可通过管理员 MCP 工具 `mcp_feedback_update` 更新处理结果。Agent 可通过 `initialize.instructions`、`spool_overview` 的 `feedback` 提示和普通工具错误的 `feedback_hint` 发现反馈入口，成功调用与其他协议行为不受影响。

## [1.9.0] - 2026-12-20

### Added

- 临时命令执行支持自动注入平台 `SP_` 环境变量，与工具、流程保持一致。

### Changed

- 新增版本号与 Git tag 管理规范（`VERSIONING.md`）及本变更日志。

## [1.8.1-beta.2] - 2026-12-18

### Fixed

- 改进平台环境变量长值的展示与复制体验。

## [1.8.1-beta.1] - 2026-12-17

### Fixed

- 优化资源描述区域的布局与编辑体验。

## [1.8.1] - 2026-12-16

### Added

- 文件上传显示实时进度，文件下载改用浏览器原生下载。

## [1.8.0] - 2026-12-16

### Added

- 工具参数新增多行文本类型。

## [1.7.1] - 2026-12-13

### Changed

- CI 在推送发布 tag 时自动构建并推送 Docker 镜像。

## [1.7.0] - 2026-12-13

### Security

- 加固公网部署面：主机指纹校验默认改为 `strict`；HTTPS 下自动启用安全 Cookie；支持配置可信反向代理；收紧数据目录与数据库文件权限；登录失败限流覆盖 IP 与账号；限制 SSE 并发数与日志下载大小；systemd 与 Docker Compose 启用最小权限限制。

## [1.6.3] - 2026-12-13

### Fixed

- 工作台概览统计改为服务端聚合，提升统计准确性与加载性能。

## [1.6.2] - 2026-12-11

### Fixed

- 重试失败流程时同样注入平台环境变量。

## [1.6.1] - 2026-12-11

### Added

- 失败流程支持从失败节点继续重试，已成功节点不重复执行。

## [1.6.0] - 2026-12-11

### Added

- 工具支持同类型跨工具版本对比。

## [1.5.4] - 2026-12-09

### Fixed

- 用户列表列宽自适应，避免内容溢出。

## [1.5.3] - 2026-12-09

### Added

- 定时任务通知支持选择指定用户作为通知对象，发送时读取用户个人邮箱。

## [1.5.2] - 2026-12-08

### Fixed

- 优化任务历史列表的列宽与显示。

## [1.5.1] - 2026-12-08

### Fixed

- 修正任务历史名称跳转到对应执行详情。

## [1.5.0] - 2026-12-07

### Added

- 工具版本支持 tar.gz 导入导出，并可手动指定新版本号（需大于当前版本）。
- 工具卡片支持整卡点击进入详情。

### Fixed

- 任务历史优先展示定时任务名称。

## [1.4.1] - 2026-12-05

### Added

- MCP 新增通知渠道管理工具。

## [1.4.0] - 2026-12-05

### Added

- 通知渠道支持 SMTP 邮件（SSL、STARTTLS、无认证中继），SMTP 密码独立加密存储。

## [1.3.27] - 2026-12-05

### Added

- 工具卡片视图显示 Linux/Python 类型图标。

### Changed

- 调整定时任务列表列宽。

## [1.3.26] - 2026-12-05

### Added

- 定时任务详情中的执行对象可跳转到对应工具或流程。

### Changed

- 改进 MCP 面向 Agent 的说明与响应结构：补充流程输入推导、环境变量注入、节点数量与时区规则，返回结构化错误、精简工具列表、参数来源映射、cron 预览与节点级执行摘要。

## [1.3.25] - 2026-12-05

### Fixed

- 优化执行日志查看器的垂直留白。

## [1.3.24] - 2026-12-05

### Changed

- 列表默认隐藏已停用资源，可手动勾选显示。

## [1.3.23] - 2026-12-05

### Added

- 平台环境变量支持 MCP 查询与管理工具，以及 CSV 批量导入（模板下载、预览、逐行校验与审计）。

### Changed

- 工具参数名增加合法性校验，并限制脚本编辑器高度。

## [1.3.22] - 2026-12-04

### Changed

- 管理页面适配移动端。

## [1.3.21] - 2026-12-04

### Fixed

- 主机列表完整显示 IP 地址，避免截断。

## [1.3.20] - 2026-12-04

首个正式发布版本。

### Added

- 平台基础：Go + SQLite 单二进制、内嵌 React 前端；YAML 配置与环境变量覆盖；首次启动管理员账号与强制改密；会话登录；只读/操作员/管理员三级权限；审计日志和用户管理。
- 主机与凭据：主机分组、标签、启停、CSV 批量导入导出；SSH 连通性测试与环境探测；主机指纹校验；凭据独立管理，AES-256-GCM 加密且只写不读。
- 工具与版本：Shell/Python 单文件脚本；参数类型（字符串、整数、布尔、枚举、敏感等）、默认值、sudo、超时；不可变版本、分类树、版本对比页面、回滚、删除、克隆、搜索与最近访问。
- 执行：多主机并发执行，SSH/SFTP 下发与 SSE 实时日志、断线回放、日志下载；取消、超时与步骤重试；执行历史按资产类型隔离；过期执行记录自动清理（默认 90 天）。
- 流程编排（DAG）：可视化流程编辑器；条件分支、并行分支与 `any`/`all` 网关合流；节点独立主机与参数来源/上游引用；流程执行图与节点执行详情。
- 定时任务与通知：5 段 cron 调度、分类、目标过滤、任务历史、并发策略（跳过/排队）；Webhook/机器人通知渠道与投递记录。
- 临时命令与文件传输：直接向多台主机执行临时 Shell 命令；文件并发分发、流式下载及历史筛选。
- 平台环境变量：统一 `SP_` 前缀集中管理，敏感值加密，值默认可掩码查看，自动注入工具和流程。
- MCP 服务：只读与执行类工具、Token 管理与能力目录，覆盖查询、执行及运维资产管理；提供 Agent 使用文档。
- 界面与体验：亮/暗主题、分组折叠侧边栏、代码编辑器、移动端适配、工作台统计与执行趋势、路由懒加载与长日志窗口化。
- 交付：Docker Compose 部署、systemd 单元、单二进制构建、`VERSION` 文件与界面版本展示。

### Changed

- 重构执行历史为按资产类型拆分并嵌套导航。
- 重置数据库 schema，移除旧版流程参数兼容逻辑。
- 调整工具执行主机为内置主机类型参数，移除旧的 prepare 命令。
- Docker 构建默认使用国内镜像源。

### Fixed

- 修复 SSH 连接失败时步骤被错误标记为跳过、远程工作目录未创建、Python 输出缓冲等问题。
- 修复审计日志使用不可读 ID、执行详情跳转与筛选、传输失败处理等问题。
- 修复流程网关节点渲染、画布缩放、参数默认值与执行输入校验等问题。

### Security

- 敏感参数与凭据加密存储、不回显、不写审计；MCP 不返回凭据与敏感值。
- MCP Token 哈希存储并按角色与 scope 校验；主机与凭据管理仅管理员可操作，传输类 MCP 工具只读。

[Unreleased]: https://github.com/Hopetree/spool/compare/v1.11.0...HEAD
[1.11.0]: https://github.com/Hopetree/spool/releases/tag/v1.11.0
[1.10.1]: https://github.com/Hopetree/spool/releases/tag/v1.10.1
[1.10.0]: https://github.com/Hopetree/spool/releases/tag/v1.10.0
[1.9.0]: https://github.com/Hopetree/spool/releases/tag/v1.9.0
[1.8.1-beta.2]: https://github.com/Hopetree/spool/releases/tag/v1.8.1-beta.2
[1.8.1-beta.1]: https://github.com/Hopetree/spool/releases/tag/v1.8.1-beta.1
[1.8.1]: https://github.com/Hopetree/spool/commit/501b6a5c0a1fa0564b42e60c50f8957185b24b0c
[1.8.0]: https://github.com/Hopetree/spool/releases/tag/v1.8.0
[1.7.1]: https://github.com/Hopetree/spool/releases/tag/v1.7.1
[1.7.0]: https://github.com/Hopetree/spool/releases/tag/v1.7.0
[1.6.3]: https://github.com/Hopetree/spool/commit/17aa941c2ec1229b2bcab9660e480796474fe68b
[1.6.2]: https://github.com/Hopetree/spool/commit/62a0a48199e8e95feff1bbcd5a8481d1d72c8732
[1.6.1]: https://github.com/Hopetree/spool/commit/27536e6ac78e3e8bd01fbfe72176be055d6b8ed9
[1.6.0]: https://github.com/Hopetree/spool/releases/tag/v1.6.0
[1.5.4]: https://github.com/Hopetree/spool/commit/b17aa27f810def2e3717247428e7f7577d9fc5b7
[1.5.3]: https://github.com/Hopetree/spool/commit/4453ce9774e79ef0b966c92c7a6cef9955733dad
[1.5.2]: https://github.com/Hopetree/spool/commit/a93c4b34d9df0485da2ac8664f2ccefe230cdd95
[1.5.1]: https://github.com/Hopetree/spool/commit/e5c719c7e0658b6c6c0a8cdc9d6f6afbcc8f97da
[1.5.0]: https://github.com/Hopetree/spool/releases/tag/v1.5.0
[1.4.1]: https://github.com/Hopetree/spool/commit/25517bc1928b20f50f56efdbb7a096638dd573a7
[1.4.0]: https://github.com/Hopetree/spool/releases/tag/v1.4.0
[1.3.27]: https://github.com/Hopetree/spool/commit/39b010e7c10d43d4c702337507ecb23b75f5af37
[1.3.26]: https://github.com/Hopetree/spool/commit/a281a7c4c4743d824d35a3a7873303ffdb4df3bb
[1.3.25]: https://github.com/Hopetree/spool/commit/80a04ba9a2b1b44704c6f74cda73d769093738a4
[1.3.24]: https://github.com/Hopetree/spool/releases/tag/v1.3.24
[1.3.23]: https://github.com/Hopetree/spool/releases/tag/v1.3.23
[1.3.22]: https://github.com/Hopetree/spool/releases/tag/v1.3.22
[1.3.21]: https://github.com/Hopetree/spool/releases/tag/v1.3.21
[1.3.20]: https://github.com/Hopetree/spool/releases/tag/v1.3.20

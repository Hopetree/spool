# Spool

内网 Linux 运维平台：无 Agent、SSH 直连，把日常操作沉淀为带版本的脚本工具，支持多主机批量执行、实时输出、DAG 流程编排与定时任务。

> 当前状态：**M0–M5 核心功能完成**，并在其上完成 DAG 流程图编排、工具/流程分类、主机批量导入、执行历史增强与界面统一；MCP 只读接入（M6-1）、核心执行（M6-2）与运维资产管理（M6-3）已完成。设计文档见 [docs/superpowers/specs](docs/superpowers/specs/2026-11-26-spool-design.md)，待办需求见 [docs/backlog.md](docs/backlog.md)。

## 功能概览

### 主机与凭据

- 主机分组、标签、启用状态，按分组/标签/关键字筛选；左侧分组栏显示数量
- CSV 批量导入：模板下载、逐行校验、文件内重名检查、导入结果与错误行号；支持导出
- 凭据独立管理（密码/私钥），AES-256-GCM 加密存储，接口只写不读
- SSH 连通性测试与环境探测：系统、Bash、Python、SFTP、免密 sudo、setsid/timeout
- 主机指纹 TOFU 首次记录、指纹变化拒绝连接、管理员显式更新

### 工具与版本

- Shell/Python 单文件脚本；参数声明（类型/必填/默认/枚举/敏感）、sudo、超时
- 每个工具内置一个必填的“执行主机”主机类型参数，可配置默认主机；显示名称固定，直接执行工具时默认回填该默认主机
- 参数以环境变量注入；敏感参数独立加密、不回显、不写审计
- 平台环境变量统一管理（AES-256-GCM 加密、统一 `SP_` 前缀），工具与流程执行自动注入；显式参数优先，临时命令不注入
- 环境变量值在管理页可见：敏感值默认掩码、可点击查看，查看动作写审计
- 不可变版本：每次保存生成新版本，支持版本对比、回滚、删除版本、克隆、停用/删除工具
- 斜杠分类 `运维/部署/应用`，留空归入“默认”；工具列表左侧分类树（搜索/计数，数量统一右对齐）+ 右侧列表/卡片视图，支持按名称/描述/脚本内容搜索，按 Shell/Python 类型、状态筛选
- 工具与流程列表在筛选行下方直接展示最近访问（按账号记录在浏览器本地，最多 5 个），不上传服务端
- CodeMirror 6 脚本编辑：Shell/Python 语法高亮、行号；代码块复制/下载按钮悬停显示，行号栏与内容背景区分
- 工具编辑未保存时离开页面会弹出确认，覆盖侧边栏、返回、面包屑、浏览器后退与刷新关闭
- 工具详情聚合该工具的执行历史、版本列表、引用对象（流程/定时任务）与常用操作

### 执行

- 多主机批量执行，SSH/SFTP 下发脚本与环境文件，实时输出（SSE）、断线回放、历史回看、日志下载
- 工具/临时命令执行详情：左侧主机成功/失败/退出码，右侧按主机过滤的实时输出，打开即直出
- 取消、超时、步骤级重试；主机级状态与错误摘要
- SSH 连接或主机不可用会标记对应主机和步骤失败，并返回 `ssh_error` / `host_unavailable` 错误码；只有流程分支未触发的节点才标记为跳过
- 并发控制：全局步骤/主机上限、同一主机跨任务串行、单步输出 20MB 截断
- 状态：queued/running/success/partial/failed/cancelled/interrupted；服务重启后未完成执行标记 interrupted
- 临时命令：不建工具直接对一批主机执行 shell，保留执行记录与实时输出；历史支持状态/时间/命令搜索与服务端分页
- 执行历史按资产类型隔离：工具、流程、临时命令、定时任务各自独立；资产详情只显示自身记录

### 流程编排（DAG）

- React Flow 流程图编辑器：双击画布或从节点句柄拖到空白处直接建节点；节点即工具，连线即执行顺序
- 流程编辑按“基本信息 → 流程设计 → 参数设置”三步组织；超时、重试在节点配置中完成，执行主机与普通参数统一在第三步配置来源
- 条件分支：`always` / `success` / `failure` / `output_contains` / `output_not_contains`
- 并行分支：一个节点可有多条出边，满足条件的下游同时执行；汇合为 OR-join（任一入边触发即可执行）
- 失败被非 `always` 条件边匹配时视为已处理，不会让流程失败；未被处理的失败导致对应主机执行失败
- 参数按节点工具配置，来源支持工具默认值、固定值、执行时输入、引用上游节点参数；执行输入的输入名与显示标题流程内唯一，后续节点通过引用复用
- 执行时输入不继承工具默认值，执行表单默认留空；需要默认值时应选择“工具默认值”来源
- 引用在上游祖先节点间编译期解析，支持同类型参数复用；敏感值沿引用链传播，遵循同一套加密与脱敏规则
- 执行主机是工具内置的主机类型参数，来源支持工具默认值、固定主机、执行时选择、引用上游参数；节点只在其解析后的主机上执行，与其他参数遵循同一套引用和唯一性规则
- 支持流程最大执行时长；流程执行详情展示执行图，点击节点查看该节点的工具执行详情与输出
- 流程列表支持按名称/描述/工具搜索，分类树计数与最近访问布局同工具列表
- 流程分类、复制、启停、删除

### 定时任务

- 5 段 cron + 常用周期，中文人类可读描述与下次运行时间预览
- 目标为工具或流程；工具始终使用任务指定的主机，流程使用流程内主机参数的值；并发策略（跳过/排队），手动立即执行
- 错过触发不补跑；支持启停与删除
- 支持斜杠分类（如 `运维/发布/日常`，留空归入“默认”），列表左侧分类树搜索与计数，可按分类筛选
- 列表展示名称、分类、执行对象、cron、运行时间和状态，列较多时支持横向滚动查看完整内容
- 列表支持任务名称、执行对象类型、执行对象名称和状态过滤
- 独立的任务历史页：全部定时任务执行情况，单任务详情内也可查看自身历史

### 通知、文件与系统管理

- 通知：Webhook / 飞书 / 钉钉 / 企业微信机器人，失败或每次都通知，加签密钥加密，投递重试与投递记录
- 文件分发：上传文件并并发 SFTP 分发到多台主机（目录/文件名/权限/覆盖策略/进度/取消），左侧配置、右侧传输详情与最近分发
- 文件下载：从主机流式下载，左侧配置、右侧传输详情与最近下载
- 传输历史：支持按文件/路径/主机/操作人搜索，按方向、状态、时间范围过滤和服务端分页
- 用户：管理员/操作员/只读三级角色；管理员管理全部与系统配置，操作员可管理运维资产并执行任务，只读仅查看；创建/编辑/停用、重置密码（强制改密）、强制下线、删除，保护最后一个管理员；权限矩阵见 [角色与权限](docs/roles-and-permissions.md)
- 环境变量：系统管理下集中维护，统一 `SP_` 前缀；值可见，敏感值默认掩码并可点击查看；查看与变更写审计
- 审计日志：筛选查询人为操作（登录、主机、凭据、工具、流程、执行、定时任务管理/手动触发、通知、用户、传输等）；自动调度执行不写入审计

### 界面与使用

- 侧边栏支持整栏折叠；菜单按图标分组展示，分类标题不可点击，除“系统配置”默认折叠外其余分组默认展开；工作台提供统计、近 7 天执行趋势（悬浮查看每日明细）、快捷操作与可筛选的执行历史
- 资源统一为“列表 → 详情（历史/版本/引用）→ 编辑（配置）”：工具、流程、定时任务结构一致
- 统一 PageHeader（面包屑/标题/操作）、表格行内文字链 + “更多”菜单、浅色状态标签
- 列表支持搜索、状态与时间范围过滤、分页；不同资产的执行历史分开查看
- 支持亮色/暗色主题切换，入口在侧边栏底部用户菜单；偏好保存在浏览器本地，日志与代码编辑器保持深色

### MCP 接入（M6-1 / M6-2 / M6-3）

- 独立 Bearer Token：绑定平台用户，scope 为 `read`/`execute`/`admin`，支持编辑名称/权限/有效期、轮换密钥、吊销和删除，明文只在创建或轮换时显示一次
- `/mcp`：Streamable HTTP + JSON-RPC 2.0，支持 `initialize`、`tools/list`、`tools/call`
- 59 个工具，按平台功能分类；`tools/list` 按 Token scope 与用户角色过滤
- 每个工具描述包含用途、适用场景、返回结果、下一步工具和参数来源；`initialize` 返回推荐工作流，便于 Agent 按场景选择工具
- 23 个只读工具：21 个常规只读（含凭据元数据、通知渠道列表，需操作员及以上）；审计、用户查询为 admin 专用
- 7 个执行工具：工具/流程/临时命令执行、等待、取消、重跑、立即触发定时任务；支持可选 `idempotency_key`
- 17 个运维资产管理工具：工具/流程/定时任务的新增、编辑、克隆、启停、回滚、删除，cron 预览
- 12 个主机与凭据工具（仅管理员）：主机/分组/凭据的新增、编辑、删除、导入、指纹更新和主机测试
- `/mcp` 接入页：Token 管理、端点、Claude Desktop/Cursor/Cline 配置片段、按分类查看的能力清单；所有调用按真实用户写审计

## 技术栈

- 后端：Go 1.26、Gin、sqlx、goose、SQLite（modernc，纯 Go，无 CGO）、bcrypt、log/slog、robfig/cron、x/crypto/ssh、pkg/sftp
- 加密：AES-256-GCM；凭据与敏感参数使用独立主密钥 `master.key`（0600）
- 前端：React 18、TypeScript、Vite、Ant Design 5、TanStack Query、Zustand、React Router、CodeMirror 6、@xyflow/react
- 交付：前端构建产物 `go:embed` 进二进制，单文件运行；优先使用 Docker Compose 部署

## 本地开发

```bash
# 后端（默认监听 :8080，数据目录 ./data）
make dev-api

# 前端（Vite dev server，:5173，代理 /api 到 :8080）
make dev-web
```

首次启动会在后端 stdout 打印初始管理员账号与随机密码，登录后强制修改。

可选：复制配置模板后按需修改。

```bash
cp config.example.yaml config.yaml
```

### 开发测试数据

```bash
make seed           # 清空 data/ 并重建多场景测试数据
```

种子数据包含 4 个账号（`admin/Admin@1234`、`ops/Ops@12345`、`viewer/Viewer@123`、停用账号）、6 台本地演示主机、12 个工具、8 个流程、8 个定时任务、20 条执行记录、12 条传输记录及审计数据。演示执行依赖本机 `127.0.0.1:2222` 的 SSH 沙箱；不可用时用 `go run ./cmd/seed -reset -skip-executions` 只生成资源。

## 构建

```bash
make build          # 产物 bin/spool，前端已嵌入
make test           # go test ./... + 前端 vitest
```

`make build` 会先构建前端并复制到 `internal/web/dist`，再以 `CGO_ENABLED=0` 编译单二进制。

## 部署

### Docker Compose（推荐）

需要 Docker 20.10+ 与 Compose v2。首次部署：

```bash
cp .env.example .env
# 按需修改 SPOOL_BASE_URL、SPOOL_PORT、SPOOL_TIMEZONE
# HTTPS 反向代理部署时设置 SPOOL_COOKIE_SECURE=true
docker compose up -d --build
docker compose logs -f spool
```

启动日志会打印初始管理员账号与随机密码：

```bash
docker compose logs spool | grep "Initial password"
```

默认访问 `http://<host>:8080`。`SPOOL_PORT` 只修改宿主机端口，容器内始终监听 8080。

升级：

```bash
git pull
docker compose up -d --build
```

数据保存在命名卷 `spool-data` 中，包含 `spool.db`、`master.key`、`logs/` 和 `tmp/`。卷名可通过 `SPOOL_VOLUME` 修改；若修改了卷名，请同步替换下面备份/恢复命令中的 `spool-data`。备份建议先停止容器，确保 SQLite 一致性：

```bash
docker compose stop spool
mkdir -p backup
docker run --rm -v spool-data:/data -v "$PWD/backup":/backup alpine \
  tar czf /backup/spool-data-$(date +%F-%H%M).tar.gz -C /data .
docker compose start spool
```

恢复时同样先停止容器，将归档解压回卷（会覆盖现有数据，请先确认）：

```bash
docker compose stop spool
docker run --rm -v spool-data:/data -v "$PWD/backup":/backup alpine \
  sh -c 'rm -rf /data/* && tar xzf /backup/spool-data-YYYY-MM-DD-HHMM.tar.gz -C /data'
docker compose start spool
```

如果必须让数据落在宿主机目录，可把 `docker-compose.yml` 中的 `spool-data:/data` 改为 `./data:/data`，并确保目录对容器内 UID 10001 可写：

```bash
mkdir -p data && sudo chown -R 10001:10001 data
docker compose up -d --build
```

如需配置文件（例如直接启用 TLS），可将 `config.example.yaml` 复制为 `config.yaml`，并在 `docker-compose.yml` 的 `volumes` 下增加：

```yaml
      - ./config.yaml:/app/config.yaml:ro
```

环境变量会覆盖文件中的对应值。

### systemd（可选）

```bash
useradd --system --home /var/lib/spool --shell /usr/sbin/nologin spool
install -d -o spool -g spool -m 0755 /opt/spool /var/lib/spool /etc/spool
install -o spool -g spool -m 0755 bin/spool /opt/spool/spool
install -o spool -g spool -m 0600 config.example.yaml /etc/spool/config.yaml
install -m 0644 deploy/spool.service /etc/systemd/system/spool.service
systemctl daemon-reload && systemctl enable --now spool
```

初始密码：

```bash
journalctl -u spool -n 50 | grep "Initial password"
```

首次登录后必须修改密码。

### 数据目录

Docker 部署的数据目录是卷内 `/data`；systemd 部署默认 `/var/lib/spool`：

```
spool.db      SQLite（WAL）
master.key    凭据/敏感参数加密主密钥（0600）
logs/         执行日志（JSONL，按执行 ID）
tmp/          传输暂存
spool.lock    单实例锁
```

systemd 备份：使用 `sqlite3 /var/lib/spool/spool.db ".backup '/backup/spool.db'"`，并复制 `logs/` 与 `master.key`。**丢失 `master.key` 会导致所有已存凭据与敏感参数作废**，需与数据库一并妥善备份。

> 数据库 schema 已收敛为单一基线迁移，不再兼容旧版本数据库。从旧版本升级时请先备份，再清空 `spool.db` 后重新初始化。

## 配置

完整示例见 [config.example.yaml](config.example.yaml)；Docker Compose 的环境变量模板见 [.env.example](.env.example)。

| 键 | 默认 | 说明 |
|---|---|---|
| `server.listen` | `:8080` | 监听地址 |
| `server.base_url` | 空 | 对外访问地址，用于通知链接与 Origin 校验 |
| `server.cookie_secure` | `false` | HTTPS 部署时置 `true` |
| `server.tls.cert/key` | 空 | 同时配置则直接启用 HTTPS |
| `data_dir` | `./data` | 数据目录 |
| `timezone` | `Asia/Shanghai` | 展示与调度时区 |
| `logging.level` | `info` | debug/info/warn/error |
| `security.session_ttl_hours` | `12` | 会话有效期 |
| `security.login_max_failures` | `5` | 登录失败锁定阈值 |
| `security.login_lockout_minutes` | `5` | 锁定时长 |
| `security.host_key_policy` | `tofu` | 主机指纹策略（tofu/strict） |
| `execution.max_concurrent_steps` | `20` | 全局并行步骤上限 |
| `execution.max_concurrent_host_runs` | `50` | 全局并行主机执行上限 |
| `execution.default_step_timeout_sec` | `300` | 默认步骤超时 |
| `execution.step_output_limit_mb` | `20` | 单步输出截断阈值 |
| `execution.retention_days` | `90` | 执行记录保留天数（清理任务待实现） |
| `transfer.max_upload_mb` | `512` | 单次分发文件大小上限 |
| `transfer.max_download_mb` | `200` | 单次下载文件大小上限 |
| `transfer.concurrency` | `10` | 分发并发数 |

环境变量可覆盖：`SPOOL_LISTEN`、`SPOOL_BASE_URL`、`SPOOL_DATA_DIR`、`SPOOL_LOG_LEVEL`、`SPOOL_TIMEZONE`、`SPOOL_COOKIE_SECURE`。

## 安全说明

- 会话为服务端会话表 + HttpOnly Cookie（SameSite=Lax），登录后重新生成 token
- 修改类请求校验 Origin，跨站请求直接拒绝
- 密码 bcrypt cost 12；连续失败锁定
- 凭据与敏感参数只写不读，接口不回显明文；审计不记录敏感值
- 响应包含 CSP、X-Frame-Options、nosniff 等安全头
- 生产环境建议启用 HTTPS（直接配置证书或反向代理），并设置 `server.cookie_secure: true`

## 目录结构

```
cmd/spool                启动与装配
internal/config          配置
internal/store           SQLite、迁移
internal/auth            密码、会话、引导管理员
internal/audit           审计写入
internal/credential      凭据加密与主密钥
internal/host            主机、分组、SSH 探测
internal/tool            工具与版本
internal/flow            流程 DAG、参数来源与引用解析、编译
internal/exec            执行引擎、图调度、SSE 事件、日志
internal/schedule        定时任务
internal/notify          通知渠道与投递
internal/transfer        文件分发/下载
internal/api             HTTP 路由与中间件
internal/web             前端产物嵌入
web/                     React 应用
docs/                    设计文档、调研与待办
deploy/                  systemd 单元
Dockerfile               多阶段构建镜像
docker-compose.yml       推荐部署方式
.env.example             Compose 环境变量模板
```

## 待办需求

### MCP 接入（M6-1 / M6-2 / M6-3 已完成）

任意支持 MCP 的 Agent 可通过独立 Bearer Token 接入 `/mcp`（Streamable HTTP + JSON-RPC 2.0），当前开放只读查询、执行与运维资产管理：平台概览、主机与分组、凭据、工具/版本/引用、流程、定时任务、执行历史/事件/日志、传输记录；工具、流程、定时任务可创建、编辑和删除。主机、分组、凭据的管理与主机测试仅管理员可用；凭据元数据对操作员可读，审计与用户查询需 admin 角色 + admin scope。

- Token 绑定平台用户，scope 为 `read`/`execute`/`admin`，可设有效期、可吊销，记录最近使用；所有 `tools/call` 按真实用户写审计
- 执行工具：工具/流程/临时命令执行、等待、取消、重跑、立即触发定时任务；可选幂等键
- 管理工具：工具/流程/定时任务 CRUD、工具回滚/版本删除、流程克隆/启停、定时任务 cron 预览
- 管理员工具：主机/分组/凭据 CRUD、主机导入/指纹/测试，以及审计和用户查询
- 接入页 `/mcp`：Token 管理、接入地址、Claude Desktop/Cursor/Cline 配置片段、按分类查看的能力清单
- 限流、客户端真实联调仍待后续阶段；MCP 文件传输只提供历史与详情查询，不开放上传、下载或取消
- 详细能力清单与阶段计划见 [docs/backlog.md](docs/backlog.md)

**对当前开发的要求**：新增能力优先放在 service 层并保持与 HTTP/UI 解耦，参数校验、权限、审计、稳定 JSON DTO 可被 MCP 层复用；长任务保持“创建返回 ID + 查询状态/日志”的模式。

### 工具版本导入导出（暂不实施）

支持将单个工具版本导出为 JSON 文件并重新导入，用于备份、迁移、分享和离线归档。导出内容包含脚本、参数定义、执行主机默认值、超时、sudo 等版本信息；不包含执行历史、日志、主机、凭据和敏感参数值。导入默认新建工具或作为已有工具的新版本、同名冲突与格式策略待确认，详见 [docs/backlog.md](docs/backlog.md)。当前不实现接口与页面。


## 路线图

| 里程碑 | 内容 |
|---|---|
| M0（已完成） | 骨架、登录、会话、审计基础、前端外壳、CI |
| M1（已完成） | 主机、分组/标签、凭据加密、连通性测试与环境探测、指纹 |
| M2（已完成） | 工具与不可变版本、参数、SSH/SFTP 执行、实时输出（SSE）、历史、取消/超时/重试 |
| M3（已完成） | 流程：DAG 节点图、条件/并行分支、节点参数来源与引用、执行图与节点输出 |
| M4（已完成） | 定时任务（cron、并发策略）、通知渠道 |
| M5（已完成） | 临时命令、文件分发/下载、用户管理、审计页面、打包 |
| M5+（已完成） | 工具/流程分类、批量导入、执行历史隔离与增强、界面统一 |
| M6-1（已完成） | MCP Token、Streamable HTTP JSON-RPC、23 个只读工具、接入页 |
| M6-2（已完成） | 8 个执行工具（含管理员专属的主机测试）、等待/取消/重跑、幂等键 |
| M6-3（已完成） | 28 个管理工具：17 个操作员工具/流程/定时任务工具 + 11 个管理员主机/凭据管理工具 |
| M6-4（待排期） | 限流、客户端真实联调 |
| 待排期 | 工具版本导入导出 |
| 收尾（待排期） | 执行记录自动清理、运行时设置页、前端分包与日志虚拟滚动 |

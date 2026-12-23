<h1 align="center">Spool</h1>

<p align="center">
  内网 Linux 运维平台 · 无 Agent · SSH 直连
  <br>
  把日常操作沉淀为带版本的脚本工具，支持多主机批量执行、实时日志、DAG 流程编排与定时任务。
</p>

<p align="center">
  <img alt="Go" src="https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&logoColor=white">
  <img alt="React" src="https://img.shields.io/badge/React-18-61DAFB?logo=react&logoColor=black">
  <img alt="TypeScript" src="https://img.shields.io/badge/TypeScript-5-3178C6?logo=typescript&logoColor=white">
  <img alt="SQLite" src="https://img.shields.io/badge/SQLite-embedded-003B57?logo=sqlite&logoColor=white">
  <a href="https://hub.docker.com/r/hopetree/spool"><img alt="Docker Hub" src="https://img.shields.io/badge/Docker%20Hub-hopetree%2Fspool-2496ED?logo=docker&logoColor=white"></a>
  <img alt="Docker Compose" src="https://img.shields.io/badge/Docker-Compose-2496ED?logo=docker&logoColor=white">
</p>

<p align="center">
  <img alt="MCP Server 75 tools" src="https://img.shields.io/badge/MCP%20Server-75%20tools-7C3AED">
  <img alt="Agentless SSH" src="https://img.shields.io/badge/Agentless-SSH-0EA5E9?logo=linux&logoColor=white">
  <img alt="DAG Flows" src="https://img.shields.io/badge/DAG-Flows-8B5CF6">
  <img alt="Realtime SSE" src="https://img.shields.io/badge/Realtime-SSE-10B981">
  <img alt="RBAC 3 roles" src="https://img.shields.io/badge/RBAC-3%20roles-EA580C">
  <img alt="SMTP Notify" src="https://img.shields.io/badge/SMTP-Notify-EC4899">
</p>

<p align="center">
  <a href="#截图">截图</a> ·
  <a href="#核心功能">核心功能</a> ·
  <a href="#快速开始">快速开始</a> ·
  <a href="#文档">文档</a> ·
  <a href="#开发">开发</a>
</p>

## 为什么是 Spool

- **无 Agent**：通过标准 SSH 连接主机，不安装客户端，主机侧无需额外端口。
- **脚本即资产**：工具带不可变版本、参数定义、执行主机和审计记录，可回滚、可复用。
- **流程而不是命令堆叠**：DAG 编排、条件分支、并行与网关合流，失败与重试有明确语义。
- **部署足够轻**：Go 单二进制内嵌前端，SQLite 存储，官方 Docker 镜像 `hopetree/spool` 拉取即可运行。
- **为 Agent 准备**：内置 MCP 服务，75 个工具覆盖查询、执行、运维资产管理，并支持 Agent 与管理员通过 MCP 查询、上报和更新 MCP 使用问题反馈。

## 截图

<table>
  <tr>
    <td colspan="2"><img src="docs/screenshots/home.webp" width="100%" loading="lazy" alt="工作台"><br><sub>工作台：资源统计、近 7 天执行趋势与可筛选的执行历史</sub></td>
  </tr>
  <tr>
    <td width="50%"><img src="docs/screenshots/hosts.webp" width="100%" loading="lazy" alt="主机与凭据"><br><sub>主机分组、标签、连通性测试与指纹状态</sub></td>
    <td width="50%"><img src="docs/screenshots/tools.webp" width="100%" loading="lazy" alt="工具库"><br><sub>带版本的 Shell/Python 工具与分类</sub></td>
  </tr>
  <tr>
    <td><img src="docs/screenshots/flow-detail.webp" width="100%" loading="lazy" alt="流程详情"><br><sub>DAG 流程图、条件分支与并行执行</sub></td>
    <td><img src="docs/screenshots/execution-detail.webp" width="100%" loading="lazy" alt="执行详情"><br><sub>节点状态、主机结果与实时日志</sub></td>
  </tr>
  <tr>
    <td><img src="docs/screenshots/schedules.webp" width="100%" loading="lazy" alt="定时任务"><br><sub>cron 任务、执行对象与下次运行时间</sub></td>
    <td><img src="docs/screenshots/mcp.webp" width="100%" loading="lazy" alt="MCP 接入"><br><sub>MCP Token、能力清单与工具调用</sub></td>
  </tr>
</table>

## 核心功能

- **主机与凭据**：分组、标签、CSV 批量导入/导出；SSH 连通性测试与环境探测；主机指纹默认严格校验（strict）；凭据 AES-256-GCM 加密，只写不读。
- **工具与版本**：Shell/Python 单文件脚本，参数（类型/必填/默认/枚举/敏感）、默认主机、超时与 sudo；不可变版本、手动版本号、版本对比与同类型工具对比、回滚与克隆；支持 tar.gz 版本导入导出。
- **执行**：多主机并发执行，SSE 实时输出与断线回放，取消、超时与步骤重试；失败流程可从失败节点继续执行（已成功节点不重跑，使用工具最新版本）；工具/流程/临时命令/定时任务执行历史相互隔离。
- **流程编排**：React Flow 画布；`always`/`success`/`failure`/输出匹配条件边；并行分支与 `any`/`all` 网关合流；节点参数支持默认值、固定值、执行时输入和上游引用。
- **自动化**：5 段 cron、错过不补跑、跳过/排队并发策略；邮件（SMTP，SSL/STARTTLS）通知，通知对象从用户个人信息读取邮箱；文件分发与下载。
- **平台能力**：管理员/操作员/只读三级权限、审计日志、平台环境变量（工具、流程和临时命令自动注入）、亮暗主题与移动端适配；MCP 提供 75 个按功能分类的工具，支持 Agent 查重、反馈问题并通过 MCP 处理闭环。

完整说明见 [功能清单](docs/features.md)。

## 快速开始

### Docker 官方镜像（推荐）

官方镜像仓库：[`hopetree/spool`](https://hub.docker.com/r/hopetree/spool)，支持 `linux/amd64`，提供 `latest`、`1.10`、`1.10.0` 等标签。需要 Docker 20.10+。

```bash
docker pull hopetree/spool:latest
docker run -d --name spool \
  --restart unless-stopped \
  --init \
  -p 8080:8080 \
  -v spool-data:/data \
  -e SPOOL_BASE_URL=http://localhost:8080 \
  -e SPOOL_TIMEZONE=Asia/Shanghai \
  --read-only --tmpfs /tmp --cap-drop ALL \
  --security-opt no-new-privileges:true \
  hopetree/spool:latest
docker logs spool | grep "Initial password"
```

启动日志会打印初始管理员账号与随机密码，首次登录后强制修改。默认访问 `http://<host>:8080`。

升级、备份恢复、Docker Compose 构建、systemd 与完整配置见 [部署与配置](docs/deployment.md)。

### 单二进制

```bash
make build
./bin/spool
```

产物为 `bin/spool`，前端已嵌入；默认监听 `:8080`，数据目录 `./data`。

## 技术栈

- **后端**：Go 1.26、Gin、sqlx、goose、SQLite（modernc，纯 Go，无 CGO）、bcrypt、robfig/cron、x/crypto/ssh、pkg/sftp
- **前端**：React 18、TypeScript、Vite、Ant Design 5、TanStack Query、Zustand、CodeMirror 6、@xyflow/react
- **加密**：AES-256-GCM，凭据与敏感参数使用独立主密钥 `master.key`
- **交付**：前端构建产物 `go:embed` 进二进制，官方镜像 `hopetree/spool` 为首选部署方式

## 文档

- [功能清单](docs/features.md)：完整模块与行为说明
- [部署与配置](docs/deployment.md)：Docker 部署、Compose、systemd、数据目录、备份与配置项
- [角色与权限](docs/roles-and-permissions.md)：三级角色与 MCP scope 矩阵
- [MCP 接入](docs/mcp.md)：端点、Token、75 个工具目录、Agent 工作流与安全边界
- [变更日志](CHANGELOG.md)：版本发布记录与更新说明
- [后续计划](docs/backlog.md)：未完成事项

## 开发

需要 Go 1.26+、Node.js 20+。

```bash
make dev-api   # 后端，默认 :8080
make dev-web   # 前端，Vite :5173，代理 /api 到 :8080
make test      # go test ./... + 前端 vitest
make build     # 单二进制 bin/spool
```

本地演示数据：

```bash
make seed      # 清空 data/ 并重建多场景测试数据
```

## 安全

- 凭据密码、私钥、敏感参数和通知密钥只写不读；敏感值加密存储，审计不记录明文。
- 密码 bcrypt 加盐，服务端会话 + HttpOnly Cookie；修改类请求校验 Origin，响应带 CSP 等安全头。
- 登录失败锁定；生产环境建议启用 HTTPS 并设置 `server.cookie_secure: true`。
- MCP Token 使用 SHA-256 哈希存储，按用户角色与 scope 双重校验，可过期、轮换和吊销。

## 项目结构

```text
cmd/spool          启动与依赖装配
internal/          业务模块（host、tool、flow、exec、schedule、notify、transfer、mcp 等）
web/               React 前端
docs/              功能、部署、权限、MCP 与截图
deploy/            systemd 单元
Dockerfile         多阶段构建镜像
docker-compose.yml 推荐部署方式
```

---

Spool 面向内网或受信任网络设计。如需暴露到公网，请配合 HTTPS、访问控制与定期备份。

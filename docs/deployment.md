# 部署与配置

> Docker Compose、systemd、数据目录、备份与完整配置说明。

## Docker Compose（推荐）

需要 Docker 20.10+ 与 Compose v2。首次部署：

```bash
cp .env.example .env
# 按需修改 SPOOL_BASE_URL、SPOOL_PORT、SPOOL_TIMEZONE
# HTTPS 反向代理部署时设置 SPOOL_COOKIE_SECURE=true
docker compose up -d --build
docker compose logs -f spool
```

镜像构建默认使用国内网络镜像：npm 使用 `https://registry.npmmirror.com`，Go 使用 `https://goproxy.cn,direct`。可在 `.env` 中修改 `NPM_CONFIG_REGISTRY`、`GOPROXY` 覆盖。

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

## systemd（可选）

```bash
useradd --system --home /var/lib/spool --shell /usr/sbin/nologin spool
install -d -o spool -g spool -m 0755 /opt/spool /etc/spool
install -d -o spool -g spool -m 0700 /var/lib/spool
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

## 数据目录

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

完整示例见 [config.example.yaml](../config.example.yaml)；Docker Compose 的环境变量模板见 [.env.example](../.env.example)。

| 键 | 默认 | 说明 |
|---|---|---|
| `server.listen` | `:8080` | 监听地址 |
| `server.base_url` | 空 | 对外访问地址，用于通知链接与 Origin 校验 |
| `server.cookie_secure` | 自动 | HTTPS/base_url 为 https 时强制开启 |
| `server.trusted_proxies` | 空 | 可信反向代理 IP/CIDR；为空时不信任 `X-Forwarded-For` |
| `server.tls.cert/key` | 空 | 同时配置则直接启用 HTTPS |
| `data_dir` | `./data` | 数据目录 |
| `timezone` | `Asia/Shanghai` | 展示与调度时区 |
| `logging.level` | `info` | debug/info/warn/error |
| `security.session_ttl_hours` | `12` | 会话有效期 |
| `security.login_max_failures` | `5` | 登录失败锁定阈值 |
| `security.login_lockout_minutes` | `5` | 锁定时长 |
| `security.host_key_policy` | `strict` | 主机指纹策略（strict/tofu；tofu 仅建议内网临时使用） |
| `execution.max_concurrent_steps` | `20` | 全局并行步骤上限 |
| `execution.max_concurrent_host_runs` | `50` | 全局并行主机执行上限 |
| `execution.default_step_timeout_sec` | `300` | 默认步骤超时 |
| `execution.step_output_limit_mb` | `20` | 单步输出截断阈值 |
| `execution.retention_days` | `90` | 执行记录保留天数，每日 03:00 自动清理 |
| `transfer.max_upload_mb` | `512` | 单次分发文件大小上限 |
| `transfer.max_download_mb` | `200` | 单次下载文件大小上限 |
| `transfer.concurrency` | `10` | 分发并发数 |

环境变量可覆盖：`SPOOL_LISTEN`、`SPOOL_BASE_URL`、`SPOOL_DATA_DIR`、`SPOOL_LOG_LEVEL`、`SPOOL_TIMEZONE`、`SPOOL_COOKIE_SECURE`、`SPOOL_TRUSTED_PROXIES`。

## 安全建议

- 会话为服务端会话表 + HttpOnly Cookie（SameSite=Lax），登录后重新生成 token
- 修改类请求校验 Origin，跨站请求直接拒绝；反向代理需保留原始 Host 或配置 `server.base_url`
- 仅当请求来自 `server.trusted_proxies` 时才采信 `X-Forwarded-For`；代理应覆盖该头而不是追加
- 密码 bcrypt cost 12；连续失败按账号、IP、IP+账号三个维度锁定
- 凭据与敏感参数只写不读，接口不回显明文；审计不记录敏感值
- 主机默认 `strict` 指纹策略；新主机先执行连通性测试并核对指纹，地址/端口变更会自动清空旧指纹
- 响应包含 CSP、frame-ancestors、Permissions-Policy 等安全头；HTTPS 时自动下发 HSTS 并强制安全 Cookie
- 生产环境必须启用 HTTPS（直接配置证书或反向代理），端口只绑定内网/回环地址
- `master.key` 与数据库分开保管、分开备份；数据库文件权限应为 0600，数据目录 0700

# 版本与 tag 管理规范

本文件是 Spool 项目版本号与 Git tag 的唯一标准来源。每次发布、打 tag 或判断版本号前，必须先阅读并遵循本文件。

## 1. tag 命名格式（强制）

### 1.1 正式版

格式：`vX.Y.Z`

示例：`v1.4.2`、`v2.0.0`

### 1.2 非正式版（beta）

格式：`vX.Y.Z-beta.N`

示例：`v1.4.2-beta.1`

固定规则：

- 必须以小写 `v` 开头，紧跟 `X.Y.Z` 三段非负整数。
- 禁止写成 `1.4.2`、`v1.4`、`V1.4.2`、`release-1.4.2`。
- 非正式版只允许 `-beta.N` 后缀：
  - `Z` 与 `beta` 之间是连字符 `-`
  - `beta` 与 `N` 之间是点号 `.`
  - 禁止 `vX.Y.Z.beta.N`、`vX.Y.Z-betaN`、`vX.Y.Z-beta1`、`vX.Y.Z-beta.0`、`-rc.1`、`.alpha.1`、`.dev`、`-SNAPSHOT`、`final` 等写法。
- `N` 从 `1` 开始；同一 `X.Y.Z` 下每次预发布递增 1（如 `-beta.1` → `-beta.2`）。
- 一旦正式版 `vX.Y.Z` 发布，该 `X.Y.Z` 的 beta 序列即结束，后续改动必须递增版本号，不得再出现该版本的 `-beta.N+1`。
- 禁止使用 `latest`、`stable`、`vX.Y.Z.new`、`vX.Y.Z-old` 等无意义命名；正式版不得使用四段数字（如 `v1.4.2.1`）。
- 同一版本不得存在同义 tag（如 `v1.4.2.beta.1`、`v1.4.2-rc.1`）。
- tag 一律使用 **annotated tag**；历史 lightweight tag 保持不动，不得重打或移动。

## 2. 版本号递增规则

按以下顺序判断，一次改动同时命中多类时取影响面最大的一类（X 优先于 Y，Y 优先于 Z）：

| 改动类型 | 动作 | 示例 |
|---|---|---|
| 大型改动：架构重构、模块拆分或合并、不兼容的 API/协议/数据格式变更、整体重写、地基性技术选型更换 | X + 1，Y 与 Z 归零 | `v1.4.2` → `v2.0.0` |
| 涉及数据库改动：表结构、字段、索引、约束、migration、数据回填或清洗脚本 | Y + 1，Z 归零 | `v1.4.2` → `v1.5.0` |
| 新增功能（即使同时含数据库改动也成立） | Y + 1，Z 归零 | `v1.4.2` → `v1.5.0` |
| 小改动：bug 修复、文案/样式微调、配置调整、日志与埋点补充、依赖小版本升级、测试补充 | Z + 1 | `v1.4.2` → `v1.4.3` |

判定细则：

- 给出更低版本号即为错误；不得因为“觉得版本号太大”而降级，也不得跳号。
- 四类都不命中时（如仅改注释、仅内部格式整理），按最小改动取 Z + 1，并在判定依据注明“仅文档/格式类改动，按最小改动处理”；若改动尚未合入或无需发布，明确写“本次无需新 tag”并说明原因。
- 升到新的 X 或 Y 时，必须显式说明被归零的位（如 `v1.4.2` → `v2.0.0`，Y、Z 归零）。
- 非正式版：先按上表算出目标 `X.Y.Z`，再追加 `-beta.N`；`N` = 仓库中该 `X.Y.Z` 下已存在的最大 beta 序号 + 1，不存在则为 1。无法读取仓库 tag 时如实说明并请用户提供已有 tag，不得凭空假定序号。

## 3. 版本号声明位置与同步要求

### 3.1 本项目版本号声明位置

发布时必须同步以下位置，不得只改一处：

1. 根目录 `VERSION` 文件：`X.Y.Z` 或 `X.Y.Z-beta.N`
2. `.env.example` 中 `SPOOL_VERSION`：与 `VERSION` 一致
3. `web/package.json` 中 `version`：与 `VERSION` 一致
4. `web/package-lock.json` 中顶层 `version` 与 `packages[""].version`：与 `VERSION` 一致
5. `CHANGELOG.md`：包含与 `VERSION` 一致的版本小节，标题格式为 `## [X.Y.Z] - YYYY-MM-DD` 或 `## [X.Y.Z-beta.N] - YYYY-MM-DD`

以下位置从上述声明派生，不需要单独维护版本号：

- `Makefile` 从 `VERSION` 读取并写入二进制 `main.version`
- `Dockerfile` 使用 `ARG VERSION`，未传时读取 `VERSION`
- `.github/workflows/ci.yml` 从 tag 推导镜像版本
- 运行时 `/api/v1/version` 返回构建时写入的版本
- 依赖包自身在 `web/package-lock.json` 中的版本不随发布修改

其他版本号来源（如未来新增部署清单、Helm chart 等）在引入时必须同步纳入本节清单。

### 3.2 写法与发布顺序

- 正式版 `vX.Y.Z` ↔ 版本号 `X.Y.Z`。
- 非正式版 `vX.Y.Z-beta.N` ↔ 版本号 `X.Y.Z-beta.N`（不得写成 `X.Y.Z.beta.N`）。
- 本项目版本号文件一律不带前缀 `v`，仅 tag 带 `v`。
- 发布顺序固定：判定版本号 → 修改全部版本号声明文件 → 按 3.3 更新 `CHANGELOG.md` → 运行测试和构建 → 提交 → 创建 annotated tag → 推送（先推提交，再推 tag）。tag 指向的提交中版本号必须已是新值。
- 发现版本号与现有 tag 不一致时，不得沉默；列入输出并给出修正方案。历史 tag 一律不重写，只报告。

### 3.3 CHANGELOG 维护规范

- `CHANGELOG.md` 遵循 [Keep a Changelog 1.1.0](https://keepachangelog.com/zh-CN/1.1.0/) 格式，版本号遵循语义化版本规范。
- 日常改动在 `## [Unreleased]` 下按 `Added` / `Changed` / `Deprecated` / `Removed` / `Fixed` / `Security` 分类记录，未发布前不写日期；只记录对使用者有意义的重要变更。
- 发布时在 `Unreleased` 下方新增版本小节，标题使用 `## [X.Y.Z] - YYYY-MM-DD`（预发布为 `## [X.Y.Z-beta.N] - YYYY-MM-DD`），将待发布条目移入该小节并填写发布当天日期，随后保持 `Unreleased` 为空模板；版本按时间倒序排列，最新版本在最前。
- 同步维护文末版本链接；版本号、发布日期必须与 `VERSION`、tag 保持一致，禁止发布后再补写或修改历史版本小节。
- 发布提交必须包含 `CHANGELOG.md` 的相对应更新；纯内部调整且无需发布时，可不写入 `CHANGELOG.md`。

## 4. 发布与打标推送步骤

1. 读取本文件，检查现有 tag 与版本号声明文件，确认目标版本未被占用。
2. 同步 `VERSION`、`.env.example`、`web/package.json`、`web/package-lock.json`。
3. 按 3.3 更新 `CHANGELOG.md`：将 `[Unreleased]` 内容归入新版本小节并填写发布日期，同步更新版本链接。
4. 运行测试和构建（Go 全量测试、前端测试与生产构建）。
5. 提交版本变更（包含 `CHANGELOG.md`），提交信息使用 `chore(release): bump version to <版本号>`（或符合项目惯例的等价说明）。
6. 创建 annotated tag：

   ```bash
   git tag -a vX.Y.Z -m "release: <一句话说明本次发布内容>"
   # 或
   git tag -a vX.Y.Z-beta.N -m "release: <一句话说明本次发布内容>"
   ```

7. 先推提交，再推 tag：

   ```bash
   git push origin main
   git push origin <tag>
   ```

   本项目 `origin` 配置了 GitHub 与内网 Gitea 双推送地址，推送后校验两端 refs。

8. 校验远端 tag、版本号文件与 `/api/v1/version` 一致。
9. Docker Hub 镜像由 tag CI 自动构建：
   - 正式版 `vX.Y.Z`：推送 `X.Y.Z`、`X.Y`、`latest`
   - 非正式版 `vX.Y.Z-beta.N`：仅推送 `X.Y.Z-beta.N`，不更新基础版本和 `latest`

## 5. 禁止事项

禁止以下操作：

- 使用不符合 `vX.Y.Z` 或 `vX.Y.Z-beta.N` 的 tag 名，尤其是已废弃的 `vX.Y.Z.beta.N` 点号写法
- 版本号与 tag 不一致
- 只打 tag 不更新版本号声明文件，或只改一处版本号
- 发布时遗漏 `CHANGELOG.md` 更新，或 `CHANGELOG.md` 中的版本号、日期与 `VERSION`、tag 不一致
- 修改或删除已发布版本的 `CHANGELOG.md` 历史记录
- 让正式版与同版本 beta 序列并存/续发
- 跳号、降级或凭“版本号太大”修改判定结果
- 删除、移动、重打历史 tag；使用 `git tag -f`、`git push --force`
- 未获用户确认就改版本号、打 tag 或推送远端
- 覆盖已有 `VERSIONING.md`、`AGENTS.md`、`README.md` 或其它说明文件

## 6. 历史 tag 与版本号不一致的处理

- 不删除、不移动、不重打历史 tag。
- 历史 tag 命名不合规时只报告，并给出今后合规映射建议，不改动历史。
- 历史 tag 为 lightweight tag 时保留现状；从本规范生效起，新 tag 一律使用 annotated tag。
- 若历史记录中存在正式版发布后仍发布同版本 beta 的情况，只报告不修正历史；后续不得继续该版本的 beta 序列，必须按改动类型递增版本号。

## 7. 规范变更流程

- 只有用户明确要求时才修改本规范。
- 变更前必须说明影响范围：历史 tag 如何对待、已有版本号声明是否需同步修改。
- 变更后同步更新本文件与必要说明，并在输出中报告本次规则变更点。
- 历史 tag 仍然只报告、不重写。
- 若本规范与用户临时指令冲突，先报告冲突和建议处理方式并请用户确认，不得静默选边。

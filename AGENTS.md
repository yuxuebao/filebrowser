# AGENTS.md - Core Development Rules & Collaboration Contract

> **所有 Coding Agent（含 WorkBuddy）在修改任何代码前，必须完整阅读本文件及 `docs/lessons.md`。**
> 构建与测试细节见 `CONTRIBUTING.md`，PR 交接使用 `.github/PULL_REQUEST_TEMPLATE.md`。

## 1. Project Overview & Tech Stack

- **项目名称**：File Browser（社区维护 fork，`github.com/yuxuebao/filebrowser`，模块路径 `github.com/filebrowser/filebrowser/v2`）
- **当前形态**：维护模式（见 `SECURITY.md`），版本线 `2.64.x`，只做小而可控的修复与改进
- **分支模型**：`develop` 为集成分支，PR 默认目标分支；`master` 放发布版本（release 从 `master` 切出）
- **核心技术栈**：Go 1.26.x（后端）+ Vue 3 / TypeScript（`frontend/`）+ Node.js 24.x + pnpm 10（版本以 `frontend/package.json` 的 `packageManager` 为准）+ Taskfile
- **包管理器**：Go modules 与 pnpm，严禁混用 npm/yarn 生成锁文件

## 2. Verification Commands (Run Before Commit)

```bash
# Backend
go vet ./...
go test -race ./...

# Frontend (run inside frontend/)
pnpm install --frozen-lockfile
pnpm run typecheck
pnpm run lint
pnpm run check:i18n
pnpm run test:coverage

# Documentation sync (also enforced by CI job "Doc Sync Check")
python3 scripts/check-doc-sync.py --strict
```

- **构建顺序**：`frontend/assets.go` 通过 `embed` 打包 `frontend/dist/*`；改动前端后先在 `frontend/` 执行 `pnpm run build`，再 `go build ./...`（或直接 `task build`）。
- 后端测试同时覆盖 Linux 与 Windows 行为差异，路径/符号链接相关改动需注意两类平台的差异。

## 3. Directory Structure & Boundaries

- `cmd/`、`http/`、`auth/`、`storage/`、`users/`、`files/`、`fileutils/`、`search/`、`share/`、`settings/`、`runner/`、`rules/`、`diskcache/`：Go 核心逻辑（新增功能必须附带单元测试）
- `frontend/src/`：Vue 前端与 i18n 文案；改语言文件时所有受支持语言必须同步（CI 会校验键一致性）
- `docs/`：用户文档；`docs/cli/` 为生成产物（`task docs:cli:generate` 刷新）
- `docs/adr/`：架构决策记录（**只读基线**，未经人工确认禁止推翻已有 ADR）
- `docs/lessons.md`：团队与 Agent 共享的踩坑经验库
- `docs/skills/pr-review/SKILL.md`：本地语义 Review 技能源文件（使用时复制到本机技能目录）
- `docs/security-advisories-playbook.md`：维护者处理安全公告的操作手册
- `scripts/`：仅 `check-doc-sync.py` 随仓库发布，其余脚本为本地私有部署工具，禁止提交
- `.github/`：CI/CD 与协作模板；`.githooks/pre-push`：推送前文档同步提示钩子（非阻断，强制校验由 CI 的 `Doc Sync Check` 承担）

## 4. Code Style & Development Guidelines

- **最小化变更**：只修改与当前任务直接相关的代码，禁止顺手大规模重构无关文件。
- **错误处理**：禁止忽略或吞掉错误（空 `catch {}`、丢弃 `err`），错误信息必须带上下文。
- **环境变量与密钥**：严禁硬编码 Token、密码、服务器地址或内网信息；统一通过环境变量读取并同步 `.env.example`。
- **i18n**：新增用户可见文案必须提供所有受支持语言的键，禁止只改单一语言。
- **语言规范**：PR 标题、Commit Message、分支名、PR 模板/文档章节标题与字段名、文件名与路径一律使用英文（ASCII 字符）；PR 正文、文档正文与代码注释语言不限。
- **提交规范**：Conventional Commits（`feat:`、`fix:`、`docs:`、`chore:`、`refactor:`、`test:`、`ci:`、`perf:`）。
- **文档同步**：改动对外可见的 CLI/flag、认证会话、存储/数据库、执行器 hook 等行为时，必须同步更新对应文档并让 `check-doc-sync.py --strict` 通过（CI 的 `Doc Sync Check` 会校验）。

## 5. Never Do (Red Lines)

- ❌ 严禁直接向 `master` 推送代码或打发布 tag；功能/修复走独立分支并提 PR 到 `develop`。维护者按 `CONTRIBUTING.md` 的发布流程直推 `master` / 打发布 tag 属唯一例外（`v*` 发布 tag 已由 `Protect release tags` ruleset 保护，release job 需 `release` environment 审批，详见 `CONTRIBUTING.md`）。
- ❌ 严禁使用 `git push --force` 覆盖远端分支历史。
- ❌ 严禁为跳过报错而禁用测试、注释 Lint 规则或降级核心依赖版本。
- ❌ 严禁提交 `deploy/`、`deploy-local.sh`、`deploy-release.sh`、`/scripts/` 下的本地私有部署脚本或个人环境信息。
- ❌ 严禁提交 `.workbuddy-ai/`、`.workbuddy/` 等 Coding Agent 本机会话数据目录下的任何文件（整目录不入库；团队经验写入 `docs/lessons.md`）。
- ❌ 严禁在未同步更新文档的情况下修改对外暴露的 API、CLI 参数或配置项。

## 6. Lessons Learned Loop (Required)

遇到以下任一情况，**必须在当前 PR 中同步向 `docs/lessons.md` 追加条目**（【现象 → 根因 → 解决方案】，每条不超过 5 行）：

1. 修复了非显而易见的 Bug 或跨平台/环境兼容性问题；
2. 人工在 Review 或对话中纠正了实现方式；
3. 发现了第三方库、外部接口或构建链的隐藏限制。

## 7. Multi-Agent Collaboration

- **先读后写**：开始任务前阅读 `AGENTS.md`、`docs/lessons.md`、`docs/adr/` 与相关模块代码；PR 标题遵循 Conventional Commits（`lint-pr` 工作流会校验）且使用英文 ASCII。
- **并行开发**：同一机器并行任务使用独立分支 + `git worktree` 独立目录，避免互相覆盖工作区与依赖缓存。
- **PR 交接单**：人工 PR 必须按 `.github/PULL_REQUEST_TEMPLATE.md` 填写（英文标题 `Summary` / `Verification & Testing` / `Lessons Learned` / `Risks & Handoff`，纯文档/配置变更勾选 `N/A` 并写明依据）并勾选实际完成的验证项；`.github/workflows/agent-pr-gate.yml` 会做硬性门禁（含 PR 标题、正文标题行与变更文件名的 ASCII 英文校验）。机器人 PR（`author.type == "Bot"`）跳过命名与交接单检查，草稿 PR 转为 ready for review 后再校验。
- **本地语义 Review**：由 WorkBuddy 按 `docs/skills/pr-review/SKILL.md` 执行（技能源文件入库，使用时复制到本机 `.workbuddy/skills/pr-review/`），结论与修改建议（含文件行号）回写到 PR 评论，回评后执行 `gh pr edit <PR> --remove-label needs:review` 移除待审标签；报告写入仓库外临时文件，不要提交 `review.md`。
- **记忆分工**：团队共享经验进 `docs/lessons.md` / `docs/adr/`；个人会话记忆与本地技能留在本机会话目录（WorkBuddy 国际版 `.workbuddy-ai/`、国内版 `.workbuddy/`；其他 Agent 用各自目录），整目录不提交版本库。

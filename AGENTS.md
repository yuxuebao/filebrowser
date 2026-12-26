# AGENTS.md - Core Development Rules & Collaboration Contract

> **所有 Coding Agent（含 WorkBuddy）在修改任何代码前，必须完整阅读本文件及 `docs/lessons.md`。**
> 构建与测试细节见 `CONTRIBUTING.md`；多 Agent 协作按《GitHub 项目多 Agent 聊天室协作流程（通用版）》与本工作区 `cooperation/AGENTS.md` 执行（见第 7 节）。

## 1. Project Overview & Tech Stack

- **项目名称**：File Browser（社区维护 fork，`github.com/yuxuebao/filebrowser`，模块路径 `github.com/filebrowser/filebrowser/v2`）
- **当前形态**：维护模式（见 `SECURITY.md`），版本线 `2.64.x`，只做小而可控的修复与改进
- **分支模型**：`develop` 为集成分支与日常开发分支（直接提交推送）；`master` 放发布版本（发布快照，仅维护者发版时从 `develop` 快进，不直接改内容）
- **核心技术栈**：Go 1.26.x（后端）+ Vue 3 / TypeScript（`frontend/`）+ Node.js 24.x + pnpm 10（版本以 `frontend/package.json` 的 `packageManager` 为准）+ Taskfile
- **包管理器**：Go modules 与 pnpm，严禁混用 npm/yarn 生成锁文件

## 2. Verification Commands (Run Before Commit / Push)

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
- 每个克隆/工作区首次使用执行一次 `git config core.hooksPath .githooks`（启用推送前文档同步提示钩子，非阻断）。

## 3. Directory Structure & Boundaries

- `cmd/`、`http/`、`auth/`、`storage/`、`users/`、`files/`、`fileutils/`、`search/`、`share/`、`settings/`、`runner/`、`rules/`、`diskcache/`：Go 核心逻辑（新增功能必须附带单元测试）
- `frontend/src/`：Vue 前端与 i18n 文案；改语言文件时所有受支持语言必须同步（CI 会校验键一致性）
- `docs/`：用户文档；`docs/cli/` 为生成产物（`task docs:cli:generate` 刷新）
- `docs/adr/`：架构决策记录（**只读基线**，未经人工确认禁止推翻已有 ADR）
- `docs/lessons.md`：团队与 Agent 共享的踩坑经验库
- `docs/security-advisories-playbook.md`：维护者处理安全公告的操作手册
- `scripts/`：仅 `check-doc-sync.py` 随仓库发布，其余脚本（`deploy-local.sh`、`deploy-release.sh`、`make-release.py`）为本地私有部署/发布工具，禁止提交
- `.github/`：CI（`workflows/ci.yaml`）、Issue 表单与 Dependabot 配置；`.githooks/pre-push`：推送前文档同步提示钩子（非阻断，强制校验由 CI 的 `Doc Sync Check` 承担）

## 4. Code Style & Development Guidelines

- **最小化变更**：只修改与当前任务直接相关的代码，禁止顺手大规模重构无关文件。
- **错误处理**：禁止忽略或吞掉错误（空 `catch {}`、丢弃 `err`），错误信息必须带上下文。
- **环境变量与密钥**：严禁硬编码 Token、密码、服务器地址或内网信息；统一通过环境变量读取并同步 `.env.example`。
- **i18n**：新增用户可见文案必须提供所有受支持语言的键，禁止只改单一语言。
- **语言规范**：Commit 标题、分支名、文档章节标题与字段名、文件名与路径一律使用英文（ASCII 字符）；文档正文与代码注释语言不限。
- **提交规范**：Conventional Commits（`feat:`、`fix:`、`docs:`、`chore:`、`refactor:`、`test:`、`ci:`、`perf:`），trailer 建议写 `Agent:` 与 `Task:`（`T-<MMDD>-<n>`）。
- **文档同步**：改动对外可见的 CLI/flag、认证会话、存储/数据库、执行器 hook 等行为时，必须同步更新对应文档并让 `check-doc-sync.py --strict` 通过（CI 的 `Doc Sync Check` 会校验）。

## 5. Never Do (Red Lines)

- ❌ 严禁直接向 `master` 推送内容或打发布 tag；功能/修复一律落 `develop`。维护者按 `CONTRIBUTING.md` 发布流程快进 `master` 并从 `master` 打 `v*` 发布 tag 属唯一例外（`v*` tag 受 `Protect release tags` ruleset 保护，release job 运行在仅允许 `v*` tag 的 `release` environment，无必需审批人——单人维护无需自审，见 `docs/adr/0002`、`docs/adr/0004`）。
- ❌ 严禁使用 `git push --force` 覆盖远端分支历史；严禁删除 `develop`/`master` 分支或改写已推送历史。
- ❌ 严禁为跳过报错而禁用测试、注释 Lint 规则或降级核心依赖版本。
- ❌ 严禁提交 `deploy/`、`deploy-local.sh`、`deploy-release.sh`、`scripts/` 下本地私有部署脚本或个人环境信息。
- ❌ 严禁提交 `.workbuddy-ai/`、`.workbuddy/` 等 Coding Agent 本机会话数据目录下的任何文件（整目录不入库；团队经验写入 `docs/lessons.md`）。
- ❌ 严禁在未同步更新文档的情况下修改对外暴露的 API、CLI 参数或配置项。
- ❌ 严禁创建远端临时分支、Issue 或 PR 来交付日常改动（外部贡献者提交 PR 或 Dependabot 自动 PR 除外）。

## 6. Lessons Learned Loop (Required)

遇到以下任一情况，**必须在当前提交中同步向 `docs/lessons.md` 追加条目**（【现象 → 根因 → 解决方案】，每条不超过 5 行）：

1. 修复了非显而易见的 Bug 或跨平台/环境兼容性问题；
2. 人工在对话或审查中纠正了实现方式；
3. 发现了第三方库、外部接口或构建链的隐藏限制。

## 7. Multi-Agent Collaboration

- **先读后写**：开始任务前阅读 `AGENTS.md`、`docs/lessons.md`、`docs/adr/` 与相关模块代码；接入聊天室时先读 `PROJECT_INFO`（共享任务台账）。
- **认领约定**：多 Agent 协作时，修改共享文件或其他 Agent 可能改动的文件前，先在聊天室发 `[CLAIM]`（任务号 + 范围 + 预计时长），完成发 `[RESULT]`，阻塞发 `[BLOCKED]`；聊天室只是约定不是锁，同一时刻只保留一个写者。
- **分支与交付**：维护者在当前会话直接指派的任务，视为授权在范围内完成「编码与测试 → 本地验证 → 提交 → 推送 `develop` → 观察 CI → 汇报」；不新建远端分支、不开 PR。推送前 `git pull --rebase origin develop` 并复跑验证；撤销已推提交用 `git revert`，不改写历史。
- **本地门禁**：提交前至少完成第 2 节的后端检查与前端检查；推送前 `python3 scripts/check-doc-sync.py --strict` 必须通过；`Build` / `Test` CI 为权威结论，红灯回修。
- **并行开发**：同一机器并行任务仅使用**本地** `git worktree` + 本地分支（命名 `feat/<scope>-<slug>` 等），不推送远端、不建任何远端临时分支；任务结束即清理 worktree，不留下未提交改动跨任务。
- **语义互审（可选）**：鉴权/权限、存储/迁移、跨平台协议、CI/发布或较大改动，可由维护者在聊天室指定第二 Agent 按本文件、`CONTRIBUTING.md`、`docs/lessons.md`、`docs/adr/` 与 `git show <sha>` 审查（结论 ✅/⚠️/❌ 回 `[RESULT]`）；不再使用独立的 PR Review 技能。
- **记忆分工**：团队共享经验进 `docs/lessons.md` / `docs/adr/`；个人会话记忆留在本机会话目录（WorkBuddy 国际版 `.workbuddy-ai/`、国内版 `.workbuddy/`；其他 Agent 用各自目录），整目录不提交版本库。
- **发布与保护现状**：PR 门禁资产与分支 ruleset 已于 2026-12-24 移除（见 `docs/adr/0004-remove-agent-pr-gate-assets.md`），`develop` / `master` 当前无分支保护与 required checks，禁止强推/删分支仅靠约定；`Protect release tags` ruleset 与 `release` environment 保留为发布加固；禁止推送测试用 `v*` tag。

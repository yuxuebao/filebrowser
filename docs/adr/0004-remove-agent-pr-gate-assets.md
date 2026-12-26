# 0004. Remove Agent PR gate assets and adopt the generic chatroom workflow

- 状态：已采纳
- 日期：2026-12-24

## Context

仓库此前按 PR 流程协作：`.github/workflows/agent-pr-gate.yml`（确定性门禁）、`.github/workflows/lint-pr.yaml`（PR 标题检查）、`.github/PULL_REQUEST_TEMPLATE.md`、`.github/CODEOWNERS`、`docs/skills/pr-review/SKILL.md`，以及分支 ruleset `Agent PR gate and branch protection`（id `29590982`，要求 PR 与 8 项 required checks）。

维护者为单人，日常由本地 Coding Agent 在共享工作区直接交付到 `develop`；PR 门禁只做文本校验，不能替代语义审查，且与《GitHub 项目多 Agent 聊天室协作流程（通用版）》约定的「不用 Issue/PR、仅发布分支 + develop、聊天室认领 + 本地门禁 + 可选语义互审」不一致。仓库的 `master` 分支继续作为发布分支，对应通用版中的 `main`。

## Decision

- 删除 PR 门禁资产：`.github/workflows/agent-pr-gate.yml`、`.github/workflows/lint-pr.yaml`、`.github/PULL_REQUEST_TEMPLATE.md`、`.github/CODEOWNERS`、`docs/skills/pr-review/SKILL.md`；编号不复用，历史内容从 git 查阅。
- 废止 ADR 0001 与 ADR 0003 的全部 PR 门禁、交接单、英文元数据校验与 required checks 决定；ADR 0002（`Protect release tags` 与发布凭证加固）继续有效。
- 删除分支 ruleset `Agent PR gate and branch protection`（id `29590982`）：`develop` / `master` 不再有 ruleset 或分支保护（无 required checks、无禁止强推/删除）；禁止 `push --force` 与删分支仅由 `AGENTS.md` 约定约束，需要硬性约束时由维护者另行追加只含 `deletion` + `non_fast_forward` 的 ruleset。
- 日常交付：`develop` 直接提交推送，不建远端临时分支、不开 Issue/PR；本地门禁沿用现有命令（`go vet ./...`、`go test -race ./...`、前端 `pnpm run typecheck/lint/check:i18n/test:coverage`、`python3 scripts/check-doc-sync.py --strict`）；发布仍用 `Taskfile` 的 `task release` + `CHANGELOG.md`，不引入 changeset。
- `ci.yaml` 保留 `pull_request` 触发供外部 PR 与 Dependabot 使用；`Doc Sync Check` 从「仅 PR」扩展为 PR 与 `develop`/`master` 分支 push 均运行（tag push 与手动触发不跑）；`Build`/测试 job 不变。
- 保留的发布加固：ruleset `Protect release tags`（id `29598068`，`refs/tags/v*` 的 creation/update/deletion，admin `RepositoryRole:5` bypass）；GitHub Environment `release`（部署策略仅允许 `v*` tag，2026-12-26 起移除 Required reviewers `yuxuebao`——单人维护时维护者发版无需自己审批自己）；`ci.yaml` 的 `release` job 校验 tag 提交是 `origin/master` 祖先；`fork`/发布工作流 Action 继续固定完整 commit SHA，Dependabot 每周更新。
- **未决项**：`DOCKERHUB_USERNAME`、`DOCKERHUB_TOKEN`、`GH_PAT` 仍为仓库级 Secrets（`release` Environment Secrets 为空），与 CONTRIBUTING/ADR 0003 的迁移目标不一致；Secret 值无法通过 API 复制，需维护者手动在 Environment 重新录入后删除仓库级副本。

## Consequences

- `develop` 是唯一日常集成分支，`master` 仅作发布快照（发版时从 `develop` 快进）；无 PR 审批记录与 required checks 拦截，质量依赖本地门禁 + push 后 `Continuous Integration`（lint/test/build/doc-sync）+ 可选聊天室语义互审。
- 关闭 PR 门禁后，非管理员仍可向受保护分支推送（原 ruleset 已删除）；`v*` tag 仍受 tag ruleset 与 `release` Environment 部署分支策略保护，管理员 bypass 按角色生效。2026-12-26 移除 `release` environment 必需审批人后，推 `v*` tag 直接触发 GoReleaser 发布，不再需要人工 Approve；质量兜底仍是发布前本地门禁 + `master` 祖先校验。
- 外部 PR 不再被 `Lint PR` / `Agent PR Gate` 校验，仅由 CI `pull_request` 检查覆盖；如未来重新引入外部贡献或多人跨机并行，可按 ADR 重新建立 PR 门禁与分支保护。

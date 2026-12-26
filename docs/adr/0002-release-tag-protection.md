# 0002. Protect release tags with a dedicated tag ruleset

- 状态：已采纳
- 日期：2026-12-15

## Context

分支 ruleset（`Agent PR gate and branch protection`）只覆盖 `refs/heads/develop` 与 `refs/heads/master`，不覆盖 `refs/tags/*`。`.github/workflows/ci.yaml` 的 `release` job 由 `v*` tag 推送触发，并持有 `DOCKERHUB_USERNAME`、`DOCKERHUB_TOKEN`、`GH_PAT` 等仓库级 Secrets；而 `push` tag 事件运行的是 tag 指向 commit 上的工作流文件，任何拥有写权限的主体都可创建、移动或删除发布 tag，进而触发发布流程或篡改已发布版本。

## Decision

新增 tag ruleset `Protect release tags`（id `29598068`），`enforcement: active`，覆盖 `refs/tags/v*`，启用 `creation`、`update`、`deletion` 三条规则；仅管理员角色（`RepositoryRole:5`）保留 `bypass_mode: always`，以维持单人维护者的发布流程。

## Consequences

- 非管理员写权限主体无法创建、移动或删除 `v*` 发布 tag；已发布版本号不可重指向其他提交。
- bypass 按仓库角色生效，管理员本人的令牌泄露仍可绕过；发布密钥迁入 GitHub Environment 为后续加固项。2026-12-26 移除 `release` environment 的 Required reviewers `yuxuebao`（单人维护无需自己审批自己），保留仅允许 `v*` tag 的部署分支策略。
- 禁止推送 `v*` 测试 tag（会真实触发 release 工作流）；验证规则集需使用非管理员身份或查看 Settings → Rules → Rule insights。
- 注：分支 ruleset `Agent PR gate and branch protection` 已于 2026-12-24 随 `docs/adr/0004-remove-agent-pr-gate-assets.md` 移除；本 ADR 的 tag ruleset 与 `release` environment 保留不变。

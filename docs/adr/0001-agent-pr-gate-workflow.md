# 0001. Adopt deterministic Agent PR gate and local semantic review

- 状态：已采纳（required check 名称与范围、英文校验、Bot 豁免收紧见 ADR-0003）
- 日期：2026-12-15

## Context

仓库为个人维护的 File Browser fork，需要在不引入外部 LLM 凭据的前提下，约束多 Agent 与人工 PR 的交接单完整性，并把语义审查留在本地工作区完成。现有 CI 已覆盖 lint/test/build，但 PR 模板与协作约定此前没有自动校验。

## Decision

采用 `.github/workflows/agent-pr-gate.yml` 做确定性门禁：分支命名仅提示、ADR 修改告警（合规取代标注豁免）、PR 交接单章节与验证项校验；`handoff-report` 生成可原地更新的交接评论、记录正文摘要并在通过时为人工 PR 打 `needs:review` 标签；语义审查由本地 Coding Agent 按 `docs/skills/pr-review/SKILL.md` 完成。工作流仅使用 `GITHUB_TOKEN`，不调用外部 LLM。

## Consequences

- PR 需按 `.github/PULL_REQUEST_TEMPLATE.md` 填写；纯文档/配置变更可勾选「不适用 / N/A」并写明依据。
- `develop`/`master` 的 ruleset 要求门禁检查（原名称 `1. 硬性规则与 PR 模板检查`，已由 ADR-0003 更新为 `1. Rule Gatekeeper` 并加入 CI required checks），管理员保留直推 bypass 以兼容发布流程。
- 门禁是流程约定与文本校验，不防恶意冒用；强正确性依赖 CI required checks 与人工/Agent 审查。

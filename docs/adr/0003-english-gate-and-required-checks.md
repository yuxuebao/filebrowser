# 0003. Enforce English PR metadata, tighten gate exemptions, and require CI checks

- 状态：被 ADR-0004 取代（2026-12-24，PR 门禁与 required checks 已移除；2026-12-26 亦移除 `release` environment 的必需审批人，见 ADR-0004）
- 日期：2026-12-16

## Context

Before this decision, `.github/workflows/agent-pr-gate.yml` accepted bilingual/Chinese section headings and aliases, did not enforce ASCII English on PR titles, Markdown headings, or changed file paths, and treated any branch starting with `dependabot/` or `renovate/` as a bot PR. The branch ruleset required only the gate job check (old name `1. 硬性规则与 PR 模板检查`), while lint/test/build and doc-sync were not required; the release job still used repository-level secrets without an approval gate. The workflow guide requires English-only metadata in PR titles, headings and file paths, a valid CODEOWNERS target, required checks covering real CI, and protected release credentials.

## Decision

- Gate job names become `1. Rule Gatekeeper` and `2. Handoff Report`; the required status check context is updated in the same change.
- The gate checks PR title, all Markdown headings in the PR body, and changed file paths for ASCII English (`[\x20-\x7E]`); the PR template and `docs/` headings are converted to English headings/field names while body text stays Chinese or any language.
- `sectionSpecs` keeps only English aliases matching the English PR template; `changed_files` is exported with `-c core.quotepath=false` and NUL separators (`-z`).
- Bot exemption is judged only by `pull_request.user.type == "Bot"`; branch-name prefixes no longer bypass the gate.
- Required checks on `develop` and `master` cover the gate plus CI jobs `Lint Frontend`, `Test Frontend`, `Lint Backend`, `Test (ubuntu-latest)`, `Test (windows-latest)`, `Build`, and the new PR-only `Doc Sync Check`.
- The release job validates that the tag commit is an ancestor of `origin/master`, uses a protected `release` GitHub Environment (required reviewer, tag policy `v*`), and actions used by workflows are pinned to full commit SHAs.
- CODEOWNERS points to the real maintainer account `@yuxuebao` instead of a non-existent team.

## Consequences

- Human PRs must use English ASCII PR titles, section headings and changed file paths; non-English content remains allowed in body text and comments.
- Dependabot and other GitHub App bots still pass; a human cannot bypass the gate by naming a branch `dependabot/*` or `renovate/*`.
- Every PR must pass the gate and all CI required checks; maintainers can still bypass ruleset requirements as repository admins, which is documented in `CONTRIBUTING.md`.
- Release tag pushes wait for `release` environment approval. Repository secret values cannot be copied via API; moving `DOCKERHUB_USERNAME`, `DOCKERHUB_TOKEN`, and `GH_PAT` values into Environment secrets and deleting repository-level copies remains a maintainer follow-up until those values are re-entered.

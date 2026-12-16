# Architecture Decision Records (ADR)

本目录保存项目的重要技术选型与架构决策，**作为只读基线**：所有 Agent 与开发者在修改相关代码前应先阅读；未经人工确认不得推翻已有决策。

## Naming and Format

- 文件名：`NNNN-<slug>.md`（四位序号递增，例如 `0001-use-pnpm-for-frontend.md`）。
- 每条 ADR 至少包含：**背景（Context）**、**决定（Decision）**、**后果（Consequences）**。
- 决策发生变更时，不直接改写历史文件：新增一份 ADR，并在旧文件顶部标注 `状态：被 ADR-NNNN 取代`。

## Template

```markdown
# NNNN. <Decision Title>

- 状态：提议 / 已采纳 / 被 ADR-NNNN 取代
- 日期：YYYY-MM-DD

## Context
[面临的问题、约束与备选方案]

## Decision
[最终选择及理由]

## Consequences
[带来的收益、限制与后续需要遵守的约定]
```

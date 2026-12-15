## 变更摘要

- **关联 Issue**: Closes #[填写 Issue 编号]
- **执行角色/Agent**: [例如：WorkBuddy / 开发者名称]
- **变更类型**:
  - [ ] 新功能 (feat)
  - [ ] Bug 修复 (fix)
  - [ ] 重构 (refactor)
  - [ ] 文档/配置 (docs/chore)
- **核心改动说明**:
  - [简述修改了哪个模块、解决了什么问题]

## 验证与测试结果

> 机器人 PR（Bot 作者或 `dependabot/*`、`renovate/*` 分支）由门禁跳过本章节检查；人工 PR 必须填写。正文由系统生成时，可由维护者或 Coding Agent 按本模板补全。

- [ ] 后端检查通过：`go vet ./...` 与 `go test -race ./...`
- [ ] 前端检查通过：`pnpm run typecheck`、`pnpm run lint`、`pnpm run check:i18n`、`pnpm run test:coverage`
- [ ] 构建验证通过（前端先 `pnpm run build`，再 `go build ./...` 或 `task build`）
- [ ] 文档同步检查通过：`python3 scripts/check-doc-sync.py --strict`
- [ ] 【不适用】本次变更无需或无法在本地运行上述验证（如纯文档/配置、自动化生成的依赖升级），依据见下方说明
- **验证命令与关键输出**:
  ```text
  [贴入关键测试通过的命令行输出摘要]
  ```

## 经验沉淀（自检）

- [ ] 本次任务未遇到特殊踩坑
- [ ] 本次任务遇到了典型问题，**已将经验更新至 `docs/lessons.md`**
- [ ] 涉及架构决策变更，已新增/更新 `docs/adr/`
- [ ] 不涉及架构决策变更

## 风险提示与交接说明（给 Reviewer / 下游 Agent）

- **潜在影响范围**: [说明是否影响其他模块、配置项、CLI 或存储结构，无则填“无”]
- **未尽事项 / 待办（TODO）**: [如任务只完成一部分，明确列出下一步接手的模块和接口约定]
- **给 WorkBuddy 的 Review 提示**: [希望重点检查的边界、权限或兼容性问题，可留空]

---

## Description

<!-- Please explain the changes you made here. -->

## Additional Information

<!-- If it is a relatively large or complex change, please add more information to explain what you did, how you did it, if you considered any alternatives, etc. -->

## Checklist

Before submitting your PR, please indicate which issues are either fixed or closed by this PR. See [GitHub Help: Closing issues using keywords](https://help.github.com/articles/closing-issues-via-commit-messages/).

- [ ] I am making a PR against the `develop` branch (releases are cut from `master`).
- [ ] I have read [CONTRIBUTING.md](https://github.com/yuxuebao/filebrowser/blob/master/CONTRIBUTING.md) and understand this is a community-maintained fork.
- [ ] I am sure File Browser can be successfully built. See [CONTRIBUTING.md](https://github.com/yuxuebao/filebrowser/blob/master/CONTRIBUTING.md).

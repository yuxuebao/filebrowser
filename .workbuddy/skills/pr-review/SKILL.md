---
name: pr-review
description: 对照 AGENTS.md、docs/lessons.md 与 docs/adr 审查 Pull Request，并在 PR 下发表审查评论；用户说「审查 PR」「review 这个 PR」「pr-review」时使用。
---

# PR Review（WorkBuddy 本地语义审查）

## 步骤

1. 读取 PR 元数据与交接单：
   ```bash
   gh pr view <PR_NUMBER> --json title,body,headRefName,baseRefName,files,commits
   ```
2. 获取完整 Diff（排除锁文件与大产物）：
   ```bash
   gh pr diff <PR_NUMBER> > /tmp/pr_<PR_NUMBER>.diff
   ```
   若 `gh` 未安装或未登录，降级为：使用 WorkBuddy 的 GitHub 连接器读取 PR；或 `git fetch origin pull/<PR_NUMBER>/head:pr-<PR_NUMBER> && git diff origin/<base>...pr-<PR_NUMBER>`。
3. 读取仓库契约：`AGENTS.md`、`CONTRIBUTING.md`、`docs/lessons.md`、`docs/adr/` 下全部文件。
4. 按以下维度审查并给出结论：
   - 【红线与规范合规性】是否违反 `AGENTS.md`（硬编码密钥/主机信息、吞错误、无关重构、未同步文档、提交本地私有部署脚本）；
   - 【历史经验防复发】是否重犯 `docs/lessons.md` 已记录的坑（如前端 build 顺序、pnpm 构建脚本白名单、跨平台路径差异）；
   - 【架构决策一致性】是否与 `docs/adr/` 冲突且未说明理由；
   - 【交接单一致性】代码实际改动与 PR 描述中的变更摘要、验证结果是否一致，勾选项是否真实完成；
   - 【潜在 Bug 与风险】边界条件、权限/身份一致性、资源释放、并发与缓存问题。
5. 输出中文审查报告：结论（✅ 通过 / ⚠️ 建议修改 / ❌ 拒绝合并）+ 具体问题与可执行修改建议（带文件路径与行号），不写客套话。
6. 将报告写入 `review.md`，再发布到 PR：
   ```bash
   gh pr comment <PR_NUMBER> --body-file review.md
   ```

## 大 PR 与二进制文件

- Diff 超过约 2000 行时，按文件分批读取（先用 `git diff --stat` 列出优先级，先看 Go 核心包 `http/`、`auth/`、`storage/`、`users/` 与工作流/配置改动）；不要只读截断后的首屏就下结论。
- 二进制/生成物（`frontend/dist/`、锁文件、图片）跳过内容审查，只确认是否本应提交。
- 报告过长时，把重复性问题合并为一条并列出受影响文件，避免刷屏。

## 约束

- 只读审查，不直接修改 PR 分支；需要修复时由主任务按用户指示另行处理。
- 不臆造未在 Diff 中出现的改动；引用问题时给出文件路径与行号。
- 若发现 `docs/lessons.md` 未收录的通用坑，在报告末尾提醒补充条目。

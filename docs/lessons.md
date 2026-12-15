# 项目踩坑与经验库 (Lessons Learned)

> 本文件由开发者与各 Coding Agent（含 WorkBuddy）共同维护。
> 新增条目请按【现象 → 根因 → 解决方案】精简记录（每条不超过 5 行）。
> 个人会话记忆请写入 `.workbuddy/memory/`，不要写到这里。
> 架构级决策请写入 `docs/adr/`，这里只记录可复用的踩坑经验。

### [2026-12-10] 前端构建顺序导致后端路由全 404
- **现象**: `go build` 成功，但所有非 API 路由返回 404。
- **根因**: `frontend/assets.go` 用 `embed` 打包 `frontend/dist/*`，dist 为空时二进制内没有 `index.html`。
- **解决方案**: 先在 `frontend/` 执行 `pnpm run build` 再 `go build`，或直接使用 `task build`。

### [2026-12-10] Windows 与 Linux 路径/符号链接测试行为不一致
- **现象**: 同一提交在 Ubuntu 通过、在 Windows 失败（或相反）。
- **根因**: `filepath.Join`、符号链接解析、盘符根与 `exec.Command` 行为存在平台差异。
- **解决方案**: 不要当作 flaky 重跑；按平台语义检查代码，CI 两端都需通过。

### [2026-12-10] pnpm 10 默认拦截依赖构建脚本
- **现象**: 安装依赖后部分包缺少构建产物。
- **根因**: pnpm 10 默认不执行依赖的 install 脚本。
- **解决方案**: 在 `frontend/package.json` 的 `pnpm.onlyBuiltDependencies` 中显式放行需要的包，不要全局关闭校验。

### [2026-12-10] 改动代码后推送前发现文档缺口
- **现象**: 代码修复完成，但相关用户文档未同步。
- **根因**: 代码路径到文档的映射没有自动校验。
- **解决方案**: 推送前执行 `python3 scripts/check-doc-sync.py --strict`；新模块需在脚本 `DOC_MAP` 中登记对应文档。

### [2026-12-15] `.workbuddy/` 只忽略 `memory/` 导致技能文件被误提交
- **现象**: `.gitignore` 仅写 `.workbuddy/memory/`，`git add` 时 `.workbuddy/skills/pr-review/SKILL.md` 进入版本库。
- **根因**: Coding Agent 本机会话目录未整目录忽略，且技能源文件被放进了不入库的目录。
- **解决方案**: `.gitignore` 写 `.workbuddy-ai/` 与 `.workbuddy/` 整目录规则；技能源文件放 `docs/skills/`，本机复制到技能目录使用。

### [2026-12-15] PR 模板与门禁章节解析需同步演进
- **现象**: PR 模板标题改为中英双语或勾选文案改为「不适用 / N/A」后，若门禁的 `sectionSpecs`/关键字未同步，合法 PR 会被误判缺章节或无依据。
- **根因**: 门禁按标题精确匹配（允许尾部括号说明）与关键字正则判定，模板与脚本是两份独立文本。
- **解决方案**: 修改 `.github/PULL_REQUEST_TEMPLATE.md` 时同步检查 `agent-pr-gate.yml` 的 `sectionSpecs`、`isNotApplicable` 关键字，并用 dry-run 覆盖中英文样例。

### [2026-12-15] 分支 ruleset 不覆盖发布 tag
- **现象**: 分支已配置保护与 required check，但 `v*` 发布 tag 仍可被任意写权限主体创建、移动或删除，并触发持有发布 Secrets 的 release 工作流。
- **根因**: 分支（`refs/heads/*`）与 tag（`refs/tags/*`）是独立 ref 命名空间；`push` tag 事件运行 tag 指向 commit 上的工作流文件。
- **解决方案**: 为发布 tag 单独建 tag ruleset（`creation`/`update`/`deletion`，管理员 bypass，见 `docs/adr/0002-release-tag-protection.md`）；发布 Secrets 放 Environment 并加审批；不要用 `v*` 测试 tag 验证。

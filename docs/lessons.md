# Lessons Learned

> 本文件由开发者与各 Coding Agent（含 WorkBuddy）共同维护。
> 新增条目请按【现象 → 根因 → 解决方案】精简记录（摘要每条不超过 5 行，复杂问题可附链接）。
> 个人会话记忆请写入 Coding Agent 本地会话目录（WorkBuddy 国际版 `.workbuddy-ai/memory/`、国内版 `.workbuddy/memory/`），不要写到这里。
> 架构级决策请写入 `docs/adr/`，这里只记录可复用的踩坑经验。

### [2026-12-10] Frontend build order makes all non-API routes return 404
- **现象**: `go build` 成功，但所有非 API 路由返回 404。
- **根因**: `frontend/assets.go` 用 `embed` 打包 `frontend/dist/*`，dist 为空时二进制内没有 `index.html`。
- **解决方案**: 先在 `frontend/` 执行 `pnpm run build` 再 `go build`，或直接使用 `task build`。

### [2026-12-10] Windows and Linux path/symlink tests behave differently
- **现象**: 同一提交在 Ubuntu 通过、在 Windows 失败（或相反）。
- **根因**: `filepath.Join`、符号链接解析、盘符根与 `exec.Command` 行为存在平台差异。
- **解决方案**: 不要当作 flaky 重跑；按平台语义检查代码，CI 两端都需通过。

### [2026-12-10] pnpm 10 blocks dependency build scripts by default
- **现象**: 安装依赖后部分包缺少构建产物。
- **根因**: pnpm 10 默认不执行依赖的 install 脚本。
- **解决方案**: 在 `frontend/package.json` 的 `pnpm.onlyBuiltDependencies` 中显式放行需要的包，不要全局关闭校验。

### [2026-12-10] Documentation gap found only before push
- **现象**: 代码修复完成，但相关用户文档未同步。
- **根因**: 代码路径到文档的映射没有自动校验。
- **解决方案**: 推送前执行 `python3 scripts/check-doc-sync.py --strict`（CI 的 `Doc Sync Check` 在 PR 与 `develop`/`master` push 上运行）；新模块需在脚本 `DOC_MAP` 中登记对应文档。

### [2026-12-15] Ignoring only .workbuddy/memory left skill files tracked
- **现象**: `.gitignore` 仅写 `.workbuddy/memory/`，`git add` 时 `.workbuddy/skills/...` 进入版本库。
- **根因**: Coding Agent 本机会话目录未整目录忽略，且技能源文件被放进了不入库的目录。
- **解决方案**: `.gitignore` 写 `.workbuddy-ai/` 与 `.workbuddy/` 整目录规则；技能源文件放仓库普通目录（如 `docs/` 下的普通文件或项目约定的 skills 目录），本机复制到技能目录使用。

### [2026-12-15] Tag protection must be a separate ref namespace
- **现象**: 即使分支有保护与 required check，`v*` 发布 tag 仍可被任意写权限主体创建、移动或删除，并触发持有发布 Secrets 的 release 工作流。
- **根因**: 分支（`refs/heads/*`）与 tag（`refs/tags/*`）是独立 ref 命名空间；`push` tag 事件运行 tag 指向 commit 上的工作流文件。
- **解决方案**: 为发布 tag 单独建 tag ruleset（`Protect release tags`，`creation`/`update`/`deletion`，管理员 bypass，见 `docs/adr/0002-release-tag-protection.md`）；release job 走受保护的 `release` environment 并校验 tag 指向 `master`。2026-12-24 起分支 ruleset 已移除，tag 保护保留（`docs/adr/0004`）。

### [2026-12-17] External file drop on a folder item moved selected files
- **现象**: 列表已有选中项时从桌面拖文件到文件夹图标，选中项被移动，同时被拖入文件也开始上传；部分浏览器拖入目录无反应。
- **根因**: ListingItem 的 drop 只凭 selectedCount 判断内部拖拽，未区分外部文件拖入；document 层又依赖 `dataTransfer.files.length`，而 Firefox 拖入目录时该列表为空。
- **解决方案**: 新增 `isExternalFileDrop()` 按 `items`/`files`/`types` 判定外部拖入，ListingItem 遇外部拖入直接返回交给 document 层；`scanFiles` 补错误回调并兜底空结果与 `getAsFile()`。

### [2026-12-26] Single-maintainer release environment must not require self-approval
- **现象**: `release` environment 配置 Required reviewers = `yuxuebao` 后，维护者推 `v*` tag 触发的 Release job 长期停在 `waiting`，须本人打开审批页点 Approve 才会执行 GoReleaser。
- **根因**: GitHub Environment 的 required reviewers 无法按触发者豁免；单人维护时审批人与发布者是同一人，只增加手工阻塞而不增加制衡（`prevent_self_review: false` 且管理员 bypass 本就存在）。
- **解决方案**: 通过 `PUT /repos/{owner}/{repo}/environments/release` 传 `{"reviewers": null, "deployment_branch_policy": {"protected_branches": false, "custom_branch_policies": true}}` 移除必需审批人，保留仅允许 `v*` tag 的部署策略；配合 tag ruleset 与 `release` job 的 `origin/master` 祖先校验兜底。注意：移除审批人时正在 `waiting` 的 job 会直接以 `failure`（无 steps/日志）结束，需重跑该 job。

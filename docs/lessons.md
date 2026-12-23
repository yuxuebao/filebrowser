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
- **解决方案**: 推送前执行 `python3 scripts/check-doc-sync.py --strict`（CI 的 `Doc Sync Check` 已设为 required）；新模块需在脚本 `DOC_MAP` 中登记对应文档。

### [2026-12-15] Ignoring only .workbuddy/memory left skill files tracked
- **现象**: `.gitignore` 仅写 `.workbuddy/memory/`，`git add` 时 `.workbuddy/skills/pr-review/SKILL.md` 进入版本库。
- **根因**: Coding Agent 本机会话目录未整目录忽略，且技能源文件被放进了不入库的目录。
- **解决方案**: `.gitignore` 写 `.workbuddy-ai/` 与 `.workbuddy/` 整目录规则；技能源文件放 `docs/skills/`，本机复制到技能目录使用。

### [2026-12-15] PR template and gate section parsing must evolve together
- **现象**: PR 模板标题改为中英双语或勾选文案改为「不适用 / N/A」后，若门禁的 `sectionSpecs`/关键字未同步，合法 PR 会被误判缺章节或无依据。
- **根因**: 门禁按标题精确匹配（允许尾部括号说明）与关键字正则判定，模板与脚本是两份独立文本。
- **解决方案**: 修改 `.github/PULL_REQUEST_TEMPLATE.md` 时同步检查 `agent-pr-gate.yml` 的 `sectionSpecs`、`isNotApplicable` 关键字，并用 dry-run 覆盖样例。

### [2026-12-15] Branch ruleset does not cover release tags
- **现象**: 分支已配置保护与 required check，但 `v*` 发布 tag 仍可被任意写权限主体创建、移动或删除，并触发持有发布 Secrets 的 release 工作流。
- **根因**: 分支（`refs/heads/*`）与 tag（`refs/tags/*`）是独立 ref 命名空间；`push` tag 事件运行 tag 指向 commit 上的工作流文件。
- **解决方案**: 为发布 tag 单独建 tag ruleset（`creation`/`update`/`deletion`，管理员 bypass，见 `docs/adr/0002-release-tag-protection.md`）；release job 走受保护的 `release` environment 并校验 tag 指向 `master`。

### [2026-12-16] English gate policy must sync with template and docs
- **现象**: 门禁新增 PR 标题/章节标题/文件名的 ASCII 英文校验后，仍保留中文/双语章节标题的模板与文档会让合法 PR 直接红灯；人工用 `dependabot/*` 分支名也能冒充 Bot 跳过检查。
- **根因**: 语言规则只在规范文本中声明，未与模板、`sectionSpecs` 别名、Bot 豁免条件和存量文档标题一起迁移。
- **解决方案**: PR 模板与文档章节标题统一英文 ASCII，`sectionSpecs` 只保留英文别名；Bot 豁免仅按 `pull_request.user.type == "Bot"` 判定；规则集同步 required checks 并一起改名 job 时同步更新 required check 名称。

### [2026-12-16] OCI LB/NLB health gate limits for active-passive
- **现象**: OCI Load Balancer 后端健康检查拒绝 `HTTPS` 协议；LB/NLB 公网 8443 监听创建后仍不可达；NLB 沿用 `is_preserve_source=true` 会被主机防火墙拦掉。
- **根因**: OCI LB 健康检查只接受 `HTTP`/`TCP`；公网入口流量受 LB/NLB 所在子网安全列表约束；NLB 源 IP 保留会改变后端看到的来源地址。
- **解决方案**: 增加仅内部可达的明文 HTTP 健康监听（`--healthAddress/--healthPort`）供 `/ready` 检查；在安全列表放行 0.0.0.0/0 TCP 8443；NLB 的 filebrowser 后端集设 `is_preserve_source=false`，主机防火墙只放行 VCN 私网段。

### [2026-12-16] lsyncd 2.2.3 config keys and delayed sync window
- **现象**: `lsyncd` 启动后日志无输出或 rsync 未传文件；配置报 `rsync.delete`/`rsync.numeric_ids` unknown。
- **根因**: lsyncd 2.2.3 的 `delete` 属于 `sync` 块而不是 `rsync` 表；`numeric_ids`/`chmod` 需通过 `_extra` 传给 rsync；默认 `maxDelays` 会让同步有数秒延迟。
- **解决方案**: 用 `lsyncd -nodaemon /etc/lsyncd/lsyncd.conf.lua` 校验配置，`delete = true` 放在 `sync` 内，其余 rsync 选项放 `_extra`；验证同步时等待一个延迟周期。

### [2026-12-16] lsyncd LSB init script reports active after external kill
- **现象**: 主备切换后停止旧主 `lsyncd`，回切时 `systemctl start lsyncd` 返回成功且状态显示 `active (exited)`，但 `pgrep -x lsyncd` 无进程，文件同步未恢复。
- **根因**: lsyncd 使用 SysV LSB init 脚本，systemd 仅跟踪 init 脚本的退出状态；外部 `pkill`/`kill` 停止守护进程后状态可能仍显示为 active，后续 `start` 变成空操作。
- **解决方案**: 切换脚本使用 `/etc/init.d/lsyncd restart` 启动，并在之后用 `pgrep -x lsyncd` 校验进程存在；不要只依赖 `systemctl start` 的返回码。

### [2026-12-17] External file drop on a folder item moved selected files
- **现象**: 列表已有选中项时从桌面拖文件到文件夹图标，选中项被移动，同时被拖入文件也开始上传；部分浏览器拖入目录无反应。
- **根因**: ListingItem 的 drop 只凭 selectedCount 判断内部拖拽，未区分外部文件拖入；document 层又依赖 `dataTransfer.files.length`，而 Firefox 拖入目录时该列表为空。
- **解决方案**: 新增 `isExternalFileDrop()` 按 `items`/`files`/`types` 判定外部拖入，ListingItem 遇外部拖入直接返回交给 document 层；`scanFiles` 补错误回调并兜底空结果与 `getAsFile()`。

### [2026-12-18] rsync 3.5.2 partial basis error breaks lsyncd
- **现象**: `lsyncd` 批量同步文件后退出，日志出现 `rsync: refusing unconfined partial basis`（exitcode 2），主备文件停止同步。
- **根因**: `--delay-updates` 隐式启用 `.~tmp~` partial dir，`maxProcesses = 2` 时多个 rsync 进程并发共用该目录；rsync 3.5.2 daemon 端在 `use chroot = yes` 下校验 partial basis 失败并拒绝接收。
- **解决方案**: 保留 `use chroot = yes`，lsyncd 配置移除 `--delay-updates` 并将 `maxProcesses` 设为 `1`；修改前备份 `/etc/lsyncd/lsyncd.conf.lua`。

### [2026-12-18] HA watchdog must verify real processes and listening ports
- **现象**: active 节点 `lsyncd` 退出后文件长期不同步；standby 的 `rsyncd` 停止后 lsyncd 推送持续失败。
- **根因**: `lsyncd` 为 SysV LSB 脚本，`systemctl is-active` 可能误报 `active (exited)`；`rsyncd` 即使进程存在也可能未监听 873 端口，systemd `Restart=on-failure` 不会处理。
- **解决方案**: watchdog 在 active 节点用 `pgrep -x lsyncd` 判断并重启 `lsyncd`；两台节点检查 `rsyncd` 服务状态与 873 端口监听，异常时重启并带 60 秒冷却；连续失败阈值调整为 6（约 90 秒自动切换）。

### [2026-12-18] Snapshot pull timer never fires after late start
- **现象**: 主备切换后在 standby 上 `systemctl enable --now fb-snapshot-pull.timer` 显示 active，但 `systemctl list-timers` 的 NEXT 为 `-`，`snapshots-incoming` 长期不更新。
- **根因**: 定时器仅配置 `OnBootSec=30s` 与 `OnUnitActiveSec=1min`；系统启动很久后再启用定时器时 `OnBootSec` 已过期且没有上次触发记录，不会产生下一次触发时间。
- **解决方案**: 将 `OnBootSec=30s` 改为 `OnActiveSec=30s`，再配合 `OnUnitActiveSec=1min` 周期触发；启用后确认 `list-timers` 出现 NEXT 时间。

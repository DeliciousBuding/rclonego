# Changelog

## Unreleased

## 0.1.0-alpha.7 - 2026-12-12

### English

- Keep selected files after refresh when their identity and metadata have not changed.
- Keep the keyboard selection visible in the command palette without overriding manual scrolling.
- Refuse to treat a truncated remote listing as complete.
- Update MyGo to 0.11.1 and Go to 1.27.5. Isolate Windows build resources and verify the real Linux DEB entry point.

### 简体中文

- 刷新后保留身份和元数据未改变的文件选择。
- 命令面板跟随键盘选择滚动，不干扰手动滚动。
- 不再把截断的远程文件列表当作完整结果。
- 升级到 MyGo 0.11.1 和 Go 1.27.5，隔离 Windows 构建资源，并验证 Linux DEB 的实际入口。

## 0.1.0-alpha.6 - 2026-11-29

### English

- Invariants & Correctness: fix `RestoreRun` cache tracking so deleting a restored evicted workflow actually removes its SQLite rows; preserve chronological `ORDER BY rowid` on `runs`/`attempts` reload so 200-run eviction never drops recent runs; deep-copy `Job.FileVersion` in `cloneState`; delete `Runs` and `Attempts` alongside steps in `DeleteWorkflow`; cancel dead `interrupted` steps in `ActOnRun("cancel")` and clear `pausing` on explicit `Cancel`; make `sync` `preview_id` single-use, timezone-independent, and bounded against `NotBefore` deferral while keeping `copy` previews out of the 64-slot `sync` confirmation table; tighten `sameJobIntent`, `StartWorkflow`/`AddWorkflow` idempotency matching, `AddOfflineCopy` (`409 idempotency_conflict`), `WorkflowBlocked` (`step >= 1`), remote path overlap normalization, and `tasks`-token access to `/api/v1/health` and `/api/v1/doctor`.
- Performance (50x–1000x on hot paths): add `Store.Read`, `Store.UpdateIf`, `Store.UpdateSettings`, `Store.UpdateLiveStats`, row-level `persistence.DB.Apply(Changeset)`, and WAL `synchronous=NORMAL` + `busy_timeout=5000`; replace 1s SSE SQLite polling with in-process push notifications and instant token revocation; add `O(1)` `WorkflowIndex`; reuse loopback `http.Transport` across RC and CLI clients; cache `MountTargets` and login-startup eligibility off the UI render thread; default `scripts/test.py` rclone cache to `.local/cache/rclone-test`.
- Property & Fuzz Testing & API Guards: add deterministic queue state-machine model tests (`TestQueueSchedulerStateMachine`), persistence/eviction oracle tests, counterexample regressions, stdlib `testing.F` fuzzers (`FuzzPathAndPreviewInvariants`, `FuzzScopeAllowlists`), store/queue/SSE microbenchmarks, and an in-package AST guard (`TestRegisteredRoutesMatchOpenAPIAndDelegatedGuards`) enforcing 1:1 parity between `Server.Handler()` and `openapi.json` plus explicit delegated-token classification.
- Native UI & Documentation: fix OAuth account session polling delay and Enter-to-submit, fix copy-log accessible label/tooltip/toast and Overview download wording, add standalone task deletion in the Queue inspector, add `Cmd+N` / `Cmd+R` / `Escape` shortcuts, update stale "Resources" engine hints to Settings, delete dead UI/CLI helpers (`sparkline`, `pageTitle`, `historyJobs`, `statusPill`, `localesText`, `runReport`, `valueOr`), and add `docs/FEATURE_MAP.md`.
- Open-Source Supply Chain & Packaging: add deterministic UUIDv5 `serialNumber` to CycloneDX SBOMs, wire free GitHub Artifact Attestations (`actions/attest@v4` SLSA provenance + per-platform SBOM attestations) into `.github/workflows/release.yml`, publish MyGo-built Linux `.rpm` packages alongside `.deb`/`.tar.gz`, add Windows PE version metadata (`VIProductVersion`/`VIAddVersionKey`) and external uninstaller import hooks to NSIS for SignPath readiness, enable PR verification with main-safe concurrency in `.github/workflows/verify.yml`, and document the Code signing policy.

### 简体中文

- 不变量与正确性修复：修复 `RestoreRun` 恢复淘汰运行后未同步登记缓存导致 `DeleteWorkflow` 无法删库的问题；为 `runs`/`attempts` 加载补充 `ORDER BY rowid` 避免重启后误淘汰最新运行；补齐 `cloneState` 对 `Job.FileVersion` 的深拷贝；`DeleteWorkflow` 同步清理 `Runs` 与 `Attempts`；`ActOnRun("cancel")` 同步取消已退出进程的 `interrupted` 步骤，显式 `Cancel` 覆盖 `Pause`；`sync` 的 `preview_id` 改为一次性消费、时区无关且禁止通过 `NotBefore` 无限推迟，非 `sync` 预览不再占用 64 条确认额度；收紧 `sameJobIntent`、`StartWorkflow`/`AddWorkflow` 幂等匹配、`AddOfflineCopy`（`409`）、`WorkflowBlocked`（`step >= 1`）、远端路径重叠归一化，以及 `tasks` 令牌对 `/api/v1/health` 与 `/api/v1/doctor` 的只读访问。
- 性能跃升（关键热路径 50x–1000x）：新增 `Store.Read`、`Store.UpdateIf`、`Store.UpdateSettings`、`Store.UpdateLiveStats`、行级增量落盘 `persistence.DB.Apply(Changeset)` 及 WAL `synchronous=NORMAL` + `busy_timeout=5000`；SSE 从 1 秒轮询 SQLite 升级为进程内推送与即时吊销通知；新增 `O(1)` `WorkflowIndex`；RC 与 CLI 复用 loopback `http.Transport`；将 `MountTargets` 与登录启动检测移出 UI 渲染热路径；`scripts/test.py` 默认复用 `.local/cache/rclone-test`。
- 属性测试、模糊测试与 API 守卫：新增零外部依赖的队列状态机模型检测（`TestQueueSchedulerStateMachine`）、持久化/淘汰 Oracle 测试、反例回归集、Go 原生 `testing.F` 模糊测试（`FuzzPathAndPreviewInvariants`、`FuzzScopeAllowlists`）、Store/Queue/SSE 基准测试，以及 `internal/api` 包内 AST 守卫（`TestRegisteredRoutesMatchOpenAPIAndDelegatedGuards`）强制校验注册路由与 `openapi.json` 1:1 对齐和委派令牌分类。
- 原生 UI 与文档收口：修复 OAuth 账户配置 15 秒空闲轮询延迟与回车提交，修正复制日志标签/提示与总览“传输”措辞，队列详情页新增独立任务删除入口，补充 `Cmd+N` / `Cmd+R` / `Escape` 快捷键，修正引擎提示路径为“设置”，清理已确认死代码，并新增 `docs/FEATURE_MAP.md` 功能地图与验证指南。
- 免费开源供应链与分发准备：为 CycloneDX SBOM 补齐确定性 UUIDv5 `serialNumber`，在 `.github/workflows/release.yml` 接入免费 GitHub Artifact Attestations（`actions/attest@v4` SLSA 构建溯源与五平台 SBOM 证明），导出 MyGo 已构建的 Linux `.rpm` 包，为 Windows NSIS 补齐 `VIProductVersion`/`VIAddVersionKey` 与外部卸载器导入钩子以适配 SignPath，在 `.github/workflows/verify.yml` 开启 PR 自动校验与主干不取消并发保护，并补全 Code signing policy 声明。

## 0.1.0-alpha.5 - 2026-11-29

### English

- Security & API: restrict `read`-scoped delegated tokens to an explicit read-only observation allowlist (blocking `/api/v1/files/preview`), validate escaped path segments, enforce `409 idempotency_conflict` when an idempotency key is reused with different intent, isolate delegated idempotency lookups, strip private RC tokens from external RC calls, and fix SSE heartbeat replay and write-deadline renewal.
- Scheduler & Reliability: reserve runnable jobs atomically under `addMu`, block concurrent dispatch/retry/delete while a live interrupted transfer process is still running, retain completed predecessors and attempts for active runs older than the recent 200-run window on restart, fix multi-step run resume when later steps are still pending, re-read automation rules per tick outside disk scans, verify mount ownership consistently across `App.InspectMounts` and `Runtime.refresh`, and use exact parent-filtered existence checks for remote file operations.
- CLI & Agent Ergonomics: add `health`, `jobs wait <id>`, grouped bilingual `--help`, stdin (`--file -`) across all `--file` commands with streaming 1 MiB bounds, 16 MiB API response bounds, unified timeout (`3`) and interrupt (`130`) exit codes, and `DiscoverInfo` so delegated tokens do not require owner `api-token` access.
- Native UI & MyGo 0.10 Adoption: replace custom language preference persistence with MyGo 0.10 `App.ChosenLocale()`, add `mygo.Power` keep-awake/keep-running (also synced while hidden to tray) and wake refresh, `Window.SetProgressBar`, `StateKey: "main"`, `OnQuitCanceled`, Windows `DWMWA_USE_IMMERSIVE_DARK_MODE`, unified light/dark surface and contrast tokens (`tokens.go`), accessible danger confirmation buttons, cancellable previews, timed toast auto-dismiss, and refreshed deterministic product screenshots via `plugins/render`.
- Workflows & Packaging: add `.github/workflows/verify.yml`, `scripts/update_contract.py --check`, `scripts/check_repository.py`, staging-based atomic `scripts/assemble_release.py`, macOS `ditto` bundle packaging, and clean SBOM generation; resolve release drafts through GitHub GraphQL and remove the retired MyGo SQLite DLL on Windows installer upgrades.

### 简体中文

- 安全与 API：将 `read` 委派令牌收紧为显式只读观察白名单（禁止读取 `/api/v1/files/preview`），按转义路径分段鉴权；幂等键用于不同意图时返回 `409 idempotency_conflict` 并隔离委派查询；外部 RC 请求不再携带私有 `RCToken`；修复 SSE 心跳重发与写超时续期。
- 调度与可靠性：在 `addMu` 下原子预留可执行任务，存在活进程证据的中断任务阻止并发派发、重试与删除；重启时保留超过最近 200 条但仍有活动步骤的旧运行及其完整尝试；修复含待执行后继步骤的多步运行恢复；自动任务巡检改为逐条重读最新规则并释放扫盘锁；统一 `MountView.Owned` 判定；远端文件存在性检查改用父目录精确过滤，避免大目录截断与对象存储假阳性。
- CLI 与 Agent 接入：新增 `health`、`jobs wait <id>`、分组双语 `--help`、全部 `--file` 支持 `-` 读 stdin（流式 1 MiB 上限），统一 `16 MiB` 响应上限与退出码（超时 `3`、中断 `130`），拆分 `DiscoverInfo` 使委派令牌不依赖本机 owner `api-token`。
- 原生 UI 与 MyGo 0.10 复用：全面迁移至 MyGo 0.10 原生 `App.ChosenLocale()` 并消融自定义语言偏好文件实现；接入 `mygo.Power` 防休眠/后台保活（隐藏到托盘期间同步维护）与唤醒刷新、`Window.SetProgressBar`、`StateKey: "main"`、`OnQuitCanceled` 及 Windows 暗色标题栏属性；沉淀统一明暗色板与对比度 token（`tokens.go`），修复删除确认按钮暗色对比度、预览取消与弹窗遮罩，并用 `plugins/render` 重绘 6 张产品截图。
- 工作流与分发：新增持续验证流水线 `.github/workflows/verify.yml`、`scripts/update_contract.py --check` 与 `scripts/check_repository.py`，`scripts/assemble_release.py` 改为临时目录原子总装，完善 macOS `ditto` 打包与 SBOM 校验；继续包含 GraphQL 草稿查询与 Windows 升级清理旧 SQLite DLL。

## 0.1.0-alpha.4 - 2026-11-23

### English

- Compare filesystem identity in automation and offline-copy tests so release checks pass on macOS and Windows, where temp paths resolve differently. No runtime behavior change.
- Update the native packaging dependencies: go-crypto 1.5.2, CIRCL 1.6.5, compress 1.20.5 and xz 0.5.17, including upstream security fixes.

### 简体中文

- 自动任务与离线副本测试改用文件系统身份比较，修复 macOS 与 Windows 临时路径解析差异导致的发布检查失败；运行时行为不变。
- 更新原生打包依赖：go-crypto 1.5.2、CIRCL 1.6.5、compress 1.20.5 与 xz 0.5.17，包含上游安全修复。

## 0.1.0-alpha.3 - 2026-11-23

### English

- Use MyGo 0.10 with its native SQLite module and the current Go toolchain; pin the build tool with a Go tool directive.
- Make Files more compact with on-demand path editing and one action footer.
  Show partial batch results, retry only items not added, link to their queue
  tasks and explain reading failures with applicable next actions.
- Unify Windows caption, sidebar and frame backgrounds through light/dark
  changes while retaining native window controls. Use provider marks beside
  mappings, recent transfers and file locations; refresh the product previews.
- Add a native Files workspace with breadcrumbs, multi-selection, context menus,
  text/image previews, queued uploads/downloads/copy and scoped file changes.
- Offer available Windows mount letters and cache defaults; browse observed
  external drives without taking ownership. Keep mapping form actions fixed.
- Restore system title bars on Windows/Linux; reserve macOS traffic lights in
  one inset toolbar and keep global commands with navigation.
- Restore near-black content, dark material and clear blue interactions. Keep
  navigation selection translucent as focus moves, give the initial window a
  wider proportion and identify active storage with its provider mark.
- Import Data Ops Console tasks through an explicit preview and step-boundary
  handoff, retaining order, historical results and exclusion evidence.
- Add current-page file search/sorting, keyboard navigation and copy-path
  details. Collapse backend capabilities and unify generated/runtime marks.
- Inspect account quota and backend capabilities, browse files with sizes, and
  request cancellable directory statistics through GUI, CLI and API.
- Show the official rclone engine mark and distinguish external engine
  processes from this client's resource totals. Retain per-attempt diagnostics.
- Use MyGo's native update window, signed archive verification and stable/preview
  channels. Active transfers and owned mounts defer update-triggered relaunch.
- Verify generated update archives and delta signatures before drafting a release.
- Recover durable task state, stop dispatch when storage fails, verify process
  ownership and bound task logs.
- Browse remote directories and inspect structured transfer previews.
- Edit, clone, import and export workflows, page through history and verify only
  selected entries.
- Add opt-in directory watching and recurring workflows to the shared queue.
- Use official MyGo Glass and language catalogs, command search and background
  refresh throttling.
- Keep appearance, language, login startup and updates in one Settings page,
  with engine management and new-task defaults collapsed until needed.
- Follow system preferences on first launch and clearly show language overrides.
- Unify profile selection across GUI/CLI and keep profile-specific startup disabled.
- Add safe per-user Windows installation, owned-startup cleanup and data retention.
- Run release checks and native packaging only on manual Actions dispatch, pinned
  to one commit and producing an unpublished draft.
- Align page headings and primary actions and move secondary workflow actions
  to More.
- Clarify activity phases, use file counts for verification, show mount routes
  and keep empty history and task details concise.
- Keep task actions visible, explain input issues at their fields and present
  results with verification evidence and recovery. Retain critical engine errors.
- Observe owned VFS cache/writeback state and queue persistent offline copies.
- Extend Agent contracts, event streaming and revocable task permissions.

### 简体中文

- 升级 MyGo 0.10 及其原生 SQLite 模块与当前 Go 工具链；构建工具通过 Go tool 指令固定版本。
- 文件页合并路径展示与底部操作，提高列表密度；批量操作交代部分成功，只重试
  未加入项，并链接到对应队列任务。读取失败提供简短说明与适用的下一步。
- Windows 标题栏、侧栏与外框使用一致的明暗背景，保留系统窗口按钮；映射、
  最近任务和文件位置使用对应服务标识，更新产品示例预览。
- 新增原生文件工作页，支持目录导航、多选、右键菜单、文本/图片预览，以及队列中的
  上传下载、复制和范围明确的文件更改。
- 映射提供可用盘符与缓存默认值，展示外部 Windows rclone 挂载而不接管，表单操作固定。
- Windows/Linux 恢复系统标题栏；macOS 顶栏为原生交通灯留位，全局操作随导航布局。
- 恢复接近黑色的正文、深色材质和清晰蓝色；导航选中态保持低透明度，默认窗口比例更宽，
  活动任务显示对应存储标识。
- 通过预览与步骤边界交接导入旧客户端任务，保留顺序、历史结果和排除证明。
- 文件浏览支持当前页搜索排序、键盘导航与路径复制，后端能力默认折叠，统一品牌源。
- GUI、CLI 和 API 共用账户容量、后端能力、文件浏览与可取消的目录统计。
- 使用官方 rclone 标识，区分外部引擎和本客户端资源，保留每次尝试的诊断计数。
- 接入 MyGo 官方原生更新窗口、签名归档校验和稳定版/预览版通道。
  活动传输与本实例拥有的挂载会推迟更新重启。
- 创建发行草稿前核验更新归档与差量包签名。
- 完善持久化恢复、存储失败时停止调度、进程归属校验与任务日志限制。
- 新增云端目录浏览、结构化预览、工作流编辑/复制/导入导出和历史分页。
- 最终校验遵循所选步骤范围；目录监听和周期工作流复用同一队列。
- 使用 MyGo 官方 Glass 和语言目录，加入命令搜索与后台刷新降频。
- 设置页统一管理主题、语言、登录启动与更新，引擎和新任务默认参数按需展开。
- 首次启动跟随系统偏好，语言选择明确区分自动匹配和手动指定。
- GUI/CLI 使用统一配置目录，独立配置不误登记默认配置的登录启动。
- Windows 按当前用户安全安装，清理所属启动项并保留用户数据。
- 只有手动 Actions 发行才运行完整检查与原生打包，固定同一提交，生成未公开草稿。
- 统一页面标题与主操作，工作流低频操作收进“更多”。
- 区分活动阶段，校验按文件数显示进度；补齐映射路径，精简空历史与任务详情。
- 固定任务操作区，就地显示输入问题；结果窗口展示校验依据与恢复入口，保留引擎关键错误。
- 展示本实例挂载的 VFS 缓存与写回状态，支持独立离线副本任务。
- 完善 Agent 契约、事件流和可撤销的任务权限。

## 0.1.0-alpha.2

### English

Native component polish, provider logos, bilingual project documentation,
embedded notices, bounded history and verified public preview packages.

### 简体中文

打磨原生组件和服务标志，完善双语项目文档、内嵌许可、历史保留与公开预览包校验。

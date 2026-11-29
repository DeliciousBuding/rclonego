# RcloneGo 0.1.0-alpha.5

## English

This preview hardens scheduler reliability, delegated Agent API permissions and
persistence recovery, deepens MyGo 0.10 native UI adoption, and adds a manual
CI verification workflow and atomic release assembly.

- **Security & API**: restrict `read`-scoped delegated tokens to an explicit
  read-only observation allowlist (blocking `/api/v1/files/preview`), validate
  escaped path segments, enforce `409 idempotency_conflict` when an idempotency
  key is reused with different intent, isolate delegated idempotency lookups,
  strip private RC tokens from external RC calls, and fix SSE heartbeat replay
  and write-deadline renewal.
- **Scheduler & Reliability**: reserve runnable jobs atomically under `addMu`,
  block concurrent dispatch/retry/delete while a live interrupted transfer
  process is still running, retain completed predecessors and attempts for
  active runs older than the 200-run window on restart, fix multi-step run
  resume when later steps are pending, re-read automation rules per tick outside
  disk scans, unify `MountView.Owned` verification, and use exact
  parent-filtered existence checks for remote file operations.
- **CLI & Agent Ergonomics**: add `health`, `jobs wait <id>`, grouped bilingual
  `--help`, stdin (`--file -`) across all `--file` commands with streaming 1 MiB
  bounds, 16 MiB API response bounds, unified timeout (`3`) and interrupt
  (`130`) exit codes, and `DiscoverInfo` so delegated tokens do not require
  owner `api-token` access.
- **Native UI & MyGo 0.10**: replace custom language preference persistence with
  `App.ChosenLocale()`, adopt `mygo.Power` keep-awake/keep-running (also synced
  while hidden to tray) and wake refresh, `Window.SetProgressBar`,
  `StateKey: "main"`, `OnQuitCanceled`, Windows `DWMWA_USE_IMMERSIVE_DARK_MODE`,
  unified light/dark surface and contrast tokens (`tokens.go`), accessible
  danger confirmation buttons, cancellable previews, and refreshed product
  screenshots via `plugins/render`.
- **Workflows, Installer & Packaging**: add `.github/workflows/verify.yml`,
  `scripts/update_contract.py --check`, `scripts/check_repository.py`,
  staging-based atomic `scripts/assemble_release.py`, macOS `ditto` bundle
  packaging, clean SBOM generation, GraphQL release draft lookup, and removal of
  the retired `mygo-sqlite3.dll` on Windows installer upgrades.

All five native targets run their full product tests, `go vet`, packaged CLI
checks and signed update archive checks in the Release workflow: Windows
amd64/arm64, Linux amd64 and macOS amd64/arm64 (Linux with `-race`). Prior to
tagging, isolated end-to-end verification passed on Linux arm64 (`-race` + real
`rclone` serve/CLI/API/SSE/delegated-token/restart flows) and Windows amd64
(standalone executable without adjacent SQLite DLL across the same end-to-end
flows), and the manual `verify.yml` workflow passed on Linux.

The release includes Windows EXE installers, ZIPs and standalone executables;
Linux DEB and tar.gz packages; macOS DMGs and application ZIPs; and signed MyGo
update manifests and archives for all five targets. `SHA256SUMS` and dependency
inventories accompany the packages.

Windows packages are not Authenticode signed. macOS uses ad-hoc signing without
Developer ID notarization. Manual Windows ARM64/macOS GUI installation, real
cloud sign-in, sleep/wake and cross-version in-app update/relaunch remain
separate acceptance checks. Renamed standalone Windows executables use manual
updates. No stable release is available yet.

## 简体中文

本预览版全面硬化调度可靠性、委派 Agent API 权限边界与持久化恢复，深化 MyGo 0.10
原生 UI 能力，并补齐手动验证流水线与原子化发行总装。

- **安全与 API**：将 `read` 委派令牌收紧为显式只读观察白名单（禁止读取
  `/api/v1/files/preview`），按转义路径分段鉴权；幂等键用于不同意图时返回
  `409 idempotency_conflict` 并隔离委派查询；外部 RC 请求不再携带私有
  `RCToken`；修复 SSE 心跳重发与写超时续期。
- **调度与可靠性**：在 `addMu` 下原子预留可执行任务，存在活进程证据的中断任务阻止
  并发派发、重试与删除；重启时保留超过最近 200 条但仍有活动步骤的旧运行及其完整尝试；
  修复含待执行后继步骤的多步运行恢复；自动任务巡检逐条重读最新规则并释放扫盘锁；
  统一 `MountView.Owned` 判定；远端文件存在性检查改用父目录精确过滤。
- **CLI 与 Agent 接入**：新增 `health`、`jobs wait <id>`、分组双语 `--help`、
  全部 `--file` 支持 `-` 读 stdin（流式 1 MiB 上限），统一 `16 MiB` 响应上限与退出码
  （超时 `3`、中断 `130`），拆分 `DiscoverInfo` 使委派令牌不依赖本机 owner `api-token`。
- **原生 UI 与 MyGo 0.10**：迁移至 `App.ChosenLocale()` 并消融自定义语言偏好文件实现；
  接入 `mygo.Power` 防休眠/后台保活（隐藏到托盘期间同步维护）与唤醒刷新、
  `Window.SetProgressBar`、`StateKey: "main"`、`OnQuitCanceled` 及 Windows
  暗色标题栏属性；沉淀统一明暗色板与对比度 token（`tokens.go`），修复暗色删除确认按钮
  对比度、预览取消与弹窗遮罩，并用 `plugins/render` 重绘 6 张产品截图。
- **工作流、安装器与分发**：新增 `.github/workflows/verify.yml`、
  `scripts/update_contract.py --check` 与 `scripts/check_repository.py`，
  `scripts/assemble_release.py` 改为临时目录原子总装，完善 macOS `ditto` 打包与
  干净 SBOM；纳入 GraphQL 草稿查询修复，并在 Windows 安装器升级时清理退役的
  `mygo-sqlite3.dll`。

发行工作流在 Windows amd64/arm64、Linux amd64、macOS amd64/arm64 五个原生目标上
执行完整产品测试、`go vet`、打包后 CLI 检查与签名更新归档检查（Linux 同时运行
`-race`）。打 tag 前已在 Linux arm64（`-race` 及真实 `rclone` 端到端链路）与
Windows amd64（无相邻 SQLite DLL 独立 exe 端到端链路）完成隔离实机验证，并跑通
Linux `verify.yml` 工作流。

发行包含 Windows EXE 安装器、ZIP 与单独 exe，Linux DEB 与 tar.gz，macOS DMG 与
app ZIP，以及五个平台的 MyGo 签名更新 manifest 和归档，同时提供 `SHA256SUMS` 与依赖清单。

Windows 尚无 Authenticode 签名；macOS 使用 ad-hoc 签名，尚无 Developer ID 公证。
Windows ARM64/macOS 人工界面安装、真实云账户登录、休眠唤醒与跨版本应用内更新重启仍待
独立验收。重命名的 Windows 单独 exe 使用手动更新；目前尚无稳定版。

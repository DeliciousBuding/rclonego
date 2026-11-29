# RcloneGo Feature Map & Verification Guide

> User-facing map of desktop pages, modals, shortcuts, CLI entry points,
> synthetic verification commands, and known sharp edges. Update this file when
> adding or removing a page, shortcut, modal, or public verification path.

## 1. Desktop Workspace Pages

All 9 pages share one persistent `core.App` + SQLite WAL scheduler and are
reachable from the left sidebar (`ui.Sidebar` keys `navigation` and
`preferences-navigation`) or the command palette (`Cmd/Ctrl+K`).

| Page ID | Sidebar Label (EN / 中文) | Key Component Keys & Primary Controls | Source |
| --- | --- | --- | --- |
| `overview` | Overview / 总览 | `overview-active-details`, `overview-setup-engine`, `overview-add-account`, `overview-new-job`, `overview-open-files`; transfer progress, live speed chart, mounts summary, recent tasks | `internal/ui/ui_overview.go` |
| `queue` | Task queue / 任务队列 | `pending-jobs`, `up-<id>`, `down-<id>`, `log-<id>`, `edit-job-parameters`, `cancel-pending-<id>`, `retry-<id>`, `delete-<id>`, `copy-job-log`; virtualized history table + inspector | `internal/ui/ui_jobs.go`, `internal/ui/ui_transfers.go` |
| `workflows` | Workflows / 工作流 | Saved reusable workflow definitions, run history list, run result modal (`workflowOverlays`), import/export JSON | `internal/ui/ui_workflows.go`, `internal/ui/workflow_editor.go` |
| `automations` | Automations / 自动任务 | Opt-in local directory watch & interval triggers backed by the shared queue (`automationOverlays`) | `internal/ui/ui_automations.go` |
| `mounts` | Mounts / 盘符映射 | `browse-<id>`, `start-<id>`, `stop-<id>`, `more-<id>`, `mount-editor` (`mount-name`, `mount-remote`, `mount-drive`, `mount-cache`); VFS cache & offline copy modals (`cacheOverlays`) | `internal/ui/native_ui.go`, `internal/ui/ui_mounts.go`, `internal/ui/ui_mount_actions.go`, `internal/ui/ui_cache.go` |
| `files` | Files / 文件 | `upload`, `back`, `forward`, `parent`, `path`, `download`, `copy-to`, `rename`, `delete`, `previous`, `next`; drag-and-drop upload, multi-select context menu, text/image preview (`fileOverlays`) | `internal/ui/ui_files.go`, `internal/ui/ui_file_actions.go`, `internal/ui/ui_file_operations.go` |
| `remotes` | Cloud accounts / 云端账户 | `show-remote-form`, `new-remote-name`, `new-remote-type`, `account-client-id`, `account-client-secret`, `create-remote`, `account-answer-<name>`, `answer-account`, `cancel-account`; quota & backend capabilities | `internal/ui/ui_remotes.go`, `internal/ui/ui_storage.go` |
| `resources` | Resources / 运行与资源 | Engine status, client vs external rclone CPU/memory/thread table, live bandwidth controls | `internal/ui/ui_resources.go` |
| `settings` | Settings / 设置 | `about`, `appearance`, `language-preferences`, `open-at-login`, `update-channel`, `engine-settings` (`install-engine`), collapsible transfer defaults, legacy handoff (`handoffPreferences`) | `internal/ui/ui_settings.go`, `internal/ui/ui_language.go`, `internal/ui/ui_updates.go` |

## 2. Keyboard Shortcuts & System Menus

| Scope | Shortcut | Behavior | Source |
| --- | --- | --- | --- |
| Global | `Cmd/Ctrl+,` | Open Settings | `internal/ui/ui_shell.go`, `internal/ui/window.go` |
| Global | `Cmd/Ctrl+K` | Open command palette (`command-palette`, `command-search`) | `internal/ui/ui_shell.go`, `internal/ui/ui_commands.go` |
| Global | `Cmd/Ctrl+N` | Open New Task dialog (when no modal is open) | `internal/ui/ui_shell.go` |
| Global | `Cmd/Ctrl+R` | Refresh runtime & UI state (when no modal is open) | `internal/ui/ui_shell.go` |
| Global | `Cmd/Ctrl+Q` | Quit application (application & tray menu) | `internal/ui/window.go` |
| Queue | `Escape` | Close open task log inspector (when no modal is open) | `internal/ui/ui_shell.go` |
| Command palette | `Up` / `Down` / `Enter` | Navigate and execute matched command | `internal/ui/ui_commands.go` |
| Account wizard | `Enter` | Submit current configuration answer (`account-answer-*`) | `internal/ui/ui_remotes.go` |
| Files | `Cmd/Ctrl+L` / `Escape` | Toggle / cancel path editor | `internal/ui/ui_files.go` |
| Files (selection) | `Cmd/Ctrl+C` | Copy selected path(s) to clipboard | `internal/ui/ui_files.go` |
| Files (single item) | `Enter` / `Space` / `F2` / `Delete` / `Backspace` | Open/preview, preview file, rename, delete, go to parent | `internal/ui/ui_files.go` |

## 3. CLI & Agent Verification Entry Points

Use isolated synthetic state (`RCLONEGO_DATA`) and never touch a developer's
active profile, mounts, or transfers.

```sh
# 1. Offline contract & help inspection (no running instance required)
rclonego --help
rclonego --version
rclonego schema
rclonego licenses

# 2. Isolated headless daemon + CLI end-to-end smoke
RCLONEGO_DATA=/tmp/rclonego-smoke rclonego serve &
RCLONEGO_DATA=/tmp/rclonego-smoke rclonego health --json
RCLONEGO_DATA=/tmp/rclonego-smoke rclonego doctor --json
RCLONEGO_DATA=/tmp/rclonego-smoke rclonego status --json
RCLONEGO_DATA=/tmp/rclonego-smoke rclonego jobs add --json --name "Smoke" \
  --source /tmp/src --destination /tmp/dst --idempotency-key smoke-1
RCLONEGO_DATA=/tmp/rclonego-smoke rclonego jobs wait <job-id> --json
RCLONEGO_DATA=/tmp/rclonego-smoke rclonego events --after 0 --json

# 3. Delegated token boundary smoke (does not need owner api-token)
RCLONEGO_DATA=/tmp/rclonego-smoke RCLONEGO_TOKEN_FILE=/tmp/read.tok rclonego status --json
```

## 4. Automated Verification & Screenshot Commands

```sh
# Fast package-level verification + in-package contract & scope guards
go test ./internal/api ./internal/core ./internal/cli ./internal/ui ./internal/persistence

# Full integration suite with pinned verified rclone engine (cached in .local/cache/rclone-test)
python scripts/test.py
python scripts/test.py --race   # on Linux/macOS or cgo-enabled Windows

# Contract, repository, i18n, public-source, and cross-platform vet checks
python scripts/check_public.py --tracked
python scripts/check_repository.py
go tool mygo i18n check
go vet ./...

# Deterministic synthetic screenshot regeneration (6 product PNGs under assets/screenshots/)
RCLONEGO_UPDATE_SCREENSHOTS=1 go test ./internal/ui -run TestRenderVisualSnapshots -count=1

# Benchmarks proving Store/Queue/SSE hot-path performance
go test -run=^$ -bench=. -benchmem ./internal/core ./internal/api
```

## 5. Known Boundaries & Verification Caveats

- **Windows GUI subsystem CLI stdout**: packaged `RcloneGo.exe` is built with
  `-H=windowsgui`. When invoking CLI subcommands from PowerShell or automated
  harnesses, redirect stdout/stderr explicitly (e.g., `ProcessStartInfo` with
  UTF-8 encoding) instead of relying on an attached console.
- **No disk/OS I/O in view construction**: `MountTargets`, `PendingJobs`,
  `WorkflowIndex`, and `canConfigureLogin()` are cached off the immediate-mode
  render path; new UI views must not call `os.Stat`, `EvalSymlinks`, or
  `app.Snapshot()` per frame.
- **Delegated token boundaries**: `read` tokens are strictly allowlisted and
  blocked from `/api/v1/files/preview`; `tasks` tokens can call `/api/v1/health`,
  `/api/v1/doctor`, `/api/v1/browse`, `/api/v1/jobs*` within granted roots and
  operations only. Every new route registered in `internal/api/server.go` must
  pass `TestRegisteredRoutesMatchOpenAPIAndDelegatedGuards` in `internal/api`.
- **Sync preview confirmation**: destructive `sync` requires `allow_delete: true`
  and an unexpired, matching, single-use `preview_id` with zero preview errors.
- **Native UI acceptance**: headless `ui.Tester` and `plugins/render` verify
  layout, contrast, and hierarchy, but platform packaging still requires native
  OS verification before claiming platform runtime acceptance.

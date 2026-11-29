# RcloneGo 0.1.0-alpha.6

## English

This preview delivers row-level SQLite persistence and push-based SSE events,
fixes formal state-machine and retention invariants backed by property/fuzz
tests, removes render-thread I/O from the native UI, and adds GitHub Artifact
Attestations (SLSA provenance + CycloneDX SBOMs) and Linux `.rpm` packages.

- **Invariants & Correctness**: register restored evicted runs in the SQLite
  cache so `DeleteWorkflow` deletes them durably; load `runs` and `attempts` in
  chronological `ORDER BY rowid` so 200-run eviction never drops recent runs;
  deep-copy `Job.FileVersion` in `cloneState`; remove `Runs` and `Attempts`
  alongside steps in `DeleteWorkflow`; cancel dead `interrupted` steps in
  `ActOnRun("cancel")` and let explicit `Cancel` override `Pause`; make `sync`
  `preview_id` single-use, timezone-independent, and bounded against `NotBefore`
  deferral while keeping `copy` previews out of the 64-slot `sync` table;
  tighten `sameJobIntent`, `StartWorkflow`/`AddWorkflow` idempotency,
  `AddOfflineCopy` (`409 idempotency_conflict`), `WorkflowBlocked`, remote path
  overlap normalization, and `tasks`-token access to `/api/v1/health` and
  `/api/v1/doctor`.
- **Performance (48x–3600x on core hot paths)**: introduce `Store.Read`,
  `Store.UpdateIf`, `Store.UpdateSettings`, `Store.UpdateLiveStats`, row-level
  `persistence.DB.Apply(Changeset)`, and WAL `synchronous=NORMAL` +
  `busy_timeout=5000`; replace 1s SSE SQLite polling with in-process push
  delivery (<0.4ms) and instant token revocation; add `O(1)` `WorkflowIndex`;
  share loopback `http.Transport` across RC and CLI clients; cache
  `MountTargets` and login-startup checks off the UI render thread.
- **Property/Fuzz Tests & In-Package Guards**: add deterministic scheduler and
  persistence/eviction model tests, counterexample regressions, stdlib
  `testing.F` fuzzers, microbenchmarks, and an AST guard in `internal/api`
  enforcing 1:1 parity between registered routes and `openapi.json` plus
  delegated-token classification.
- **Native UI & Verification Map**: keep account OAuth polling active during
  setup with Enter-to-submit, fix copy-log labels and neutral transfer wording,
  add standalone task deletion in the Queue inspector, add `Cmd+N` / `Cmd+R` /
  `Escape` shortcuts, prune dead helpers, and publish `docs/FEATURE_MAP.md`.
- **Supply Chain & Packaging**: add deterministic UUIDv5 `serialNumber` to
  CycloneDX SBOMs, publish GitHub Artifact Attestations (`actions/attest@v4`
  SLSA build provenance + per-platform SBOM attestations), ship MyGo-built Linux
  `.rpm` packages alongside `.deb`/`.tar.gz`, add PE version metadata
  (`VIProductVersion`/`VIAddVersionKey`) and external uninstaller hooks to the
  Windows NSIS installer for SignPath readiness, and document the Code signing
  policy.

All five native targets run their full product tests, `go vet`, packaged CLI
checks and signed update archive checks in the Release workflow: Windows
amd64/arm64, Linux amd64 and macOS amd64/arm64 (Linux with `-race`). Verify
downloaded assets with `SHA256SUMS` or
`gh attestation verify <file> --repo DeliciousBuding/rclonego`.

The release includes Windows EXE installers, ZIPs and standalone executables;
Linux DEB, RPM and tar.gz packages; macOS DMGs and application ZIPs; and signed
MyGo update manifests and archives for all five targets, plus `SHA256SUMS` and
CycloneDX SBOMs.

Windows packages are not Authenticode signed yet (SignPath Foundation
open-source signing preparation is in place). macOS uses ad-hoc signing without
Developer ID notarization. Manual Windows ARM64/macOS GUI installation, real
cloud sign-in, sleep/wake and cross-version in-app update/relaunch remain
separate acceptance checks. Renamed standalone Windows executables use manual
updates. No stable release is available yet.

## 简体中文

本预览版落地行级 SQLite 增量落盘与进程内推送 SSE，闭环多项状态机与持久化不变量反例并
引入属性/模糊测试，彻底移除原生 UI 绘制线程 I/O，同时新增 GitHub Artifact
Attestations（SLSA 溯源 + 五平台 CycloneDX SBOM 证明）与 Linux `.rpm` 发行包。

- **不变量与正确性修复**：修复 `RestoreRun` 恢复淘汰运行后未同步登记缓存导致
  `DeleteWorkflow` 无法删库的问题；`runs`/`attempts` 重启加载按 `ORDER BY rowid`
  保序避免误淘汰最新运行；补齐 `cloneState` 对 `Job.FileVersion` 的深拷贝；
  `DeleteWorkflow` 联动清理 `Runs` 与 `Attempts`；`ActOnRun("cancel")` 同步取消
  已退出进程的 `interrupted` 步骤，显式 `Cancel` 覆盖 `Pause`；`sync` 的
  `preview_id` 改为一次性消费、时区无关且禁止通过 `NotBefore` 推迟绕过时效，
  非 `sync` 预览不再占用 64 条确认额度；收紧 `sameJobIntent`、
  `StartWorkflow`/`AddWorkflow`/`AddOfflineCopy` 幂等匹配、`WorkflowBlocked`、
  远端路径重叠归一化，以及 `tasks` 令牌访问 `/api/v1/health` 与 `/api/v1/doctor`。
- **性能跃升（关键热路径 48x–3600x）**：新增 `Store.Read`、`Store.UpdateIf`、
  `Store.UpdateSettings`、`Store.UpdateLiveStats`、行级 `DB.Apply(Changeset)`
  与 WAL `synchronous=NORMAL` + `busy_timeout=5000`；SSE 从 1 秒轮询 SQLite
  升级为亚毫秒进程内推送与吊销瞬断；新增 `O(1)` `WorkflowIndex`；RC 与 CLI
  复用 loopback `http.Transport`；将 `MountTargets` 与登录启动检查移出绘制热路径。
- **属性/模糊测试与包内守卫**：新增零依赖调度器与持久化状态机模型测试、反例回归、
  Go 原生 `testing.F` 模糊测试、微基准测试，以及 `internal/api` 包内 AST 守卫强制
  校验注册路由与 `openapi.json` 1:1 一致及委派令牌分类。
- **原生 UI 与功能地图**：修复 OAuth 账户配置 15 秒空闲轮询延迟并支持回车提交，修正
  复制日志标签与总览“传输”措辞，队列详情页新增独立任务删除，补充 `Cmd+N`/`Cmd+R`/
  `Escape` 快捷键，清理死代码并新增 `docs/FEATURE_MAP.md`。
- **免费开源供应链与分发**：为 CycloneDX SBOM 补齐确定性 UUIDv5 `serialNumber`，
  通过免费 `actions/attest@v4` 签发 SLSA 构建溯源与五平台 SBOM 证明，新增导出
  MyGo 原生构建的 Linux `.rpm` 包，为 Windows NSIS 补齐 `VIProductVersion`/
  `VIAddVersionKey` 与外部卸载器钩子以衔接 SignPath，并补齐 Code signing policy。

五个原生平台（Windows amd64/arm64、Linux amd64、macOS amd64/arm64）均在 Release
工作流内运行完整产品测试、`go vet`、打包后 CLI 检查与签名更新归档检查（Linux 含
`-race`）。下载产物可通过 `SHA256SUMS` 或
`gh attestation verify <file> --repo DeliciousBuding/rclonego` 校验。

发行包含 Windows EXE 安装器、ZIP 与单独 exe，Linux DEB、RPM 与 tar.gz，macOS DMG
与 app ZIP，以及五个平台的 MyGo 签名更新 manifest 和归档，同时提供 `SHA256SUMS` 与
CycloneDX SBOM。

Windows 尚未启用 Authenticode 签名（已完成 SignPath Foundation 免费开源签名代码与
策略前置准备）；macOS 使用 ad-hoc 签名，尚无 Developer ID 公证。Windows ARM64/macOS
人工界面安装、真实云账户登录、休眠唤醒与跨版本应用内更新重启仍待独立验收。重命名的
Windows 单独 exe 使用手动更新；目前尚无稳定版。

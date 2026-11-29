# Contributing / 参与贡献

[English](#english) · [简体中文](#简体中文)

## English

Start with a reproducible problem or a concrete storage workflow. Small fixes
can be submitted directly; use an issue to discuss changes to task semantics,
account authorization or persisted state before a large implementation.

Read [architecture](docs/architecture.md), [API](docs/api.md) and the
[feature map & verification guide](docs/FEATURE_MAP.md). GUI, CLI and API
must use one application service and scheduler. Use the existing components,
native MyGo APIs and bounded state instead of adding a second execution path.

Format modified Go files and run tests/vet for the affected packages. Check
public changes with `python scripts/check_public.py --tracked`. Use the full
integration suite when the change warrants it; `python scripts/test.py` supplies
a verified temporary rclone engine. If the API changes, regenerate
`python scripts/update_contract.py`.

Pull requests targeting `main` run the lightweight **Verify** workflow
(`.github/workflows/verify.yml`, with superseded PR runs cancelled automatically);
maintainers can also dispatch it manually. Version tags and direct pushes do
not trigger **Release packages** — maintainers manually dispatch it with an
existing tag for five-platform native packaging and draft creation.

For native UI changes, inspect a real window with synthetic data, narrow and
regular widths, light and dark appearance, long labels and display scaling.
Headless layout tests complement this inspection. A cross-build does not
establish platform runtime support.

Use temporary data and an isolated configuration. Do not test on personal
accounts, running transfers or existing mounts. Source, examples, screenshots,
logs and release artifacts must contain no credentials or private environment
information. Security reports belong in the private
[advisory form](https://github.com/DeliciousBuding/rclonego/security/advisories/new).

Keep personal plans and runtime evidence in the ignored `.local/` directory,
outside public docs and PR descriptions. Use a separate sample profile for
public screenshots; inspect image pixels and metadata before committing.
The source check covers text and filenames, not images or Git history.

Keep a PR focused on one result. Describe the before/after behavior and relevant
verification. Note AI or automation assistance when used. Contributions are
licensed under Apache-2.0; preserve imported assets' original notices and
trademarks. The [release guide](docs/releasing.md) describes packaging.

## 简体中文

先说明可复现的问题或具体的存储工作流。小修复可以直接提交；涉及任务语义、
账户授权或持久状态的大改动，先通过 Issue 说明方案与兼容影响。

阅读[架构](docs/architecture.md)、[API](docs/api.md)与[功能地图与验证指南](docs/FEATURE_MAP.md)。GUI、CLI 和 API
共用应用服务与调度器。沿用已有组件、MyGo 原生能力和有界状态，避免新增第二条执行链。

格式化修改过的 Go 文件，针对受影响的包运行测试和 vet，公开改动执行
`python scripts/check_public.py --tracked`。改动需要完整集成验证时，
`python scripts/test.py` 会提供经过校验的临时 rclone 引擎。
修改 API 后运行 `python scripts/update_contract.py` 同步契约。

面向 `main` 的 PR 会自动运行轻量 **Verify** 工作流（`.github/workflows/verify.yml`，PR 重复推送会自动取消旧跑，主干不取消），维护者也可手动触发。版本 tag 与直接 push 不触发“Release packages”；需要五平台原生构建与发行草稿时由维护者针对已有 tag 手动运行。

原生 UI 修改需要用合成数据检查真实窗口：窄窗口与常规窗口、浅深主题、
长标签和显示缩放。无窗口布局测试作为补充。跨平台构建成功不等于实际运行通过。

测试使用临时目录与隔离配置，不操作私人账户、活动传输和已有挂载。
源码、示例、截图、日志和发行产物不得包含凭据或私人环境信息。安全问题通过
[私密报告入口](https://github.com/DeliciousBuding/rclonego/security/advisories/new)反馈。

个人计划和现役验收记录放在已忽略的 `.local/`，不写入公开文档或 PR 描述。
公开截图使用独立合成配置，提交前检查画面和元数据。
源码检查覆盖文本与文件名，不代替图片审阅或 Git 历史检查。

每个 PR 围绕一个结果，写明修改前后行为和相关验证。使用 AI 或自动化时说明参与部分。
贡献采用 Apache-2.0，保留引入资产的许可与商标说明。
打包方式见[发行指南](docs/releasing.md)。

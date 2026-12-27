# Contributing to Maidoro / 为 Maidoro 做贡献

[English](#english) | [简体中文](#简体中文)

---

<a id="english"></a>

## English

Thank you for your interest in contributing to Maidoro! Bug reports, theme pack and animation improvements, documentation updates, and patches that make the desktop companion lighter, steadier, and nicer to use are all welcome.

### Development Environment

- Windows 10/11 (with Microsoft Edge WebView2 Runtime — preinstalled on Windows 11)
- Go **1.27+** (zero CGO, no MSVC toolchain required)
- [Bun](https://bun.sh/) (for building and managing `frontend/`)
- PowerShell 7 (`pwsh`)
- *Optional*: Microsoft Edge and `ffmpeg` (for built-in WebM compression and CLI transition audit `scripts/audit-transitions.mjs`)

### Common Commands

```powershell
# Full build: frontend -> go test ./... -> compress embedded WebM -> dist/maidoro.exe & dist/maidoro-cli.exe
pwsh -File scripts/build.ps1

# Fast local build without ffmpeg (skips embedded WebM re-encoding)
pwsh -File scripts/build.ps1 -WebmSize 0

# Run Go unit tests only
go test -v ./...

# Frontend typecheck & production build
cd frontend && bun run build

# Frontend standalone preview (built-in Mock; visit /#/pet or /#/settings)
cd frontend && bun run dev

# Automated animation transition audit (ffmpeg VP9-RGBA frame alignment + headless Edge transparency flash check)
node scripts/audit-transitions.mjs

# 5-locale UI overflow & layout audit (headless Edge/Chrome CDP)
node scripts/audit-i18n-ui.mjs
```

### Engineering Guidelines

- **Keep zero CGO and minimal dependencies**: Do not introduce dependencies requiring CGO or external runtime services. Discuss new npm / Go production dependencies in an issue or PR first.
- **Single source of truth**:
  - `internal/timer` is the sole authority for timer state; the frontend renders state and sends actions.
  - Transition routing (`frontend/src/utils/usePetTransition.ts`) sits downstream of `visualState`—do not rewrite `PetPage.tsx` business state logic to fix transitions.
  - Theme resolution and `transitions` path validation live in `internal/theme/theme.go` and `frontend/src/utils/theme.ts`; preserve strict theme isolation.
- **When editing animations or transition assets**: Re-verify with `node scripts/audit-transitions.mjs` (`blankFrames === 0` and `minCoreAlpha >= 0.95` in `staggered` mode) and check `asset-fix-list.md`. Debug panel tuning applies only to preview/rehearsal and must never write to `settings.json`.
- **Temporary files**: Keep scratch scripts, screenshots, and comparisons under `.tmp/` (git-ignored).
- **Meaningful tests**: Add tests that lock real regressions or key contracts (theme isolation, path safety, timer boundaries) rather than redundant coverage padding.
- **Line endings & built-in assets**: Follow `.gitattributes` (source LF, `.ps1`/`.bat` CRLF, media binary). When updating built-in themes, sync `themes/<id>/` with `internal/assets/builtin_themes/<id>/` and preserve polished `dialogues*.json`.

### Commits & Pull Requests

- Use Conventional Commits: `type(scope): summary`, e.g. `fix(pet): align ground shadow with canvas anchor`.
- Keep each PR focused on one change, explaining the motivation, verification commands, and results.
- Include screenshots, recordings, or key `audit-transitions.mjs` / `audit-i18n-ui.mjs` metrics for UI or animation changes.

### Reporting Issues

Please include:
- Windows version and Maidoro version / commit hash
- Steps to reproduce and expected vs. actual behavior
- For theme/animation issues: theme ID, motion mode (`procedural` / `native`), and minimal reproduction

Please **do not** paste personal focus backups, private paths, API tokens, or sensitive window titles in public issues.

### Code of Conduct & Licensing

- Participation is governed by [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md).
- Source code is licensed under **GNU GPL v3.0 or later** (`GPL-3.0-or-later`, see [LICENSE](LICENSE)). Built-in original character assets (`pink-maid`, `pink-casual`) are licensed separately under **CC BY-NC-SA 4.0** (see [LICENSE-ASSETS.md](LICENSE-ASSETS.md)). Third-party notices and plugin/theme boundaries are documented in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
- By submitting a Pull Request, you agree that your code contributions are licensed under `GPL-3.0-or-later`. If your PR includes third-party assets or code, state the source and compatible license.

---

<a id="简体中文"></a>

## 简体中文

感谢你愿意参与 Maidoro 的开发与打磨。仓库欢迎 bug 报告、主题包与动画改进、文档完善，以及任何让桌宠更稳、更轻、更顺手的提交。

### 开发环境

- Windows 10/11（需已安装 Microsoft Edge WebView2 Runtime，Windows 11 默认内置）
- Go **1.27+**（零 CGO，无需 MSVC 工具链）
- [Bun](https://bun.sh/)（用于 `frontend/` 构建与依赖管理）
- PowerShell 7（`pwsh`）
- 可选：Microsoft Edge 与 `ffmpeg`（用于压缩内嵌 WebM 与运行 CLI 动画过渡审计 `scripts/audit-transitions.mjs`）

### 常用命令

```powershell
# 一键构建：前端构建 -> go test ./... -> 压缩内嵌 WebM -> dist/maidoro.exe & dist/maidoro-cli.exe
pwsh -File scripts/build.ps1

# 无 ffmpeg 环境下的快速构建（跳过内嵌 WebM 压缩）
pwsh -File scripts/build.ps1 -WebmSize 0

# 仅运行 Go 单元测试
go test -v ./...

# 前端类型检查与生产构建
cd frontend && bun run build

# 前端独立预览（内置 Mock，浏览器访问 /#/pet 或 /#/settings）
cd frontend && bun run dev

# 自动化动画过渡审计（ffmpeg VP9-RGBA 首尾帧对齐 + 无头 Edge 透明截帧闪白检测）
node scripts/audit-transitions.mjs

# 5 语言 UI 溢出与布局自动化审计（无头 Edge/Chrome CDP）
node scripts/audit-i18n-ui.mjs
```

### 工程与改动约定

- **保持零 CGO 与最小依赖**：不要引入需要 CGO 或额外运行时服务的依赖；新增 npm / Go 生产依赖前请先在 issue 或 PR 中说明理由。
- **单一数据源**：
  - 计时状态机唯一权威在 `internal/timer`；前端只负责展示与发送操作请求。
  - 动画过渡路由 `frontend/src/utils/usePetTransition.ts` 位于 `visualState` 下游，不要为了修过渡而重写 `PetPage.tsx` 的业务状态机。
  - 主题解析与 `transitions` 路径校验集中在 `internal/theme/theme.go` 与 `frontend/src/utils/theme.ts`，并保持主题间严格隔离（不要让 `pink-maid` 的过渡配置泄漏给其他主题）。
- **改动动画或过渡素材时**：使用 `node scripts/audit-transitions.mjs` 复核播放回归（`staggered` 模式下 `blankFrames === 0` 且 `minCoreAlpha >= 0.95`）和 `asset-fix-list.md` 对齐指标；调试面板调参仅作用于预览/演练，不应写入 `settings.json`。
- **临时文件**：探测脚本、截图、对比图等本地临时产物统一放在 `.tmp/`（已在 `.gitignore` 中忽略），不要提交到仓库根目录。
- **有意义的测试**：只补充能锁住真实回归或覆盖关键契约的测试（如主题隔离、路径安全、状态机边界），避免为覆盖率堆砌重复测试。
- **行尾与资源同步**：遵循 `.gitattributes`（源码 LF、`.ps1`/`.bat` CRLF、媒体 binary）。更新内置主题时需同步 `themes/<id>/` 与精简内嵌目录 `internal/assets/builtin_themes/<id>/`，并注意保留已润色的 `dialogues*.json`。

### 提交与 Pull Request

- 提交信息采用 Conventional Commits：`type(scope): summary`，例如 `fix(pet): align ground shadow with canvas anchor`。
- 一个 PR 聚焦一件事，说明改动原因、验证命令与结果。
- 涉及 UI 或动画变化的 PR，建议附上截图、录屏或 `audit-transitions.mjs` / `audit-i18n-ui.mjs` 关键指标。

### 报告问题

提交 issue 时请尽量附上：

- Windows 版本与 Maidoro 版本号 / 提交号
- 复现步骤与预期/实际行为
- 若涉及主题或动画：主题 ID、动画模式（`procedural` / `native`）与最小复现片段

请**不要**在公开 issue 中粘贴个人记录备份、隐私路径、API 令牌或敏感窗口标题。

### 行为准则与许可

- 参与社区讨论与贡献请遵守 [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md)。
- 本项目源代码以 **GNU GPL v3.0 或更高版本**（`GPL-3.0-or-later`）发布，详见 [LICENSE](LICENSE)；内置原创角色美术资产（`pink-maid`、`pink-casual`）单独采用 **CC BY-NC-SA 4.0** 授权，详见 [LICENSE-ASSETS.md](LICENSE-ASSETS.md)；第三方依赖、内嵌字体（Nunito, SIL OFL 1.1）及外部主题/插件许可边界见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。提交 Pull Request 即表示你同意自己的代码贡献同样以 `GPL-3.0-or-later` 授权。若包含第三方素材或代码，请在 PR 中注明来源与兼容许可。

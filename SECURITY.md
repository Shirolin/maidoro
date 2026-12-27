# Security Policy / 安全策略

[English](#english) | [简体中文](#简体中文)

---

<a id="english"></a>

## English

### Supported Versions

Only the **latest commit** on `main` (HEAD) is actively maintained. There are no long-term support release branches; fixes are merged into `main` and shipped in subsequent builds.

### Reporting a Vulnerability

**Please do not disclose security vulnerability details in public issues.** Use GitHub's private vulnerability reporting form:

- <https://github.com/Shirolin/maidoro/security/advisories/new> (under the repository **Security** tab → **Report a vulnerability**)

If that channel is unavailable, open a public issue **without any exploit or vulnerability details** requesting a private contact channel.

Please include where possible:
- Affected version or commit hash
- OS version (Windows / macOS / Linux) and WebView runtime (WebView2 / WKWebView / WebKitGTK)
- Minimal reproduction steps and impact scope (read/write/execute boundary)

### Security & Privacy Boundaries

- **100% local desktop application**: No cloud backend, no account system, no telemetry, and no remote script/config delivery. All user data resides in `%APPDATA%\Maidoro\` (Windows), `~/Library/Application Support/Maidoro/` (macOS), or `~/.config/Maidoro/` (Linux).
- **Gentle Focus Guard (off by default)** (`internal/guard`): Reads the foreground window process name and title via zero-CGO Windows APIs **strictly in memory** for local keyword matching; never persisted to disk or sent over the network.
- **`.zip` theme import protection** (`internal/theme/import.go`): Validates archive entries against Zip Slip path traversal and enforces a **`256 MiB`** total extraction cap (`maxImportTotalBytes`).
- **JSON backup restore protection** (`internal/store/store.go`): Enforces a **`32 MiB`** single-file cap (`maxBackupBytes`) and validates `format`, `version`, and schema integrity.
- **Local theme handler** (`internal/theme`): Sanitizes request path segments to prevent reading files outside theme directories.
- **Local Control API & Webhooks (off by default)** (`internal/automation`): Loopback-only (`127.0.0.1`), validates `Host` header against DNS Rebinding, requires `Authorization: Bearer <token>` on all endpoints except `/v1/health` (`api_token` is excluded from JSON backups). Webhook secrets are cleared on backup export.
- **Sidecar plugin trust boundary (off by default)** (`internal/plugin`): Newly discovered plugins start disabled and require explicit user opt-in. Plugins authenticate with per-instance ephemeral scoped tokens over the loopback HTTP + SSE API. Plugins execute as child processes under the **current OS user's privileges**; manifest `permissions` only gate Maidoro API endpoints and are **not an OS-level sandbox**. Only enable plugins from trusted sources. Plugin KV and settings (including `secret` fields) live in `plugin_data/` and are excluded from JSON backups.

#### High-Priority Report Categories

- Path traversal or arbitrary file read/write bypassing `.zip` import or `/theme/` boundaries
- Resource exhaustion or malformed input bypassing the `256 MiB` theme cap or `32 MiB` backup cap
- Unexpected outbound network traffic or unintended persistence of window titles, notes, or records
- Supply-chain discrepancies or undeclared remote requests in release binaries

#### Known Non-Vulnerabilities

- **Windows SmartScreen / macOS Gatekeeper warnings on community builds**: Release binaries are not signed with commercial Authenticode or Apple Developer ID certificates (macOS CI builds use ad-hoc signing).
- **User-imported untrusted theme packs**: Maidoro defends against path traversal and decompression bombs, not the licensing or content of third-party media files.
- **Global hotkey conflicts or missing WebView2 Runtime**: Please file a normal bug report.

### Response Process

Maintainers will triage and fix confirmed issues on a best-effort basis, commit fixes to `main` without exploit details, and credit reporters in release notes upon consent.

---

<a id="简体中文"></a>

## 简体中文

### 支持范围

仅维护**最新提交**（`main` 分支 HEAD）。本项目暂无长期维护的历史发布分支，修复会直接合入 `main` 并在后续构建中提供。

### 报告方式

**请不要通过公开 issue 披露安全漏洞细节。** 请使用 GitHub 的私密漏洞报告入口提交：

- <https://github.com/Shirolin/maidoro/security/advisories/new>（仓库 Security 标签页中的 **Report a vulnerability**）

若该入口不可用，可先新建一个**不含任何漏洞细节**的公开 issue，说明需要私下沟通安全问题。

报告中请尽量包含：

- 受影响的版本号或提交号
- 操作系统版本（Windows / macOS / Linux）与 WebView 运行时版本（WebView2 / WKWebView / WebKitGTK）
- 最小复现步骤与影响范围（读/写/执行边界）

### Maidoro 的安全与隐私边界

先明确本程序的权限与数据边界，有助于判断问题是否属于安全漏洞：

- **100% 本地桌面应用**：无云端后端、无账号体系、无遥测统计、无远程动态脚本或配置下发。所有用户数据均保存在本机数据目录：`%APPDATA%\Maidoro\`（Windows）、`~/Library/Application Support/Maidoro/`（macOS）或 `~/.config/Maidoro/`（Linux）。
- **温和防分心（默认关闭）**：`internal/guard` 通过 Windows 原生 API（零 CGO）读取前台窗口进程名与标题，**仅在内存中做本地关键词比对**，绝不落盘、绝不上传、不记录浏览历史或键盘输入。
- **`.zip` 主题包导入保护**（`internal/theme/import.go`）：强制校验压缩包内路径以防 Zip Slip 目录穿越，并设总解压体积上限 **`256 MiB`**（`maxImportTotalBytes`）。
- **JSON 备份恢复保护**（`internal/store/store.go`）：限制单文件大小不超过 **`32 MiB`**（`maxBackupBytes`），并校验 `format` 与 `version` 字段及数据合法性。
- **本地主题 HTTP/协议服务**（`internal/theme`）：`/theme/` 处理器对请求路径段进行清理与边界校验，防止越权读取主题目录外文件。
- **本地控制 API 与 Webhook（默认关闭）**（`internal/automation`）：本地 API 强制绑定 `127.0.0.1`，校验 `Host` 头防 DNS Rebinding，除 `/v1/health` 外均要求 `Authorization: Bearer <token>`（`api_token` 文件不进入 JSON 备份）。Webhook 导出备份时自动清空 `Secret`。
- **Sidecar 插件信任边界（默认关闭）**（`internal/plugin`）：新发现插件默认禁用，需用户手动启用。插件通过宿主按实例签发的内存态作用域 Token 访问统一本地 HTTP + SSE API；插件以**当前操作系统用户权限**作为独立子进程运行，清单中的 `permissions` 仅约束其可调用的 Maidoro API 范围，**并非操作系统级沙箱**；请仅安装并启用来自可信来源的插件。插件私有 KV 与配置（含 `secret` 字段）存于 `plugin_data/`，不进入 JSON 备份。

因此，我们尤其欢迎以下类别的报告：

- **路径穿越与任意文件读写**：能绕过 `.zip` 导入或 `/theme/` 资产路径校验读写 `%APPDATA%\Maidoro\themes\` 之外文件的输入
- **资源耗尽与畸形文件解析**：能绕过 256 MiB 解压上限或 32 MiB 备份上限导致异常内存/磁盘占用或崩溃的构造文件
- **意外外联或隐私落盘**：导致前台窗口标题、专注小记或历史记录在未经用户操作下被写入日志或发往外部网络的行为
- **供应链问题**：构建产物与源码不一致或被注入未声明的远程请求

### 已知但**不属于**安全漏洞的情况

- **未签名/临时签名构建触发 Windows SmartScreen 或 macOS Gatekeeper 提示**：社区发布产物未购买商业 Authenticode / Apple Developer ID 证书（macOS CI 产物采用 ad-hoc 签名），首次运行触发系统提示属平台默认行为。
- **用户主动导入来源不明的主题包**：主题包属于用户自行挑选的本地静态/媒体资产，Maidoro 仅防护目录穿越与解压炸弹，不对第三方图片/音视频内容本身的来源或授权负责。
- **全局快捷键冲突或 WebView2 缺失**：属于环境兼容性问题，请提交普通 issue。

### 处理流程

维护者会在尽力而为的前提下尽快确认与修复，并在 `main` 提交不含利用细节的修复说明；如报告者同意，将在发布说明中致谢。

<div align="center">
  <img src="themes/pink-maid/icons/maidoro-icon-256.png" width="108" height="108" alt="Maidoro Icon" />

  <h1>Maidoro</h1>
  <p>
    <b>跨平台温柔陪伴型二次元女仆桌宠番茄钟（Windows / macOS / Linux）— 透明悬浮窗、无黑底透明通道过渡动画、5 轨白噪音与零 CGO 原生构建</b>
  </p>

  <p>
    <a href="README.md">English</a> | 简体中文 | <a href="README.zh-TW.md">繁體中文</a> | <a href="README.ja.md">日本語</a> | <a href="README.ko.md">한국어</a>
  </p>

  <p>
    <a href="https://github.com/Shirolin/maidoro/releases/latest"><img src="https://img.shields.io/github/v/release/Shirolin/maidoro?color=success&label=Release" alt="Release" /></a>
    <a href="https://github.com/Shirolin/maidoro/actions/workflows/ci.yml"><img src="https://github.com/Shirolin/maidoro/actions/workflows/ci.yml/badge.svg" alt="CI" /></a>
    <img src="https://img.shields.io/badge/Platform-Windows_%7C_macOS_%7C_Linux-0078D6?logoColor=white" alt="Platform" />
    <img src="https://img.shields.io/badge/Go-1.27%2B_%C2%B7_Zero_CGO-00ADD8?logo=go&logoColor=white" alt="Go + MyGo" />
    <a href="LICENSE"><img src="https://img.shields.io/badge/License-GPL--3.0-blue.svg" alt="License" /></a>
  </p>

  <p>
    <code>Go + MyGo (Zero CGO)</code> · <code>React 19 + Vite 6</code> · <code>VP9 Alpha Transitions</code> · <code>100% 本地运行</code> · <code>GPL-3.0-or-later</code>
  </p>
</div>

---

## 项目概述

**Maidoro** 是一款基于 **Go**、**`github.com/egoist/mygo`**、**React + TypeScript** 与各系统原生 WebView（Windows **WebView2** / macOS **WKWebView** / Linux **WebKitGTK 6.0**）打造的跨平台桌面女仆番茄钟。

不捆绑 Chromium，无需安装 MSVC/CGO 工具链，不依赖账号与云端服务——直接编译为单个 `dist/maidoro.exe`，提供透明悬浮窗、精确异形点击区域与点击穿透、VP9 透明通道状态过渡动画、内置「动作与动画」调试面板、温和防分心以及可热加载的 `.zip` 主题包系统。

---

## 效果预览

| 专注模式 | 休息模式 | 迷你胶囊 |
| :---: | :---: | :---: |
| ![Focus](docs/screenshots/focus.png) | ![Break](docs/screenshots/break.png) | ![Mini](docs/screenshots/mini.png) |

| 设置与主题选择 | 动作与动画调试台 | 统计、热力图与近期记录 |
| :---: | :---: | :---: |
| ![Settings](docs/screenshots/settings.png) | ![Motion Inspector](docs/screenshots/motion.png) | ![Stats](docs/screenshots/stats.png) |

---

## 核心特性（截至 v0.9.0）

#### ✨ 专注体验增强（Issue #1–#10）
- **延长本轮与心流超时续跑（#1）**：倒计时最后 1 分钟或到点等待确认时可 `+5 min`，延长部分合并计入同一条记录；设置「专注节奏」新增「心流超时续跑」开关（默认关闭），到点轻提示后转为 `+MM:SS` 正计时，主动结算再进入休息。
- **极简今日待办队列（#2）**：`#/tasks` 独立可聚焦浮层，单层任务支持标题、预计番茄数、标签、排序/删除/清理已完成；选中当前任务后每完成一轮自动 +1，并把标题/标签写入记录；任务存于 `tasks.json`，备份/恢复兼容旧版。
- **全屏 / 会议自动避让（#3）**：检测到全屏应用或白名单会议/录屏进程时自动隐藏桌宠并静音提示音，退出后恢复；内置 7 个常见会议/录屏进程，三开关默认开启；自动避让与手动隐藏互不覆盖，仅内存检测、零 CGO。
- **温和休息引导（#4）**：可选关闭 / 轻量卡片 / 柔光遮罩（默认关闭），内置 4-7-8 呼吸（2 轮共 38 秒）与 20-20-20 远眺（20 秒）；不抢焦点、不锁屏，始终可跳过本次或延后 2 分钟。
- **本地成就徽章墙（#5）**：6 枚徽章（初遇 / 晨光伴读 / 深夜守望 / 心流潜行 / 七日之约 / 百炼成钢）由本地记录实时推导；老用户升级静默点亮不刷屏；主题包可通过 `variants`（`minBondLevel` / `festival`）与 `hiddenDialogues` 增加羁绊/节日彩蛋。
- **专注时段分布（#6）**：统计页「专注节律」卡片提供 24 小时、6 时段、星期分布与黄金专注窗口摘要，支持近 30/90 天/全部及标签筛选，无新依赖。
- **声音体验升级（#7）**：纯 Web Audio 专注滴答声（独立音量、仅专注期播放）、本地自定义循环音（MP3/WAV/OGG/FLAC，≤ 50 MiB，随专注淡入淡出，缺失或解码失败时降级提示）与可选渐入提示音。
- **托盘进度与勿扰联动（#8，部分实现）**：托盘 64×64 动态进度环（5% 步进节流、深浅任务栏自适应配色）与多语言 Tooltip 已实现；Windows 未开放无需管理员权限的官方接口自动开关系统勿扰，设置页提供禁用开关与原因说明。
- **专注场景预设（#9）**：内置「深度编码 50/10」「静心阅读 25/5」「心流冲刺正计时」3 套模板，可新建/编辑/删除（上限 16 个）；设置页与桌宠右键菜单一键切换，原子应用时长、模式、标签、白噪音、滴答与防分心；手动微调不写回模板，运行中切换不重置当前轮次。
- **本地 Markdown 日报落盘（#10）**：设置「高级」可指定本地目录与文件名模板（默认 `YYYY-MM-DD.md`，支持 `YYYY`/`MM`/`DD` 占位符）；每完成一轮自动同步，也可在统计页点「同步到笔记」；只替换 `<!-- maidoro:start -->…<!-- maidoro:end -->` 区块，原子写入且不覆盖手写内容。

#### ⏱️ 权威 Go 番茄钟与心流正计时引擎
- 基于单调时钟 + 挂钟 deadline（`internal/timer`），休眠唤醒精准结算不连环补算。
- **锁屏 / 空闲自动暂停**：锁屏、休眠或空闲达到设定时长后暂停当前轮次（默认开启，空闲默认 5 分钟）。空闲会回拨到最后一次输入；全屏、演示或会议中不把无操作当成离开。回来后需手动继续。
- 支持**经典倒计时**（内置 `25/5`、`50/10`、`90/20` 快捷预设）与**心流正计时（Stopwatch）**（从 `00:00` 向上计时，点击完成结算自动衔接休息倒计时）。
- 跳过 ≥ 60 秒记录未完成专注时长且不增轮次；重置不写记录。

#### 🎬 VP9 透明通道状态过渡动画
- **5 状态 `enter`/`exit` 中枢拼接**：内置 **`pink-maid` v0.3.18** 为 `focus`、`focus-end`、`break`、`long-break`、`celebrate` 配备完整进出场透明 WebM，经 `idle` 中枢丝滑衔接，快速连点自动抢占不排队。
- **两段式防闪白叠化 + 备用槽位预解码**：消除传统线性交叉的 Porter-Duff `0.75` 透底闪白（真实合成截帧验证 `minCoreAlpha >= 0.999`），显著降低拼接延迟。
- **零延迟打断**：`drag`、`poke`、`paused` 即时硬切无拖影；拖拽/戳一戳结束后直回目标循环，不重复播放 `enter`。
- **自动平滑回退**：未配备过渡片段的自定义主题自动回退 `180ms` 交叉叠化 + `240ms` Q 弹缩放，零报错、零黑帧。
- **脚底锚点阴影**：地面椭圆阴影 `.pet-shadow` 按 `canvas.anchor`（默认 `50% 92%`）自适应紧贴鞋底。

#### 🔬 内置「动作与动画」查看与调试面板
- 收纳于 **`#/settings` → 快捷键与高级 → 主题开发者工具**（默认折叠），直接复用真实 `usePetTransition` + `PetMediaCrossfade` 渲染链路：
  - **交互预览舞台**：提供**棋盘格 / 亮白底**双背景，支持切换**脚底锚点十字线 `(50%, 92%)`**、**实时包围盒框线**与 **`idle` 基准帧洋葱皮**。
  - **双控制模式**：状态切换模式（10 个视觉状态按钮带 `E`/`X` 徽章 + 4 组预设剧本）与单片段检视模式（全量 `loop`/`enter`/`exit` 片段、`0.25x`/`0.5x`/`1x` 倍速、24fps `±1 帧` 步进与时间轴拖拽）。
  - **仅预览调参栏**：调节 `blendMs`（0–200 ms）与叠化模式（分段叠化 / 线性交叉），**绝不写入 `settings.json`**。
  - **自动诊断与探针**：浏览器端近似首尾对齐扫描（明确标注近似值）、预览舞台采样、**真实桌宠演练探针**（`MotionDebugCommand` / `MotionDebugReport`，支持隐藏/迷你模式提示与拖拽/戳一戳中止），以及诊断 JSON 一键复制。
  - **CLI 自动化审计**：`node scripts/audit-transitions.mjs` 调用 `ffmpeg`（`libvpx-vp9` RGBA）输出精确首尾帧返修清单，并用无头 Edge CDP 透明截帧校验零闪白。

#### 🎧 白噪音、专注标签与温和防分心
- **专注标签与小记**：设置页维护常用标签库，桌宠悬停药丸一键切换标签并通过原生可聚焦浮层（`#/note`）填写本轮专注小记（轮次结算自动归档、悬停桌宠胶囊只读浮卡预览、统计页行内编辑），以及**手动补录与两步删除记录**。
- **零依赖 5 轨 Web Audio 白噪音混音器**：纯本地无缝合成细雨、壁炉柴火、林间微风、咖啡馆氛围、柔和粉红噪 5 轨音频（默认折叠精调）与 3 组场景配方，专注自动淡入、休息/暂停自动淡出，由桌宠单宿主播放。
- **羁绊 Lv.1–5、连续专注与时段台词**：从本地记录推导羁绊等级与连续天数（Streak），解锁早/午/晚/深夜问候、羁绊彩蛋台词与休息期健康微提醒（护眼/喝水/拉伸）。
- **温和防分心**（`internal/guard`）：零 CGO Windows 前台窗口感知（**默认关闭**，仅内存比对绝不落盘或上传），支持宽限/冷却时间、「本轮放过我」豁免及「读取当前窗口」搜索添加。

#### 🔌 自动化集成、系统媒体联动与 Sidecar 插件
- **本地控制 API 与 `maidoro-cli`**：仅绑定 `127.0.0.1` 的 HTTP + SSE 控制接口（默认关闭，强制 Host 校验防 DNS Rebinding + Bearer Token 鉴权），配套提供独立命令行工具 `maidoro-cli`（`status|start|pause|toggle|skip|reset|task`）。
- **出站 Webhook**：支持按事件筛选、可选 HMAC-SHA256 签名与失败退避重试，导出 JSON 备份时自动脱敏密钥。
- **系统媒体联动（Windows SMTC，默认关闭）**：通过 Windows 原生 SMTC 控制已打开的外部播放器，支持专注开始播放、进入休息/暂停时暂停以及仅恢复由 Maidoro 暂停的同一播放器。
- **Sidecar 插件宿主（默认关闭）**：自动发现 `<exe 同级目录>\plugins\` 与 `%APPDATA%\Maidoro\plugins\` 下的独立进程插件，统一复用 `127.0.0.1` HTTP + SSE 协议，按实例签发最小权限临时 Token，支持 `settingsSchema` 自动表单、私有 KV、日志查看、崩溃退避与 Windows Job Object 进程清理。详见 [`docs/automation-and-plugins.md`](docs/automation-and-plugins.md) 与示例 [`plugins/example-hello/`](plugins/example-hello/)。

#### 🖥️ 透明桌宠、一体化设置与统计
- **桌宠悬浮窗（`#/pet`）**：透明置顶、脚底锚点换图不跳位、拖拽/戳一戳回弹、滚轮缩放（`0.6x–1.8x`，默认 `Ctrl + 滚轮` 防误触）、**不透明度调节（`60%–100%`）**、**一键重置位置**（托盘/右键/设置页三入口）、迷你胶囊、锁定、点击穿透与精确 DIP 输入区域同步。
- **一体化设置与统计（`#/settings`）**：精简为 **专注节奏 / 声音与防分心 / 外观与桌宠 / 快捷键与高级** 4 大分区，支持无边框自定义顶栏、深浅色与系统实时同步、可视化主题卡片选择、默认值标注与恢复默认、底部 Snackbar 反馈、独立沉底的**维护与危险操作区**（恢复默认与覆盖恢复均带二次确认）、**JSON 便携备份与恢复**（合并/覆盖，≤ 32 MB 校验）、今日目标环、7 天柱状图、**自然周复盘（周一~周日环比与全量小记）**、**近 90 天热力图**、标签联动筛选、**日报/周报 Markdown 复制**与 **UTF-8 BOM CSV** 导出。
- **零依赖合成提示音**（`internal/audio`）：纯 Go 合成 `start` / `break` / `complete` 三段柔和 WAV，主题未自带音效时自动回退。

---

## 数据与主题路径

- **配置与记录目录**：`%APPDATA%\Maidoro\`（Windows）· `~/Library/Application Support/Maidoro/`（macOS）· `~/.config/Maidoro/`（Linux）
  - `settings.json`：用户设置（原子写）
  - `records.json`：历史专注记录（原子写）
  - `window_state.json`：位置、缩放、锁定、迷你与穿透状态
  - `tasks.json`：今日待办任务队列（兼容旧版备份）
  - `achievements.json`：已触发祝贺的本地成就 ID
  - `api_token`：本地控制 API 令牌（不进入 JSON 备份）
  - `plugin_data/`：插件私有 KV 与配置（不进入 JSON 备份）
  - `plugins/`：用户安装的 Sidecar 插件目录（默认禁用）
- **主题加载优先级（高优先级覆盖同名低优先级）**：
  1. `%APPDATA%\Maidoro\themes\<theme-id>\`（用户主题目录，修改后自动防抖热加载）
  2. `<maidoro.exe 同级目录>\themes\<theme-id>\`
  3. 内嵌默认主题 `internal/assets/builtin_themes/`（`pink-maid` v0.3.18、`pink-casual` v0.4.8）

---

## 构建与运行

### 环境要求

- **Windows 10/11**：Microsoft Edge WebView2 Runtime（Windows 11 默认内置）
- **macOS 13+**（`arm64` / `amd64`）：系统自带 WKWebView，无需额外运行时。CI 构建的 `.dmg` 使用 ad-hoc 签名，首次打开若被 Gatekeeper 拦截可执行：
  ```bash
  xattr -dr com.apple.quarantine /Applications/Maidoro.app
  ```
- **Linux**（`amd64` / `arm64`，正式支持 X11 / XWayland）：需安装 GTK 4.14+、WebKitGTK 6.0 及 GStreamer VP9 透明通道解码插件：
  ```bash
  sudo apt-get install -y libgtk-4-1 libwebkitgtk-6.0-4 gstreamer1.0-plugins-good gstreamer1.0-plugins-bad
  ```
  *（Linux 启动时未显式指定 `GDK_BACKEND` 会默认设为 `x11` 以保证全局拖拽与置顶；原生 Wayland 暂不支持。若在原生 GNOME 等无托盘桌面开启了点击穿透，可用 `maidoro --disable-click-through` 或 `maidoro --settings` 唤回。注：专注守护前台检测、全屏/会议自动避让与系统媒体联动当前仅支持 Windows。）*
- **构建依赖**：Go 1.27+、[Bun](https://bun.sh/)，以及可选 `ffmpeg`（用于压缩内置 WebM 或在 macOS 上编码 HEVC Alpha `.mov`）

### 跨平台一键构建

```bash
# 构建当前平台（默认通过 ffmpeg 优化内置动画；macOS 自动转为 HEVC-Alpha .mov）
bun scripts/build.mjs

# 跳过 ffmpeg 压缩并交叉编译指定平台
bun scripts/build.mjs --os linux --arch amd64 --webm-size 0
bun scripts/build.mjs --os darwin --arch arm64 --webm-size 0

# 构建并通过 mygo build 打包（macOS .dmg / Linux .deb + .tar.gz）
bun scripts/build.mjs --package

# Windows 快捷入口（内部委托至 scripts/build.mjs）
pwsh -File scripts/build.ps1

# 在 Windows 开发机通过 WSL 验证 Linux 版（默认 Xvfb 无头探针，加 --gui 走 WSLg 真窗口）
bun scripts/verify-linux-wsl.mjs
```

### 运行测试与过渡审计

```powershell
# 运行 Go 单元测试
go test -v ./...

# 运行 ffmpeg 精确首尾帧对齐扫描 + 无头 Edge CDP 透明截帧审计
# 产物输出至 .tmp/transition-audit/report.json 与 asset-fix-list.md
node scripts/audit-transitions.mjs
```

### 前端独立预览（内置 Mock）

```powershell
cd frontend
bun install
bun run dev
```

浏览器打开 `/#/pet` 或 `/#/settings` 即可在无原生壳环境下预览交互。

---

## 主题包与 `transitions` 规范

在设置页「外观与桌宠」点击 **「导入 .zip」** 即可自动校验并解压主题包至 `%APPDATA%\Maidoro\themes\`（内置防 Zip Slip 路径穿越校验，上限 256 MiB）。兼容根目录 `theme.json`、`<theme-id>/theme.json` 以及 `themes/<theme-id>/theme.json` 三种常见压缩包结构。

```text
my-theme/
├── theme.json        # 元信息、配色、锚点、motionMode、variants、transitions 与图标映射
├── dialogues.json    # 可选扩展台词（时段问候、bondLv2–5、distracted、wellness）
├── assets/           # 透明底 PNG / GIF / WebP / VP9-Alpha WebM
├── icons/            # 可选：自定义应用与托盘图标
└── sounds/           # 可选：start / break / complete (.wav/.mp3/.ogg)
```

任意状态均可在 `theme.json` 中可选配置 `transitions`（精确文件名匹配，缺失片段自动过滤且不回退 `.png`）：

```json
"focus": {
  "image": "assets/focus.webm",
  "static": "assets/focus.png",
  "motionMode": "native",
  "transitions": {
    "enter": "assets/focus-enter.webm",
    "exit": "assets/focus-exit.webm",
    "enterMs": 1042,
    "exitMs": 1042
  }
}
```

- **10 个视觉状态**：`idle`、`focus`、`focus-end`、`break`、`long-break`、`paused`、`celebrate`、`drag`、`poke`、`mini`，建议统一脚底中心锚点（如 `canvas.anchor: "50% 92%"`）。
- **双动画模式**：`"procedural"`（静态 PNG + 程序化微动效，防双重动画）与 `"native"`（VP9-Alpha WebM/WebP 逐帧播放，失败自动回退同名静态 PNG）。
- **偶发小动作（`variants`）**：配置 `variantIntervalSec` 与带权重的 `variants` 数组，随机插播非循环小动作。

---

## 已知限制

- **Windows SmartScreen 提示**：未进行代码签名的本地构建 `maidoro.exe` 首次在他人电脑运行可能触发 SmartScreen 拦截，点击「更多信息 → 仍要运行」即可。
- **全局快捷键冲突**：若快捷键已被系统或其他应用占用，注册失败会记录日志且不影响其他功能，可在设置页更换或清空。
- **WebView2 依赖**：精简版 Windows 10 如未安装 Evergreen WebView2 Runtime，请先从微软官网安装。
- **系统勿扰联动（#8）**：Windows 10/11 未向第三方应用开放无需管理员权限的「专注助手 / 勿扰」自动开关接口，Maidoro 仅提供托盘进度图标；设置中的勿扰开关为禁用说明态，需要时请在系统设置手动开启。

---

## 🤝 赞助与支持

如果 Maidoro 让你的专注时光更温暖高效，欢迎支持项目的持续维护：

- **爱发电 (Afdian)**：<https://ifdian.net/a/shirolin>
- **Ko-fi**：<https://ko-fi.com/shirolin>
- **GitHub Star**：在 [Shirolin/maidoro](https://github.com/Shirolin/maidoro) 点亮右上角 ⭐ Star，帮助更多人发现它。

欢迎提交 Issue 或 Pull Request 参与贡献！提交前请参阅 [CONTRIBUTING.md](CONTRIBUTING.md)。

---

## 参与贡献、安全与许可

- **贡献指南**：请参阅 [CONTRIBUTING.md](CONTRIBUTING.md)。
- **行为准则**：请参阅 [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md)。
- **安全策略**：隐私边界与漏洞私密报告渠道请参阅 [SECURITY.md](SECURITY.md)。
- **本地 API 与插件文档**：请参阅 [docs/automation-and-plugins.md](docs/automation-and-plugins.md)。
- **变更记录**：请参阅 [CHANGELOG.md](CHANGELOG.md)。
- **第三方许可与生态边界**：内嵌字体（Nunito，SIL OFL 1.1）、依赖许可及第三方主题/插件许可边界详见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。
- **开源许可**：源代码基于 **GNU General Public License v3.0 or later**（`GPL-3.0-or-later`，详见 [LICENSE](LICENSE)）；内置原创角色美术资产（`pink-maid`、`pink-casual`）单独采用 **CC BY-NC-SA 4.0** 授权（详见 [LICENSE-ASSETS.md](LICENSE-ASSETS.md)）。

```text
Copyright (C) 2026 Shirolin

Maidoro is free software: you can redistribute it and/or modify it under
the terms of the GNU General Public License as published by the Free Software
Foundation, either version 3 of the License, or (at your option) any later version.
```

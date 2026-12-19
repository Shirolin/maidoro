# Maidoro

Windows 二次元女仆桌宠番茄钟：透明悬浮窗 + 异形可点击区域 + 点击穿透 + 系统托盘 + 零 CGO 单文件可执行程序 + 支持热加载的四件套主题包系统。

## 为什么选择 MyGo

Maidoro 基于 **`github.com/egoist/mygo` (`v1.0.0-beta.14`)** 与 **React + TypeScript + Vite** 构建：

- **单文件零 CGO**：纯 Go + 系统 WebView2 运行时，无需携带 Chromium（相比 Electron 体积大幅缩小），也无需安装 MSVC/CGO 工具链即可直接编译出单个 `dist/maidoro.exe`。
- **原生桌宠能力开箱即用**：内置 `Frameless` / `Transparent` / `AlwaysOnTop` / `SkipTaskbar` / `DisableFocus` / `DisableShadow`，直接提供精确到 DIPs 矩形列表的 `SetInputRegion` 与穿透开关 `SetIgnoreMouseEvents`。
- **完整的桌面系统集成**：内置 `Protocol.Handle`（用于 `theme://` 自定义主题资产与提示音协议）、`Power.KeepRunning`（防 Windows 后台节流）、`Power.OnSuspend` / `OnResume`（休眠唤醒精准结算）、`WatchFiles`（外部主题热加载）、单实例锁、全局快捷键、原生托盘、原生右键菜单、保存文件对话框与开机自启。

## 核心特性

- **权威 Go 番茄钟与心流引擎**（`internal/timer`）：单调时钟 + 挂钟 deadline，支持**经典倒计时**（内置 `25/5`、`50/10`、`90/20` 快捷预设）与**心流正计时（Stopwatch）**（从 `00:00` 向上计时，主动完成结算自动串联休息倒计时）；休眠唤醒精准结算不连环补算；跳过 ≥ 60 秒记录未完成时长且不增轮次，重置不写记录。
- **轻量专注标签与专注小记**：常用标签自由增删，桌宠悬浮窗点击标签药丸即可呼出轻量浮层一键切换标签或模式；支持为当前轮次填写可选专注小记并在结算时自动归档、悬停桌宠胶囊只读查看、在统计页行内补写/修改、**手动补录与两步删除记录**；CSV 导出同步包含 `mode`、`tag` 与 `note` 列。
- **零依赖 5 轨白噪音混音器**（`frontend/src/utils/ambient.ts`）：纯 Web Audio 无缝合成细雨、壁炉、林间微风、静谧咖啡馆、护耳粉红噪 5 条独立音轨，内置「雨夜书房 / 暖炉木屋 / 静谧咖啡馆」场景配方；支持专注自动淡入、休息/暂停自动淡出，桌面端由桌宠单宿主播放、悬停耳机按钮一键开关。
- **羁绊成长、连续专注与时段解锁台词**：从历史记录推导 Lv.1–Lv.5 羁绊等级、宽容连续专注天数（Streak）与每日专注目标进度环；支持早/午/晚/深夜四时段问候、随等级解锁彩蛋台词与休息期健康微提醒（20-20-20 护眼/喝水/肩颈拉伸）。
- **温和防分心（窗口感知）**（`internal/guard`）：零 CGO Windows 原生前台窗口感知（默认关闭，仅本地内存比对绝不落盘）；专注期停留摸鱼应用或分心网页超过宽限时间时，女仆轻抖吐槽提醒并支持「本轮放过我」临时豁免；设置页支持「读取当前窗口」实时搜索一键加入黑名单。
- **桌宠悬浮窗**（`#/pet`）：透明置顶、脚底中心锚点换图不跳位、程序化呼吸/浮动/倾斜动画、完成轮次粒子庆祝、左键拖拽/戳一戳、滚轮缩放（0.6x–1.8x，支持 `Ctrl + 滚轮` 防误触与百分比轻提示）、**不透明度调节（60%–100%）**、**悬停只读小记浮卡**、右键「人物大小」子菜单、**一键重置位置到主屏右下角**（托盘/右键/设置页三入口）、迷你模式、位置与大小锁定、点击穿透与自动输入区域同步。
- **一体化设置与统计窗**（`#/settings`）：隐藏 Windows 原生标题栏的一体化自定义顶栏，支持深浅色手动/原生跟随系统实时同步、人物大小与不透明度滑块、可视化角色主题卡片选择、底部居中 Snackbar 保存反馈、**JSON 便携备份与恢复（合并/覆盖）**；内置 Win11 西文优先系统字体、`Cascadia Mono` 等宽快捷键/进程名与离线圆体数字字体（`Nunito` Latin 子集），以及今日目标环、本周 7 天柱状图、**自然周复盘（本周/上周环比与全量小记）**、近 90 天 GitHub 风格热力图、可联动筛选的标签分布、支持补录/编辑小记/删除的近期记录表、**日报/周报 Markdown 复制**与 UTF-8 BOM CSV 导出。
- **零依赖合成提示音**（`internal/audio`）：纯 Go 合成 `start` / `break` / `complete` 三段柔和风铃/木琴 WAV，主题包未自带音效时自动回退。

## 数据与主题路径

- **配置与记录目录**：`%APPDATA%\Maidoro\`
  - `settings.json`：用户设置（原子写）
  - `records.json`：番茄历史记录（原子写）
  - `window_state.json`：桌宠位置、缩放、锁定、迷你与穿透状态
- **主题包加载优先级（高优先级覆盖同名低优先级）**：
  1. `%APPDATA%\Maidoro\themes\<theme-id>\`（用户主题目录，可在设置页或右键菜单一键打开）
  2. `<maidoro.exe 同级目录>\themes\<theme-id>\`
  3. 内嵌默认主题 `pink-maid`（`internal/assets/default_theme/`）

外部主题目录修改文件后会自动防抖热加载并刷新桌宠画面与台词。

## 构建与运行

### 环境要求

- Windows 10/11（需已安装 Microsoft Edge WebView2 Runtime，Windows 11 默认内置）
- Go 1.27+
- Bun（用于构建 `frontend/`）
- PowerShell 7 (`pwsh`)

### 一键构建单文件（推荐）

```powershell
pwsh -File scripts/build.ps1
```

脚本会依次执行前端构建（`frontend/dist/`）、`go test ./...` 与无黑框发布编译，最终产出 `dist/maidoro.exe`。

### 仅运行测试

```powershell
go test -v ./...
```

### 前端独立预览（内置 Mock）

```powershell
cd frontend
bun install
bun run dev
```

浏览器打开 `/#/pet` 或 `/#/settings` 即可在无原生壳环境下预览交互。

## 主题包制作与导入（v0.4.0）

### 一键导入 `.zip` 主题包

在设置页「提示音与外观主题」点击 **「导入主题包 (.zip)」**，选择任意主题压缩包即可自动校验、解压至 `%APPDATA%\Maidoro\themes\` 并立即出现在可视化主题卡片列表中（内置防 Zip Slip 路径穿越校验）。兼容以下三种常见压缩包结构：

1. 根目录直接包含 `theme.json`（以压缩包名或 `id` 作为主题 ID）
2. 一级目录 `<theme-id>/theme.json`
3. 多主题打包 `themes/<theme-id>/theme.json`（一次可导入多套主题）

### 主题包目录结构

在 `%APPDATA%\Maidoro\themes\<你的主题ID>\` 中放入以下结构（可参考仓库内 `themes/pink-maid/`、`themes/pink-casual/` 或 `themes/example-placeholder/`）：

```text
my-theme/
├── theme.json        # 元信息、配色、锚点、动画模式、偶发小动作与图标映射
├── dialogues.json    # 台词数组（支持 start/halfway/break/longBreak 等，同组不连续重复）
├── assets/           # 透明底 PNG / GIF / WebP / 透明通道 WebM (VP9 Alpha)
├── icons/            # 可选：自定义应用与四态托盘图标
└── sounds/           # 可选：start / break / complete (.wav/.mp3/.ogg)
```

- **10 个视觉状态**：`idle`、`focus`、`focus-end`、`break`、`long-break`、`paused`、`celebrate`、`drag`、`poke`、`mini`。建议所有状态图保持统一脚底中心锚点（如 `canvas.anchor: "50% 92%"`），切换状态时角色不会跳位。
- **双动画模式（`motionMode`）**：
  - `"procedural"`（默认静态主题，如内置 `pink-maid` / `pink-casual`）：优先使用 `state.static` 静态 PNG 搭配前端程序化呼吸/浮动/倾斜与微特效挂件（防双重动画叠加）。
  - `"native"`（或 `state.image` 为 `.webm`）：原生播放透明通道 WebM（支持 HTTP Range 206 流式播放）或 WebP/GIF 逐帧动画，自动关闭重复的浮动/呼吸缩放，同时保留拖拽物理钟摆、戳一戳回弹、庆祝粒子与挂件；加载失败时自动回退同名 `static` PNG。
- **偶发小动作（`variants`）**：可为任意主状态配置 `variantIntervalSec`（如 `[25, 55]` 秒）与 `variants` 数组（`{ "image": "assets/idle-blink.webm", "durationMs": 2200, "weight": 3 }`），按权重随机非循环插播并以 180ms 双图层无闪烁交叉叠化切回主循环。
- **v0.4.0 扩展台词键（`dialogues.json`，均为可选）**：
  - 时段问候：`morning`（5–10点）、`afternoon`（11–17点）、`evening`（18–22点）、`lateNight`（23–4点）
  - 羁绊等级解锁：`bondLv2`、`bondLv3`、`bondLv4`、`bondLv5`
  - 陪伴互动：`distracted`（温和防分心吐槽）、`wellness`（休息期护眼/喝水/拉伸健康微提醒）
- **自动容错回退**：缺失的图片/视频、字段、台词组、音效或损坏的 JSON 均不会导致崩溃，`.webm`/`.webp` 缺失时优先回退同名 `.png`，最终回退默认主题 `pink-maid` 与内置合成提示音。

## 已知限制

- **Windows SmartScreen 提示**：未进行代码签名的本地构建 `maidoro.exe` 首次在他人电脑运行时可能触发 Windows Defender SmartScreen 拦截提示，点击「更多信息 → 仍要运行」即可。
- **全局快捷键冲突**：若配置的快捷键已被系统或其他应用占用，注册失败会写入日志且不影响程序其余功能，可在设置页更换或清空快捷键。
- **WebView2 依赖**：精简版 Windows 10 如未安装 Evergreen WebView2 Runtime，需先从微软官网安装。

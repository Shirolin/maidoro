<div align="center">
  <img src="themes/pink-maid/icons/maidoro-icon-256.png" width="108" height="108" alt="Maidoro Icon" />

  <h1>Maidoro</h1>
  <p>
    <b>跨平台溫柔陪伴型二次元女僕桌寵番茄鐘（Windows / macOS / Linux）— 透明懸浮窗、無黑底透明通道滑順過渡動畫、5 軌白噪音與零 CGO 原生建置</b>
  </p>

  <p>
    <a href="README.md">English</a> | <a href="README.zh-CN.md">简体中文</a> | 繁體中文 | <a href="README.ja.md">日本語</a> | <a href="README.ko.md">한국어</a>
  </p>

  <p>
    <a href="https://github.com/Shirolin/maidoro/releases/latest"><img src="https://img.shields.io/github/v/release/Shirolin/maidoro?color=success&label=Release" alt="Release" /></a>
    <a href="https://github.com/Shirolin/maidoro/actions/workflows/ci.yml"><img src="https://github.com/Shirolin/maidoro/actions/workflows/ci.yml/badge.svg" alt="CI" /></a>
    <img src="https://img.shields.io/badge/Platform-Windows_%7C_macOS_%7C_Linux-0078D6?logoColor=white" alt="Platform" />
    <img src="https://img.shields.io/badge/Go-1.27%2B_%C2%B7_Zero_CGO-00ADD8?logo=go&logoColor=white" alt="Go + MyGo" />
    <a href="LICENSE"><img src="https://img.shields.io/badge/License-GPL--3.0-blue.svg" alt="License" /></a>
  </p>

  <p>
    <code>Go + MyGo (Zero CGO)</code> · <code>React 19 + Vite 6</code> · <code>VP9 Alpha Transitions</code> · <code>100% 本機執行</code> · <code>GPL-3.0-or-later</code>
  </p>
</div>

---

## 專案概述

**Maidoro** 是一款基於 **Go**、**`github.com/egoist/mygo`**、**React + TypeScript** 與系統 **WebView2** 執行時期打造的 Windows 桌面女僕番茄鐘。

不內建 Chromium，無需安裝 MSVC/CGO 工具鏈，不依賴帳號或雲端服務——直接編譯為單一 `dist/maidoro.exe`，提供透明懸浮窗、精準異形點擊區域與點擊穿透、VP9 透明通道狀態過渡動畫、內建「動作與動畫」除錯面板、溫和防分心以及可熱載入的 `.zip` 主題包系統。

---

## 效果預覽

| 專注模式 | 休息模式 | 迷你膠囊 |
| :---: | :---: | :---: |
| ![Focus](docs/screenshots/focus.png) | ![Break](docs/screenshots/break.png) | ![Mini](docs/screenshots/mini.png) |

| 設定與主題選擇 | 動作與動畫除錯台 | 統計、熱力圖與近期紀錄 |
| :---: | :---: | :---: |
| ![Settings](docs/screenshots/settings.png) | ![Motion Inspector](docs/screenshots/motion.png) | ![Stats](docs/screenshots/stats.png) |

---

## 核心特色（截至 v0.9.0）

#### ✨ 專注體驗增強（Issue #1–#10）
- **延長本輪與心流逾時續跑（#1）**：倒數最後 1 分鐘或到點等待確認時可 `+5 min`，延長部分合併計入同一筆紀錄；設定「專注節奏」新增「心流逾時續跑」開關（預設關閉），到點輕提示後轉為 `+MM:SS` 正計時，主動結算再進入休息。
- **極簡今日待辦佇列（#2）**：`#/tasks` 獨立可聚焦浮層，單層任務支援標題、預計番茄數、標籤、排序/刪除/清理已完成；選中目前任務後每完成一輪自動 +1，並把標題/標籤寫入紀錄；任務存於 `tasks.json`，備份/還原相容舊版。
- **全螢幕 / 會議自動避讓（#3）**：偵測到全螢幕應用或白名單會議/錄影程序時自動隱藏桌寵並靜音提示音，退出後恢復；內建 7 個常見會議/錄影程序，三開關預設開啟；自動避讓與手動隱藏互不覆蓋，僅記憶體偵測、零 CGO。
- **溫和休息引導（#4）**：可選關閉 / 輕量卡片 / 柔光遮罩（預設關閉），內建 4-7-8 呼吸（2 輪共 38 秒）與 20-20-20 遠眺（20 秒）；不搶焦點、不鎖屏，始終可跳過本次或延後 2 分鐘。
- **本機成就徽章牆（#5）**：6 枚徽章（初遇 / 晨光伴讀 / 深夜守望 / 心流潛行 / 七日之約 / 百煉成鋼）由本機紀錄即時推導；老用戶升級靜默點亮不洗版；主題包可透過 `variants`（`minBondLevel` / `festival`）與 `hiddenDialogues` 增加羈絆/節日彩蛋。
- **專注時段分布（#6）**：統計頁「專注節律」卡片提供 24 小時、6 時段、星期分布與黃金專注視窗摘要，支援近 30/90 天/全部及標籤篩選，無新相依套件。
- **聲音體驗升級（#7）**：純 Web Audio 專注滴答聲（獨立音量、僅專注期播放）、本機自訂循環音（MP3/WAV/OGG/FLAC，≤ 50 MiB，隨專注淡入淡出，缺失或解碼失敗時降級提示）與可選漸入提示音。
- **系統匣進度與勿擾聯動（#8，部分實作）**：系統匣 64×64 動態進度環（5% 步進節流、深淺工作列自適應配色）與多語言 Tooltip 已實作；Windows 未開放無需管理員權限的官方介面自動開關系統勿擾，設定頁提供停用開關與原因說明。
- **專注場景預設（#9）**：內建「深度編碼 50/10」「靜心閱讀 25/5」「心流衝刺正計時」3 套範本，可新建/編輯/刪除（上限 16 個）；設定頁與桌寵右鍵選單一鍵切換，原子套用時長、模式、標籤、白噪音、滴答與防分心；手動微調不寫回範本，執行中切換不重設目前輪次。
- **本機 Markdown 日報落盤（#10）**：設定「進階」可指定本機目錄與檔名範本（預設 `YYYY-MM-DD.md`，支援 `YYYY`/`MM`/`DD` 佔位符）；每完成一輪自動同步，也可在統計頁點「同步到筆記」；只替換 `<!-- maidoro:start -->…<!-- maidoro:end -->` 區塊，原子寫入且不覆蓋手寫內容。

#### ⏱️ 權威 Go 番茄鐘與心流正計時引擎
- 基於單調時鐘 + 掛鐘 deadline（`internal/timer`），休眠喚醒精準結算不連環補算。
- **鎖屏 / 閒置自動暫停**：鎖屏、休眠或閒置達到設定時長後暫停目前輪次（預設開啟，閒置預設 5 分鐘）。閒置會回撥到最後一次輸入；全螢幕、簡報或會議中不把無操作當成離開。回來後需手動繼續。
- 支援**經典倒數**（內建 `25/5`、`50/10`、`90/20` 快捷預設）與**心流正計時（Stopwatch）**（從 `00:00` 向上計時，點擊完成結算自動銜接休息倒數）。
- 跳過 ≥ 60 秒記錄未完成專注時長且不增輪次；重置不寫入紀錄。

#### 🎬 VP9 透明通道狀態過渡動畫
- **5 狀態 `enter`/`exit` 中樞拼接**：內建 **`pink-maid` v0.3.18** 為 `focus`、`focus-end`、`break`、`long-break`、`celebrate` 配備完整進出場透明 WebM，經 `idle` 中樞滑順銜接，快速連點自動搶佔不排隊。
- **兩段式防閃白疊化 + 備用槽位預解碼**：消除傳統線性交叉的 Porter-Duff `0.75` 透底閃白（真實合成截幀驗證 `minCoreAlpha >= 0.999`），顯著降低拼接延遲。
- **零延遲打斷**：`drag`、`poke`、`paused` 即時硬切無拖影；拖曳/戳一下結束後直回目標循環，不重複播放 `enter`。
- **自動平滑回退**：未配備過渡片段的自訂主題自動回退 `180ms` 交叉疊化 + `240ms` Q 彈縮放，零錯誤、零黑幀。
- **腳底錨點陰影**：地面橢圓陰影 `.pet-shadow` 依 `canvas.anchor`（預設 `50% 92%`）自適應緊貼鞋底。

#### 🔬 內建「動作與動畫」檢視與除錯面板
- 收納於 **`#/settings` → 快捷鍵與進階 → 主題開發者工具**（預設摺疊），直接複用真實 `usePetTransition` + `PetMediaCrossfade` 渲染鏈路：
  - **互動預覽舞台**：提供**棋盤格 / 亮白底**雙背景，支援切換**腳底錨點十字線 `(50%, 92%)`**、**即時包圍盒框線**與 **`idle` 基準幀洋蔥皮**。
  - **雙控制模式**：狀態切換模式（10 個視覺狀態按鈕帶 `E`/`X` 徽章 + 4 組預設劇本）與單片段檢視模式（全量 `loop`/`enter`/`exit` 片段、`0.25x`/`0.5x`/`1x` 倍速、24fps `±1 幀` 步進與時間軸拖曳）。
  - **僅預覽調參列**：調整 `blendMs`（0–200 ms）與疊化模式（分段疊化 / 線性交叉），**絕不寫入 `settings.json`**。
  - **自動診斷與探針**：瀏覽器端近似首尾對齊掃描（明確標註近似值）、預覽舞台取樣、**真實桌寵演練探針**（`MotionDebugCommand` / `MotionDebugReport`，支援隱藏/迷你模式提示與拖曳/戳一下中止），以及診斷 JSON 一鍵複製。
  - **CLI 自動化審計**：`node scripts/audit-transitions.mjs` 呼叫 `ffmpeg`（`libvpx-vp9` RGBA）輸出精準首尾幀返修清單，並以無頭 Edge CDP 透明截幀校驗零閃白。

#### 🎧 白噪音、專注標籤與溫和防分心
- **專注標籤與小記**：設定頁維護常用標籤庫，桌寵懸停藥丸一鍵切換標籤並透過原生可聚焦浮層（`#/note`）填寫本輪專注小記（輪次結算自動歸檔、懸停桌寵膠囊唯讀浮卡預覽、統計頁行內編輯），以及**手動補錄與兩步刪除紀錄**。
- **零依賴 5 軌 Web Audio 白噪音混音器**：純本機無縫合成細雨、壁爐柴火、林間微風、咖啡館氛圍、柔和粉紅噪 5 軌音訊（預設摺疊精調）與 3 組場景配方，專注自動淡入、休息/暫停自動淡出，由桌寵單宿主播放。
- **羈絆 Lv.1–5、連續專注與時段台詞**：從本機紀錄推導羈絆等級與連續天數（Streak），解鎖早/午/晚/深夜問候、羈絆彩蛋台詞與休息期健康微提醒（護眼/喝水/伸展）。
- **溫和防分心**（`internal/guard`）：零 CGO Windows 前景視窗感知（**預設關閉**，僅記憶體比對絕不落盤或上傳），支援寬限/冷卻時間、「本輪放過我」豁免及「讀取目前視窗」搜尋加入。

#### 🔌 自動化整合、系統媒體聯動與 Sidecar 外掛
- **本機控制 API 與 `maidoro-cli`**：僅繫結 `127.0.0.1` 的 HTTP + SSE 控制介面（預設關閉，強制 Host 校驗防 DNS Rebinding + Bearer Token 驗證），配套提供獨立命令列工具 `maidoro-cli`（`status|start|pause|toggle|skip|reset|task`）。
- **出站 Webhook**：支援依事件篩選、選用 HMAC-SHA256 簽章與失敗退避重試，匯出 JSON 備份時自動脫敏金鑰。
- **系統媒體聯動（Windows SMTC，預設關閉）**：透過 Windows 原生 SMTC 控制已開啟的外部播放器，支援專注開始播放、進入休息/暫停時暫停以及僅恢復由 Maidoro 暫停的同一播放器。
- **Sidecar 外掛宿主（預設關閉）**：自動偵測 `<exe 同層目錄>\plugins\` 與 `%APPDATA%\Maidoro\plugins\` 下的獨立程序外掛，統一複用 `127.0.0.1` HTTP + SSE 協定，按實例簽發最小權限臨時 Token，支援 `settingsSchema` 自動表單、私有 KV、日誌檢視、崩潰退避與 Windows Job Object 程序清理。詳見 [`docs/automation-and-plugins.md`](docs/automation-and-plugins.md) 與範例 [`plugins/example-hello/`](plugins/example-hello/)。

#### 🖥️ 透明桌寵、一體化設定與統計
- **桌寵懸浮窗（`#/pet`）**：透明置頂、腳底錨點換圖不跳位、拖曳/戳一下回彈、滾輪縮放（`0.6x–1.8x`，預設 `Ctrl + 滾輪` 防誤觸）、**不透明度調整（`60%–100%`）**、**一鍵重設位置**（系統匣/右鍵/設定頁三入口）、迷你膠囊、鎖定、點擊穿透與精準 DIP 輸入區域同步。
- **一體化設定與統計（`#/settings`）**：精簡為 **專注節奏 / 聲音與防分心 / 外觀與桌寵 / 快捷鍵與進階** 4 大分區，支援無邊框自訂頂列、深淺色與系統即時同步、視覺化主題卡片選擇、預設值標註與恢復預設、底部 Snackbar 儲存回饋、獨立沉底的**維護與危險操作區**（恢復預設與覆蓋還原皆具二次確認）、**JSON 便攜備份與還原**（合併/覆蓋，≤ 32 MB 校驗）、今日目標環、7 天長條圖、**自然週複盤（週一~週日環比與全量小記）**、**近 90 天熱力圖**、標籤連動篩選、**日報/週報 Markdown 複製**與 **UTF-8 BOM CSV** 匯出。
- **零依賴合成提示音**（`internal/audio`）：純 Go 合成 `start` / `break` / `complete` 三段柔和 WAV，主題未自帶音效時自動回退。

---

## 資料與主題路徑

- **設定與紀錄目錄**：`%APPDATA%\Maidoro\`（Windows）· `~/Library/Application Support/Maidoro/`（macOS）· `~/.config/Maidoro/`（Linux）
  - `settings.json`：使用者設定（原子寫入）
  - `records.json`：歷史專注紀錄（原子寫入）
  - `window_state.json`：位置、縮放、鎖定、迷你與穿透狀態
  - `tasks.json`：今日待辦佇列（相容舊版備份）
  - `achievements.json`：已祝賀成就 ID 清單
  - `api_token`：本機控制 API 權杖（不進入 JSON 備份）
  - `plugin_data/`：外掛私有 KV 與設定（不進入 JSON 備份）
  - `plugins/`：使用者安裝的 Sidecar 外掛目錄（預設停用）
- **主題載入優先序（高優先序覆蓋同名低優先序）**：
  1. `%APPDATA%\Maidoro\themes\<theme-id>\`（使用者主題目錄，修改後自動防抖熱載入）
  2. `<maidoro.exe 同層目錄>\themes\<theme-id>\`
  3. 內嵌預設主題 `internal/assets/builtin_themes/`（`pink-maid` v0.3.18、`pink-casual` v0.4.8）

---

## 建置與執行

### 環境需求

- **Windows 10/11**：Microsoft Edge WebView2 Runtime（Windows 11 預設內建）
- **macOS 13+**（`arm64` / `amd64`）：系統內建 WKWebView。CI 產出的 `.dmg` 為 ad-hoc 簽章，首次開啟若遭 Gatekeeper 攔截可執行 `xattr -dr com.apple.quarantine /Applications/Maidoro.app`
- **Linux**（`amd64` / `arm64`，正式支援 X11 / XWayland）：需安裝 `libgtk-4-1`、`libwebkitgtk-6.0-4`、`gstreamer1.0-plugins-good`、`gstreamer1.0-plugins-bad`（專注守護、自動避讓與媒體聯動目前僅支援 Windows）
- **建置工具**：Go 1.27+、[Bun](https://bun.sh/)，以及選用 `ffmpeg`

### 跨平台建置

```bash
# 建置目前平台（預設以 ffmpeg 壓縮內嵌動畫；macOS 自動轉為 HEVC-Alpha .mov）
bun scripts/build.mjs

# 建置並透過 mygo build 打包（macOS .dmg / Linux .deb + .tar.gz）
bun scripts/build.mjs --package

# Windows 快捷入口（內部委派至 scripts/build.mjs）
pwsh -File scripts/build.ps1
```

### 執行測試與過渡審計

```powershell
# 執行 Go 單元測試
go test -v ./...

# 執行 ffmpeg 精準首尾幀對齊掃描 + 無頭 Edge CDP 透明截幀審計
# 產物輸出至 .tmp/transition-audit/report.json 與 asset-fix-list.md
node scripts/audit-transitions.mjs
```

### 前端獨立預覽（內建 Mock）

```powershell
cd frontend
bun install
bun run dev
```

瀏覽器開啟 `/#/pet` 或 `/#/settings` 即可在無原生殼環境下預覽互動。

---

## 主題包與 `transitions` 規範

在設定頁「外觀與桌寵」點擊 **「匯入 .zip」** 即可自動校驗並解壓主題包至 `%APPDATA%\Maidoro\themes\`（內建防 Zip Slip 路徑穿越校驗，上限 256 MiB）。相容根目錄 `theme.json`、`<theme-id>/theme.json` 以及 `themes/<theme-id>/theme.json` 三種常見壓縮包結構。

```text
my-theme/
├── theme.json        # 中繼資料、配色、錨點、motionMode、variants、transitions 與圖示對應
├── dialogues.json    # 選用擴充台詞（時段問候、bondLv2–5、distracted、wellness）
├── assets/           # 透明底 PNG / GIF / WebP / VP9-Alpha WebM
├── icons/            # 選用：自訂應用與系統匣圖示
└── sounds/           # 選用：start / break / complete (.wav/.mp3/.ogg)
```

任意狀態均可在 `theme.json` 中選用設定 `transitions`（精準檔名比對，缺失片段自動過濾且不回退 `.png`）：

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

- **10 個視覺狀態**：`idle`、`focus`、`focus-end`、`break`、`long-break`、`paused`、`celebrate`、`drag`、`poke`、`mini`，建議統一腳底中心錨點（如 `canvas.anchor: "50% 92%"`）。
- **雙動畫模式**：`"procedural"`（靜態 PNG + 程式化微動效，防雙重動畫）與 `"native"`（VP9-Alpha WebM/WebP 逐幀播放，失敗自動回退同名靜態 PNG）。
- **偶發小動作（`variants`）**：設定 `variantIntervalSec` 與帶權重的 `variants` 陣列，隨機插播非循環小動作。

---

## 已知限制

- **Windows SmartScreen 提示**：未進行程式碼簽章的本機建置 `maidoro.exe` 首次在他人電腦執行可能觸發 SmartScreen 攔截，點擊「其他資訊 → 仍要執行」即可。
- **全域快速鍵衝突**：若快速鍵已被系統或其他應用佔用，註冊失敗會記錄日誌且不影響其他功能，可在設定頁更換或清空。
- **WebView2 依賴**：精簡版 Windows 10 如未安裝 Evergreen WebView2 Runtime，請先從微軟官網安裝。
- **系統勿擾聯動（#8）**：Windows 10/11 未向第三方應用開放無需管理員權限的「專注助手 / 勿擾」自動開關介面，Maidoro 僅提供系統匣進度圖示；設定中的勿擾開關為停用說明態，需要時請在系統設定手動開啟。

---

## 🤝 贊助與支持

如果 Maidoro 讓你的專注時光更溫暖高效，歡迎支持專案的持續維護：

- **愛發電 (Afdian)**：<https://ifdian.net/a/shirolin>
- **Ko-fi**：<https://ko-fi.com/shirolin>
- **GitHub Star**：在 [Shirolin/maidoro](https://github.com/Shirolin/maidoro) 點亮右上角 ⭐ Star，幫助更多人發現它。

歡迎提交 Issue 或 Pull Request 參與貢獻！提交前請參閱 [CONTRIBUTING.md](CONTRIBUTING.md)。

---

## 參與貢獻、安全與授權

- **貢獻指南**：請參閱 [CONTRIBUTING.md](CONTRIBUTING.md)。
- **行為準則**：請參閱 [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md)。
- **安全政策**：隱私邊界與漏洞私密回報管道請參閱 [SECURITY.md](SECURITY.md)。
- **本機 API 與外掛文件**：請參閱 [docs/automation-and-plugins.md](docs/automation-and-plugins.md)。
- **變更紀錄**：請參閱 [CHANGELOG.md](CHANGELOG.md)。
- **第三方授權與生態邊界**：內嵌字體（Nunito，SIL OFL 1.1）、相依套件授權及第三方主題/外掛授權邊界詳見 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。
- **開源授權**：原始碼基於 **GNU General Public License v3.0 or later**（`GPL-3.0-or-later`，詳見 [LICENSE](LICENSE)）；內建原創角色美術資產（`pink-maid`、`pink-casual`）單獨採用 **CC BY-NC-SA 4.0** 授權（詳見 [LICENSE-ASSETS.md](LICENSE-ASSETS.md)）。

```text
Copyright (C) 2026 Shirolin

Maidoro is free software: you can redistribute it and/or modify it under
the terms of the GNU General Public License as published by the Free Software
Foundation, either version 3 of the License, or (at your option) any later version.
```

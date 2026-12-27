<div align="center">
  <img src="themes/pink-maid/icons/maidoro-icon-256.png" width="108" height="108" alt="Maidoro Icon" />

  <h1>Maidoro</h1>
  <p>
    <b>A gentle anime maid desktop companion Pomodoro timer for Windows, macOS, and Linux — transparent floating pet, seamless alpha transitions, 5-track ambient mixer, and zero-CGO native build</b>
  </p>

  <p>
    English | <a href="README.zh-CN.md">简体中文</a> | <a href="README.zh-TW.md">繁體中文</a> | <a href="README.ja.md">日本語</a> | <a href="README.ko.md">한국어</a>
  </p>

  <p>
    <a href="https://github.com/Shirolin/maidoro/releases/latest"><img src="https://img.shields.io/github/v/release/Shirolin/maidoro?color=success&label=Release" alt="Release" /></a>
    <a href="https://github.com/Shirolin/maidoro/actions/workflows/ci.yml"><img src="https://github.com/Shirolin/maidoro/actions/workflows/ci.yml/badge.svg" alt="CI" /></a>
    <img src="https://img.shields.io/badge/Platform-Windows_%7C_macOS_%7C_Linux-0078D6?logoColor=white" alt="Platform" />
    <img src="https://img.shields.io/badge/Go-1.27%2B_%C2%B7_Zero_CGO-00ADD8?logo=go&logoColor=white" alt="Go + MyGo" />
    <a href="LICENSE"><img src="https://img.shields.io/badge/License-GPL--3.0-blue.svg" alt="License" /></a>
  </p>

  <p>
    <code>Go + MyGo (Zero CGO)</code> · <code>React 19 + Vite 6</code> · <code>VP9 Alpha Transitions</code> · <code>100% Local</code> · <code>GPL-3.0-or-later</code>
  </p>
</div>

---

## Overview

**Maidoro** is a lightweight, 100% local desktop pet Pomodoro timer built for **Windows 10/11, macOS 13+, and Linux (X11 / XWayland)** with **Go**, **`github.com/egoist/mygo`**, **React + TypeScript**, and each OS's native webview (**WebView2 / WKWebView / WebKitGTK 6.0**).

No bundled Chromium, no MSVC/CGO toolchain, no account or cloud backend—just a single `dist/maidoro.exe` featuring a frameless transparent companion, click-through input-region syncing, seamless VP9-Alpha WebM state transition animations, a built-in Motion & Animation Inspector, gentle focus guard, and hot-reloadable `.zip` theme packs.

---

## Preview

| Focus Mode | Break Mode | Mini Capsule |
| :---: | :---: | :---: |
| ![Focus](docs/screenshots/focus.png) | ![Break](docs/screenshots/break.png) | ![Mini](docs/screenshots/mini.png) |

| Settings & Theme Picker | Motion & Animation Inspector | Stats, Heatmap & Records |
| :---: | :---: | :---: |
| ![Settings](docs/screenshots/settings.png) | ![Motion Inspector](docs/screenshots/motion.png) | ![Stats](docs/screenshots/stats.png) |

---

## Key Features (as of v0.9.0)

#### ✨ Focus Experience Upgrades (Issues #1–#10)
- **Extend Current Round & Flow Overtime (#1)**: `+5 min` in the last minute or while waiting at zero; extended time is merged into the same focus record. The "Flow overtime" switch in Focus Rhythm (default off) plays a soft cue at zero and switches to a `+MM:SS` count-up that settles into a break when you finish.
- **Lightweight Today's Task Queue (#2)**: A dedicated focusable `#/tasks` flyout with single-level tasks (title, estimated pomodoros, tag, reorder/delete/clear completed). The selected task increments on each completed round and feeds its title/tag into the record; stored in `tasks.json`, compatible with legacy backups.
- **Smart Auto-Hide / Silent (#3)**: Automatically hides the pet and mutes alert sounds for fullscreen apps or whitelisted meeting/recording processes, restoring on exit. Ships with 7 common meeting/recording processes and three default-on switches; auto-hide and manual hide stay independent, in-memory only, zero CGO.
- **Gentle Break Guidance (#4)**: Off / lightweight card / soft mask (default off) with 4-7-8 breathing (two rounds, 38s) and 20-20-20 eye-rest (20s). Never steals focus or locks the screen; always skippable or postponable by 2 minutes.
- **Local Achievement Badge Wall (#5)**: Six badges (First Encounter, Morning Companion, Night Watch, Flow Stealth, Seven-Day Promise, Tempered Steel) derived live from local records. Existing users get silent unlocks with no popup spam; theme packs can add bond-level / festival easter eggs via `variants` (`minBondLevel` / `festival`) and `hiddenDialogues`.
- **Focus Rhythm Analytics (#6)**: A "Focus Rhythm" stats card with 24-hour, 6-block, weekday distributions and a golden focus window summary, filterable by 30 days / 90 days / all and by tag, with no new dependencies.
- **Sound Experience Upgrade (#7)**: Pure Web Audio focus ticking (own volume, focus-only), a local custom looping ambient track (MP3/WAV/OGG/FLAC, ≤ 50 MiB, fading with focus and degrading gracefully if missing or undecodable), and an optional fade-in alert chime.
- **Tray Progress & Focus Assist (#8, partial)**: A 64×64 dynamic tray progress ring (5% throttled, light/dark taskbar aware) and localized tooltip are implemented. Windows exposes no official non-admin API to toggle Focus Assist / Do Not Disturb, so the Settings toggle is shown disabled with an explanation.
- **Focus Scene Profiles (#9)**: Three built-in templates (Deep Coding 50/10, Calm Reading 25/5, Flow Sprint stopwatch), plus create/edit/delete up to 16. One-click apply from Settings or the pet's context menu atomically sets duration, mode, tag, ambient mix, ticking, and focus guard; manual tweaks do not overwrite templates, and switching mid-session keeps the current round.
- **Local Markdown Daily Note Sync (#10)**: Under Advanced, pick a local folder and filename template (default `YYYY-MM-DD.md`, with `YYYY`/`MM`/`DD` placeholders). Syncs automatically after each completed round or manually via "Sync to note" in Stats; only the `<!-- maidoro:start -->…<!-- maidoro:end -->` block is replaced with an atomic write, preserving hand-written content.

#### ⏱️ Authoritative Go Pomodoro & Flow Stopwatch Engine
- Driven by monotonic clocks + wall-clock deadlines (`internal/timer`) with accurate sleep-resume catch-up (never cascades missed rounds).
- **Pause on lock / idle**: Pauses the current round when the screen locks, the PC sleeps, or idle time reaches the configured threshold (default on, 5 minutes). Idle pause rewinds to the last input; fullscreen, presentation, and meetings are not treated as away. Resume is manual.
- Supports **Classic Countdown** (`25/5`, `50/10`, `90/20` quick presets) and **Flow Stopwatch** (counts up from `00:00` and chains directly into a break on finish).
- Skipping ≥ 60s logs incomplete focus time without incrementing round count; reset writes nothing.

#### 🎬 Seamless VP9-Alpha State Transition Animations
- **5-state `enter`/`exit` hub transitions** in built-in **`pink-maid` v0.3.18** (`focus`, `focus-end`, `break`, `long-break`, `celebrate`) routed smoothly through the `idle` hub with no target queueing on rapid clicks.
- **Staggered no-dip dissolve + standby-slot pre-warming**: Eliminates Porter-Duff midpoint transparency flashes (`minCoreAlpha >= 0.999` verified on real composited frames) and reduces transition splice latency.
- **Instant hard interrupts**: `drag`, `poke`, and `paused` cut immediately with zero transition delay; returning from `drag`/`poke` resumes the active loop without replaying `enter`.
- **Automatic fallback**: Custom themes without transition clips fall back smoothly to a `180ms` crossfade + `240ms` squash animation with zero console or blank-frame errors.
- **Foot-anchored ground shadow**: `.pet-shadow` binds directly to `canvas.anchor` (default `50% 92%`) so the elliptical shadow hugs the character's shoes across scales.

#### 🔬 Built-in Motion & Animation Inspector
- Collapsible **`#/settings` → Hotkeys & Advanced → Theme Developer Tools** panel reusing the real `usePetTransition` + `PetMediaCrossfade` codepath:
  - Interactive stage with **checkerboard / white** backgrounds and toggles for **foot-anchor crosshair `(50%, 92%)`**, **live bounding box**, and **`idle` onion-skin overlay**.
  - **Dual modes**: state-switching (10 `visualState` buttons with `E`/`X` badges + 4 scripted scenarios) and single-clip inspector (all `loop`/`enter`/`exit` clips, `0.25x`/`0.5x`/`1x` speed, `±1 frame` step at 24fps, timeline scrubber).
  - **Preview-only tuning bar** (`blendMs` 0–200ms, `staggered` vs `linear` dissolve — never modifies `settings.json`).
  - **Automated diagnostics**: browser-side approximate alignment scan (labeled approximate), preview-stage model probe, **live transparent pet rehearsal probe** (`MotionDebugCommand` / `MotionDebugReport` with hidden/mini refusal & drag/poke abort), and JSON report copy.
  - **CLI audit tool**: `node scripts/audit-transitions.mjs` uses `ffmpeg` (`libvpx-vp9` RGBA) for exact first/last frame alignment fix lists plus headless Edge CDP transparent screencast verification.

#### 🎧 Ambient Mixer, Focus Tags & Gentle Focus Guard
- **Focus Tags & Notes**: Manage the reusable tag library in Settings, quick-switch tags from the pet's floating pill, and write optional focus notes in a native focusable flyout (`/#/note`, auto-archived on finish, hover read-only preview card on the pet capsule, inline editing in Stats), plus **manual record backfill** and **2-step inline delete**.
- **Zero-dependency 5-track Web Audio Ambient Mixer**: Procedural Rain, Fireplace, Forest Wind, Café Ambience, and Soft Pink Noise with 3 scene presets (collapsible 5-track fine-tuning under Sound & Focus Guard), auto fade-in on focus and fade-out on break/pause, hosted by the pet window.
- **Bond Lv.1–5, Streak & Time-of-Day Dialogues**: Derived from local history, unlocking morning/afternoon/evening/late-night greetings, bond-level lines, and gentle break wellness reminders (20-20-20 eye rest, water, stretch).
- **Gentle Focus Guard** (`internal/guard`): Zero-CGO Windows foreground window check (**off by default**, strictly in-memory, never persisted or uploaded). Includes grace/cooldown timers, "skip this round" exemption, and a live open-window picker.

#### 🔌 Automation, Media Sync & Sidecar Plugins
- **Local Control API & `maidoro-cli`**: Loopback-only (`127.0.0.1`) HTTP + SSE API with Host-header DNS-rebinding guard and Bearer Token auth (off by default), paired with a standalone console binary `maidoro-cli` (`status|start|pause|toggle|skip|reset|task`).
- **Outbound Webhooks**: Event-filtered HTTP callbacks with optional HMAC-SHA256 signing and exponential backoff retries; secrets are automatically stripped on JSON backup export.
- **System Media Sync (Windows SMTC, off by default)**: Controls your existing desktop media player via Windows SMTC—plays on focus start, pauses on break/pause, and resumes only the player Maidoro paused.
- **Sidecar Plugin Host (off by default)**: Discovers standalone sidecar plugins in `<exe dir>\plugins\` and `%APPDATA%\Maidoro\plugins\`, sharing the unified `127.0.0.1` HTTP + SSE API with per-plugin scoped ephemeral tokens, declarative `settingsSchema` forms, private KV store, log viewer, crash backoff, and Windows Job Object cleanup. See [`docs/automation-and-plugins.md`](docs/automation-and-plugins.md) and [`plugins/example-hello/`](plugins/example-hello/).

#### 🖥️ Frameless Pet, Unified Settings & Stats
- **Pet Window (`#/pet`)**: Transparent always-on-top overlay, foot-anchor switching, drag/poke physics, wheel scaling (`0.6x–1.8x` with `Ctrl + Wheel` default), **opacity slider (`60%–100%`)**, one-click **reset position** (tray, right-click menu, Settings), mini capsule mode, lock, click-through, and dynamic DIP input-region sync.
- **Settings & Stats Window (`#/settings`)**: Streamlined into 4 clear sections (*Focus Rhythm*, *Sound & Focus Guard*, *Appearance & Pet*, *Hotkeys & Advanced*) with custom frameless titlebar, light/dark/system sync, theme card picker, default value hints & reset actions, Snackbar feedback, isolated **Maintenance & Danger Zone** (2-step confirmation for full reset and overwrite restore), **portable JSON backup & restore** (merge/replace, ≤ 32 MB validation), daily goal ring, 7-day bar chart, **weekly WoW review** (Mon–Sun with full notes), **90-day heatmap**, tag-linked record filtering, **Markdown daily/weekly report copy**, and **UTF-8 BOM CSV** export.
- **Built-in Synthetic Sounds** (`internal/audio`): Pure Go synthesized `start` / `break` / `complete` WAV chimes used automatically when a theme omits custom sounds.

---

## Data & Theme Paths

- **User data**: `%APPDATA%\Maidoro\` (Windows) · `~/Library/Application Support/Maidoro/` (macOS) · `~/.config/Maidoro/` (Linux)
  - `settings.json` — Preferences (atomic writes)
  - `records.json` — Focus history (atomic writes)
  - `window_state.json` — Position, scale, lock, mini, and click-through state
  - `tasks.json` — Today's task queue (legacy backup compatible)
  - `achievements.json` — IDs of achievements already congratulated
  - `api_token` — Local Control API Bearer Token (excluded from JSON backups)
  - `plugin_data/` — Per-plugin private KV and settings (excluded from JSON backups)
  - `plugins/` — User-installed sidecar plugins (disabled by default)
- **Theme load priority** (higher overrides lower with matching ID):
  1. `%APPDATA%\Maidoro\themes\<theme-id>\` (user theme packs, hot-reloaded on file changes)
  2. `<maidoro.exe directory>\themes\<theme-id>\`
  3. Embedded built-in themes in `internal/assets/builtin_themes/` (`pink-maid` v0.3.18, `pink-casual` v0.4.8)

---

## Build & Run

### Prerequisites

- **Windows 10/11**: Microsoft Edge WebView2 Runtime (preinstalled on Windows 11)
- **macOS 13+** (`arm64` / `amd64`): System WKWebView (no extra runtime). CI `.dmg` artifacts use ad-hoc signing; on first launch remove the quarantine attribute if Gatekeeper blocks it:
  ```bash
  xattr -dr com.apple.quarantine /Applications/Maidoro.app
  ```
- **Linux** (`amd64` / `arm64`, X11 / XWayland): GTK 4.14+, WebKitGTK 6.0, and GStreamer VP9 alpha plugins:
  ```bash
  sudo apt-get install -y libgtk-4-1 libwebkitgtk-6.0-4 gstreamer1.0-plugins-good gstreamer1.0-plugins-bad
  ```
  *(Maidoro defaults to `GDK_BACKEND=x11` on Linux so global pet positioning and always-on-top work reliably under X11 and XWayland. Native Wayland without XWayland is not supported. Note: Focus Guard, Smart Auto-Hide, and System Media Sync are currently Windows-only.)*
- **Build tools**: Go 1.27+, [Bun](https://bun.sh/), and optional `ffmpeg` (for builtin WebM / macOS HEVC-Alpha compression)

### Cross-Platform Production Build

```bash
# Build for current OS/arch (compresses builtin media with ffmpeg; macOS encodes HEVC-Alpha .mov)
bun scripts/build.mjs

# Cross-compile for a specific target without ffmpeg compression
bun scripts/build.mjs --os linux --arch amd64 --webm-size 0
bun scripts/build.mjs --os darwin --arch arm64 --webm-size 0

# Build + package (.dmg on macOS, .deb + .tar.gz on Linux) via mygo build
bun scripts/build.mjs --package

# Windows convenience wrapper (delegates to scripts/build.mjs)
pwsh -File scripts/build.ps1

# Verify Linux build from Windows via WSL (Xvfb headless smoke check, or --gui for WSLg)
bun scripts/verify-linux-wsl.mjs
```

### Tests & Transition Audit

```powershell
# Run Go unit tests
go test -v ./...

# Run exact ffmpeg alignment scan + headless Edge CDP composited transition audit
# Outputs: .tmp/transition-audit/report.json and asset-fix-list.md
node scripts/audit-transitions.mjs
```

### Frontend Standalone Preview (with Built-in Mock)

```powershell
cd frontend
bun install
bun run dev
```

Open `/#/pet` or `/#/settings` in a browser to preview the UI without the native desktop shell.

---

## Theme Packs & `transitions` Schema

Click **Import `.zip`** in Settings → Appearance & Pet to validate and extract custom theme packs into `%APPDATA%\Maidoro\themes\` (protected against Zip Slip path traversal, 256 MiB cap). Supported zip layouts: root `theme.json`, `<theme-id>/theme.json`, or `themes/<theme-id>/theme.json`.

```text
my-theme/
├── theme.json        # Metadata, colors, anchor, motionMode, variants, transitions, icons
├── dialogues.json    # Optional dialogue pools (time-of-day, bondLv2–5, distracted, wellness)
├── assets/           # Transparent PNG / GIF / WebP / VP9-Alpha WebM
├── icons/            # Optional custom app & tray icons
└── sounds/           # Optional start / break / complete (.wav/.mp3/.ogg)
```

In `theme.json`, any state can optionally declare `transitions` (exact file match required; missing clips drop gracefully without falling back to `.png`):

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

- **10 visual states**: `idle`, `focus`, `focus-end`, `break`, `long-break`, `paused`, `celebrate`, `drag`, `poke`, `mini`. Keep a shared foot-center anchor (e.g. `canvas.anchor: "50% 92%"`) across clips.
- **Motion modes**: `"procedural"` (static PNG + CSS/rAF motion, avoiding double animation) or `"native"` (VP9-Alpha WebM/WebP playback with automatic fallback to static PNG on decode error).
- **Occasional variants**: Configure `variantIntervalSec` and weighted `variants` arrays to play spontaneous micro-actions.

---

## Known Limitations

- **Windows SmartScreen warning**: Unsigned local builds of `maidoro.exe` may trigger SmartScreen on another PC; choose **More info → Run anyway**.
- **Global hotkey conflicts**: If a configured hotkey is claimed by the OS or another app, registration failure is logged without affecting the rest of the app.
- **WebView2 Runtime**: Stripped-down Windows 10 installations without Evergreen WebView2 Runtime must install it from Microsoft first.
- **System Do Not Disturb integration (#8)**: Windows 10/11 does not provide an official non-admin API for third-party apps to toggle Focus Assist / Do Not Disturb. Maidoro provides only the tray progress icon; the DND toggle in Settings is disabled with an explanation—enable it manually in Windows Settings when needed.

---

## 🤝 Support & Sponsorship

If Maidoro makes your focus sessions a little warmer, consider supporting its ongoing maintenance:

- **Afdian (爱发电)**: <https://ifdian.net/a/shirolin>
- **Ko-fi**: <https://ko-fi.com/shirolin>
- **GitHub Star**: Star [Shirolin/maidoro](https://github.com/Shirolin/maidoro) in the top-right corner to help others discover the project.

Issues and Pull Requests are welcome! Please read [CONTRIBUTING.md](CONTRIBUTING.md) before submitting.

---

## Contributing, Security & License

- **Contributing**: See [CONTRIBUTING.md](CONTRIBUTING.md) for dev setup, coding rules, and PR checklist.
- **Code of Conduct**: See [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md).
- **Security**: See [SECURITY.md](SECURITY.md) for privacy boundaries and private vulnerability reporting.
- **Automation & Plugin Docs**: See [docs/automation-and-plugins.md](docs/automation-and-plugins.md).
- **Changelog**: See [CHANGELOG.md](CHANGELOG.md) for release notes.
- **Third-Party Notices**: See [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) for bundled font (Nunito, SIL OFL 1.1), dependency licenses, and theme/plugin license boundaries.
- **License**: Source code is released under **GNU General Public License v3.0 or later** (`GPL-3.0-or-later`, see [LICENSE](LICENSE)). Built-in original character assets (`pink-maid`, `pink-casual`) are licensed separately under **CC BY-NC-SA 4.0** (see [LICENSE-ASSETS.md](LICENSE-ASSETS.md)).

```text
Copyright (C) 2026 Shirolin

Maidoro is free software: you can redistribute it and/or modify it under
the terms of the GNU General Public License as published by the Free Software
Foundation, either version 3 of the License, or (at your option) any later version.
```

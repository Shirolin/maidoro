<div align="center">
  <img src="themes/pink-maid/icons/maidoro-icon-256.png" width="108" height="108" alt="Maidoro Icon" />

  <h1>Maidoro</h1>
  <p>
    <b>A gentle anime maid desktop companion Pomodoro timer for Windows — transparent floating pet, seamless VP9-Alpha transitions, 5-track ambient mixer, and zero-CGO single-file build</b>
  </p>

  <p>
    English | <a href="README.zh-CN.md">简体中文</a> | <a href="README.zh-TW.md">繁體中文</a> | <a href="README.ja.md">日本語</a> | <a href="README.ko.md">한국어</a>
  </p>

  <p>
    <a href="https://github.com/Shirolin/maidoro/releases/latest"><img src="https://img.shields.io/github/v/release/Shirolin/maidoro?color=success&label=Release" alt="Release" /></a>
    <a href="https://github.com/Shirolin/maidoro/actions/workflows/ci.yml"><img src="https://github.com/Shirolin/maidoro/actions/workflows/ci.yml/badge.svg" alt="CI" /></a>
    <img src="https://img.shields.io/badge/Platform-Windows_10%2F11-0078D6?logo=windows&logoColor=white" alt="Platform" />
    <img src="https://img.shields.io/badge/Go-1.27%2B_%C2%B7_Zero_CGO-00ADD8?logo=go&logoColor=white" alt="Go + MyGo" />
    <a href="LICENSE"><img src="https://img.shields.io/badge/License-GPL--3.0-blue.svg" alt="License" /></a>
  </p>

  <p>
    <code>Go + MyGo (Zero CGO)</code> · <code>React 19 + Vite 6</code> · <code>VP9 Alpha Transitions</code> · <code>100% Local</code> · <code>GPL-3.0-or-later</code>
  </p>
</div>

---

## Overview

**Maidoro** is a lightweight, 100% local desktop pet Pomodoro timer built for Windows 10/11 with **Go**, **`github.com/egoist/mygo`**, **React + TypeScript**, and the system **WebView2** runtime.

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
- **5-state `enter`/`exit` hub transitions** in built-in **`pink-maid` v0.3.17** (`focus`, `focus-end`, `break`, `long-break`, `celebrate`) routed smoothly through the `idle` hub with no target queueing on rapid clicks.
- **Staggered no-dip dissolve + standby-slot pre-warming**: Eliminates Porter-Duff midpoint transparency flashes (`minCoreAlpha >= 0.999` verified on real composited frames) and reduces transition splice latency.
- **Instant hard interrupts**: `drag`, `poke`, and `paused` cut immediately with zero transition delay; returning from `drag`/`poke` resumes the active loop without replaying `enter`.
- **Automatic fallback**: Themes without transition clips—such as built-in **`pink-casual` v0.3.3**—fall back smoothly to a `180ms` crossfade + `240ms` squash animation with zero console or blank-frame errors.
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

#### 🖥️ Frameless Pet, Unified Settings & Stats
- **Pet Window (`#/pet`)**: Transparent always-on-top overlay, foot-anchor switching, drag/poke physics, wheel scaling (`0.6x–1.8x` with `Ctrl + Wheel` default), **opacity slider (`60%–100%`)**, one-click **reset position** (tray, right-click menu, Settings), mini capsule mode, lock, click-through, and dynamic DIP input-region sync.
- **Settings & Stats Window (`#/settings`)**: Streamlined into 4 clear sections (*Focus Rhythm*, *Sound & Focus Guard*, *Appearance & Pet*, *Hotkeys & Advanced*) with custom frameless titlebar, light/dark/system sync, theme card picker, default value hints & reset actions, Snackbar feedback, isolated **Maintenance & Danger Zone** (2-step confirmation for full reset and overwrite restore), **portable JSON backup & restore** (merge/replace, ≤ 32 MB validation), daily goal ring, 7-day bar chart, **weekly WoW review** (Mon–Sun with full notes), **90-day heatmap**, tag-linked record filtering, **Markdown daily/weekly report copy**, and **UTF-8 BOM CSV** export.
- **Built-in Synthetic Sounds** (`internal/audio`): Pure Go synthesized `start` / `break` / `complete` WAV chimes used automatically when a theme omits custom sounds.

---

## Data & Theme Paths

- **User data**: `%APPDATA%\Maidoro\`
  - `settings.json` — Preferences (atomic writes)
  - `records.json` — Focus history (atomic writes)
  - `window_state.json` — Position, scale, lock, mini, and click-through state
  - `tasks.json` — Today's task queue (legacy backup compatible)
  - `achievements.json` — IDs of achievements already congratulated
- **Theme load priority** (higher overrides lower with matching ID):
  1. `%APPDATA%\Maidoro\themes\<theme-id>\` (user theme packs, hot-reloaded on file changes)
  2. `<maidoro.exe directory>\themes\<theme-id>\`
  3. Embedded built-in themes in `internal/assets/builtin_themes/` (`pink-maid` v0.3.17, `pink-casual` v0.3.3)

---

## Build & Run

### Prerequisites

- Windows 10/11 (with Microsoft Edge WebView2 Runtime — preinstalled on Windows 11)
- Go 1.27+
- [Bun](https://bun.sh/) (for building `frontend/`)
- PowerShell 7 (`pwsh`)
- *Optional (for CLI transition audit)*: Microsoft Edge + `ffmpeg` in `PATH`

### Single-file Production Build

```powershell
pwsh -File scripts/build.ps1
```

Builds `frontend/dist/`, runs `go test ./...`, and compiles the GUI binary to `dist/maidoro.exe`.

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
- **Security**: See [SECURITY.md](SECURITY.md) for privacy boundaries and private vulnerability reporting.
- **Changelog**: See [CHANGELOG.md](CHANGELOG.md) for release notes.
- **License**: Released under **GNU General Public License v3.0 or later** (`GPL-3.0-or-later`). See [LICENSE](LICENSE) for full terms.

```text
Copyright (C) 2026 Shirolin

Maidoro is free software: you can redistribute it and/or modify it under
the terms of the GNU General Public License as published by the Free Software
Foundation, either version 3 of the License, or (at your option) any later version.
```

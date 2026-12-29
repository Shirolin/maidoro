import React, { Suspense, lazy, useCallback, useEffect, useId, useMemo, useRef, useState } from "react";
import {
  AddManualRecord,
  ApplyFocusProfile,
  DeleteFocusProfile,
  DeleteRecord,
  ExportBackupJSON,
  ExportCSV,
  GetDailyMarkdown,
  GetFocusRhythm,
  GetWeeklyReport,
  ImportBackupJSON,
  ImportThemeZip,
  SelectCustomAmbientAudio,
  SelectNoteSyncDir,
  TestWebhook,
  GetLocalAPIStatus,
  GetMediaState,
  TestMediaToggle,
  ListPlugins,
  SetPluginEnabled,
  RestartPlugin,
  ReadPluginLog,
  GetPluginSettings,
  SetPluginSettings,
  OpenPluginsDir,
  RegenerateLocalAPIToken,
  ListOpenWindows,
  SyncDailyNote,
  OpenThemesDir,
  PreviewBreakGuide,
  ResetPetPosition,
  SaveFocusProfile,
  SetScale,
  SettingsClose,
  SettingsMinimize,
  SettingsToggleMaximize,
  SimulateAutoHide,
  ToggleMockUserHidden,
  UpdateRecordNote,
  UpdateSettings,
  isMyGoRuntime,
  onSettingsNavigate,
} from "../bridge";
import { AccessibleField } from "../components/AccessibleField";
import { OctopusMark } from "../components/OctopusMark";
import { navCurrentAriaProps, toggleButtonAriaProps } from "../components/AriaWidgets";
import { usePrefersReducedMotion } from "../utils/usePrefersReducedMotion";
import { useRovingTabindex } from "../utils/useRovingTabindex";
import type {
  Achievement,
  AmbientSettings,
  AmbientTrackId,
  AppearanceMode,
  AppStatePayload,
  AutoHideSettings,
  AutoPauseSettings,
  BreakGuideKind,
  BreakGuideMode,
  BreakGuideSettings,
  FocusGuardSettings,
  FocusProfile,
  FocusRhythm,
  FocusRhythmRange,
  LanguageMode,
  NoteSyncSettings,
  AutomationSettings,
  LocalAPIStatus,
  MediaState,
  MediaSyncSettings,
  PluginInfo,
  OpenWindowInfo,
  Settings,
  WebhookTarget,
  SettingsPatch,
  WeeklyReport,
} from "../types";
import { useI18n, type Messages } from "../i18n";
import {
  AMBIENT_TRACK_META,
  DEFAULT_AMBIENT_SETTINGS,
  ambientMixer,
  type CustomTrackStatus,
} from "../utils/ambient";
import {
  clamp,
  formatDateTimeShort,
  formatMinutesCompact,
} from "../utils/format";
import { copyTextToClipboard } from "../utils/clipboard";
import { playThemeSound } from "../utils/sound";
const MotionDebugPanel = lazy(() =>
  import("../components/MotionDebugPanel").then((m) => ({ default: m.MotionDebugPanel })),
);
import { buildAssetUrl, isVideoMedia } from "../utils/theme";
import "../styles/settings.css";

interface SettingsPageProps {
  state: AppStatePayload;
}

type ActiveTab = "settings" | "stats";
type SettingsSection = "general" | "focus" | "sound" | "guard" | "data";
type SettingsCardId =
  | "general"
  | "rhythm"
  | "breakGuide"
  | "focusManage"
  | "sound"
  | "ambient"
  | "media"
  | "guard"
  | "autoHide"
  | "hotkeys"
  | "noteSync"
  | "backup"
  | "devIntegrations"
  | "danger";
type HotkeyField = "hotkeyToggle" | "hotkeyVisibility" | "hotkeyClickThrough";

interface SearchCardMeta {
  section: SettingsSection;
  labelKeys: Array<keyof Messages>;
  aliases: string[];
}

const SETTINGS_SEARCH_META: Record<SettingsCardId, SearchCardMeta> = {
  general: {
    section: "general",
    labelKeys: [
      "settings.appearance.title",
      "settings.appearance.languageName",
      "settings.appearance.themeModeName",
      "settings.backup.openAtLoginName",
      "settings.appearance.petSizeName",
      "settings.appearance.petOpacityName",
      "settings.appearance.themePacksName",
      "settings.danger.resetPosName",
    ],
    aliases: [
      "语言", "中文", "english", "language", "外观", "深色", "浅色", "暗黑", "夜间", "dark", "light", "theme",
      "开机", "自启", "启动", "startup", "login", "桌宠", "大小", "缩放", "scale", "透明度", "opacity",
      "主题", "皮肤", "zip", "位置", "召回", "position",
    ],
  },
  rhythm: {
    section: "focus",
    labelKeys: [
      "settings.rhythm.title",
      "settings.rhythm.focusLabel",
      "settings.rhythm.shortBreakLabel",
      "settings.rhythm.longBreakLabel",
      "settings.rhythm.dailyGoalLabel",
      "settings.rhythm.autoBreakName",
      "settings.rhythm.autoFocusName",
      "settings.rhythm.overtimeName",
      "settings.rhythm.autoPauseName",
    ],
    aliases: [
      "番茄", "时长", "分钟", "休息", "目标", "goal", "pomodoro", "自动", "超时", "续跑", "overtime",
      "锁屏", "空闲", "离开", "暂停", "idle", "lock", "pause",
    ],
  },
  breakGuide: {
    section: "focus",
    labelKeys: [
      "settings.breakGuide.title",
      "settings.breakGuide.kindBreathing",
      "settings.breakGuide.kindEyeRest",
    ],
    aliases: ["休息引导", "呼吸", "4-7-8", "护眼", "远眺", "20-20-20", "eye", "breathing", "break"],
  },
  focusManage: {
    section: "focus",
    labelKeys: ["settings.profiles.title", "settings.tags.title"],
    aliases: ["场景", "预设", "模板", "profile", "标签", "分类", "tag"],
  },
  sound: {
    section: "sound",
    labelKeys: [
      "settings.sound.title",
      "settings.sound.enableName",
      "settings.sound.volumeName",
      "settings.sound.fadeInName",
    ],
    aliases: ["声音", "提示音", "铃声", "闹钟", "静音", "音量", "淡入", "柔和", "sound", "chime", "alarm", "mute", "volume"],
  },
  ambient: {
    section: "sound",
    labelKeys: [
      "settings.ambient.title",
      "settings.ambient.followFocusName",
      "settings.ambient.masterName",
      "settings.ambient.tickingName",
      "settings.ambient.customTrackName",
    ],
    aliases: ["白噪音", "环境音", "雨声", "壁炉", "风声", "咖啡馆", "粉红噪", "滴答", "本地音频", "mp3", "wav", "ambient", "noise", "ticking"],
  },
  media: {
    section: "sound",
    labelKeys: ["settings.media.title", "settings.media.enabledName"],
    aliases: ["媒体", "音乐", "播放器", "spotify", "网易云", "暂停", "播放", "media", "music", "smtc"],
  },
  guard: {
    section: "guard",
    labelKeys: [
      "settings.guard.title",
      "settings.guard.enableName",
      "settings.guard.procsLabel",
      "settings.guard.keywordsLabel",
      "settings.guard.soundAlertName",
    ],
    aliases: ["防分心", "摸鱼", "守护", "微信", "steam", "bilibili", "youtube", "进程", "关键词", "guard", "distract"],
  },
  autoHide: {
    section: "guard",
    labelKeys: [
      "settings.autoHide.title",
      "settings.autoHide.hidePetName",
      "settings.autoHide.muteName",
      "settings.autoHide.procsLabel",
    ],
    aliases: ["避让", "全屏", "会议", "录制", "腾讯会议", "zoom", "obs", "teams", "隐藏", "静音", "fullscreen", "meeting", "autohide"],
  },
  hotkeys: {
    section: "data",
    labelKeys: [
      "settings.hotkeys.title",
      "settings.hotkeys.toggleName",
      "settings.hotkeys.visibilityName",
      "settings.hotkeys.clickThroughName",
    ],
    aliases: ["快捷键", "热键", "穿透", "点击穿透", "hotkey", "shortcut", "click-through"],
  },
  noteSync: {
    section: "data",
    labelKeys: [
      "settings.noteSync.title",
      "settings.noteSync.enabledName",
      "settings.noteSync.dirName",
      "settings.noteSync.templateName",
    ],
    aliases: ["笔记", "同步", "日报", "markdown", "obsidian", "logseq", "note", "daily"],
  },
  backup: {
    section: "data",
    labelKeys: [
      "settings.backup.title",
      "settings.backup.exportName",
      "settings.backup.mergeName",
    ],
    aliases: ["备份", "导出", "导入", "恢复", "迁移", "json", "backup", "export", "import"],
  },
  devIntegrations: {
    section: "data",
    labelKeys: [
      "settings.webhook.title",
      "settings.localApi.title",
      "settings.plugin.title",
      "settings.devTool.title",
    ],
    aliases: [
      "webhook", "zapier", "home assistant", "api", "cli", "raycast", "端口", "令牌", "token", "port",
      "插件", "plugin", "开发者", "调试", "动作", "motion", "debug",
    ],
  },
  danger: {
    section: "data",
    labelKeys: [
      "settings.danger.title",
      "settings.danger.resetAllName",
      "settings.danger.replaceBackupName",
    ],
    aliases: ["危险", "重置", "恢复默认", "覆盖", "清空", "reset", "danger", "overwrite"],
  },
};

function formatMediaAppName(appId?: string): string {
  const raw = (appId ?? "").trim();
  if (!raw) return "";
  const bang = raw.lastIndexOf("!");
  const tail = bang >= 0 && bang + 1 < raw.length ? raw.slice(bang + 1) : raw;
  const slash = Math.max(tail.lastIndexOf("\\"), tail.lastIndexOf("/"));
  const base = slash >= 0 ? tail.slice(slash + 1) : tail;
  return base.replace(/\.exe$/i, "");
}

function parseSettingsTargetFromHash(): string {
  if (typeof window === "undefined") return "";
  const hash = window.location.hash || "";
  const qIdx = hash.indexOf("?");
  if (qIdx < 0) return "";
  try {
    return (new URLSearchParams(hash.slice(qIdx + 1)).get("target") || "").trim();
  } catch {
    return "";
  }
}

const DAILY_GOAL_PRESETS = [60, 100, 150, 240];

const DEFAULT_HOTKEYS: Record<HotkeyField, string> = {
  hotkeyToggle: "Ctrl+Alt+P",
  hotkeyVisibility: "Ctrl+Alt+H",
  hotkeyClickThrough: "Ctrl+Alt+T",
};

const DEFAULT_BREAK_GUIDE: BreakGuideSettings = {
  mode: "off",
  kind: "breathing",
};

const DEFAULT_RHYTHM = {
  focusMinutes: 25,
  shortBreakMinutes: 5,
  longBreakMinutes: 15,
  roundsBeforeLongBreak: 4,
  dailyGoalMinutes: 100,
};

interface RhythmPreset {
  id: string;
  labelKey: keyof Messages;
  subKey: keyof Messages;
  focusMinutes: number;
  shortBreakMinutes: number;
  longBreakMinutes: number;
}

const DEFAULT_FOCUS_GUARD: FocusGuardSettings = {
  enabled: false,
  soundAlert: false,
  graceSeconds: 10,
  cooldownSeconds: 90,
  processes: ["steam.exe", "weixin.exe", "wechat.exe", "qq.exe"],
  titleKeywords: ["哔哩哔哩", "bilibili", "抖音", "youtube"],
};

const QUICK_GUARD_PROCESSES: Array<{ label?: string; labelKey?: keyof Messages; value: string }> = [
  { label: "Steam", value: "steam.exe" },
  { labelKey: "settings.guard.quickProc.wechat", value: "weixin.exe" },
  { labelKey: "settings.guard.quickProc.wechatLegacy", value: "wechat.exe" },
  { label: "QQ", value: "qq.exe" },
  { labelKey: "settings.guard.quickProc.cloudmusic", value: "cloudmusic.exe" },
];

const DEFAULT_AUTO_PAUSE: AutoPauseSettings = {
  pauseOnLock: true,
  pauseOnIdle: true,
  idlePauseMinutes: 5,
};

const DEFAULT_AUTO_HIDE: AutoHideSettings = {
  hidePet: true,
  muteSound: true,
  detectFullscreen: true,
  whitelistProcesses: [
    "wemeetapp.exe",
    "zoom.exe",
    "ms-teams.exe",
    "teams.exe",
    "obs64.exe",
    "dingtalk.exe",
    "feishu.exe",
  ],
};

const QUICK_AUTO_HIDE_PROCESSES: Array<{ labelKey: keyof Messages; value: string }> = [
  { labelKey: "settings.autoHide.quickProc.wemeet", value: "wemeetapp.exe" },
  { labelKey: "settings.autoHide.quickProc.zoom", value: "zoom.exe" },
  { labelKey: "settings.autoHide.quickProc.teams", value: "ms-teams.exe" },
  { labelKey: "settings.autoHide.quickProc.obs", value: "obs64.exe" },
  { labelKey: "settings.autoHide.quickProc.dingtalk", value: "dingtalk.exe" },
  { labelKey: "settings.autoHide.quickProc.feishu", value: "feishu.exe" },
];

const QUICK_GUARD_KEYWORDS_BY_LOCALE: Record<string, string[]> = {
  en: ["YouTube", "Reddit", "X", "Twitch", "TikTok", "Instagram"],
  "zh-CN": ["哔哩哔哩", "抖音", "YouTube", "微博", "知乎", "小红书"],
  "zh-TW": ["YouTube", "巴哈姆特", "PTT", "Dcard", "Instagram", "Threads"],
  ja: ["YouTube", "X", "ニコニコ", "Twitch", "TikTok", "Instagram"],
  ko: ["YouTube", "치지직", "인스타그램", "X", "네이버 웹툰", "TikTok"],
};

const BUILTIN_PROFILE_DEFAULT_NAMES: Record<string, keyof Messages> = {
  "builtin-coding": "settings.profiles.builtin.coding",
  "builtin-reading": "settings.profiles.builtin.reading",
  "builtin-flow": "settings.profiles.builtin.flow",
};

const BUILTIN_PROFILE_STORED_NAMES: Record<string, string> = {
  "builtin-coding": "深度编码",
  "builtin-reading": "静心阅读",
  "builtin-flow": "心流冲刺",
};

const PROFILE_TRACK_IDS: AmbientTrackId[] = ["rain", "fireplace", "wind", "cafe", "pink"];

function emptyProfileTracks(): Record<AmbientTrackId, number> {
  return { rain: 0, fireplace: 0, wind: 0, cafe: 0, pink: 0 };
}

function cloneProfileTracks(src?: Partial<Record<string, number>> | null): Record<AmbientTrackId, number> {
  const tracks = emptyProfileTracks();
  for (const id of PROFILE_TRACK_IDS) {
    const v = src?.[id];
    tracks[id] = typeof v === "number" && Number.isFinite(v) ? clamp(v, 0, 1) : 0;
  }
  return tracks;
}

function blankFocusProfile(): FocusProfile {
  return {
    id: "",
    name: "",
    timerMode: "countdown",
    focusMinutes: 25,
    shortBreakMinutes: 5,
    longBreakMinutes: 15,
    roundsBeforeLongBreak: 4,
    tag: "",
    ambient: { enabled: false, tracks: emptyProfileTracks(), tickingEnabled: false },
    focusGuardEnabled: false,
  };
}

function profileFromSettings(settings: Settings, id = "", name = ""): FocusProfile {
  return {
    id,
    name,
    timerMode: settings.timerMode === "stopwatch" ? "stopwatch" : "countdown",
    focusMinutes: settings.focusMinutes,
    shortBreakMinutes: settings.shortBreakMinutes,
    longBreakMinutes: settings.longBreakMinutes,
    roundsBeforeLongBreak: settings.roundsBeforeLongBreak,
    tag: settings.activeTag ?? "",
    ambient: {
      enabled: Boolean(settings.ambient?.enabled),
      tracks: cloneProfileTracks(settings.ambient?.tracks),
      tickingEnabled: Boolean(settings.ambient?.tickingEnabled),
    },
    focusGuardEnabled: Boolean(settings.focusGuard?.enabled),
  };
}

function profileMatchesSettings(profile: FocusProfile, settings: Settings): boolean {
  const tracks = settings.ambient?.tracks ?? {};
  for (const id of PROFILE_TRACK_IDS) {
    if (Math.abs((profile.ambient.tracks[id] ?? 0) - (tracks[id] ?? 0)) > 0.005) {
      return false;
    }
  }
  return (
    profile.timerMode === settings.timerMode &&
    profile.focusMinutes === settings.focusMinutes &&
    profile.shortBreakMinutes === settings.shortBreakMinutes &&
    profile.longBreakMinutes === settings.longBreakMinutes &&
    profile.roundsBeforeLongBreak === settings.roundsBeforeLongBreak &&
    (profile.tag ?? "") === (settings.activeTag ?? "") &&
    Boolean(profile.ambient.enabled) === Boolean(settings.ambient?.enabled) &&
    Boolean(profile.ambient.tickingEnabled) === Boolean(settings.ambient?.tickingEnabled) &&
    Boolean(profile.focusGuardEnabled) === Boolean(settings.focusGuard?.enabled)
  );
}

const AMBIENT_TRACK_I18N: Record<AmbientTrackId, { labelKey: keyof Messages; descKey: keyof Messages }> = {
  rain: { labelKey: "ambient.track.rain.label", descKey: "ambient.track.rain.desc" },
  fireplace: { labelKey: "ambient.track.fireplace.label", descKey: "ambient.track.fireplace.desc" },
  wind: { labelKey: "ambient.track.wind.label", descKey: "ambient.track.wind.desc" },
  cafe: { labelKey: "ambient.track.cafe.label", descKey: "ambient.track.cafe.desc" },
  pink: { labelKey: "ambient.track.pink.label", descKey: "ambient.track.pink.desc" },
};

const ACHIEVEMENT_COPY: Record<string, { title: keyof Messages; desc: keyof Messages }> = {
  first_focus: {
    title: "stats.achievements.first_focus.title",
    desc: "stats.achievements.first_focus.desc",
  },
  morning_reader: {
    title: "stats.achievements.morning_reader.title",
    desc: "stats.achievements.morning_reader.desc",
  },
  night_owl: {
    title: "stats.achievements.night_owl.title",
    desc: "stats.achievements.night_owl.desc",
  },
  deep_flow: {
    title: "stats.achievements.deep_flow.title",
    desc: "stats.achievements.deep_flow.desc",
  },
  streak_7: {
    title: "stats.achievements.streak_7.title",
    desc: "stats.achievements.streak_7.desc",
  },
  century_focus: {
    title: "stats.achievements.century_focus.title",
    desc: "stats.achievements.century_focus.desc",
  },
};

function AchievementBadgeIcon({ id }: { id: string }) {
  const common = {
    width: 22,
    height: 22,
    viewBox: "0 0 24 24",
    fill: "none",
    stroke: "currentColor",
    strokeWidth: 1.55,
    strokeLinecap: "round" as const,
    strokeLinejoin: "round" as const,
    "aria-hidden": true as const,
  };
  switch (id) {
    case "morning_reader":
      return (
        <svg {...common}>
          <circle cx="12" cy="12" r="3.5" />
          <path d="M12 3.5v2.2M12 18.3v2.2M3.5 12h2.2M18.3 12h2.2M6.2 6.2l1.6 1.6M16.2 16.2l1.6 1.6M17.8 6.2l-1.6 1.6M7.8 16.2l-1.6 1.6" />
        </svg>
      );
    case "night_owl":
      return (
        <svg {...common}>
          <path d="M15.5 4.8A7.4 7.4 0 1 0 19.2 16 5.8 5.8 0 0 1 15.5 4.8z" />
        </svg>
      );
    case "deep_flow":
      return (
        <svg {...common}>
          <path d="M4 9.5c1.8 0 1.8 2 3.6 2s1.8-2 3.6-2 1.8 2 3.6 2 1.8-2 3.6-2" />
          <path d="M4 14.5c1.8 0 1.8 2 3.6 2s1.8-2 3.6-2 1.8 2 3.6 2 1.8-2 3.6-2" />
        </svg>
      );
    case "streak_7":
      return (
        <svg {...common}>
          <rect x="4" y="5.5" width="16" height="14" rx="2.2" />
          <path d="M8 3.8v3.2M16 3.8v3.2M4 9.5h16" />
          <path d="M8.2 14.2h2.2M13.6 14.2h2.2" />
        </svg>
      );
    case "century_focus":
      return (
        <svg {...common}>
          <path d="M7 8.2 12 5.5 17 8.2v5.2c0 3.3-2.2 5.3-5 6.3-2.8-1-5-3-5-6.3z" />
        </svg>
      );
    default:
      return (
        <svg {...common}>
          <path d="M12 4.5 13.7 9h4.8l-3.9 3 1.5 4.8L12 14.4 7.9 16.8 9.4 12 5.5 9h4.8z" />
        </svg>
      );
  }
}

const LANGUAGE_OPTIONS: Array<{ value: LanguageMode; labelKey: keyof Messages }> = [
  { value: "system", labelKey: "lang.system" },
  { value: "en", labelKey: "lang.en" },
  { value: "zh-CN", labelKey: "lang.zh-CN" },
  { value: "zh-TW", labelKey: "lang.zh-TW" },
  { value: "ja", labelKey: "lang.ja" },
  { value: "ko", labelKey: "lang.ko" },
];

type RhythmWeekdayMode = "total" | "avg";

const RHYTHM_RANGE_OPTIONS: Array<{ value: FocusRhythmRange; labelKey: keyof Messages }> = [
  { value: "30d", labelKey: "stats.rhythm.range30d" },
  { value: "90d", labelKey: "stats.rhythm.range90d" },
  { value: "all", labelKey: "stats.rhythm.rangeAll" },
];

const RHYTHM_SLOT_I18N: Record<string, keyof Messages> = {
  earlyMorning: "stats.rhythm.slot.earlyMorning",
  morning: "stats.rhythm.slot.morning",
  afternoon: "stats.rhythm.slot.afternoon",
  evening: "stats.rhythm.slot.evening",
  night: "stats.rhythm.slot.night",
  lateNight: "stats.rhythm.slot.lateNight",
};

function padHourLabel(hour: number): string {
  return String(((hour % 24) + 24) % 24).padStart(2, "0");
}

function slotClockRange(startHour: number, endHour: number): { start: string; end: string } {
  const endInclusive = (endHour + 23) % 24;
  return {
    start: `${padHourLabel(startHour)}:00`,
    end: `${padHourLabel(endInclusive)}:59`,
  };
}

const RHYTHM_PRESETS: RhythmPreset[] = [
  {
    id: "classic",
    labelKey: "settings.rhythm.presetClassic",
    subKey: "settings.rhythm.presetClassicSub",
    focusMinutes: 25,
    shortBreakMinutes: 5,
    longBreakMinutes: 15,
  },
  {
    id: "deep",
    labelKey: "settings.rhythm.presetDeep",
    subKey: "settings.rhythm.presetDeepSub",
    focusMinutes: 50,
    shortBreakMinutes: 10,
    longBreakMinutes: 20,
  },
  {
    id: "flow",
    labelKey: "settings.rhythm.presetFlow",
    subKey: "settings.rhythm.presetFlowSub",
    focusMinutes: 90,
    shortBreakMinutes: 20,
    longBreakMinutes: 30,
  },
];

function formatKeyCombo(e: KeyboardEvent): string | null {
  const ignoreOnlyModifiers = new Set(["Control", "Shift", "Alt", "Meta"]);
  if (ignoreOnlyModifiers.has(e.key)) return null;

  const parts: string[] = [];
  if (e.ctrlKey) parts.push("Ctrl");
  if (e.altKey) parts.push("Alt");
  if (e.shiftKey) parts.push("Shift");
  if (e.metaKey) parts.push("Meta");

  let mainKey = e.key;
  if (mainKey === " ") {
    mainKey = "Space";
  } else if (mainKey.length === 1) {
    mainKey = mainKey.toUpperCase();
  } else if (mainKey.startsWith("Arrow")) {
    mainKey = mainKey.slice(5);
  }

  parts.push(mainKey);
  return parts.join("+");
}

function Switch({
  checked,
  onChange,
  label,
  disabled = false,
}: {
  checked: boolean;
  onChange: (next: boolean) => void;
  label: string;
  disabled?: boolean;
}) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={label}
      disabled={disabled}
      className={`switch-btn${checked ? " is-on" : ""}${disabled ? " is-disabled" : ""}`}
      onClick={() => {
        if (!disabled) onChange(!checked);
      }}
    >
      <span className="switch-thumb" />
    </button>
  );
}

function NumberStepper({
  label,
  unit,
  value,
  min,
  max,
  step = 1,
  onChange,
}: {
  label: string;
  unit: string;
  value: number;
  min: number;
  max: number;
  step?: number;
  onChange: (next: number) => void;
}) {
  const { t } = useI18n();
  const inputId = useId();
  const unitId = `${inputId}-unit`;
  const commit = (raw: number) => {
    if (Number.isNaN(raw)) return;
    const clamped = clamp(Math.round(raw), min, max);
    if (clamped !== value) onChange(clamped);
  };

  return (
    <div className="duration-item">
      <div>
        <label htmlFor={inputId} className="duration-label">
          {label}
        </label>
        <div id={unitId} className="duration-unit">
          {unit}
        </div>
      </div>
      <div className="stepper">
        <button
          type="button"
          className="stepper-btn"
          aria-label={t("settings.stepperDecrease", { label })}
          onClick={() => commit(value - step)}
        >
          -
        </button>
        <input
          id={inputId}
          type="number"
          className="stepper-input tabular-nums"
          aria-describedby={unitId}
          min={min}
          max={max}
          value={value}
          onChange={(e) => commit(Number(e.target.value))}
        />
        <button
          type="button"
          className="stepper-btn"
          aria-label={t("settings.stepperIncrease", { label })}
          onClick={() => commit(value + step)}
        >
          +
        </button>
      </div>
    </div>
  );
}

export const SettingsPage: React.FC<SettingsPageProps> = ({ state }) => {
  const { locale, t, formatDuration, formatWeekday, formatMonthShort, phaseLabel, bondTitle } =
    useI18n();
  const { settings, windowState, themes, activeTheme, stats, themeVersion } = state;

  const [tab, setTab] = useState<ActiveTab>("settings");
  const [section, setSection] = useState<SettingsSection>("general");
  const [searchQuery, setSearchQuery] = useState("");
  const searchInputRef = useRef<HTMLInputElement | null>(null);
  const tagsSectionRef = useRef<HTMLDivElement | null>(null);
  const profilesSectionRef = useRef<HTMLDivElement | null>(null);
  const [showFocusManage, setShowFocusManage] = useState(false);
  const [showDevIntegrations, setShowDevIntegrations] = useState(false);
  const [confirmDeleteWebhookId, setConfirmDeleteWebhookId] = useState<string | null>(null);
  const confirmDeleteWebhookTimerRef = useRef<number | null>(null);
  const [confirmRegenToken, setConfirmRegenToken] = useState(false);
  const confirmRegenTokenTimerRef = useRef<number | null>(null);
  const [pluginSettingsDirty, setPluginSettingsDirty] = useState(false);
  const [hoveredHeatDay, setHoveredHeatDay] = useState<{
    date: string;
    focusSeconds: number;
    completedRounds: number;
  } | null>(null);
  const [focusedHeatDate, setFocusedHeatDate] = useState<string | null>(null);
  const heatmapCellRefs = useRef<Map<string, HTMLButtonElement>>(new Map());
  const prefersReducedMotion = usePrefersReducedMotion();
  const [recordingField, setRecordingField] = useState<HotkeyField | null>(null);
  const [newTagInput, setNewTagInput] = useState("");
  const [editingNoteId, setEditingNoteId] = useState<string | null>(null);
  const [editingNoteDraft, setEditingNoteDraft] = useState("");
  const [showManualForm, setShowManualForm] = useState(false);
  const [manualEndedAt, setManualEndedAt] = useState("");
  const [manualMinutes, setManualMinutes] = useState("25");
  const [manualMode, setManualMode] = useState<"countdown" | "stopwatch">("countdown");
  const [manualTag, setManualTag] = useState("");
  const [manualNote, setManualNote] = useState("");
  const [savingManual, setSavingManual] = useState(false);
  const [confirmDeleteId, setConfirmDeleteId] = useState<string | null>(null);
  const confirmDeleteTimerRef = useRef<number | null>(null);
  const [backupBusy, setBackupBusy] = useState(false);
  const [webhookNameDraft, setWebhookNameDraft] = useState("");
  const [webhookUrlDraft, setWebhookUrlDraft] = useState("");
  const [webhookSecretDraft, setWebhookSecretDraft] = useState("");
  const [localApiStatus, setLocalApiStatus] = useState<LocalAPIStatus | null>(null);
  const [localPortDraft, setLocalPortDraft] = useState("38421");
  const [mediaState, setMediaState] = useState<MediaState | null>(null);
  const [plugins, setPlugins] = useState<PluginInfo[]>([]);
  const [pluginLog, setPluginLog] = useState("");
  const [editingPluginId, setEditingPluginId] = useState<string | null>(null);
  const [pluginSettingsDraft, setPluginSettingsDraft] = useState<Record<string, unknown>>({});
  const [recordTagFilter, setRecordTagFilter] = useState<string>("__all__");
  const [weekOffset, setWeekOffset] = useState<number>(0);
  const [weeklyReport, setWeeklyReport] = useState<WeeklyReport | null>(null);
  const [rhythmRange, setRhythmRange] = useState<FocusRhythmRange>("30d");
  const [rhythmTag, setRhythmTag] = useState("");
  const [rhythmWeekdayMode, setRhythmWeekdayMode] = useState<RhythmWeekdayMode>("total");
  const [focusRhythm, setFocusRhythm] = useState<FocusRhythm | null>(null);
  const [hoveredRhythmHour, setHoveredRhythmHour] = useState<number | null>(null);
  const [showAllWeeklyNotes, setShowAllWeeklyNotes] = useState(false);
  const [newProcInput, setNewProcInput] = useState("");
  const [newKwInput, setNewKwInput] = useState("");
  const [openWindows, setOpenWindows] = useState<OpenWindowInfo[]>([]);
  const [windowFilter, setWindowFilter] = useState("");
  const [loadingWindows, setLoadingWindows] = useState(false);
  const [showWindowPicker, setShowWindowPicker] = useState(false);
  const [newAutoHideProcInput, setNewAutoHideProcInput] = useState("");
  const [autoHideOpenWindows, setAutoHideOpenWindows] = useState<OpenWindowInfo[]>([]);
  const [autoHideWindowFilter, setAutoHideWindowFilter] = useState("");
  const [loadingAutoHideWindows, setLoadingAutoHideWindows] = useState(false);
  const [showAutoHideWindowPicker, setShowAutoHideWindowPicker] = useState(false);
  const [showAmbientTracks, setShowAmbientTracks] = useState(false);
  const [customTrackStatus, setCustomTrackStatus] = useState<CustomTrackStatus>("idle");
  const customAudioInputRef = useRef<HTMLInputElement | null>(null);
  const customPreviewUrlRef = useRef("");
  const [showMotionDebug, setShowMotionDebug] = useState(false);
  const [confirmReplaceBackup, setConfirmReplaceBackup] = useState(false);
  const [confirmResetAll, setConfirmResetAll] = useState(false);
  const [noteDirDraft, setNoteDirDraft] = useState(settings.noteSync?.dir ?? "");
  const [noteTemplateDraft, setNoteTemplateDraft] = useState(
    settings.noteSync?.filenameTemplate || "YYYY-MM-DD.md",
  );
  const [syncingNote, setSyncingNote] = useState(false);
  const [editingProfile, setEditingProfile] = useState<FocusProfile | null>(null);
  const [confirmDeleteProfileId, setConfirmDeleteProfileId] = useState<string | null>(null);
  const confirmDeleteProfileTimerRef = useRef<number | null>(null);
  const [profileBusy, setProfileBusy] = useState(false);
  const [saveStatus, setSaveStatus] = useState<"idle" | "saving" | "saved" | "error">("idle");
  const saveStatusTimerRef = useRef<number | null>(null);
  const [exporting, setExporting] = useState(false);
  const [importingTheme, setImportingTheme] = useState(false);
  const [systemDark, setSystemDark] = useState<boolean>(
    () => window.matchMedia("(prefers-color-scheme: dark)").matches,
  );
  const [toast, setToast] = useState<{ text: string; isError?: boolean } | null>(null);
  const toastTimerRef = useRef<number | null>(null);

  useEffect(() => {
    const mql = window.matchMedia("(prefers-color-scheme: dark)");
    const onChange = (e: MediaQueryListEvent) => setSystemDark(e.matches);
    setSystemDark(mql.matches);
    mql.addEventListener("change", onChange);
    return () => mql.removeEventListener("change", onChange);
  }, []);

  const showToast = useCallback((text: string, isError = false) => {
    setToast({ text, isError });
    if (toastTimerRef.current !== null) {
      window.clearTimeout(toastTimerRef.current);
    }
    toastTimerRef.current = window.setTimeout(() => {
      setToast(null);
    }, 3600);
  }, []);

  useEffect(() => {
    return () => {
      if (toastTimerRef.current !== null) {
        window.clearTimeout(toastTimerRef.current);
      }
      if (saveStatusTimerRef.current !== null) {
        window.clearTimeout(saveStatusTimerRef.current);
      }
      if (confirmDeleteTimerRef.current !== null) {
        window.clearTimeout(confirmDeleteTimerRef.current);
      }
      if (confirmDeleteProfileTimerRef.current !== null) {
        window.clearTimeout(confirmDeleteProfileTimerRef.current);
      }
      if (confirmDeleteWebhookTimerRef.current !== null) {
        window.clearTimeout(confirmDeleteWebhookTimerRef.current);
      }
      if (confirmRegenTokenTimerRef.current !== null) {
        window.clearTimeout(confirmRegenTokenTimerRef.current);
      }
    };
  }, []);

  const navigateToTarget = useCallback((target: string) => {
    const clean = target.trim().toLowerCase();
    if (!clean) return;
    setTab("settings");
    setSearchQuery("");
    if (clean === "tags" || clean === "profiles") {
      setSection("focus");
      setShowFocusManage(true);
      window.setTimeout(() => {
        const el = clean === "tags" ? tagsSectionRef.current : profilesSectionRef.current;
        el?.scrollIntoView({ behavior: "smooth", block: "nearest" });
      }, 60);
    } else if (clean === "general" || clean === "focus" || clean === "sound" || clean === "guard" || clean === "data") {
      setSection(clean);
    }
  }, []);

  useEffect(() => {
    const initial = parseSettingsTargetFromHash();
    if (initial) {
      navigateToTarget(initial);
    }
    const onHash = () => {
      const next = parseSettingsTargetFromHash();
      if (next) navigateToTarget(next);
    };
    window.addEventListener("hashchange", onHash);
    const unsub = onSettingsNavigate(navigateToTarget);
    return () => {
      window.removeEventListener("hashchange", onHash);
      unsub();
    };
  }, [navigateToTarget]);

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "f" && tab === "settings") {
        e.preventDefault();
        searchInputRef.current?.focus();
        searchInputRef.current?.select();
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [tab]);

  const isTimerActive = state.timer.state !== "idle";

  const patchSettings = useCallback(
    (patch: SettingsPatch) => {
      if (saveStatusTimerRef.current !== null) {
        window.clearTimeout(saveStatusTimerRef.current);
        saveStatusTimerRef.current = null;
      }
      setSaveStatus("saving");
      void UpdateSettings(patch)
        .then(() => {
          setSaveStatus("saved");
          saveStatusTimerRef.current = window.setTimeout(() => {
            saveStatusTimerRef.current = null;
            setSaveStatus("idle");
          }, 2200);
        })
        .catch((err) => {
          setSaveStatus("error");
          saveStatusTimerRef.current = window.setTimeout(() => {
            saveStatusTimerRef.current = null;
            setSaveStatus("idle");
          }, 3600);
          showToast(t("toast.saveFailed", { err: err instanceof Error ? err.message : String(err) }), true);
        });
    },
    [showToast, t],
  );

  const noteSync: NoteSyncSettings = settings.noteSync ?? {
    enabled: false,
    dir: "",
    filenameTemplate: "YYYY-MM-DD.md",
  };

  useEffect(() => {
    setNoteDirDraft(noteSync.dir ?? "");
  }, [noteSync.dir]);

  useEffect(() => {
    setNoteTemplateDraft(noteSync.filenameTemplate || "YYYY-MM-DD.md");
  }, [noteSync.filenameTemplate]);

  const patchNoteSync = useCallback(
    (partial: Partial<NoteSyncSettings>) => {
      patchSettings({
        noteSync: {
          enabled: partial.enabled ?? noteSync.enabled,
          dir: partial.dir ?? noteDirDraft.trim(),
          filenameTemplate: partial.filenameTemplate ?? noteTemplateDraft.trim(),
        },
      });
    },
    [noteSync.enabled, noteDirDraft, noteTemplateDraft, patchSettings],
  );

  const automation: AutomationSettings = settings.automation ?? {
    webhooks: [],
    localApi: { enabled: false, port: 38421 },
  };
  const mediaSync: MediaSyncSettings = settings.mediaSync ?? {
    enabled: false,
    playOnFocus: true,
    pauseOnBreak: true,
    pauseOnTimerStop: true,
    resumeAfterBreak: true,
  };

  const patchAutomation = useCallback(
    (next: AutomationSettings) => {
      patchSettings({ automation: next });
    },
    [patchSettings],
  );

  const noteDirDraftRef = useRef(noteDirDraft);
  noteDirDraftRef.current = noteDirDraft;
  const noteTemplateDraftRef = useRef(noteTemplateDraft);
  noteTemplateDraftRef.current = noteTemplateDraft;

  useEffect(() => {
    const trimmed = noteDirDraft.trim();
    if (trimmed === (noteSync.dir ?? "")) return;
    const timer = window.setTimeout(() => {
      patchNoteSync({ dir: trimmed });
    }, 450);
    return () => window.clearTimeout(timer);
  }, [noteDirDraft, noteSync.dir, patchNoteSync]);

  useEffect(() => {
    const trimmed = noteTemplateDraft.trim();
    if (trimmed === (noteSync.filenameTemplate || "YYYY-MM-DD.md")) return;
    const timer = window.setTimeout(() => {
      patchNoteSync({ filenameTemplate: trimmed });
    }, 450);
    return () => window.clearTimeout(timer);
  }, [noteTemplateDraft, noteSync.filenameTemplate, patchNoteSync]);

  useEffect(() => {
    setLocalPortDraft(String(automation.localApi.port || 38421));
  }, [automation.localApi.port]);

  useEffect(() => {
    if (!automation.localApi.enabled) return;
    const port = Number(localPortDraft);
    if (!Number.isInteger(port) || port < 1024 || port > 65535) return;
    if (port === (automation.localApi.port || 38421)) return;
    const timer = window.setTimeout(() => {
      patchAutomation({
        ...automation,
        localApi: { ...automation.localApi, port },
      });
    }, 450);
    return () => window.clearTimeout(timer);
  }, [localPortDraft, automation, patchAutomation]);

  useEffect(() => {
    if (section !== "sound" && !searchQuery.trim()) return;
    void GetMediaState()
      .then(setMediaState)
      .catch(() => setMediaState(null));
  }, [section, searchQuery, mediaSync.enabled]);

  useEffect(() => {
    if (section !== "data" && !searchQuery.trim()) return;
    void GetLocalAPIStatus()
      .then(setLocalApiStatus)
      .catch(() => setLocalApiStatus(null));
    void ListPlugins()
      .then((list) => setPlugins(Array.isArray(list) ? list : []))
      .catch(() => setPlugins([]));
  }, [section, searchQuery, automation.localApi.enabled, automation.localApi.port]);

  const tags = settings.tags ?? [];
  const breakGuide: BreakGuideSettings = settings.breakGuide ?? DEFAULT_BREAK_GUIDE;
  // Keep the latest guide choice in a ref so rapid consecutive clicks can't overwrite each other
  // with the stale settings snapshot from the previous render.
  const breakGuideRef = useRef<BreakGuideSettings>(breakGuide);
  useEffect(() => {
    breakGuideRef.current = breakGuide;
  }, [breakGuide]);
  const patchBreakGuide = useCallback(
    (partial: Partial<BreakGuideSettings>) => {
      const next = { ...breakGuideRef.current, ...partial };
      breakGuideRef.current = next;
      patchSettings({ breakGuide: next });
    },
    [patchSettings],
  );
  const activeTag = settings.activeTag ?? "";
  const isStopwatchMode = settings.timerMode === "stopwatch";
  const appearance: AppearanceMode = settings.appearance ?? "system";
  const effectiveDark =
    appearance === "dark"
      ? true
      : appearance === "light"
        ? false
        : isMyGoRuntime() && typeof state.effectiveDark === "boolean"
          ? state.effectiveDark
          : systemDark;

  const ambient: AmbientSettings = useMemo(
    () => ({
      ...DEFAULT_AMBIENT_SETTINGS,
      ...(settings.ambient ?? {}),
      tracks: {
        ...DEFAULT_AMBIENT_SETTINGS.tracks,
        ...(settings.ambient?.tracks ?? {}),
      },
    }),
    [settings.ambient],
  );

  // In browser standalone preview (without PetPage mounted), preview ambient audio directly.
  // In MyGo desktop runtime, PetPage is the single persistent audio host to avoid double playback.
  useEffect(() => {
    if (isMyGoRuntime()) return;
    ambientMixer.sync(ambient, ambient.enabled, {
      isFocusing: state.timer.state === "focus",
    });
  }, [ambient, state.timer.state]);

  useEffect(() => {
    return ambientMixer.onCustomTrackStatus(setCustomTrackStatus);
  }, []);

  useEffect(() => {
    if (isMyGoRuntime()) return;
    return () => ambientMixer.stop();
  }, []);

  const patchAmbient = useCallback(
    (partial: Partial<AmbientSettings>) => {
      patchSettings({
        ambient: {
          ...ambient,
          ...partial,
          tracks: partial.tracks ? { ...ambient.tracks, ...partial.tracks } : { ...ambient.tracks },
        },
      });
    },
    [ambient, patchSettings],
  );

  const handleTrackVolumeChange = useCallback(
    (trackId: AmbientTrackId, value: number) => {
      const clamped = clamp(Number(value.toFixed(2)), 0, 1);
      patchAmbient({
        tracks: {
          ...ambient.tracks,
          [trackId]: clamped,
        },
      });
    },
    [ambient.tracks, patchAmbient],
  );

  const handleToggleTrackQuick = useCallback(
    (trackId: AmbientTrackId) => {
      const cur = ambient.tracks[trackId] ?? 0;
      handleTrackVolumeChange(trackId, cur > 0.01 ? 0 : 0.6);
    },
    [ambient.tracks, handleTrackVolumeChange],
  );

  const revokeCustomPreview = useCallback(() => {
    if (customPreviewUrlRef.current.startsWith("blob:")) {
      try {
        URL.revokeObjectURL(customPreviewUrlRef.current);
      } catch {
        // ignore
      }
    }
    customPreviewUrlRef.current = "";
    ambientMixer.setCustomTrackPreviewUrl("");
  }, []);

  const handleClearCustomTrack = useCallback(() => {
    revokeCustomPreview();
    patchAmbient({ customTrackPath: "", customTrackName: "" });
    showToast(t("toast.customAudioCleared"));
  }, [patchAmbient, revokeCustomPreview, showToast, t]);

  const handlePickCustomTrack = useCallback(async () => {
    if (!isMyGoRuntime()) {
      customAudioInputRef.current?.click();
      return;
    }
    try {
      const res = await SelectCustomAmbientAudio();
      if (res?.canceled) return;
      if (!res?.ok) {
        showToast(res?.message || t("toast.customAudioFailed"), true);
        return;
      }
      showToast(t("toast.customAudioSelected", { name: res.name || "" }));
    } catch (err) {
      showToast(
        t("toast.customAudioFailedErr", { err: err instanceof Error ? err.message : String(err) }),
        true,
      );
    }
  }, [showToast, t]);

  const handleMockCustomFile = useCallback(
    (e: React.ChangeEvent<HTMLInputElement>) => {
      const file = e.target.files?.[0];
      e.target.value = "";
      if (!file) return;
      const ext = file.name.slice(file.name.lastIndexOf(".")).toLowerCase();
      if (![".mp3", ".wav", ".ogg", ".flac"].includes(ext)) {
        showToast(t("toast.customAudioInvalid"), true);
        return;
      }
      if (file.size > 50 * 1024 * 1024) {
        showToast(t("toast.customAudioTooLarge"), true);
        return;
      }
      revokeCustomPreview();
      const url = URL.createObjectURL(file);
      customPreviewUrlRef.current = url;
      ambientMixer.setCustomTrackPreviewUrl(url);
      patchAmbient({
        customTrackPath: url,
        customTrackName: file.name,
        customTrackVolume: (ambient.customTrackVolume ?? 0) > 0.005 ? ambient.customTrackVolume : 0.6,
      });
      showToast(t("toast.customAudioSelected", { name: file.name }));
    },
    [ambient.customTrackVolume, patchAmbient, revokeCustomPreview, showToast, t],
  );

  const focusGuard: FocusGuardSettings = useMemo(
    () => ({
      ...DEFAULT_FOCUS_GUARD,
      ...(settings.focusGuard ?? {}),
      processes: settings.focusGuard?.processes ?? DEFAULT_FOCUS_GUARD.processes,
      titleKeywords: settings.focusGuard?.titleKeywords ?? DEFAULT_FOCUS_GUARD.titleKeywords,
    }),
    [settings.focusGuard],
  );

  const patchFocusGuard = useCallback(
    (partial: Partial<FocusGuardSettings>) => {
      patchSettings({
        focusGuard: {
          ...focusGuard,
          ...partial,
          processes: partial.processes ?? focusGuard.processes,
          titleKeywords: partial.titleKeywords ?? focusGuard.titleKeywords,
        },
      });
    },
    [focusGuard, patchSettings],
  );

  const handleAddGuardProcess = useCallback(
    (raw: string) => {
      const val = raw.trim().toLowerCase().slice(0, 64);
      if (!val) return;
      if (focusGuard.processes.some((p) => p.toLowerCase() === val)) {
        showToast(t("toast.guardProcExists", { val }));
        return;
      }
      if (focusGuard.processes.length >= 32) {
        showToast(t("toast.guardProcLimit"), true);
        return;
      }
      patchFocusGuard({ processes: [...focusGuard.processes, val] });
      setNewProcInput("");
    },
    [focusGuard.processes, patchFocusGuard, showToast, t],
  );

  const handleRemoveGuardProcess = useCallback(
    (proc: string) => {
      patchFocusGuard({ processes: focusGuard.processes.filter((p) => p !== proc) });
    },
    [focusGuard.processes, patchFocusGuard],
  );

  const handleAddGuardKeyword = useCallback(
    (raw: string) => {
      const val = raw.trim().slice(0, 32);
      if (!val) return;
      if (focusGuard.titleKeywords.some((k) => k.toLowerCase() === val.toLowerCase())) {
        showToast(t("toast.guardKwExists", { val }));
        return;
      }
      if (focusGuard.titleKeywords.length >= 32) {
        showToast(t("toast.guardKwLimit"), true);
        return;
      }
      patchFocusGuard({ titleKeywords: [...focusGuard.titleKeywords, val] });
      setNewKwInput("");
    },
    [focusGuard.titleKeywords, patchFocusGuard, showToast, t],
  );

  const handleRemoveGuardKeyword = useCallback(
    (kw: string) => {
      patchFocusGuard({ titleKeywords: focusGuard.titleKeywords.filter((k) => k !== kw) });
    },
    [focusGuard.titleKeywords, patchFocusGuard],
  );

  const autoHide: AutoHideSettings = useMemo(
    () => ({
      ...DEFAULT_AUTO_HIDE,
      ...(settings.autoHide ?? {}),
      whitelistProcesses: settings.autoHide?.whitelistProcesses ?? DEFAULT_AUTO_HIDE.whitelistProcesses,
    }),
    [settings.autoHide],
  );

  const autoPause: AutoPauseSettings = useMemo(
    () => ({
      ...DEFAULT_AUTO_PAUSE,
      ...(settings.autoPause ?? {}),
    }),
    [settings.autoPause],
  );

  const patchAutoPause = useCallback(
    (partial: Partial<AutoPauseSettings>) => {
      patchSettings({
        autoPause: {
          ...autoPause,
          ...partial,
        },
      });
    },
    [autoPause, patchSettings],
  );

  const patchAutoHide = useCallback(
    (partial: Partial<AutoHideSettings>) => {
      patchSettings({
        autoHide: {
          ...autoHide,
          ...partial,
          detectFullscreen: true,
          whitelistProcesses: partial.whitelistProcesses ?? autoHide.whitelistProcesses,
        },
      });
    },
    [autoHide, patchSettings],
  );

  const handleAddAutoHideProcess = useCallback(
    (raw: string) => {
      const val = raw.trim().toLowerCase().slice(0, 64);
      if (!val) return;
      if (autoHide.whitelistProcesses.some((p) => p.toLowerCase() === val)) {
        showToast(t("toast.autoHideProcExists", { val }));
        return;
      }
      if (autoHide.whitelistProcesses.length >= 32) {
        showToast(t("toast.autoHideProcLimit"), true);
        return;
      }
      patchAutoHide({ whitelistProcesses: [...autoHide.whitelistProcesses, val] });
      setNewAutoHideProcInput("");
    },
    [autoHide.whitelistProcesses, patchAutoHide, showToast, t],
  );

  const handleRemoveAutoHideProcess = useCallback(
    (proc: string) => {
      patchAutoHide({ whitelistProcesses: autoHide.whitelistProcesses.filter((p) => p !== proc) });
    },
    [autoHide.whitelistProcesses, patchAutoHide],
  );

  const handleRefreshAutoHideWindows = useCallback(async () => {
    if (loadingAutoHideWindows) return;
    setLoadingAutoHideWindows(true);
    setShowAutoHideWindowPicker(true);
    try {
      const list = await ListOpenWindows();
      setAutoHideOpenWindows(list ?? []);
    } catch (err) {
      showToast(
        t("toast.readWindowsFailed", { err: err instanceof Error ? err.message : String(err) }),
        true,
      );
    } finally {
      setLoadingAutoHideWindows(false);
    }
  }, [loadingAutoHideWindows, showToast, t]);

  const handleRefreshOpenWindows = useCallback(async () => {
    if (loadingWindows) return;
    setLoadingWindows(true);
    setShowWindowPicker(true);
    try {
      const list = await ListOpenWindows();
      setOpenWindows(list ?? []);
    } catch (err) {
      showToast(
        t("toast.readWindowsFailed", { err: err instanceof Error ? err.message : String(err) }),
        true,
      );
    } finally {
      setLoadingWindows(false);
    }
  }, [loadingWindows, showToast, t]);

  const handleApplyPreset = useCallback(
    (preset: RhythmPreset) => {
      patchSettings({
        timerMode: "countdown",
        focusMinutes: preset.focusMinutes,
        shortBreakMinutes: preset.shortBreakMinutes,
        longBreakMinutes: preset.longBreakMinutes,
      });
      const label = t(preset.labelKey);
      showToast(
        isTimerActive ? t("toast.presetAppliedNext", { label }) : t("toast.presetApplied", { label }),
      );
    },
    [isTimerActive, patchSettings, showToast, t],
  );

  const handleResetRhythmDefaults = useCallback(() => {
    patchSettings({
      timerMode: "countdown",
      ...DEFAULT_RHYTHM,
    });
    showToast(isTimerActive ? t("toast.rhythmResetNext") : t("toast.rhythmReset"));
  }, [isTimerActive, patchSettings, showToast, t]);

  const handleResetHotkeysDefaults = useCallback(() => {
    setRecordingField(null);
    patchSettings({ ...DEFAULT_HOTKEYS });
    showToast(t("toast.hotkeysReset"));
  }, [patchSettings, showToast, t]);

  const handleResetSoundDefaults = useCallback(() => {
    revokeCustomPreview();
    patchSettings({
      soundEnabled: true,
      soundVolume: 0.7,
      soundFadeIn: false,
      soundFadeInSec: 2.0,
      ambient: {
        ...DEFAULT_AMBIENT_SETTINGS,
        tracks: { ...DEFAULT_AMBIENT_SETTINGS.tracks },
      },
      mediaSync: {
        enabled: false,
        playOnFocus: true,
        pauseOnBreak: true,
        pauseOnTimerStop: true,
        resumeAfterBreak: true,
      },
    });
    showToast(t("toast.soundReset"));
  }, [patchSettings, revokeCustomPreview, showToast, t]);

  const handleResetGuardDefaults = useCallback(() => {
    patchSettings({
      focusGuard: {
        ...DEFAULT_FOCUS_GUARD,
        processes: [...DEFAULT_FOCUS_GUARD.processes],
        titleKeywords: [...DEFAULT_FOCUS_GUARD.titleKeywords],
      },
      autoHide: {
        ...DEFAULT_AUTO_HIDE,
        whitelistProcesses: [...DEFAULT_AUTO_HIDE.whitelistProcesses],
      },
    });
    showToast(t("toast.guardReset"));
  }, [patchSettings, showToast, t]);

  const handleAddTag = useCallback(() => {
    const cleaned = newTagInput.trim().slice(0, 20);
    if (!cleaned) return;
    if (tags.includes(cleaned)) {
      showToast(t("toast.tagExists", { tag: cleaned }));
      setNewTagInput("");
      return;
    }
    if (tags.length >= 16) {
      showToast(t("toast.tagLimit"), true);
      return;
    }
    patchSettings({
      tags: [...tags, cleaned],
    });
    setNewTagInput("");
  }, [newTagInput, tags, patchSettings, showToast, t]);

  const handleRemoveTag = useCallback(
    (tag: string) => {
      const nextTags = tags.filter((item) => item !== tag);
      const patch: SettingsPatch = { tags: nextTags };
      if (activeTag === tag) {
        patch.activeTag = "";
      }
      patchSettings(patch);
    },
    [tags, activeTag, patchSettings],
  );

  const profiles = settings.profiles ?? [];
  const activeProfileId = settings.activeProfileId ?? "";
  const activeProfile = profiles.find((p) => p.id === activeProfileId) ?? null;
  const activeProfileCustomized = Boolean(
    activeProfile && !profileMatchesSettings(activeProfile, settings),
  );

  const profileDisplayName = useCallback(
    (profile: FocusProfile) => {
      const key = BUILTIN_PROFILE_DEFAULT_NAMES[profile.id];
      if (key && profile.name === BUILTIN_PROFILE_STORED_NAMES[profile.id]) {
        return t(key);
      }
      return profile.name;
    },
    [t],
  );

  const handleApplyProfile = useCallback(
    async (profile: FocusProfile, reapply = false) => {
      if (profileBusy) return;
      setProfileBusy(true);
      try {
        await ApplyFocusProfile(profile.id);
        const name = profileDisplayName(profile);
        showToast(
          isTimerActive
            ? t("toast.profileAppliedNext", { name })
            : t("toast.profileApplied", { name }),
        );
        if (reapply) {
          setEditingProfile(null);
        }
      } catch (err) {
        showToast(t("toast.saveFailed", { err: err instanceof Error ? err.message : String(err) }), true);
      } finally {
        setProfileBusy(false);
      }
    },
    [isTimerActive, profileBusy, profileDisplayName, showToast, t],
  );

  const handleSaveProfile = useCallback(async () => {
    if (!editingProfile || profileBusy) return;
    const name = editingProfile.name.trim();
    if (!name) {
      showToast(t("toast.profileNameRequired"), true);
      return;
    }
    if (!editingProfile.id && profiles.length >= 16) {
      showToast(t("toast.profileLimit"), true);
      return;
    }
    setProfileBusy(true);
    try {
      const saved = await SaveFocusProfile({ ...editingProfile, name });
      showToast(t("toast.profileSaved", { name: profileDisplayName(saved) }));
      setEditingProfile(null);
    } catch (err) {
      const msg = err instanceof Error ? err.message : String(err);
      if (msg.includes("profile name is required")) {
        showToast(t("toast.profileNameRequired"), true);
      } else if (msg.includes("16")) {
        showToast(t("toast.profileLimit"), true);
      } else {
        showToast(t("toast.saveFailed", { err: msg }), true);
      }
    } finally {
      setProfileBusy(false);
    }
  }, [editingProfile, profileBusy, profileDisplayName, profiles.length, showToast, t]);

  const handleDeleteProfile = useCallback(
    async (profile: FocusProfile) => {
      if (confirmDeleteProfileId !== profile.id) {
        setConfirmDeleteProfileId(profile.id);
        if (confirmDeleteProfileTimerRef.current !== null) {
          window.clearTimeout(confirmDeleteProfileTimerRef.current);
        }
        confirmDeleteProfileTimerRef.current = window.setTimeout(() => {
          setConfirmDeleteProfileId(null);
        }, 2800);
        return;
      }
      if (confirmDeleteProfileTimerRef.current !== null) {
        window.clearTimeout(confirmDeleteProfileTimerRef.current);
        confirmDeleteProfileTimerRef.current = null;
      }
      setConfirmDeleteProfileId(null);
      setProfileBusy(true);
      try {
        await DeleteFocusProfile(profile.id);
        showToast(t("toast.profileDeleted", { name: profileDisplayName(profile) }));
        if (editingProfile?.id === profile.id) {
          setEditingProfile(null);
        }
      } catch (err) {
        showToast(t("toast.saveFailed", { err: err instanceof Error ? err.message : String(err) }), true);
      } finally {
        setProfileBusy(false);
      }
    },
    [confirmDeleteProfileId, editingProfile?.id, profileDisplayName, showToast, t],
  );

  // Hotkey recording listener
  useEffect(() => {
    if (!recordingField) return;

    const handleKeyDown = (e: KeyboardEvent) => {
      e.preventDefault();
      e.stopPropagation();

      if (e.key === "Escape") {
        setRecordingField(null);
        return;
      }

      if (e.key === "Backspace" || e.key === "Delete") {
        patchSettings({ [recordingField]: "" } as SettingsPatch);
        setRecordingField(null);
        showToast(t("toast.hotkeyCleared"));
        return;
      }

      const combo = formatKeyCombo(e);
      if (!combo) return;

      patchSettings({ [recordingField]: combo } as SettingsPatch);
      setRecordingField(null);
      showToast(t("toast.hotkeyUpdated", { combo }));
    };

    const handleBlur = () => setRecordingField(null);

    window.addEventListener("keydown", handleKeyDown, true);
    window.addEventListener("blur", handleBlur);
    return () => {
      window.removeEventListener("keydown", handleKeyDown, true);
      window.removeEventListener("blur", handleBlur);
    };
  }, [recordingField, patchSettings, showToast, t]);

  const handlePreviewSound = useCallback(() => {
    void playThemeSound(
      activeTheme.id,
      "complete",
      themeVersion,
      settings.soundVolume,
      !isMyGoRuntime(),
      {
        fadeIn: Boolean(settings.soundFadeIn),
        fadeInSec: settings.soundFadeInSec ?? 2.0,
      },
    );
  }, [activeTheme.id, themeVersion, settings.soundVolume, settings.soundFadeIn, settings.soundFadeInSec]);

  const handleOpenThemesDir = useCallback(() => {
    void OpenThemesDir().catch((err) => {
      showToast(
        t("toast.openThemesDirFailed", { err: err instanceof Error ? err.message : String(err) }),
        true,
      );
    });
  }, [showToast, t]);

  const handleImportThemeZip = useCallback(async () => {
    if (importingTheme) return;
    setImportingTheme(true);
    try {
      const res = await ImportThemeZip();
      if (res?.canceled) return;
      if (res?.ok) {
        const names = res.imported?.length ? ` (${res.imported.join(", ")})` : "";
        showToast(res.message || t("toast.importThemeSuccess", { names }));
      } else {
        showToast(res?.message || t("toast.importThemeFailed"), true);
      }
    } catch (err) {
      showToast(
        t("toast.importThemeFailedErr", { err: err instanceof Error ? err.message : String(err) }),
        true,
      );
    } finally {
      setImportingTheme(false);
    }
  }, [importingTheme, showToast, t]);

  const handleSaveRecordNote = useCallback(
    async (id: string) => {
      const cleaned = editingNoteDraft.trim().slice(0, 120);
      setEditingNoteId(null);
      try {
        await UpdateRecordNote(id, cleaned);
        showToast(cleaned ? t("toast.noteSaved") : t("toast.noteCleared"));
      } catch (err) {
        showToast(
          t("toast.noteSaveFailed", { err: err instanceof Error ? err.message : String(err) }),
          true,
        );
      }
    },
    [editingNoteDraft, showToast, t],
  );

  const formatLocalDateTimeInput = (d: Date) => {
    const yyyy = d.getFullYear();
    const mm = String(d.getMonth() + 1).padStart(2, "0");
    const dd = String(d.getDate()).padStart(2, "0");
    const hh = String(d.getHours()).padStart(2, "0");
    const min = String(d.getMinutes()).padStart(2, "0");
    return `${yyyy}-${mm}-${dd}T${hh}:${min}`;
  };

  const handleToggleManualForm = useCallback(() => {
    setShowManualForm((prev) => {
      const next = !prev;
      if (next) {
        setManualEndedAt(formatLocalDateTimeInput(new Date()));
        setManualMinutes(String(settings.focusMinutes || 25));
        setManualMode(settings.timerMode === "stopwatch" ? "stopwatch" : "countdown");
        setManualTag(settings.activeTag || "");
        setManualNote("");
      }
      return next;
    });
  }, [settings.focusMinutes, settings.timerMode, settings.activeTag]);

  const handleSubmitManualRecord = useCallback(
    async (e: React.FormEvent) => {
      e.preventDefault();
      if (savingManual) return;
      const mins = Math.round(Number(manualMinutes));
      if (!Number.isFinite(mins) || mins < 1 || mins > 240) {
        showToast(t("toast.manualRangeError"), true);
        return;
      }
      setSavingManual(true);
      try {
        await AddManualRecord({
          endedAt: manualEndedAt,
          actualMinutes: mins,
          mode: manualMode,
          tag: manualTag,
          note: manualNote.trim(),
        });
        setShowManualForm(false);
        setManualNote("");
        showToast(t("toast.manualAdded", { mins }));
      } catch (err) {
        showToast(
          t("toast.manualFailed", { err: err instanceof Error ? err.message : String(err) }),
          true,
        );
      } finally {
        setSavingManual(false);
      }
    },
    [savingManual, manualMinutes, manualEndedAt, manualMode, manualTag, manualNote, showToast, t],
  );

  const handleDeleteRecord = useCallback(
    async (id: string) => {
      if (confirmDeleteId !== id) {
        setConfirmDeleteId(id);
        if (confirmDeleteTimerRef.current !== null) {
          window.clearTimeout(confirmDeleteTimerRef.current);
        }
        confirmDeleteTimerRef.current = window.setTimeout(() => {
          setConfirmDeleteId(null);
        }, 3200);
        return;
      }
      if (confirmDeleteTimerRef.current !== null) {
        window.clearTimeout(confirmDeleteTimerRef.current);
        confirmDeleteTimerRef.current = null;
      }
      setConfirmDeleteId(null);
      try {
        await DeleteRecord(id);
        showToast(t("toast.recordDeleted"));
      } catch (err) {
        showToast(
          t("toast.deleteFailed", { err: err instanceof Error ? err.message : String(err) }),
          true,
        );
      }
    },
    [confirmDeleteId, showToast, t],
  );

  const handleExportBackup = useCallback(async () => {
    if (backupBusy) return;
    setBackupBusy(true);
    try {
      const res = await ExportBackupJSON();
      if (res?.canceled) return;
      if (res?.ok) {
        showToast(res.message || t("toast.backupExported"));
      } else {
        showToast(res?.message || t("toast.backupExportFailed"), true);
      }
    } catch (err) {
      showToast(
        t("toast.backupExportFailedErr", { err: err instanceof Error ? err.message : String(err) }),
        true,
      );
    } finally {
      setBackupBusy(false);
    }
  }, [backupBusy, showToast, t]);

  const handleImportBackup = useCallback(
    async (mode: "merge" | "replace") => {
      if (backupBusy) return;
      setBackupBusy(true);
      try {
        const res = await ImportBackupJSON(mode);
        if (res?.canceled) return;
        if (res?.ok) {
          showToast(res.message || t("toast.backupRestored"));
        } else {
          showToast(res?.message || t("toast.backupRestoreFailed"), true);
        }
      } catch (err) {
        showToast(
          t("toast.backupRestoreFailedErr", {
            err: err instanceof Error ? err.message : String(err),
          }),
          true,
        );
      } finally {
        setBackupBusy(false);
      }
    },
    [backupBusy, showToast, t],
  );

  const handleExportCSV = useCallback(async () => {
    if (exporting) return;
    setExporting(true);
    try {
      const res = await ExportCSV();
      if (res?.canceled) {
        return;
      }
      if (res?.ok) {
        showToast(
          res.message ||
            (res.path ? t("toast.csvExportedPath", { path: res.path }) : t("toast.csvExported")),
        );
      } else {
        showToast(res?.message || t("toast.csvExportFailed"), true);
      }
    } catch (err) {
      showToast(
        t("toast.csvExportFailedErr", { err: err instanceof Error ? err.message : String(err) }),
        true,
      );
    } finally {
      setExporting(false);
    }
  }, [exporting, showToast, t]);

  // Weekly stats aggregation
  const weekly = stats.week ?? [];
  const tagStats = stats.tags ?? [];
  const bond = stats.bond ?? {
    level: 1,
    title: bondTitle(1),
    points: 0,
    currentLevelPts: 0,
    nextLevelPts: 60,
    totalFocusSec: 0,
    totalRounds: 0,
    currentStreak: 0,
    longestStreak: 0,
    activeToday: false,
  };
  const resolvedBondTitle = bondTitle(bond.level);
  const achievements: Achievement[] = stats.achievements ?? [];
  const unlockedAchievementCount = achievements.filter((item) => item.unlocked).length;
  const isMaxBond = bond.level >= 5 || bond.nextLevelPts <= bond.currentLevelPts;
  const bondProgressPct = isMaxBond
    ? 100
    : clamp(
        Math.round(
          ((bond.points - bond.currentLevelPts) /
            Math.max(1, bond.nextLevelPts - bond.currentLevelPts)) *
            100,
        ),
        0,
        100,
      );
  const recentRecords = stats.recent ?? [];
  const tagTotalSeconds = useMemo(
    () => tagStats.reduce((acc, item) => acc + (item.focusSeconds || 0), 0),
    [tagStats],
  );
  const todayRounds = stats.today?.completedRounds ?? 0;
  const todayFocusSeconds = stats.today?.focusSeconds ?? 0;
  const dailyGoalMinutes = settings.dailyGoalMinutes || 100;
  const dailyGoalSeconds = dailyGoalMinutes * 60;
  const dailyGoalPct = clamp(Math.round((todayFocusSeconds / Math.max(1, dailyGoalSeconds)) * 100), 0, 100);
  const dailyGoalReached = todayFocusSeconds >= dailyGoalSeconds;
  const heatmapDays = stats.heatmap ?? [];
  const heatmapActiveDays = useMemo(
    () => heatmapDays.filter((d) => (d.focusSeconds || 0) >= 60).length,
    [heatmapDays],
  );
  // Align 91-day heatmap into Monday-first 7-row columns
  const heatmapWeeks = useMemo(() => {
    if (heatmapDays.length === 0) return [] as Array<Array<(typeof heatmapDays)[number] | null>>;
    const firstParts = heatmapDays[0].date.split("-").map(Number);
    const firstDate =
      firstParts.length === 3
        ? new Date(firstParts[0], firstParts[1] - 1, firstParts[2])
        : new Date();
    // Monday=0 .. Sunday=6
    const leadingBlanks = (firstDate.getDay() + 6) % 7;
    const cells: Array<(typeof heatmapDays)[number] | null> = [
      ...Array.from({ length: leadingBlanks }, () => null),
      ...heatmapDays,
    ];
    while (cells.length % 7 !== 0) {
      cells.push(null);
    }
    const cols: Array<Array<(typeof heatmapDays)[number] | null>> = [];
    for (let i = 0; i < cells.length; i += 7) {
      cols.push(cells.slice(i, i + 7));
    }
    return cols;
  }, [heatmapDays]);
  const heatmapMonthLabels = useMemo(() => {
    let lastMonth = -1;
    return heatmapWeeks.map((col) => {
      const firstReal = col.find((d) => d !== null);
      if (!firstReal) return "";
      const m = Number(firstReal.date.split("-")[1]);
      if (!Number.isNaN(m) && m !== lastMonth) {
        lastMonth = m;
        return formatMonthShort(m);
      }
      return "";
    });
  }, [heatmapWeeks, formatMonthShort]);
  const weeklyTotalSeconds = useMemo(
    () => weekly.reduce((acc, item) => acc + (item.focusSeconds || 0), 0),
    [weekly],
  );
  const weeklyMaxSeconds = useMemo(
    () => Math.max(1500, ...weekly.map((d) => d.focusSeconds || 0)),
    [weekly],
  );
  const rhythmHours = focusRhythm?.hours ?? [];
  const rhythmHourMax = useMemo(
    () => Math.max(0, ...rhythmHours.map((h) => h.focusSeconds || 0)),
    [rhythmHours],
  );
  const rhythmWeekdays = focusRhythm?.weekdays ?? [];
  const rhythmWeekdayMax = useMemo(() => {
    const values = rhythmWeekdays.map((d) =>
      rhythmWeekdayMode === "avg" ? d.avgFocusSeconds || 0 : d.focusSeconds || 0,
    );
    return Math.max(0, ...values);
  }, [rhythmWeekdays, rhythmWeekdayMode]);
  const rhythmWeekdayPeak = useMemo(() => {
    if (!focusRhythm || focusRhythm.totalFocusSec <= 0 || rhythmWeekdays.length === 0) return -1;
    if (rhythmWeekdayMode === "total") return focusRhythm.peakWeekday;
    let best = rhythmWeekdays[0];
    for (let i = 1; i < rhythmWeekdays.length; i++) {
      const cur = rhythmWeekdays[i];
      if (
        cur.avgFocusSeconds > best.avgFocusSeconds ||
        (cur.avgFocusSeconds === best.avgFocusSeconds && cur.focusSeconds > best.focusSeconds)
      ) {
        best = cur;
      }
    }
    return best.avgFocusSeconds > 0 ? best.weekday : -1;
  }, [focusRhythm, rhythmWeekdays, rhythmWeekdayMode]);
  const hoveredRhythmBucket =
    hoveredRhythmHour != null ? (rhythmHours[hoveredRhythmHour] ?? null) : null;
  const rhythmReadoutHour =
    hoveredRhythmBucket ??
    (focusRhythm && focusRhythm.peakHour >= 0 ? (rhythmHours[focusRhythm.peakHour] ?? null) : null);
  const peakSlotRange = useMemo(() => {
    if (!focusRhythm?.peakSlot) return null;
    const slot = focusRhythm.timeSlots.find((s) => s.key === focusRhythm.peakSlot);
    if (!slot) return null;
    return slotClockRange(slot.startHour, slot.endHour);
  }, [focusRhythm]);
  const todayDateStr = stats.today?.date || (weekly.length > 0 ? weekly[weekly.length - 1].date : "");

  const defaultPetScale = clamp(activeTheme?.defaultScale || 1, 0.6, 1.8);
  const petScale = clamp(windowState?.scale || defaultPetScale, 0.6, 1.8);
  const petScalePct = Math.round(petScale * 100);
  const defaultPetScalePct = Math.round(defaultPetScale * 100);
  const petOpacity = clamp(settings.petOpacity ?? 1, 0.6, 1);
  const petOpacityPct = Math.round(petOpacity * 100);

  const handleResetAllDefaults = useCallback(async () => {
    setConfirmResetAll(false);
    setRecordingField(null);
    revokeCustomPreview();
    patchSettings({
      ...DEFAULT_RHYTHM,
      autoStartBreak: false,
      autoStartFocus: false,
      overtimeEnabled: false,
      soundEnabled: true,
      soundVolume: 0.7,
      soundFadeIn: false,
      soundFadeInSec: 2.0,
      activeTheme: "pink-maid",
      openAtLogin: false,
      ...DEFAULT_HOTKEYS,
      timerMode: "countdown",
      appearance: "system",
      ambient: {
        ...DEFAULT_AMBIENT_SETTINGS,
        tracks: { ...DEFAULT_AMBIENT_SETTINGS.tracks },
      },
      focusGuard: {
        ...DEFAULT_FOCUS_GUARD,
        processes: [...DEFAULT_FOCUS_GUARD.processes],
        titleKeywords: [...DEFAULT_FOCUS_GUARD.titleKeywords],
      },
      autoHide: {
        ...DEFAULT_AUTO_HIDE,
        whitelistProcesses: [...DEFAULT_AUTO_HIDE.whitelistProcesses],
      },
      wellnessReminders: true,
      breakGuide: { ...DEFAULT_BREAK_GUIDE },
      autoPause: { ...DEFAULT_AUTO_PAUSE },
      wheelScaleMode: "ctrl",
      petOpacity: 1.0,
      language: "system",
      activeProfileId: "",
      noteSync: {
        ...noteSync,
        enabled: false,
        filenameTemplate: "YYYY-MM-DD.md",
      },
      mediaSync: {
        enabled: false,
        playOnFocus: true,
        pauseOnBreak: true,
        pauseOnTimerStop: true,
        resumeAfterBreak: true,
      },
      automation: {
        webhooks: automation.webhooks.map((w) => ({ ...w, enabled: false })),
        localApi: { enabled: false, port: 38421 },
      },
    });
    try {
      await SetScale(1.0);
    } catch {
      // ignore scale reset error
    }
    showToast(t("toast.resetAllDone"));
  }, [automation.webhooks, noteSync, patchSettings, revokeCustomPreview, showToast, t]);

  const handleResetPetPosition = useCallback(async () => {
    try {
      await ResetPetPosition();
      showToast(t("toast.resetPosDone"));
    } catch (err) {
      showToast(
        t("toast.resetPosFailed", { err: err instanceof Error ? err.message : String(err) }),
        true,
      );
    }
  }, [showToast, t]);

  const handleSetPetScale = useCallback(
    async (nextScale: number, notify = false) => {
      const clamped = clamp(Number(nextScale.toFixed(2)), 0.6, 1.8);
      try {
        await SetScale(clamped);
        if (notify) {
          showToast(t("toast.scaleUpdated", { pct: Math.round(clamped * 100) }));
        }
      } catch (err) {
        showToast(
          t("toast.scaleFailed", { err: err instanceof Error ? err.message : String(err) }),
          true,
        );
      }
    },
    [showToast, t],
  );

  const filteredOpenWindows = useMemo(() => {
    const q = windowFilter.trim().toLowerCase();
    if (!q) return openWindows;
    return openWindows.filter(
      (w) => w.processName.toLowerCase().includes(q) || w.title.toLowerCase().includes(q),
    );
  }, [openWindows, windowFilter]);

  const filteredAutoHideWindows = useMemo(() => {
    const q = autoHideWindowFilter.trim().toLowerCase();
    if (!q) return autoHideOpenWindows;
    return autoHideOpenWindows.filter(
      (w) => w.processName.toLowerCase().includes(q) || w.title.toLowerCase().includes(q),
    );
  }, [autoHideOpenWindows, autoHideWindowFilter]);

  const recordFilterOptions = useMemo(() => {
    const tagCounts = new Map<string, number>();
    let untaggedCount = 0;
    for (const rec of recentRecords) {
      if (rec.phase !== "focus") continue;
      if (rec.tag) {
        tagCounts.set(rec.tag, (tagCounts.get(rec.tag) ?? 0) + 1);
      } else {
        untaggedCount += 1;
      }
    }
    const items: Array<{ key: string; label: string; count: number }> = [];
    for (const [tag, count] of tagCounts.entries()) {
      items.push({ key: tag, label: `#${tag}`, count });
    }
    items.sort((a, b) => b.count - a.count || a.label.localeCompare(b.label, locale));
    if (untaggedCount > 0) {
      items.push({ key: "__untagged__", label: t("common.untagged"), count: untaggedCount });
    }
    return items;
  }, [recentRecords, locale, t]);

  const effectiveRecordTagFilter =
    recordTagFilter === "__all__" ||
    recordFilterOptions.some((opt) => opt.key === recordTagFilter)
      ? recordTagFilter
      : "__all__";

  const filteredRecentRecords = useMemo(() => {
    if (effectiveRecordTagFilter === "__all__") return recentRecords;
    if (effectiveRecordTagFilter === "__untagged__") {
      return recentRecords.filter((rec) => rec.phase === "focus" && !rec.tag);
    }
    return recentRecords.filter((rec) => rec.tag === effectiveRecordTagFilter);
  }, [recentRecords, effectiveRecordTagFilter]);

  const handleCopyDailyMarkdown = useCallback(async () => {
    try {
      const md = await GetDailyMarkdown();
      if (!md) {
        showToast(t("toast.dailyMdFetchFailed"), true);
        return;
      }
      const ok = await copyTextToClipboard(md);
      showToast(ok ? t("toast.dailyMdCopied") : t("toast.copyFailed"), !ok);
    } catch {
      showToast(t("toast.dailyMdFetchFailed"), true);
    }
  }, [showToast, t]);

  const handlePickNoteDir = useCallback(async () => {
    try {
      const res = await SelectNoteSyncDir();
      if (res.ok && res.path) {
        setNoteDirDraft(res.path);
        patchNoteSync({ dir: res.path });
      } else if (res.message) {
        showToast(res.message, true);
      }
    } catch (err) {
      showToast(err instanceof Error ? err.message : String(err), true);
    }
  }, [patchNoteSync, showToast]);

  const handleSyncDailyNote = useCallback(async () => {
    setSyncingNote(true);
    try {
      const trimmedDir = noteDirDraft.trim();
      const trimmedTemplate = noteTemplateDraft.trim();
      if (
        trimmedDir !== (noteSync.dir ?? "") ||
        trimmedTemplate !== (noteSync.filenameTemplate ?? "")
      ) {
        await UpdateSettings({
          noteSync: { ...noteSync, dir: trimmedDir, filenameTemplate: trimmedTemplate },
        });
      }
      const res = await SyncDailyNote();
      showToast(res.message || (res.ok ? t("toast.dailyMdCopied") : t("toast.copyFailed")), !res.ok);
    } catch (err) {
      showToast(err instanceof Error ? err.message : String(err), true);
    } finally {
      setSyncingNote(false);
    }
  }, [noteSync, noteDirDraft, noteTemplateDraft, showToast, t]);

  useEffect(() => {
    if (tab !== "stats") return;
    let active = true;
    void GetWeeklyReport(weekOffset)
      .then((rep) => {
        if (active) setWeeklyReport(rep);
      })
      .catch(() => {});
    return () => {
      active = false;
    };
  }, [tab, weekOffset, stats.recent, stats.today?.focusSeconds, stats.today?.completedRounds]);

  useEffect(() => {
    if (tab !== "stats") return;
    let active = true;
    void GetFocusRhythm(rhythmRange, rhythmTag)
      .then((rep) => {
        if (active) setFocusRhythm(rep);
      })
      .catch(() => {});
    return () => {
      active = false;
    };
  }, [tab, rhythmRange, rhythmTag, stats.recent, stats.today?.focusSeconds, stats.today?.completedRounds]);

  const handleCopyWeeklyMarkdown = useCallback(async () => {
    let rep = weeklyReport;
    if (!rep || rep.weekOffset !== weekOffset) {
      try {
        rep = await GetWeeklyReport(weekOffset);
        setWeeklyReport(rep);
      } catch {
        showToast(t("toast.weeklyFetchFailed"), true);
        return;
      }
    }

    const weekTitle =
      rep.weekOffset === 0
        ? t("stats.weekly.thisWeek")
        : rep.weekOffset === -1
          ? t("stats.weekly.lastWeek")
          : t("stats.weekly.weekOf", { date: rep.startDate });
    const rangeLabel = `${rep.startDate} ~ ${rep.endDate}`;
    const deltaSign = rep.deltaFocusSec > 0 ? "+" : rep.deltaFocusSec < 0 ? "-" : "";
    const deltaDurationText = formatDuration(Math.abs(rep.deltaFocusSec));
    const wowText = !rep.hasPrevData
      ? t("stats.weekly.wowNoPrev")
      : rep.deltaFocusSec === 0
        ? t("stats.weekly.wowFlat")
        : t("stats.weekly.wowDelta", {
            sign: deltaSign,
            duration: deltaDurationText,
            pct: rep.deltaFocusPct > 0 ? `+${rep.deltaFocusPct}` : rep.deltaFocusPct,
          });
    const roundsDeltaText = !rep.hasPrevData
      ? ""
      : rep.deltaRounds > 0
        ? t("md.weekly.roundsDeltaUp", { delta: rep.deltaRounds })
        : rep.deltaRounds < 0
          ? t("md.weekly.roundsDeltaDown", { delta: rep.deltaRounds })
          : t("md.weekly.roundsDeltaFlat");
    const peakPart =
      rep.peakDayDate && rep.peakDayFocusSec > 0
        ? t("md.weekly.peakPart", {
            date: rep.peakDayDate.slice(5),
            weekday: formatWeekday(rep.peakDayDate),
            duration: formatDuration(rep.peakDayFocusSec),
          })
        : "";

    const lines: string[] = [
      t("md.weekly.heading", { weekTitle, range: rangeLabel }),
      "",
      t("md.weekly.total", { duration: formatDuration(rep.totalFocusSec), wow: wowText }),
      t("md.weekly.rounds", {
        rounds: rep.completedRounds,
        roundsDelta: roundsDeltaText,
        avg: formatDuration(rep.avgDailySec),
      }),
      t("md.weekly.activeDays", { days: rep.activeDays, peak: peakPart }),
      t("md.weekly.streakBond", {
        streak: bond.currentStreak,
        longest: bond.longestStreak,
        level: bond.level,
        title: resolvedBondTitle,
      }),
    ];

    if (rep.days.length > 0) {
      lines.push("", t("md.weekly.dailyHeading"));
      for (const d of rep.days) {
        const shortDate = d.date.slice(5);
        lines.push(
          t("md.weekly.dayItem", {
            date: shortDate,
            weekday: formatWeekday(d.date),
            rounds: d.completedRounds || 0,
            duration: formatDuration(d.focusSeconds || 0),
          }),
        );
      }
    }

    if (rep.tags.length > 0) {
      const totalTagSec = rep.tags.reduce((acc, item) => acc + (item.focusSeconds || 0), 0);
      lines.push("", t("md.weekly.tagsHeading"));
      for (const item of rep.tags) {
        const pct = totalTagSec > 0 ? Math.round((item.focusSeconds / totalTagSec) * 100) : 0;
        const name = item.tag ? `#${item.tag}` : t("common.untagged");
        lines.push(
          t("md.weekly.tagItem", {
            name,
            duration: formatDuration(item.focusSeconds),
            rounds: item.completedRounds,
            pct,
          }),
        );
      }
    }

    if (rep.notes.length > 0) {
      lines.push("", t("md.weekly.notesHeading", { weekTitle, count: rep.notes.length }));
      for (const item of rep.notes) {
        const tagPart = item.tag ? ` \`#${item.tag}\`` : "";
        const modePart = item.mode === "stopwatch" ? t("md.modeFlowTag") : "";
        lines.push(
          `- ${formatDateTimeShort(item.startedAt)} · ${formatDuration(item.actualSeconds)}${modePart}${tagPart} — ${item.note}`,
        );
      }
    }

    const ok = await copyTextToClipboard(lines.join("\n"));
    showToast(ok ? t("toast.weeklyMdCopied", { weekTitle }) : t("toast.copyFailed"), !ok);
  }, [
    weeklyReport,
    weekOffset,
    bond.currentStreak,
    bond.longestStreak,
    bond.level,
    resolvedBondTitle,
    formatDuration,
    formatWeekday,
    showToast,
    t,
  ]);

  const quickGuardKeywords = QUICK_GUARD_KEYWORDS_BY_LOCALE[locale] ?? QUICK_GUARD_KEYWORDS_BY_LOCALE.en;

  const hotkeyRows: Array<{
    field: HotkeyField;
    name: string;
    desc: string;
    defaultVal: string;
  }> = [
    {
      field: "hotkeyToggle",
      name: t("settings.hotkeys.toggleName"),
      desc: t("settings.hotkeys.toggleDesc"),
      defaultVal: DEFAULT_HOTKEYS.hotkeyToggle,
    },
    {
      field: "hotkeyVisibility",
      name: t("settings.hotkeys.visibilityName"),
      desc: t("settings.hotkeys.visibilityDesc"),
      defaultVal: DEFAULT_HOTKEYS.hotkeyVisibility,
    },
    {
      field: "hotkeyClickThrough",
      name: t("settings.hotkeys.clickThroughName"),
      desc: t("settings.hotkeys.clickThroughDesc"),
      defaultVal: DEFAULT_HOTKEYS.hotkeyClickThrough,
    },
  ];

  const isRhythmModified =
    settings.timerMode !== "countdown" ||
    settings.focusMinutes !== DEFAULT_RHYTHM.focusMinutes ||
    settings.shortBreakMinutes !== DEFAULT_RHYTHM.shortBreakMinutes ||
    settings.longBreakMinutes !== DEFAULT_RHYTHM.longBreakMinutes ||
    settings.roundsBeforeLongBreak !== DEFAULT_RHYTHM.roundsBeforeLongBreak ||
    dailyGoalMinutes !== DEFAULT_RHYTHM.dailyGoalMinutes;

  const isHotkeysModified = hotkeyRows.some(
    (row) => ((settings[row.field] as string) || "") !== row.defaultVal,
  );

  const isSoundModified =
    !settings.soundEnabled ||
    Math.abs(clamp(settings.soundVolume, 0, 1) - 0.7) > 0.01 ||
    Boolean(settings.soundFadeIn) ||
    !ambient.followFocus ||
    Math.abs(clamp(ambient.master, 0, 1) - 0.55) > 0.01 ||
    Boolean(ambient.tickingEnabled) ||
    Boolean(ambient.customTrackPath) ||
    mediaSync.enabled;

  const isGuardModified =
    focusGuard.enabled ||
    focusGuard.soundAlert ||
    !autoHide.hidePet ||
    !autoHide.muteSound;

  const normalizedSearch = searchQuery.trim().toLowerCase();

  const matchedCards = useMemo(() => {
    if (!normalizedSearch) return null;
    const set = new Set<SettingsCardId>();
    (Object.keys(SETTINGS_SEARCH_META) as SettingsCardId[]).forEach((id) => {
      const meta = SETTINGS_SEARCH_META[id];
      const hitAlias = meta.aliases.some((a) => a.toLowerCase().includes(normalizedSearch));
      const hitLabel = meta.labelKeys.some((k) => t(k).toLowerCase().includes(normalizedSearch));
      if (hitAlias || hitLabel) {
        set.add(id);
      }
    });
    return set;
  }, [normalizedSearch, t]);

  const showCard = (id: SettingsCardId): boolean => {
    if (matchedCards) return matchedCards.has(id);
    return SETTINGS_SEARCH_META[id].section === section;
  };

  const formatMediaStatus = (ms: MediaState | null): string => {
    if (!ms || !ms.available || ms.status === "unknown") {
      return t("settings.media.stateUnavailable");
    }
    const appName = formatMediaAppName(ms.appId);
    const statusText =
      ms.status === "playing"
        ? t("settings.media.statePlaying")
        : ms.status === "paused"
          ? t("settings.media.statePaused")
          : t("settings.media.stateStopped");
    return appName ? `${appName} · ${statusText}` : statusText;
  };

  const formatPluginStatus = (status: string, enabled: boolean): string => {
    if (!enabled) return t("settings.plugin.statusDisabled");
    switch (status.toLowerCase()) {
      case "running":
        return t("settings.plugin.statusRunning");
      case "stopped":
        return t("settings.plugin.statusStopped");
      case "error":
      case "crashed":
        return t("settings.plugin.statusError");
      default:
        return status || t("settings.plugin.statusStopped");
    }
  };

  const handleDeleteWebhookClick = (whId: string) => {
    if (confirmDeleteWebhookId === whId) {
      if (confirmDeleteWebhookTimerRef.current !== null) {
        window.clearTimeout(confirmDeleteWebhookTimerRef.current);
        confirmDeleteWebhookTimerRef.current = null;
      }
      setConfirmDeleteWebhookId(null);
      patchAutomation({
        ...automation,
        webhooks: automation.webhooks.filter((item) => item.id !== whId),
      });
      return;
    }
    setConfirmDeleteWebhookId(whId);
    if (confirmDeleteWebhookTimerRef.current !== null) {
      window.clearTimeout(confirmDeleteWebhookTimerRef.current);
    }
    confirmDeleteWebhookTimerRef.current = window.setTimeout(() => {
      confirmDeleteWebhookTimerRef.current = null;
      setConfirmDeleteWebhookId(null);
    }, 3500);
  };

  const handleRegenTokenClick = () => {
    if (confirmRegenToken) {
      if (confirmRegenTokenTimerRef.current !== null) {
        window.clearTimeout(confirmRegenTokenTimerRef.current);
        confirmRegenTokenTimerRef.current = null;
      }
      setConfirmRegenToken(false);
      void RegenerateLocalAPIToken().then(() => GetLocalAPIStatus().then(setLocalApiStatus));
      return;
    }
    setConfirmRegenToken(true);
    if (confirmRegenTokenTimerRef.current !== null) {
      window.clearTimeout(confirmRegenTokenTimerRef.current);
    }
    confirmRegenTokenTimerRef.current = window.setTimeout(() => {
      confirmRegenTokenTimerRef.current = null;
      setConfirmRegenToken(false);
    }, 3500);
  };

  const autoPauseEnabled = autoPause.pauseOnLock || autoPause.pauseOnIdle;

  const isWindowsPlatform = !state.platform || state.platform === "windows";
  const formatHotkeyLabel = (accelerator: string): string => {
    if (!accelerator) return "";
    if (state.platform !== "darwin") return accelerator;
    return accelerator
      .split("+")
      .map((part) => {
        const key = part.trim().toLowerCase();
        if (key === "ctrl" || key === "control") return "⌃";
        if (key === "alt" || key === "option") return "⌥";
        if (key === "shift") return "⇧";
        if (key === "cmd" || key === "command" || key === "meta" || key === "super") return "⌘";
        return part.trim();
      })
      .join("");
  };

  const renderHotkeyRow = (row: {
    field: HotkeyField;
    name: string;
    desc: string;
    defaultVal: string;
  }) => {
    const val = (settings[row.field] as Settings[HotkeyField]) || "";
    const isRecording = recordingField === row.field;
    return (
      <div className="setting-row" key={row.field}>
        <div className="setting-info">
          <span className="setting-name">{row.name}</span>
          <span className="setting-desc">
            {row.desc}
            {t("settings.hotkeys.defaultSuffix", { val: formatHotkeyLabel(row.defaultVal) })}
          </span>
        </div>
        <div className="hotkey-group">
          <button
            type="button"
            className={`hotkey-btn${isRecording ? " is-recording" : ""}${!val && !isRecording ? " is-empty" : ""}`}
            onClick={() => setRecordingField(isRecording ? null : row.field)}
          >
            {isRecording ? t("settings.hotkeys.recording") : formatHotkeyLabel(val) || t("settings.hotkeys.unset")}
          </button>
          {val && (
            <button
              type="button"
              className="btn btn-ghost"
              onClick={() => {
                setRecordingField(null);
                patchSettings({ [row.field]: "" } as SettingsPatch);
              }}
            >
              {t("common.clear")}
            </button>
          )}
        </div>
      </div>
    );
  };

  const headerTabRoving = useRovingTabindex<HTMLButtonElement>({
    count: 2,
    activeIndex: tab === "settings" ? 0 : 1,
    orientation: "horizontal",
    onNavigate: (nextIdx) => setTab(nextIdx === 0 ? "settings" : "stats"),
  });

  const activeThemeIndex = useMemo(() => {
    const idx = themes.findIndex((th) => th.id === settings.activeTheme);
    return idx >= 0 ? idx : 0;
  }, [themes, settings.activeTheme]);

  const themeRadioRoving = useRovingTabindex<HTMLButtonElement>({
    count: themes.length,
    activeIndex: activeThemeIndex,
    orientation: "both",
    onNavigate: (nextIdx) => {
      const th = themes[nextIdx];
      if (th && settings.activeTheme !== th.id) {
        patchSettings({ activeTheme: th.id });
      }
    },
  });

  const defaultFocusedHeatDate = useMemo(() => {
    if (heatmapDays.length === 0) return null;
    if (focusedHeatDate && heatmapDays.some((d) => d.date === focusedHeatDate)) {
      return focusedHeatDate;
    }
    if (heatmapDays.some((d) => d.date === todayDateStr)) {
      return todayDateStr;
    }
    return heatmapDays[heatmapDays.length - 1]?.date ?? null;
  }, [heatmapDays, focusedHeatDate, todayDateStr]);

  const handleHeatmapKeyDown = useCallback(
    (colIdx: number, rowIdx: number, event: React.KeyboardEvent<HTMLButtonElement>) => {
      const totalCols = heatmapWeeks.length;
      if (totalCols === 0) return;

      const focusDate = (date: string) => {
        setFocusedHeatDate(date);
        const btn = heatmapCellRefs.current.get(date);
        if (btn) btn.focus();
      };

      const findInCol = (c: number, preferredRow: number, dir: 1 | -1): string | null => {
        const col = heatmapWeeks[c];
        if (!col) return null;
        if (col[preferredRow]) return col[preferredRow]!.date;
        for (let offset = 1; offset < 7; offset++) {
          const r1 = preferredRow + offset * dir;
          if (r1 >= 0 && r1 < 7 && col[r1]) return col[r1]!.date;
          const r2 = preferredRow - offset * dir;
          if (r2 >= 0 && r2 < 7 && col[r2]) return col[r2]!.date;
        }
        return null;
      };

      let targetDate: string | null = null;
      if (event.key === "ArrowUp") {
        let flat = colIdx * 7 + rowIdx - 1;
        while (flat >= 0) {
          const d = heatmapWeeks[Math.floor(flat / 7)]?.[flat % 7];
          if (d) {
            targetDate = d.date;
            break;
          }
          flat--;
        }
      } else if (event.key === "ArrowDown") {
        let flat = colIdx * 7 + rowIdx + 1;
        const maxFlat = totalCols * 7;
        while (flat < maxFlat) {
          const d = heatmapWeeks[Math.floor(flat / 7)]?.[flat % 7];
          if (d) {
            targetDate = d.date;
            break;
          }
          flat++;
        }
      } else if (event.key === "ArrowLeft") {
        for (let c = colIdx - 1; c >= 0; c--) {
          const found = findInCol(c, rowIdx, -1);
          if (found) {
            targetDate = found;
            break;
          }
        }
      } else if (event.key === "ArrowRight") {
        for (let c = colIdx + 1; c < totalCols; c++) {
          const found = findInCol(c, rowIdx, 1);
          if (found) {
            targetDate = found;
            break;
          }
        }
      } else if (event.key === "Home") {
        targetDate = heatmapDays[0]?.date ?? null;
      } else if (event.key === "End") {
        targetDate = heatmapDays[heatmapDays.length - 1]?.date ?? null;
      } else {
        return;
      }

      if (targetDate) {
        event.preventDefault();
        focusDate(targetDate);
      }
    },
    [heatmapWeeks, heatmapDays],
  );

  return (
    <div className="settings-shell" data-appearance={effectiveDark ? "dark" : "light"}>
      <header
        className="settings-header"
        onDoubleClick={(e) => {
          if ((e.target as HTMLElement).closest("button, [role='tablist']")) return;
          void SettingsToggleMaximize().catch(() => {});
        }}
      >
        <div className="settings-brand">
          <div className="settings-logo" aria-hidden="true">
            <OctopusMark width={20} height={20} />
          </div>
          <div className="settings-brand-text">
            <h1 className="settings-title">Maidoro</h1>
            <span className="settings-subtitle">{t("app.subtitle")}</span>
          </div>
        </div>

        <nav className="settings-tabs" role="tablist" aria-label={t("settings.tabsAria")}>
          <button
            id="settings-tab-settings"
            type="button"
            role="tab"
            aria-selected={tab === "settings"}
            aria-controls="settings-tabpanel-settings"
            className={`settings-tab${tab === "settings" ? " is-active" : ""}`}
            {...headerTabRoving.getItemProps(0)}
            onClick={() => setTab("settings")}
          >
            {t("settings.tabSettings")}
          </button>
          <button
            id="settings-tab-stats"
            type="button"
            role="tab"
            aria-selected={tab === "stats"}
            aria-controls="settings-tabpanel-stats"
            className={`settings-tab${tab === "stats" ? " is-active" : ""}`}
            {...headerTabRoving.getItemProps(1)}
            onClick={() => setTab("stats")}
          >
            {t("settings.tabStats")}
          </button>
        </nav>

        <div className="settings-header-right">
          {saveStatus !== "idle" && !toast && (
            <div
              className={`header-save-pill is-${saveStatus}`}
              role="status"
              aria-live="polite"
            >
              <span className="header-save-dot" aria-hidden="true" />
              <span className="header-save-text">
                {saveStatus === "saving"
                  ? t("common.saving")
                  : saveStatus === "saved"
                    ? t("common.saved")
                    : t("common.saveFailed")}
              </span>
            </div>
          )}

          <div className="window-controls" role="group" aria-label={t("settings.winControlsAria")}>
            <button
              type="button"
              className="win-ctrl-btn"
              title={t("settings.winMinimize")}
              aria-label={t("settings.winMinimize")}
              onClick={() => void SettingsMinimize().catch(() => {})}
            >
              <svg width="12" height="12" viewBox="0 0 12 12" fill="none" stroke="currentColor" strokeWidth="1.4" strokeLinecap="round" aria-hidden="true">
                <path d="M2.2 6h7.6" />
              </svg>
            </button>
            <button
              type="button"
              className="win-ctrl-btn"
              title={t("settings.winMaximize")}
              aria-label={t("settings.winMaximize")}
              onClick={() => void SettingsToggleMaximize().catch(() => {})}
            >
              <svg width="11" height="11" viewBox="0 0 12 12" fill="none" stroke="currentColor" strokeWidth="1.35" aria-hidden="true">
                <rect x="2.2" y="2.2" width="7.6" height="7.6" rx="1.6" />
              </svg>
            </button>
            <button
              type="button"
              className="win-ctrl-btn is-close"
              title={t("settings.winClose")}
              aria-label={t("settings.winClose")}
              onClick={() => void SettingsClose().catch(() => {})}
            >
              <svg width="11" height="11" viewBox="0 0 12 12" fill="none" stroke="currentColor" strokeWidth="1.45" strokeLinecap="round" aria-hidden="true">
                <path d="M2.6 2.6l6.8 6.8M9.4 2.6l-6.8 6.8" />
              </svg>
            </button>
          </div>
        </div>
      </header>

      {tab === "settings" ? (
        <div
          id="settings-tabpanel-settings"
          role="tabpanel"
          aria-labelledby="settings-tab-settings"
          className="settings-workspace"
        >
          <aside className="settings-sidebar" aria-label={t("settings.sidebarAria")}>
            <div className="sidebar-search">
              <span className="sidebar-search-icon" aria-hidden="true">
                <svg width="13" height="13" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round">
                  <circle cx="7.2" cy="7.2" r="4.8" />
                  <path d="M11 11l3 3" />
                </svg>
              </span>
              <AccessibleField label={t("settings.searchAria")} hideLabel>
                {({ id }) => (
                  <input
                    id={id}
                    ref={searchInputRef}
                    type="text"
                    className="sidebar-search-input"
                    placeholder={t("settings.searchPlaceholder")}
                    value={searchQuery}
                    onChange={(e) => setSearchQuery(e.target.value)}
                  />
                )}
              </AccessibleField>
              {searchQuery && (
                <button
                  type="button"
                  className="sidebar-search-clear"
                  aria-label={t("settings.searchClearAria")}
                  onClick={() => setSearchQuery("")}
                >
                  ×
                </button>
              )}
            </div>

            {(
              [
                {
                  id: "general",
                  label: t("settings.navGeneral"),
                  dot: "",
                  icon: (
                    <svg width="15" height="15" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                      <circle cx="8" cy="8" r="5.8" />
                      <circle cx="6.2" cy="6.2" r="0.9" fill="currentColor" stroke="none" />
                      <circle cx="9.8" cy="6.2" r="0.9" fill="currentColor" stroke="none" />
                      <circle cx="6" cy="9.6" r="0.9" fill="currentColor" stroke="none" />
                    </svg>
                  ),
                },
                {
                  id: "focus",
                  label: t("settings.navFocus"),
                  dot: "",
                  icon: (
                    <svg width="15" height="15" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                      <circle cx="8" cy="8.5" r="5.5" />
                      <path d="M8 5.6v3l2 1.2M6.2 1.8h3.6" />
                    </svg>
                  ),
                },
                {
                  id: "sound",
                  label: t("settings.navSound"),
                  dot: ambient.enabled ? "is-cyan" : "",
                  icon: (
                    <svg width="15" height="15" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                      <path d="M3 9.5V8a5 5 0 0 1 10 0v1.5" />
                      <rect x="2.2" y="9" width="2.6" height="4.2" rx="1.2" />
                      <rect x="11.2" y="9" width="2.6" height="4.2" rx="1.2" />
                    </svg>
                  ),
                },
                {
                  id: "guard",
                  label: t("settings.navGuard"),
                  dot: focusGuard.enabled || autoHide.hidePet || autoHide.muteSound ? "is-amber" : "",
                  icon: (
                    <svg width="15" height="15" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                      <path d="M8 2.2 13 4.4v3.4c0 3-2.1 5-5 6-2.9-1-5-3-5-6V4.4L8 2.2z" />
                    </svg>
                  ),
                },
                {
                  id: "data",
                  label: t("settings.navData"),
                  dot: "",
                  icon: (
                    <svg width="15" height="15" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                      <rect x="2" y="3.2" width="12" height="9.6" rx="2.2" />
                      <path d="M5 7h2M9 7h2M5 9.8h6" />
                    </svg>
                  ),
                },
              ] as const
            ).map((item) => (
              <button
                key={item.id}
                type="button"
                title={item.label}
                className={`sidebar-nav-btn${!matchedCards && section === item.id ? " is-active" : ""}`}
                {...navCurrentAriaProps(!matchedCards && section === item.id)}
                onClick={() => {
                  setSearchQuery("");
                  setSection(item.id);
                  setConfirmReplaceBackup(false);
                  setConfirmResetAll(false);
                }}
              >
                <span className="sidebar-nav-icon">{item.icon}</span>
                <span className="sidebar-nav-label">{item.label}</span>
                {item.dot && <span className={`sidebar-status-dot ${item.dot}`} />}
              </button>
            ))}
          </aside>

          <div className="settings-scroll">
            <main
              className={`settings-content is-sectioned${(section === "data" || Boolean(matchedCards?.has("devIntegrations"))) && showMotionDebug ? " is-wide" : ""}`}
            >
              {matchedCards && (
                <div className="search-results-banner" role="status">
                  <span>{t("settings.searchCount", { count: matchedCards.size })}</span>
                  <button type="button" className="btn btn-xs" onClick={() => setSearchQuery("")}>
                    {t("settings.searchClearAria")}
                  </button>
                </div>
              )}

              {matchedCards && matchedCards.size === 0 && (
                <section className="settings-card search-empty-card">
                  <span>{t("settings.searchEmpty", { q: searchQuery.trim() })}</span>
                  <button type="button" className="btn" onClick={() => setSearchQuery("")}>
                    {t("settings.searchClearAria")}
                  </button>
                </section>
              )}

              {/* 1. General & Appearance */}
              {showCard("general") && (
                <section className="settings-card">
                  <div className="card-header">
                    <h2 className="card-title">
                      <span className="card-dot" />
                      {t("settings.navGeneral")}
                    </h2>
                  </div>
                  <div className="setting-list">
                    <div className="setting-row">
                      <div className="setting-info">
                        <span className="setting-name">{t("settings.appearance.languageName")}</span>
                        <span className="setting-desc">{t("settings.appearance.languageDesc")}</span>
                      </div>
                      <select
                        className="select-control"
                        aria-label={t("settings.appearance.languageAria")}
                        value={settings.language || "system"}
                        onChange={(e) =>
                          patchSettings({ language: e.target.value as LanguageMode })
                        }
                      >
                        {LANGUAGE_OPTIONS.map((opt) => (
                          <option key={opt.value} value={opt.value}>
                            {t(opt.labelKey)}
                          </option>
                        ))}
                      </select>
                    </div>

                    <div className="setting-row">
                      <div className="setting-info">
                        <span className="setting-name">{t("settings.appearance.themeModeName")}</span>
                        <span className="setting-desc">{t("settings.appearance.themeModeDesc")}</span>
                      </div>
                      <div className="mode-segment" role="group" aria-label={t("settings.appearance.themeModeAria")}>
                        {(
                          [
                            { value: "system", label: t("settings.appearance.system") },
                            { value: "light", label: t("settings.appearance.light") },
                            { value: "dark", label: t("settings.appearance.dark") },
                          ] as const
                        ).map((opt) => (
                          <button
                            key={opt.value}
                            type="button"
                            className={`mode-seg-btn${appearance === opt.value ? " is-active" : ""}`}
                            {...toggleButtonAriaProps(appearance === opt.value)}
                            onClick={() => patchSettings({ appearance: opt.value })}
                          >
                            {opt.label}
                          </button>
                        ))}
                      </div>
                    </div>

                    <div className="setting-row">
                      <div className="setting-info">
                        <span className="setting-name">{t("settings.backup.openAtLoginName")}</span>
                        <span className="setting-desc">{t("settings.backup.openAtLoginDesc")}</span>
                      </div>
                      <Switch
                        label={t("settings.backup.openAtLoginName")}
                        checked={settings.openAtLogin}
                        onChange={(v) => patchSettings({ openAtLogin: v })}
                      />
                    </div>

                    <div className="setting-row">
                      <div className="setting-info">
                        <span className="setting-name">{t("settings.appearance.petSizeName")}</span>
                        <span className="setting-desc">
                          {windowState?.miniMode
                            ? t("settings.appearance.petSizeDescMini", { pct: defaultPetScalePct })
                            : t("settings.appearance.petSizeDescNormal", { pct: defaultPetScalePct })}
                        </span>
                      </div>
                      <div className="inline-controls is-nowrap">
                        <input
                          type="range"
                          aria-label={t("settings.appearance.petSizeSliderAria")}
                          className="volume-slider"
                          min={60}
                          max={180}
                          step={5}
                          value={petScalePct}
                          style={{
                            "--slider-pct": `${Math.round(((petScalePct - 60) / 120) * 100)}%`,
                          } as React.CSSProperties}
                          onChange={(e) => void handleSetPetScale(Number(e.target.value) / 100, false)}
                        />
                        <span className="volume-value tabular-nums">{petScalePct}%</span>
                        <button
                          type="button"
                          className="btn"
                          disabled={Math.abs(petScale - defaultPetScale) < 0.015}
                          onClick={() => void handleSetPetScale(defaultPetScale, true)}
                        >
                          {t("common.reset")}
                        </button>
                        <button
                          type="button"
                          className="btn"
                          title={t("settings.danger.resetPosDesc")}
                          onClick={() => void handleResetPetPosition()}
                        >
                          {t("settings.danger.resetPosBtn")}
                        </button>
                      </div>
                    </div>

                    <div className="setting-row">
                      <div className="setting-info">
                        <span className="setting-name">{t("settings.appearance.petOpacityName")}</span>
                        <span className="setting-desc">{t("settings.appearance.petOpacityDesc")}</span>
                      </div>
                      <div className="inline-controls is-nowrap">
                        <input
                          type="range"
                          aria-label={t("settings.appearance.petOpacitySliderAria")}
                          className="volume-slider"
                          min={60}
                          max={100}
                          step={5}
                          value={petOpacityPct}
                          style={{
                            "--slider-pct": `${Math.round(((petOpacityPct - 60) / 40) * 100)}%`,
                          } as React.CSSProperties}
                          onChange={(e) =>
                            patchSettings({ petOpacity: Number(e.target.value) / 100 })
                          }
                        />
                        <span className="volume-value tabular-nums">{petOpacityPct}%</span>
                        <button
                          type="button"
                          className="btn"
                          disabled={petOpacityPct >= 100}
                          onClick={() => patchSettings({ petOpacity: 1.0 })}
                        >
                          {t("common.reset")}
                        </button>
                      </div>
                    </div>

                    <div className="setting-row theme-picker-row">
                      <div className="theme-picker-head">
                        <div className="setting-info">
                          <span className="setting-name">{t("settings.appearance.themePacksName")}</span>
                          <span className="setting-desc">{t("settings.appearance.themePacksDesc")}</span>
                        </div>
                        <div className="inline-controls">
                          <button
                            type="button"
                            className="btn btn-primary"
                            disabled={importingTheme}
                            onClick={() => void handleImportThemeZip()}
                          >
                            {importingTheme ? t("settings.appearance.importing") : t("settings.appearance.importZip")}
                          </button>
                          <button type="button" className="btn" onClick={handleOpenThemesDir}>
                            {t("settings.appearance.themesDir")}
                          </button>
                        </div>
                      </div>

                      <div className="theme-card-grid" role="radiogroup" aria-label={t("settings.appearance.themePickerAria")}>
                        {themes.map((th, themeIdx) => {
                          const isActive = settings.activeTheme === th.id;
                          const previewUrl = th.preview
                            ? buildAssetUrl(th.id, th.preview, themeVersion)
                            : "";
                          const isVid = th.preview ? isVideoMedia(th.preview) : false;
                          const accent = th.primaryColor || "var(--brand-pink)";
                          const isCustom = Boolean(
                            th.source && th.source !== "builtin" && th.source !== "embedded",
                          );
                          return (
                            <button
                              key={th.id}
                              type="button"
                              role="radio"
                              aria-checked={isActive}
                              className={`theme-card${isActive ? " is-active" : ""}`}
                              {...themeRadioRoving.getItemProps(themeIdx)}
                              onClick={() => {
                                if (!isActive) {
                                  patchSettings({ activeTheme: th.id });
                                }
                              }}
                            >
                              <div
                                className="theme-card-thumb"
                                style={{ "--theme-accent": accent } as React.CSSProperties}
                              >
                                {previewUrl ? (
                                  isVid ? (
                                    <video
                                      className="theme-card-img"
                                      src={previewUrl}
                                      autoPlay={!prefersReducedMotion}
                                      loop
                                      muted
                                      playsInline
                                      preload="auto"
                                    />
                                  ) : (
                                    <img
                                      className="theme-card-img"
                                      src={previewUrl}
                                      alt={th.name}
                                      loading="lazy"
                                      draggable={false}
                                    />
                                  )
                                ) : (
                                  <span
                                    className="theme-card-swatch"
                                    style={{ background: accent }}
                                    aria-hidden="true"
                                  />
                                )}
                              </div>

                              <div className="theme-card-body">
                                <div className="theme-card-top">
                                  <span className="theme-card-name" title={th.name}>{th.name}</span>
                                </div>
                                <span className="theme-card-desc">
                                  {th.description || t("settings.appearance.themeFallbackDesc")}
                                </span>
                                <div className="theme-card-footer">
                                  <span className="theme-card-author">by {th.author || "Maidoro"}</span>
                                  {isActive ? (
                                    <span className="theme-card-badge is-active">{t("settings.appearance.badgeActive")}</span>
                                  ) : (
                                    <span className="theme-card-badge">
                                      {isCustom ? t("settings.appearance.badgeCustom") : t("settings.appearance.badgeBuiltin")}
                                    </span>
                                  )}
                                </div>
                              </div>
                            </button>
                          );
                        })}
                      </div>
                    </div>
                  </div>
                </section>
              )}

              {/* 2. Focus & Breaks */}
              {showCard("rhythm") && (
                <section className="settings-card">
                  <div className="card-header">
                    <h2 className="card-title">
                      <span className="card-dot" />
                      {t("settings.rhythm.title")}
                    </h2>
                    <div className="inline-controls is-nowrap">
                      <span className="card-hint">
                        {isTimerActive ? t("settings.rhythm.hintActive") : t("settings.rhythm.hintAutoSave")}
                      </span>
                      {isRhythmModified && (
                        <button
                          type="button"
                          className="btn btn-xs"
                          onClick={handleResetRhythmDefaults}
                        >
                          {t("common.resetDefault")}
                        </button>
                      )}
                    </div>
                  </div>

                  {isTimerActive && (
                    <div className="settings-inline-notice is-amber" role="status">
                      {t("settings.rhythm.activeNotice")}
                    </div>
                  )}

                  <div className="preset-row">
                    {RHYTHM_PRESETS.map((preset) => {
                      const isMatched =
                        !isStopwatchMode &&
                        settings.focusMinutes === preset.focusMinutes &&
                        settings.shortBreakMinutes === preset.shortBreakMinutes &&
                        settings.longBreakMinutes === preset.longBreakMinutes;
                      return (
                        <button
                          key={preset.id}
                          type="button"
                          className={`preset-btn${isMatched ? " is-active" : ""}`}
                          {...toggleButtonAriaProps(isMatched)}
                          onClick={() => handleApplyPreset(preset)}
                        >
                          <span className="preset-label">{t(preset.labelKey)}</span>
                          <span className="preset-sub">{t(preset.subKey)}</span>
                        </button>
                      );
                    })}
                  </div>

                  <div className="duration-grid">
                    <NumberStepper
                      label={t("settings.rhythm.focusLabel")}
                      unit={
                        isStopwatchMode
                          ? t("settings.rhythm.focusUnitStopwatch")
                          : t("settings.rhythm.focusUnitCountdown")
                      }
                      value={settings.focusMinutes}
                      min={1}
                      max={180}
                      onChange={(v) => patchSettings({ focusMinutes: v })}
                    />
                    <NumberStepper
                      label={t("settings.rhythm.shortBreakLabel")}
                      unit={t("settings.rhythm.shortBreakUnit")}
                      value={settings.shortBreakMinutes}
                      min={1}
                      max={60}
                      onChange={(v) => patchSettings({ shortBreakMinutes: v })}
                    />
                    <NumberStepper
                      label={t("settings.rhythm.longBreakLabel")}
                      unit={t("settings.rhythm.longBreakUnit")}
                      value={settings.longBreakMinutes}
                      min={1}
                      max={90}
                      onChange={(v) => patchSettings({ longBreakMinutes: v })}
                    />
                    <NumberStepper
                      label={t("settings.rhythm.roundsLabel")}
                      unit={t("settings.rhythm.roundsUnit")}
                      value={settings.roundsBeforeLongBreak}
                      min={1}
                      max={12}
                      onChange={(v) => patchSettings({ roundsBeforeLongBreak: v })}
                    />
                    <AccessibleField
                      label={t("settings.rhythm.dailyGoalLabel")}
                      description={t("settings.rhythm.dailyGoalUnit")}
                      className="duration-item duration-item-wide"
                      labelWrapperClassName=""
                      labelClassName="duration-label"
                      descriptionClassName="duration-unit"
                      descriptionAs="div"
                    >
                      {({ id, descriptionId }) => (
                        <div className="goal-wide-controls">
                          <div className="goal-quick-pills">
                            {DAILY_GOAL_PRESETS.map((m) => (
                              <button
                                key={m}
                                type="button"
                                className={`goal-quick-pill${dailyGoalMinutes === m ? " is-active" : ""}`}
                                {...toggleButtonAriaProps(dailyGoalMinutes === m)}
                                onClick={() => patchSettings({ dailyGoalMinutes: m })}
                              >
                                {m}m
                              </button>
                            ))}
                          </div>
                          <div className="stepper">
                            <button
                              type="button"
                              className="stepper-btn"
                              aria-label={t("settings.rhythm.dailyGoalDec")}
                              onClick={() =>
                                patchSettings({ dailyGoalMinutes: clamp(dailyGoalMinutes - 5, 15, 720) })
                              }
                            >
                              -
                            </button>
                            <input
                              id={id}
                              type="number"
                              className="stepper-input tabular-nums"
                              aria-describedby={descriptionId}
                              min={15}
                              max={720}
                              value={dailyGoalMinutes}
                              onChange={(e) => {
                                const v = Number(e.target.value);
                                if (!Number.isNaN(v)) {
                                  patchSettings({ dailyGoalMinutes: clamp(Math.round(v), 15, 720) });
                                }
                              }}
                            />
                            <button
                              type="button"
                              className="stepper-btn"
                              aria-label={t("settings.rhythm.dailyGoalInc")}
                              onClick={() =>
                                patchSettings({ dailyGoalMinutes: clamp(dailyGoalMinutes + 5, 15, 720) })
                              }
                            >
                              +
                            </button>
                          </div>
                        </div>
                      )}
                    </AccessibleField>
                  </div>

                  <div className="setting-list rhythm-flow-list">
                    <div className={`setting-row${isStopwatchMode ? " is-disabled" : ""}`}>
                      <div className="setting-info">
                        <span className="setting-name">{t("settings.rhythm.autoBreakName")}</span>
                        <span className="setting-desc">
                          {isStopwatchMode
                            ? t("settings.rhythm.countdownOnlyHint")
                            : t("settings.rhythm.autoBreakDesc")}
                        </span>
                      </div>
                      <Switch
                        label={t("settings.rhythm.autoBreakName")}
                        checked={settings.autoStartBreak}
                        disabled={isStopwatchMode}
                        onChange={(v) => patchSettings({ autoStartBreak: v })}
                      />
                    </div>
                    <div className="setting-row">
                      <div className="setting-info">
                        <span className="setting-name">{t("settings.rhythm.autoFocusName")}</span>
                        <span className="setting-desc">{t("settings.rhythm.autoFocusDesc")}</span>
                      </div>
                      <Switch
                        label={t("settings.rhythm.autoFocusName")}
                        checked={settings.autoStartFocus}
                        onChange={(v) => patchSettings({ autoStartFocus: v })}
                      />
                    </div>
                    <div className={`setting-row${isStopwatchMode ? " is-disabled" : ""}`}>
                      <div className="setting-info">
                        <span className="setting-name">{t("settings.rhythm.overtimeName")}</span>
                        <span className="setting-desc">
                          {isStopwatchMode
                            ? t("settings.rhythm.countdownOnlyHint")
                            : t("settings.rhythm.overtimeDesc")}
                        </span>
                      </div>
                      <Switch
                        label={t("settings.rhythm.overtimeName")}
                        checked={Boolean(settings.overtimeEnabled)}
                        disabled={isStopwatchMode}
                        onChange={(v) => patchSettings({ overtimeEnabled: v })}
                      />
                    </div>
                    <div className="setting-row">
                      <div className="setting-info">
                        <span className="setting-name">{t("settings.rhythm.autoPauseName")}</span>
                        <span className="setting-desc">{t("settings.rhythm.autoPauseDesc")}</span>
                      </div>
                      <Switch
                        label={t("settings.rhythm.autoPauseName")}
                        checked={autoPauseEnabled}
                        onChange={(v) => patchAutoPause({ pauseOnLock: v, pauseOnIdle: v })}
                      />
                    </div>
                  </div>
                  {autoPauseEnabled && (
                    <div className="duration-grid rhythm-idle-grid">
                      <NumberStepper
                        label={t("settings.rhythm.idlePauseLabel")}
                        unit={t("settings.rhythm.idlePauseUnit")}
                        value={autoPause.idlePauseMinutes}
                        min={1}
                        max={30}
                        onChange={(v) => patchAutoPause({ idlePauseMinutes: v })}
                      />
                    </div>
                  )}
                </section>
              )}

              {showCard("breakGuide") && (
                <section className="settings-card">
                  <div className="card-header">
                    <h2 className="card-title">
                      <span className="card-dot is-cyan" />
                      {t("settings.breakGuide.title")}
                    </h2>
                    <div className="inline-controls is-nowrap">
                      <span className="card-hint">
                        {breakGuide.mode === "off"
                          ? t("settings.breakGuide.statusOff")
                          : breakGuide.mode === "mask"
                            ? t("settings.breakGuide.statusMask")
                            : t("settings.breakGuide.statusCard")}
                      </span>
                      {breakGuide.mode !== "off" && (
                        <button
                          type="button"
                          className="btn btn-xs"
                          onClick={() => {
                            void PreviewBreakGuide().catch(() => {});
                          }}
                        >
                          {t("settings.breakGuide.previewBtn")}
                        </button>
                      )}
                    </div>
                  </div>

                  <div className="mode-bar">
                    <div className="mode-segment" role="group" aria-label={t("settings.breakGuide.modeAria")}>
                      {(["off", "card", "mask"] as BreakGuideMode[]).map((mode) => (
                        <button
                          key={mode}
                          type="button"
                          className={`mode-seg-btn${breakGuide.mode === mode ? " is-active" : ""}`}
                          {...toggleButtonAriaProps(breakGuide.mode === mode)}
                          onClick={() => patchBreakGuide({ mode })}
                        >
                          {mode === "off"
                            ? t("settings.breakGuide.modeOff")
                            : mode === "mask"
                              ? t("settings.breakGuide.modeMask")
                              : t("settings.breakGuide.modeCard")}
                        </button>
                      ))}
                    </div>
                    <span className="mode-hint">
                      {breakGuide.mode === "off"
                        ? t("settings.breakGuide.modeHintOff")
                        : breakGuide.mode === "mask"
                          ? t("settings.breakGuide.modeHintMask")
                          : t("settings.breakGuide.modeHintCard")}
                    </span>
                  </div>

                  {breakGuide.mode !== "off" && (
                    <div
                      className="preset-row is-two"
                      role="group"
                      aria-label={t("settings.breakGuide.kindAria")}
                    >
                      {(["breathing", "eyeRest"] as BreakGuideKind[]).map((kind) => (
                        <button
                          key={kind}
                          type="button"
                          className={`preset-btn${breakGuide.kind === kind ? " is-active" : ""}`}
                          {...toggleButtonAriaProps(breakGuide.kind === kind)}
                          onClick={() => patchBreakGuide({ kind })}
                        >
                          <span className="preset-label">
                            {kind === "eyeRest"
                              ? t("settings.breakGuide.kindEyeRest")
                              : t("settings.breakGuide.kindBreathing")}
                          </span>
                          <span className="preset-sub">
                            {kind === "eyeRest"
                              ? t("settings.breakGuide.kindEyeRestSub")
                              : t("settings.breakGuide.kindBreathingSub")}
                          </span>
                        </button>
                      ))}
                    </div>
                  )}
                </section>
              )}

              {showCard("focusManage") && (
                <section className="settings-card">
                  <div className="collapsible-bar">
                    <button
                      type="button"
                      className="collapsible-toggle"
                      aria-expanded={showFocusManage || Boolean(matchedCards?.has("focusManage"))}
                      onClick={() => setShowFocusManage((v) => !v)}
                    >
                      <span>
                        {t("settings.focusManage.toggle", {
                          profiles: profiles.length,
                          tags: tags.length,
                        })}
                      </span>
                      <span className="collapsible-chevron">
                        {showFocusManage || Boolean(matchedCards?.has("focusManage"))
                          ? t("common.collapse")
                          : t("common.expand")}
                      </span>
                    </button>
                  </div>

                  {(showFocusManage || Boolean(matchedCards?.has("focusManage"))) && (
                    <div className="dev-integrations-stack">
                      <div ref={profilesSectionRef}>
                        <div className="card-header">
                          <h3 className="card-title">
                            <span className="card-dot" />
                            {t("settings.profiles.title")}
                          </h3>
                          <div className="inline-controls is-nowrap">
                            <span className="card-hint">
                              {t("settings.profiles.countHint", { count: profiles.length })}
                            </span>
                            <button
                              type="button"
                              className="btn btn-xs btn-primary"
                              disabled={profileBusy || profiles.length >= 16}
                              onClick={() => {
                                setConfirmDeleteProfileId(null);
                                setEditingProfile(blankFocusProfile());
                              }}
                            >
                              {t("settings.profiles.addBtn")}
                            </button>
                          </div>
                        </div>
                        <p className="card-hint profile-card-hint">{t("settings.profiles.hint")}</p>

                        {profiles.length === 0 && !editingProfile ? (
                          <div className="settings-inline-notice">{t("settings.profiles.empty")}</div>
                        ) : (
                          <div className="profile-list">
                            {profiles.map((profile) => {
                              const isActive = profile.id === activeProfileId;
                              const customized = isActive && activeProfileCustomized;
                              const name = profileDisplayName(profile);
                              const durationLabel =
                                profile.timerMode === "stopwatch"
                                  ? t("settings.profiles.metaFlow")
                                  : `${profile.focusMinutes}/${profile.shortBreakMinutes}`;
                              return (
                                <div
                                  key={profile.id}
                                  className={`profile-row${isActive ? " is-active" : ""}`}
                                >
                                  <div className="profile-row-main">
                                    <div className="profile-row-title">
                                      <span className="profile-row-name">{name}</span>
                                      {isActive && (
                                        <span className="profile-badge">{t("settings.profiles.badgeActive")}</span>
                                      )}
                                      {customized && (
                                        <span
                                          className="profile-badge is-amber"
                                          title={t("settings.profiles.customizedHint")}
                                        >
                                          {t("settings.profiles.badgeCustomized")}
                                        </span>
                                      )}
                                    </div>
                                    <div className="profile-row-meta">
                                      <span className="profile-chip">{durationLabel}</span>
                                      {profile.tag ? (
                                        <span className="profile-chip">#{profile.tag}</span>
                                      ) : null}
                                      <span className="profile-chip">
                                        {profile.ambient.enabled
                                          ? t("settings.profiles.chipAmbientOn")
                                          : t("settings.profiles.chipAmbientOff")}
                                      </span>
                                      <span className="profile-chip">
                                        {profile.focusGuardEnabled
                                          ? t("settings.profiles.chipGuardOn")
                                          : t("settings.profiles.chipGuardOff")}
                                      </span>
                                    </div>
                                  </div>
                                  <div className="profile-row-actions">
                                    {customized && (
                                      <button
                                        type="button"
                                        className="btn btn-xs btn-soft-primary"
                                        disabled={profileBusy}
                                        title={t("settings.profiles.customizedHint")}
                                        onClick={() => void handleApplyProfile(profile, true)}
                                      >
                                        {t("settings.profiles.reapply")}
                                      </button>
                                    )}
                                    <button
                                      type="button"
                                      className="btn btn-xs btn-ghost"
                                      disabled={profileBusy}
                                      onClick={() => {
                                        setConfirmDeleteProfileId(null);
                                        setEditingProfile({
                                          ...profile,
                                          ambient: {
                                            ...profile.ambient,
                                            tracks: cloneProfileTracks(profile.ambient.tracks),
                                          },
                                        });
                                      }}
                                    >
                                      {t("settings.profiles.edit")}
                                    </button>
                                    <button
                                      type="button"
                                      className={`btn btn-xs ${confirmDeleteProfileId === profile.id ? "is-danger" : "btn-ghost is-danger-hover"}`}
                                      disabled={profileBusy}
                                      onClick={() => void handleDeleteProfile(profile)}
                                    >
                                      {confirmDeleteProfileId === profile.id
                                        ? t("settings.profiles.deleteConfirm")
                                        : t("settings.profiles.delete")}
                                    </button>
                                  </div>
                                </div>
                              );
                            })}
                          </div>
                        )}

                        {editingProfile && (
                          <div className="profile-editor">
                            <AccessibleField
                              label={t("settings.profiles.nameLabel")}
                              className="setting-row"
                              labelWrapperClassName="setting-info"
                              labelClassName="setting-name"
                            >
                              {({ id }) => (
                                <input
                                  id={id}
                                  type="text"
                                  className="tag-add-input profile-name-input"
                                  maxLength={32}
                                  placeholder={t("settings.profiles.namePlaceholder")}
                                  value={editingProfile.name}
                                  onChange={(e) =>
                                    setEditingProfile({ ...editingProfile, name: e.target.value })
                                  }
                                />
                              )}
                            </AccessibleField>
                            <div className="mode-bar">
                              <div className="mode-segment" role="group" aria-label={t("settings.profiles.timerMode")}>
                                <button
                                  type="button"
                                  className={`mode-seg-btn${editingProfile.timerMode !== "stopwatch" ? " is-active" : ""}`}
                                  {...toggleButtonAriaProps(editingProfile.timerMode !== "stopwatch")}
                                  onClick={() =>
                                    setEditingProfile({ ...editingProfile, timerMode: "countdown" })
                                  }
                                >
                                  {t("settings.rhythm.modeCountdown")}
                                </button>
                                <button
                                  type="button"
                                  className={`mode-seg-btn${editingProfile.timerMode === "stopwatch" ? " is-active" : ""}`}
                                  {...toggleButtonAriaProps(editingProfile.timerMode === "stopwatch")}
                                  onClick={() =>
                                    setEditingProfile({ ...editingProfile, timerMode: "stopwatch" })
                                  }
                                >
                                  {t("settings.rhythm.modeStopwatch")}
                                </button>
                              </div>
                              {!editingProfile.id && (
                                <button
                                  type="button"
                                  className="btn btn-xs"
                                  onClick={() =>
                                    setEditingProfile(
                                      profileFromSettings(settings, editingProfile.id, editingProfile.name),
                                    )
                                  }
                                >
                                  {t("settings.profiles.fillCurrent")}
                                </button>
                              )}
                            </div>

                            <div className="duration-grid">
                              <NumberStepper
                                label={t("settings.rhythm.focusLabel")}
                                unit={
                                  editingProfile.timerMode === "stopwatch"
                                    ? t("settings.rhythm.focusUnitStopwatch")
                                    : t("settings.rhythm.focusUnitCountdown")
                                }
                                value={editingProfile.focusMinutes}
                                min={1}
                                max={180}
                                onChange={(v) => setEditingProfile({ ...editingProfile, focusMinutes: v })}
                              />
                              <NumberStepper
                                label={t("settings.rhythm.shortBreakLabel")}
                                unit={t("settings.rhythm.shortBreakUnit")}
                                value={editingProfile.shortBreakMinutes}
                                min={1}
                                max={60}
                                onChange={(v) =>
                                  setEditingProfile({ ...editingProfile, shortBreakMinutes: v })
                                }
                              />
                              <NumberStepper
                                label={t("settings.rhythm.longBreakLabel")}
                                unit={t("settings.rhythm.longBreakUnit")}
                                value={editingProfile.longBreakMinutes}
                                min={1}
                                max={90}
                                onChange={(v) =>
                                  setEditingProfile({ ...editingProfile, longBreakMinutes: v })
                                }
                              />
                              <NumberStepper
                                label={t("settings.rhythm.roundsLabel")}
                                unit={t("settings.rhythm.roundsUnit")}
                                value={editingProfile.roundsBeforeLongBreak}
                                min={1}
                                max={12}
                                onChange={(v) =>
                                  setEditingProfile({ ...editingProfile, roundsBeforeLongBreak: v })
                                }
                              />
                            </div>

                            <div className="setting-row">
                              <div className="setting-info">
                                <span className="setting-name">{t("settings.profiles.tagLabel")}</span>
                              </div>
                              <div className="profile-tag-pills">
                                <button
                                  type="button"
                                  className={`goal-quick-pill${!editingProfile.tag ? " is-active" : ""}`}
                                  {...toggleButtonAriaProps(!editingProfile.tag)}
                                  onClick={() => setEditingProfile({ ...editingProfile, tag: "" })}
                                >
                                  {t("settings.profiles.tagNone")}
                                </button>
                                {tags.map((tag) => (
                                  <button
                                    key={tag}
                                    type="button"
                                    className={`goal-quick-pill${editingProfile.tag === tag ? " is-active" : ""}`}
                                    {...toggleButtonAriaProps(editingProfile.tag === tag)}
                                    onClick={() => setEditingProfile({ ...editingProfile, tag })}
                                  >
                                    #{tag}
                                  </button>
                                ))}
                              </div>
                            </div>

                            <div className="setting-list">
                              <div className="setting-row">
                                <div className="setting-info">
                                  <span className="setting-name">{t("settings.profiles.ambientLabel")}</span>
                                </div>
                                <Switch
                                  label={t("settings.profiles.ambientLabel")}
                                  checked={editingProfile.ambient.enabled}
                                  onChange={(v) =>
                                    setEditingProfile({
                                      ...editingProfile,
                                      ambient: { ...editingProfile.ambient, enabled: v },
                                    })
                                  }
                                />
                              </div>
                              {editingProfile.ambient.enabled && (
                                <div className="profile-track-grid">
                                  {PROFILE_TRACK_IDS.map((id) => {
                                    const meta = AMBIENT_TRACK_I18N[id];
                                    const label = t(meta.labelKey);
                                    const vol = clamp(editingProfile.ambient.tracks[id] ?? 0, 0, 1);
                                    return (
                                      <div key={id} className="profile-track-row">
                                        <span className="profile-track-label">{label}</span>
                                        <input
                                          type="range"
                                          className="volume-slider"
                                          aria-label={t("settings.ambient.trackVolumeAria", { label })}
                                          min={0}
                                          max={100}
                                          step={5}
                                          value={Math.round(vol * 100)}
                                          style={{ "--slider-pct": `${Math.round(vol * 100)}%` } as React.CSSProperties}
                                          onChange={(e) =>
                                            setEditingProfile({
                                              ...editingProfile,
                                              ambient: {
                                                ...editingProfile.ambient,
                                                tracks: {
                                                  ...editingProfile.ambient.tracks,
                                                  [id]: Number(e.target.value) / 100,
                                                },
                                              },
                                            })
                                          }
                                        />
                                        <span className="volume-value tabular-nums">{Math.round(vol * 100)}%</span>
                                      </div>
                                    );
                                  })}
                                </div>
                              )}
                              <div className="setting-row">
                                <div className="setting-info">
                                  <span className="setting-name">{t("settings.profiles.tickingLabel")}</span>
                                </div>
                                <Switch
                                  label={t("settings.profiles.tickingLabel")}
                                  checked={Boolean(editingProfile.ambient.tickingEnabled)}
                                  onChange={(v) =>
                                    setEditingProfile({
                                      ...editingProfile,
                                      ambient: { ...editingProfile.ambient, tickingEnabled: v },
                                    })
                                  }
                                />
                              </div>
                              <div className="setting-row">
                                <div className="setting-info">
                                  <span className="setting-name">{t("settings.profiles.guardLabel")}</span>
                                </div>
                                <Switch
                                  label={t("settings.profiles.guardLabel")}
                                  checked={editingProfile.focusGuardEnabled}
                                  onChange={(v) =>
                                    setEditingProfile({ ...editingProfile, focusGuardEnabled: v })
                                  }
                                />
                              </div>
                            </div>

                            <div className="profile-editor-actions">
                              <button
                                type="button"
                                className="btn"
                                onClick={() => setEditingProfile(null)}
                              >
                                {t("settings.profiles.cancelBtn")}
                              </button>
                              <button
                                type="button"
                                className="btn btn-primary"
                                disabled={profileBusy || !editingProfile.name.trim()}
                                onClick={() => void handleSaveProfile()}
                              >
                                {t("settings.profiles.saveBtn")}
                              </button>
                            </div>
                          </div>
                        )}
                      </div>

                      <div ref={tagsSectionRef} className="setting-list is-divided">
                        <div className="card-header">
                          <h3 className="card-title">
                            <span className="card-dot is-cyan" />
                            {t("settings.tags.title")}
                          </h3>
                          <span className="card-hint">
                            {t("settings.tags.countHint", { count: tags.length })}
                          </span>
                        </div>

                        <div className="tag-chip-list">
                          {tags.length === 0 ? (
                            <span className="card-hint">{t("settings.tags.empty")}</span>
                          ) : (
                            tags.map((tag) => (
                              <div key={tag} className="tag-chip-group">
                                <span className="tag-chip-static">#{tag}</span>
                                <button
                                  type="button"
                                  className="tag-chip-remove"
                                  aria-label={t("settings.tags.removeAria", { tag })}
                                  title={t("settings.tags.removeTitle")}
                                  onClick={() => handleRemoveTag(tag)}
                                >
                                  ×
                                </button>
                              </div>
                            ))
                          )}
                        </div>

                        <form
                          className="tag-add-form"
                          onSubmit={(e) => {
                            e.preventDefault();
                            handleAddTag();
                          }}
                        >
                          <AccessibleField label={t("settings.tags.inputAria")} hideLabel>
                            {({ id }) => (
                              <input
                                id={id}
                                type="text"
                                className="tag-add-input"
                                maxLength={20}
                                placeholder={t("settings.tags.placeholder")}
                                value={newTagInput}
                                onChange={(e) => setNewTagInput(e.target.value)}
                              />
                            )}
                          </AccessibleField>
                          <button
                            type="submit"
                            className="btn btn-primary"
                            disabled={!newTagInput.trim()}
                          >
                            {t("settings.tags.addBtn")}
                          </button>
                        </form>
                      </div>
                    </div>
                  )}
                </section>
              )}

              {/* 3. Sound & Media */}
              {showCard("sound") && (
                <section className="settings-card">
                  <div className="card-header">
                    <h2 className="card-title">
                      <span className="card-dot" />
                      {t("settings.sound.title")}
                    </h2>
                    <div className="inline-controls is-nowrap">
                      <span className="card-hint">
                        {settings.soundEnabled ? t("settings.sound.statusOn") : t("settings.sound.statusMuted")}
                      </span>
                      {isSoundModified && (
                        <button
                          type="button"
                          className="btn btn-xs"
                          onClick={handleResetSoundDefaults}
                        >
                          {t("common.resetDefault")}
                        </button>
                      )}
                    </div>
                  </div>
                  <div className="setting-list">
                    <div className="setting-row">
                      <div className="setting-info">
                        <span className="setting-name">{t("settings.sound.enableName")}</span>
                        <span className="setting-desc">{t("settings.sound.enableDesc")}</span>
                      </div>
                      <Switch
                        label={t("settings.sound.enableName")}
                        checked={settings.soundEnabled}
                        onChange={(v) => patchSettings({ soundEnabled: v })}
                      />
                    </div>

                    <div className={`setting-row${!settings.soundEnabled ? " is-disabled" : ""}`}>
                      <div className="setting-info">
                        <span className="setting-name">{t("settings.sound.volumeName")}</span>
                        <span className="setting-desc">
                          {settings.soundEnabled
                            ? t("settings.sound.volumeDescOn")
                            : t("settings.sound.volumeDescOff")}
                        </span>
                      </div>
                      <div className="inline-controls is-nowrap">
                        <input
                          type="range"
                          aria-label={t("settings.sound.volumeName")}
                          className="volume-slider"
                          disabled={!settings.soundEnabled}
                          min={0}
                          max={100}
                          step={5}
                          value={Math.round(clamp(settings.soundVolume, 0, 1) * 100)}
                          style={{
                            "--slider-pct": `${Math.round(clamp(settings.soundVolume, 0, 1) * 100)}%`,
                          } as React.CSSProperties}
                          onChange={(e) =>
                            patchSettings({ soundVolume: Number(e.target.value) / 100 })
                          }
                        />
                        <span className="volume-value tabular-nums">
                          {Math.round(clamp(settings.soundVolume, 0, 1) * 100)}%
                        </span>
                        <button
                          type="button"
                          className="btn"
                          disabled={!settings.soundEnabled}
                          onClick={handlePreviewSound}
                        >
                          {t("settings.sound.previewBtn")}
                        </button>
                      </div>
                    </div>

                    <div className={`setting-row${!settings.soundEnabled ? " is-disabled" : ""}`}>
                      <div className="setting-info">
                        <span className="setting-name">{t("settings.sound.fadeInName")}</span>
                        <span className="setting-desc">
                          {settings.soundEnabled
                            ? t("settings.sound.fadeInDesc")
                            : t("settings.sound.fadeInDescOff")}
                        </span>
                      </div>
                      <Switch
                        label={t("settings.sound.fadeInName")}
                        checked={Boolean(settings.soundFadeIn)}
                        disabled={!settings.soundEnabled}
                        onChange={(v) => patchSettings({ soundFadeIn: v, soundFadeInSec: 2.0 })}
                      />
                    </div>
                  </div>
                </section>
              )}

              {showCard("ambient") && (
                <section className="settings-card">
                  <div className="card-header">
                    <h2 className="card-title">
                      <span className="card-dot is-cyan" />
                      {t("settings.ambient.title")}
                    </h2>
                    <span className="card-hint">
                      {!ambient.enabled
                        ? t("settings.ambient.statusOff")
                        : ambient.followFocus && state.timer.state !== "focus"
                          ? t("settings.ambient.statusFollowFocus")
                          : t("settings.ambient.statusPlaying")}
                    </span>
                  </div>
                  <p className="card-hint profile-card-hint">{t("settings.ambient.quickHint")}</p>

                  <div className="setting-list">
                    <div className="setting-row">
                      <div className="setting-info">
                        <span className="setting-name">{t("settings.ambient.followFocusName")}</span>
                        <span className="setting-desc">{t("settings.ambient.followFocusDesc")}</span>
                      </div>
                      <Switch
                        label={t("settings.ambient.followFocusName")}
                        checked={ambient.followFocus}
                        onChange={(v) => patchAmbient({ followFocus: v })}
                      />
                    </div>

                    <div className="setting-row">
                      <div className="setting-info">
                        <span className="setting-name">{t("settings.ambient.masterName")}</span>
                        <span className="setting-desc">{t("settings.ambient.masterDesc")}</span>
                      </div>
                      <div className="inline-controls is-nowrap">
                        <input
                          type="range"
                          className="volume-slider"
                          aria-label={t("settings.ambient.masterAria")}
                          min={0}
                          max={100}
                          step={5}
                          value={Math.round(clamp(ambient.master, 0, 1) * 100)}
                          style={{
                            "--slider-pct": `${Math.round(clamp(ambient.master, 0, 1) * 100)}%`,
                          } as React.CSSProperties}
                          onChange={(e) => patchAmbient({ master: Number(e.target.value) / 100 })}
                        />
                        <span className="volume-value tabular-nums">
                          {Math.round(clamp(ambient.master, 0, 1) * 100)}%
                        </span>
                      </div>
                    </div>
                  </div>

                  <div className="collapsible-bar">
                    <button
                      type="button"
                      className="collapsible-toggle"
                      aria-expanded={showAmbientTracks || Boolean(matchedCards?.has("ambient"))}
                      onClick={() => setShowAmbientTracks((v) => !v)}
                    >
                      <span>{t("settings.ambient.extrasToggle")}</span>
                      <span className="collapsible-chevron">
                        {showAmbientTracks || Boolean(matchedCards?.has("ambient"))
                          ? t("common.collapse")
                          : t("common.expand")}
                      </span>
                    </button>
                  </div>

                  {(showAmbientTracks || Boolean(matchedCards?.has("ambient"))) && (
                    <div className="collapsible-body">
                      <div className="ambient-tracks">
                        {AMBIENT_TRACK_META.map((track) => {
                          const vol = clamp(ambient.tracks[track.id] ?? 0, 0, 1);
                          const pct = Math.round(vol * 100);
                          const isActive = pct > 0;
                          const trMeta = AMBIENT_TRACK_I18N[track.id];
                          const trLabel = trMeta ? t(trMeta.labelKey) : track.label;
                          const trDesc = trMeta ? t(trMeta.descKey) : track.desc;
                          return (
                            <div
                              key={track.id}
                              className={`ambient-track-row${isActive ? " is-active" : ""}`}
                            >
                              <button
                                type="button"
                                className={`ambient-track-toggle${isActive ? " is-on" : ""}`}
                                {...toggleButtonAriaProps(isActive)}
                                title={
                                  isActive
                                    ? t("settings.ambient.muteTrack", { label: trLabel })
                                    : t("settings.ambient.unmuteTrack", { label: trLabel })
                                }
                                aria-label={
                                  isActive
                                    ? t("settings.ambient.muteTrack", { label: trLabel })
                                    : t("settings.ambient.unmuteTrack", { label: trLabel })
                                }
                                onClick={() => handleToggleTrackQuick(track.id)}
                              >
                                <span className="ambient-track-dot" />
                              </button>
                              <div className="ambient-track-info">
                                <span className="ambient-track-name">{trLabel}</span>
                                <span className="ambient-track-desc">{trDesc}</span>
                              </div>
                              <input
                                type="range"
                                className="ambient-track-slider"
                                aria-label={t("settings.ambient.trackVolumeAria", { label: trLabel })}
                                min={0}
                                max={100}
                                step={5}
                                value={pct}
                                style={{ "--slider-pct": `${pct}%` } as React.CSSProperties}
                                onChange={(e) =>
                                  handleTrackVolumeChange(track.id, Number(e.target.value) / 100)
                                }
                              />
                              <span className="ambient-track-val tabular-nums">{pct}%</span>
                            </div>
                          );
                        })}
                      </div>

                      <div className="setting-list is-divided">
                        <div className="setting-row">
                          <div className="setting-info">
                            <span className="setting-name">{t("settings.ambient.tickingName")}</span>
                            <span className="setting-desc">{t("settings.ambient.tickingDesc")}</span>
                          </div>
                          <Switch
                            label={t("settings.ambient.tickingName")}
                            checked={Boolean(ambient.tickingEnabled)}
                            onChange={(v) =>
                              patchAmbient({
                                tickingEnabled: v,
                                tickingVolume:
                                  v && (ambient.tickingVolume ?? 0) <= 0.005 ? 0.35 : ambient.tickingVolume,
                              })
                            }
                          />
                        </div>

                        {Boolean(ambient.tickingEnabled) && (
                          <div className="setting-row">
                            <div className="setting-info">
                              <span className="setting-name">{t("settings.ambient.tickingVolumeName")}</span>
                              <span className="setting-desc">{t("settings.ambient.tickingVolumeDesc")}</span>
                            </div>
                            <div className="inline-controls is-nowrap">
                              <input
                                type="range"
                                className="volume-slider"
                                aria-label={t("settings.ambient.tickingVolumeAria")}
                                min={0}
                                max={100}
                                step={5}
                                value={Math.round(clamp(ambient.tickingVolume ?? 0.35, 0, 1) * 100)}
                                style={{
                                  "--slider-pct": `${Math.round(clamp(ambient.tickingVolume ?? 0.35, 0, 1) * 100)}%`,
                                } as React.CSSProperties}
                                onChange={(e) =>
                                  patchAmbient({ tickingVolume: Number(e.target.value) / 100 })
                                }
                              />
                              <span className="volume-value tabular-nums">
                                {Math.round(clamp(ambient.tickingVolume ?? 0.35, 0, 1) * 100)}%
                              </span>
                            </div>
                          </div>
                        )}
                      </div>

                      <div className="ambient-custom-block">
                        <input
                          ref={customAudioInputRef}
                          type="file"
                          accept=".mp3,.wav,.ogg,.flac,audio/mpeg,audio/wav,audio/ogg,audio/flac"
                          hidden
                          onChange={handleMockCustomFile}
                        />
                        <div className="setting-row ambient-custom-row">
                          <div className="setting-info">
                            <span className="setting-name">{t("settings.ambient.customTrackName")}</span>
                            <span className="setting-desc">{t("settings.ambient.customTrackDesc")}</span>
                            {ambient.customTrackName && (
                              <span className="file-status-chip" title={ambient.customTrackName}>
                                {ambient.customTrackName}
                              </span>
                            )}
                          </div>
                          <div className="inline-controls">
                            <button type="button" className="btn" onClick={() => void handlePickCustomTrack()}>
                              {ambient.customTrackPath
                                ? t("settings.ambient.customTrackReplace")
                                : t("settings.ambient.customTrackPick")}
                            </button>
                            {Boolean(ambient.customTrackPath) && (
                              <button type="button" className="btn btn-ghost" onClick={handleClearCustomTrack}>
                                {t("settings.ambient.customTrackClear")}
                              </button>
                            )}
                          </div>
                        </div>
                        {Boolean(ambient.customTrackPath) && (
                          <div className="setting-row">
                            <div className="setting-info">
                              <span className="setting-name">{t("settings.ambient.customTrackVolumeName")}</span>
                              <span className="setting-desc">{t("settings.ambient.customTrackVolumeDesc")}</span>
                            </div>
                            <div className="inline-controls is-nowrap">
                              <input
                                type="range"
                                className="volume-slider"
                                aria-label={t("settings.ambient.customTrackVolumeAria")}
                                min={0}
                                max={100}
                                step={5}
                                value={Math.round(clamp(ambient.customTrackVolume ?? 0.6, 0, 1) * 100)}
                                style={{
                                  "--slider-pct": `${Math.round(clamp(ambient.customTrackVolume ?? 0.6, 0, 1) * 100)}%`,
                                } as React.CSSProperties}
                                onChange={(e) =>
                                  patchAmbient({ customTrackVolume: Number(e.target.value) / 100 })
                                }
                              />
                              <span className="volume-value tabular-nums">
                                {Math.round(clamp(ambient.customTrackVolume ?? 0.6, 0, 1) * 100)}%
                              </span>
                            </div>
                          </div>
                        )}
                        {(state.customAudioMissing || customTrackStatus === "error") &&
                          Boolean(ambient.customTrackPath) && (
                            <div className="motion-banner is-warn ambient-custom-warn" role="status">
                              {state.customAudioMissing
                                ? t("settings.ambient.customTrackMissing")
                                : t("settings.ambient.customTrackError")}
                            </div>
                          )}
                      </div>
                    </div>
                  )}
                </section>
              )}

              {showCard("media") && (
                <section className="settings-card">
                  <div className="card-header">
                    <h2 className="card-title">
                      <span className="card-dot is-cyan" />
                      {t("settings.media.title")}
                    </h2>
                    <span className="card-hint">{t("settings.media.hint")}</span>
                  </div>
                  <div className="setting-list">
                    <div className="setting-row">
                      <div className="setting-info">
                        <span className="setting-name">{t("settings.media.enabledName")}</span>
                        <span className="setting-desc">
                          {isWindowsPlatform
                            ? t("settings.media.enabledDesc")
                            : t("settings.platform.windowsOnlyHint")}
                        </span>
                      </div>
                      <Switch
                        label={t("settings.media.enabledName")}
                        checked={isWindowsPlatform && mediaSync.enabled}
                        disabled={!isWindowsPlatform}
                        onChange={(v) =>
                          patchSettings({
                            mediaSync: {
                              enabled: v,
                              playOnFocus: true,
                              pauseOnBreak: true,
                              pauseOnTimerStop: true,
                              resumeAfterBreak: true,
                            },
                          })
                        }
                      />
                    </div>
                    {mediaSync.enabled && (
                      <div className="setting-row">
                        <div className="setting-info">
                          <span className="setting-name">{t("settings.media.status")}</span>
                          <span className="setting-desc">{formatMediaStatus(mediaState)}</span>
                        </div>
                        <button
                          type="button"
                          className="btn"
                          onClick={() => {
                            void TestMediaToggle().then(() => GetMediaState().then(setMediaState));
                          }}
                        >
                          {t("settings.media.test")}
                        </button>
                      </div>
                    )}
                  </div>
                </section>
              )}

              {/* 4. Focus Guard & Auto-Hide */}
              {showCard("guard") && (
                <section className="settings-card">
                  <div className="card-header">
                    <h2 className="card-title">
                      <span className="card-dot is-amber" />
                      {t("settings.guard.title")}
                    </h2>
                    <div className="inline-controls is-nowrap">
                      <span className="card-hint">
                        {!focusGuard.enabled
                          ? t("settings.guard.statusOff")
                          : state.guardSnoozed
                            ? t("settings.guard.statusSnoozed")
                            : t("settings.guard.statusActive")}
                      </span>
                      {isGuardModified && (
                        <button
                          type="button"
                          className="btn btn-xs"
                          onClick={handleResetGuardDefaults}
                        >
                          {t("common.resetDefault")}
                        </button>
                      )}
                    </div>
                  </div>

                  <div className="setting-list">
                    <div className="setting-row">
                      <div className="setting-info">
                        <span className="setting-name">{t("settings.guard.enableName")}</span>
                        <span className="setting-desc">
                          {isWindowsPlatform
                            ? t("settings.guard.enableDesc")
                            : t("settings.platform.windowsOnlyHint")}
                        </span>
                      </div>
                      <Switch
                        label={t("settings.guard.enableName")}
                        checked={isWindowsPlatform && focusGuard.enabled}
                        disabled={!isWindowsPlatform}
                        onChange={(v) => patchFocusGuard({ enabled: v })}
                      />
                    </div>
                  </div>

                  {isWindowsPlatform && focusGuard.enabled && (
                    <>
                      <div className="guard-picker-bar">
                        <span className="guard-section-label">{t("settings.guard.pickerHint")}</span>
                        <div className="inline-controls">
                          {showWindowPicker && (
                            <button
                              type="button"
                              className="btn btn-ghost"
                              onClick={() => setShowWindowPicker(false)}
                            >
                              {t("common.close")}
                            </button>
                          )}
                          <button
                            type="button"
                            className="btn"
                            disabled={loadingWindows}
                            onClick={() => void handleRefreshOpenWindows()}
                          >
                            {loadingWindows
                              ? t("settings.guard.loadingWindows")
                              : showWindowPicker
                                ? t("settings.guard.refreshWindows")
                                : t("settings.guard.readWindows")}
                          </button>
                        </div>
                      </div>

                      {showWindowPicker && (
                        <div className="guard-window-panel">
                          <AccessibleField label={t("settings.guard.searchAria")} hideLabel>
                            {({ id }) => (
                              <input
                                id={id}
                                type="text"
                                className="tag-add-input guard-window-search"
                                placeholder={t("settings.guard.searchPlaceholder")}
                                value={windowFilter}
                                onChange={(e) => setWindowFilter(e.target.value)}
                              />
                            )}
                          </AccessibleField>
                          <div className="guard-window-list">
                            {filteredOpenWindows.length === 0 ? (
                              <div className="guard-window-empty">
                                {openWindows.length === 0
                                  ? t("settings.guard.noWindows")
                                  : t("settings.guard.noMatchingWindows")}
                              </div>
                            ) : (
                              filteredOpenWindows.map((w, idx) => {
                                const procAdded = focusGuard.processes.some(
                                  (p) => p.toLowerCase() === w.processName.toLowerCase(),
                                );
                                const kwCandidate = w.title.slice(0, 20).trim();
                                const kwAdded =
                                  kwCandidate !== "" &&
                                  focusGuard.titleKeywords.some(
                                    (k) => k.toLowerCase() === kwCandidate.toLowerCase(),
                                  );
                                return (
                                  <div className="guard-window-row" key={`${w.processName}-${idx}`}>
                                    <div className="guard-window-meta">
                                      <span className="guard-window-proc">{w.processName}</span>
                                      <span className="guard-window-title" title={w.title}>
                                        {w.title}
                                      </span>
                                    </div>
                                    <div className="guard-window-actions">
                                      <button
                                        type="button"
                                        className="btn btn-xs"
                                        disabled={procAdded}
                                        onClick={() => handleAddGuardProcess(w.processName)}
                                      >
                                        {procAdded ? t("settings.guard.procAdded") : t("settings.guard.addProcShort")}
                                      </button>
                                      <button
                                        type="button"
                                        className="btn btn-xs"
                                        disabled={kwAdded || !kwCandidate}
                                        onClick={() => handleAddGuardKeyword(kwCandidate)}
                                      >
                                        {kwAdded ? t("settings.guard.titleAdded") : t("settings.guard.addTitleShort")}
                                      </button>
                                    </div>
                                  </div>
                                );
                              })
                            )}
                          </div>
                        </div>
                      )}

                      <div className="guard-block">
                        <div className="guard-block-head">
                          <span className="guard-section-label">{t("settings.guard.procsLabel")}</span>
                          <div className="guard-quick-row">
                            {QUICK_GUARD_PROCESSES.map((item) => {
                              const exists = focusGuard.processes.some(
                                (p) => p.toLowerCase() === item.value,
                              );
                              const itemLabel = item.labelKey ? t(item.labelKey) : item.label;
                              return (
                                <button
                                  key={item.value}
                                  type="button"
                                  className={`guard-quick-btn${exists ? " is-added" : ""}`}
                                  disabled={exists}
                                  onClick={() => handleAddGuardProcess(item.value)}
                                >
                                  {exists ? "✓" : "+"} {itemLabel}
                                </button>
                              );
                            })}
                          </div>
                        </div>
                        <div className="tag-chip-list">
                          {focusGuard.processes.map((proc) => (
                            <div key={proc} className="tag-chip-group">
                              <span className="tag-chip-static is-mono">{proc}</span>
                              <button
                                type="button"
                                className="tag-chip-remove"
                                aria-label={t("settings.guard.removeProcAria", { proc })}
                                onClick={() => handleRemoveGuardProcess(proc)}
                              >
                                ×
                              </button>
                            </div>
                          ))}
                        </div>
                        <form
                          className="tag-add-form"
                          onSubmit={(e) => {
                            e.preventDefault();
                            handleAddGuardProcess(newProcInput);
                          }}
                        >
                          <AccessibleField label={t("settings.guard.procInputAria")} hideLabel>
                            {({ id }) => (
                              <input
                                id={id}
                                type="text"
                                className="tag-add-input"
                                maxLength={64}
                                placeholder={t("settings.guard.procPlaceholder")}
                                value={newProcInput}
                                onChange={(e) => setNewProcInput(e.target.value)}
                              />
                            )}
                          </AccessibleField>
                          <button type="submit" className="btn" disabled={!newProcInput.trim()}>
                            {t("settings.guard.addProcBtn")}
                          </button>
                        </form>
                      </div>

                      <div className="guard-block">
                        <div className="guard-block-head">
                          <span className="guard-section-label">{t("settings.guard.keywordsLabel")}</span>
                          <div className="guard-quick-row">
                            {quickGuardKeywords.map((kw) => {
                              const exists = focusGuard.titleKeywords.some(
                                (k) => k.toLowerCase() === kw.toLowerCase(),
                              );
                              return (
                                <button
                                  key={kw}
                                  type="button"
                                  className={`guard-quick-btn${exists ? " is-added" : ""}`}
                                  disabled={exists}
                                  onClick={() => handleAddGuardKeyword(kw)}
                                >
                                  {exists ? "✓" : "+"} {kw}
                                </button>
                              );
                            })}
                          </div>
                        </div>
                        <div className="tag-chip-list">
                          {focusGuard.titleKeywords.map((kw) => (
                            <div key={kw} className="tag-chip-group">
                              <span className="tag-chip-static">{kw}</span>
                              <button
                                type="button"
                                className="tag-chip-remove"
                                aria-label={t("settings.guard.removeKwAria", { kw })}
                                onClick={() => handleRemoveGuardKeyword(kw)}
                              >
                                ×
                              </button>
                            </div>
                          ))}
                        </div>
                        <form
                          className="tag-add-form"
                          onSubmit={(e) => {
                            e.preventDefault();
                            handleAddGuardKeyword(newKwInput);
                          }}
                        >
                          <AccessibleField label={t("settings.guard.kwInputAria")} hideLabel>
                            {({ id }) => (
                              <input
                                id={id}
                                type="text"
                                className="tag-add-input"
                                maxLength={32}
                                placeholder={t("settings.guard.kwPlaceholder")}
                                value={newKwInput}
                                onChange={(e) => setNewKwInput(e.target.value)}
                              />
                            )}
                          </AccessibleField>
                          <button type="submit" className="btn" disabled={!newKwInput.trim()}>
                            {t("settings.guard.addKwBtn")}
                          </button>
                        </form>
                      </div>

                      <div className="setting-list is-divided">
                        <div className={`setting-row${!settings.soundEnabled ? " is-disabled" : ""}`}>
                          <div className="setting-info">
                            <span className="setting-name">{t("settings.guard.soundAlertName")}</span>
                            <span className="setting-desc">
                              {settings.soundEnabled
                                ? t("settings.guard.soundAlertDescOn")
                                : t("settings.guard.soundAlertDescOff")}
                            </span>
                          </div>
                          <Switch
                            label={t("settings.guard.soundAlertName")}
                            checked={focusGuard.soundAlert}
                            disabled={!settings.soundEnabled}
                            onChange={(v) => patchFocusGuard({ soundAlert: v })}
                          />
                        </div>
                      </div>
                    </>
                  )}
                </section>
              )}

              {showCard("autoHide") && (
                <section className="settings-card">
                  <div className="card-header">
                    <h2 className="card-title">
                      <span className="card-dot is-cyan" />
                      {t("settings.autoHide.title")}
                    </h2>
                    <span className="card-hint">
                      {!(autoHide.hidePet || autoHide.muteSound)
                        ? t("settings.autoHide.statusOff")
                        : state.autoHideActive || state.autoMuteActive
                          ? state.autoHideReason === "process"
                            ? t("settings.autoHide.statusProcess")
                            : t("settings.autoHide.statusFullscreen")
                          : t("settings.autoHide.statusStandby")}
                    </span>
                  </div>

                  <div className="setting-list">
                    <div className="setting-row">
                      <div className="setting-info">
                        <span className="setting-name">{t("settings.autoHide.hidePetName")}</span>
                        <span className="setting-desc">
                          {isWindowsPlatform
                            ? t("settings.autoHide.hidePetDesc")
                            : t("settings.platform.windowsOnlyHint")}
                        </span>
                      </div>
                      <Switch
                        label={t("settings.autoHide.hidePetName")}
                        checked={isWindowsPlatform && autoHide.hidePet}
                        disabled={!isWindowsPlatform}
                        onChange={(v) => patchAutoHide({ hidePet: v })}
                      />
                    </div>
                    <div className="setting-row">
                      <div className="setting-info">
                        <span className="setting-name">{t("settings.autoHide.muteName")}</span>
                        <span className="setting-desc">
                          {isWindowsPlatform
                            ? t("settings.autoHide.muteDesc")
                            : t("settings.platform.windowsOnlyHint")}
                        </span>
                      </div>
                      <Switch
                        label={t("settings.autoHide.muteName")}
                        checked={isWindowsPlatform && autoHide.muteSound}
                        disabled={!isWindowsPlatform}
                        onChange={(v) => patchAutoHide({ muteSound: v })}
                      />
                    </div>
                  </div>

                  {isWindowsPlatform && (autoHide.hidePet || autoHide.muteSound) && (
                    <>
                      <div className="guard-picker-bar">
                        <span className="guard-section-label">{t("settings.autoHide.pickerHint")}</span>
                        <div className="inline-controls">
                          {showAutoHideWindowPicker && (
                            <button
                              type="button"
                              className="btn btn-ghost"
                              onClick={() => setShowAutoHideWindowPicker(false)}
                            >
                              {t("common.close")}
                            </button>
                          )}
                          <button
                            type="button"
                            className="btn"
                            disabled={loadingAutoHideWindows}
                            onClick={() => void handleRefreshAutoHideWindows()}
                          >
                            {loadingAutoHideWindows
                              ? t("settings.autoHide.loadingWindows")
                              : showAutoHideWindowPicker
                                ? t("settings.autoHide.refreshWindows")
                                : t("settings.autoHide.readWindows")}
                          </button>
                        </div>
                      </div>

                      {showAutoHideWindowPicker && (
                        <div className="guard-window-panel">
                          <AccessibleField label={t("settings.autoHide.searchAria")} hideLabel>
                            {({ id }) => (
                              <input
                                id={id}
                                type="text"
                                className="tag-add-input guard-window-search"
                                placeholder={t("settings.autoHide.searchPlaceholder")}
                                value={autoHideWindowFilter}
                                onChange={(e) => setAutoHideWindowFilter(e.target.value)}
                              />
                            )}
                          </AccessibleField>
                          <div className="guard-window-list">
                            {filteredAutoHideWindows.length === 0 ? (
                              <div className="guard-window-empty">
                                {autoHideOpenWindows.length === 0
                                  ? t("settings.autoHide.noWindows")
                                  : t("settings.autoHide.noMatchingWindows")}
                              </div>
                            ) : (
                              filteredAutoHideWindows.map((w, idx) => {
                                const procAdded = autoHide.whitelistProcesses.some(
                                  (p) => p.toLowerCase() === w.processName.toLowerCase(),
                                );
                                return (
                                  <div className="guard-window-row" key={`${w.processName}-${idx}`}>
                                    <div className="guard-window-meta">
                                      <span className="guard-window-proc">{w.processName}</span>
                                      <span className="guard-window-title" title={w.title}>
                                        {w.title}
                                      </span>
                                    </div>
                                    <div className="guard-window-actions">
                                      <button
                                        type="button"
                                        className="btn btn-xs"
                                        disabled={procAdded}
                                        onClick={() => handleAddAutoHideProcess(w.processName)}
                                      >
                                        {procAdded
                                          ? t("settings.autoHide.procAdded")
                                          : t("settings.autoHide.addProcShort")}
                                      </button>
                                    </div>
                                  </div>
                                );
                              })
                            )}
                          </div>
                        </div>
                      )}

                      <div className="guard-block">
                        <div className="guard-block-head">
                          <span className="guard-section-label">{t("settings.autoHide.procsLabel")}</span>
                          <div className="guard-quick-row">
                            {QUICK_AUTO_HIDE_PROCESSES.map((item) => {
                              const exists = autoHide.whitelistProcesses.some(
                                (p) => p.toLowerCase() === item.value,
                              );
                              return (
                                <button
                                  key={item.value}
                                  type="button"
                                  className={`guard-quick-btn${exists ? " is-added" : ""}`}
                                  disabled={exists}
                                  onClick={() => handleAddAutoHideProcess(item.value)}
                                >
                                  {exists ? "✓" : "+"} {t(item.labelKey)}
                                </button>
                              );
                            })}
                          </div>
                        </div>
                        <div className="tag-chip-list">
                          {autoHide.whitelistProcesses.map((proc) => (
                            <div key={proc} className="tag-chip-group">
                              <span className="tag-chip-static is-mono">{proc}</span>
                              <button
                                type="button"
                                className="tag-chip-remove"
                                aria-label={t("settings.autoHide.removeProcAria", { proc })}
                                onClick={() => handleRemoveAutoHideProcess(proc)}
                              >
                                ×
                              </button>
                            </div>
                          ))}
                        </div>
                        <form
                          className="tag-add-form"
                          onSubmit={(e) => {
                            e.preventDefault();
                            handleAddAutoHideProcess(newAutoHideProcInput);
                          }}
                        >
                          <AccessibleField label={t("settings.autoHide.procInputAria")} hideLabel>
                            {({ id }) => (
                              <input
                                id={id}
                                type="text"
                                className="tag-add-input"
                                maxLength={64}
                                placeholder={t("settings.autoHide.procPlaceholder")}
                                value={newAutoHideProcInput}
                                onChange={(e) => setNewAutoHideProcInput(e.target.value)}
                              />
                            )}
                          </AccessibleField>
                          <button type="submit" className="btn" disabled={!newAutoHideProcInput.trim()}>
                            {t("settings.autoHide.addProcBtn")}
                          </button>
                        </form>
                      </div>

                      {!isMyGoRuntime() && (
                        <div className="autohide-preview-bar">
                          <span className="guard-section-label">{t("settings.autoHide.previewTitle")}</span>
                          <div className="autohide-preview-actions">
                            <button
                              type="button"
                              className="btn btn-xs"
                              onClick={() => SimulateAutoHide("")}
                            >
                              {t("settings.autoHide.previewNormal")}
                            </button>
                            <button
                              type="button"
                              className="btn btn-xs"
                              onClick={() => SimulateAutoHide("fullscreen")}
                            >
                              {t("settings.autoHide.previewFullscreen")}
                            </button>
                            <button
                              type="button"
                              className="btn btn-xs"
                              onClick={() => SimulateAutoHide("process")}
                            >
                              {t("settings.autoHide.previewMeeting")}
                            </button>
                            <button
                              type="button"
                              className="btn btn-xs"
                              onClick={() => ToggleMockUserHidden()}
                            >
                              {t("settings.autoHide.previewToggleHidden")}
                            </button>
                          </div>
                          <span className="autohide-preview-state">
                            {t("settings.autoHide.previewState", {
                              visible: state.petVisible === false
                                ? t("settings.autoHide.previewOff")
                                : t("settings.autoHide.previewOn"),
                              autoHide: state.autoHideActive
                                ? t("settings.autoHide.previewOn")
                                : t("settings.autoHide.previewOff"),
                              autoMute: state.autoMuteActive
                                ? t("settings.autoHide.previewOn")
                                : t("settings.autoHide.previewOff"),
                            })}
                          </span>
                        </div>
                      )}
                    </>
                  )}
                </section>
              )}

              {/* 5. Shortcuts, Data & Advanced */}
              {showCard("hotkeys") && (
                <section className="settings-card">
                  <div className="card-header">
                    <h2 className="card-title">
                      <span className="card-dot is-cyan" />
                      {t("settings.hotkeys.title")}
                    </h2>
                    <div className="inline-controls is-nowrap">
                      <span className="card-hint">{t("settings.hotkeys.hint")}</span>
                      {isHotkeysModified && (
                        <button
                          type="button"
                          className="btn btn-xs"
                          onClick={handleResetHotkeysDefaults}
                        >
                          {t("common.resetDefault")}
                        </button>
                      )}
                    </div>
                  </div>
                  <div className="setting-list">{hotkeyRows.map(renderHotkeyRow)}</div>
                </section>
              )}

              {showCard("noteSync") && (
                <section className="settings-card">
                  <div className="card-header">
                    <h2 className="card-title">
                      <span className="card-dot is-cyan" />
                      {t("settings.noteSync.title")}
                    </h2>
                    <span className="card-hint">{t("settings.noteSync.hint")}</span>
                  </div>
                  <div className="setting-list">
                    <div className="setting-row">
                      <div className="setting-info">
                        <span className="setting-name">{t("settings.noteSync.enabledName")}</span>
                        <span className="setting-desc">{t("settings.noteSync.enabledDesc")}</span>
                      </div>
                      <Switch
                        label={t("settings.noteSync.enabledName")}
                        checked={noteSync.enabled}
                        onChange={(v) => patchNoteSync({ enabled: v })}
                      />
                    </div>
                    {noteSync.enabled && (
                      <>
                        <AccessibleField
                          label={t("settings.noteSync.dirName")}
                          description={t("settings.noteSync.dirDesc")}
                          className="setting-row"
                          labelWrapperClassName="setting-info"
                          labelClassName="setting-name"
                          descriptionClassName="setting-desc"
                        >
                          {({ id, descriptionId }) => (
                            <div className="inline-controls is-nowrap note-sync-control">
                              <input
                                id={id}
                                type="text"
                                className="tag-add-input"
                                aria-describedby={descriptionId}
                                placeholder={t("settings.noteSync.dirPlaceholder")}
                                value={noteDirDraft}
                                onChange={(e) => setNoteDirDraft(e.target.value)}
                                onBlur={() => {
                                  const trimmed = noteDirDraft.trim();
                                  if (trimmed !== (noteSync.dir ?? "")) {
                                    patchNoteSync({ dir: trimmed });
                                  }
                                }}
                              />
                              <button
                                type="button"
                                className="btn"
                                onClick={() => void handlePickNoteDir()}
                              >
                                {t("settings.noteSync.pickDirBtn")}
                              </button>
                            </div>
                          )}
                        </AccessibleField>
                        <AccessibleField
                          label={t("settings.noteSync.templateName")}
                          description={t("settings.noteSync.templateDesc")}
                          className="setting-row"
                          labelWrapperClassName="setting-info"
                          labelClassName="setting-name"
                          descriptionClassName="setting-desc"
                        >
                          {({ id, descriptionId }) => (
                            <input
                              id={id}
                              type="text"
                              className="tag-add-input note-sync-control"
                              aria-describedby={descriptionId}
                              maxLength={80}
                              value={noteTemplateDraft}
                              onChange={(e) => setNoteTemplateDraft(e.target.value)}
                              onBlur={() => {
                                const trimmed = noteTemplateDraft.trim();
                                if (trimmed !== (noteSync.filenameTemplate ?? "")) {
                                  patchNoteSync({ filenameTemplate: trimmed });
                                }
                              }}
                            />
                          )}
                        </AccessibleField>
                      </>
                    )}
                  </div>
                </section>
              )}

              {showCard("backup") && (
                <section className="settings-card">
                  <div className="card-header">
                    <h2 className="card-title">
                      <span className="card-dot" />
                      {t("settings.backup.title")}
                    </h2>
                    <span className="card-hint">{t("settings.backup.hint")}</span>
                  </div>
                  <div className="setting-list">
                    <div className="setting-row">
                      <div className="setting-info">
                        <span className="setting-name">{t("settings.backup.exportName")}</span>
                        <span className="setting-desc">{t("settings.backup.exportDesc")}</span>
                      </div>
                      <button
                        type="button"
                        className="btn btn-primary"
                        disabled={backupBusy}
                        onClick={() => void handleExportBackup()}
                      >
                        {backupBusy ? t("common.processing") : t("settings.backup.exportBtn")}
                      </button>
                    </div>
                    <div className="setting-row">
                      <div className="setting-info">
                        <span className="setting-name">{t("settings.backup.mergeName")}</span>
                        <span className="setting-desc">{t("settings.backup.mergeDesc")}</span>
                      </div>
                      <button
                        type="button"
                        className="btn"
                        disabled={backupBusy}
                        onClick={() => void handleImportBackup("merge")}
                      >
                        {backupBusy ? t("common.processing") : t("settings.backup.mergeBtn")}
                      </button>
                    </div>
                  </div>
                </section>
              )}

              {showCard("devIntegrations") && (
                <section className="settings-card">
                  <div className="collapsible-bar">
                    <button
                      type="button"
                      className="collapsible-toggle"
                      aria-expanded={showDevIntegrations || Boolean(matchedCards?.has("devIntegrations"))}
                      onClick={() => setShowDevIntegrations((v) => !v)}
                    >
                      <span>{t("settings.devIntegrations.toggle")}</span>
                      <span className="collapsible-chevron">
                        {showDevIntegrations || Boolean(matchedCards?.has("devIntegrations"))
                          ? t("common.collapse")
                          : t("common.expand")}
                      </span>
                    </button>
                  </div>

                  {(showDevIntegrations || Boolean(matchedCards?.has("devIntegrations"))) && (
                    <div className="dev-integrations-stack">
                      {/* Outbound Webhooks */}
                      <div>
                        <div className="card-header">
                          <h3 className="card-title">
                            <span className="card-dot is-cyan" />
                            {t("settings.webhook.title")}
                          </h3>
                          <span className="card-hint">{t("settings.webhook.hint")}</span>
                        </div>
                        <p className="card-hint profile-card-hint">{t("settings.webhook.eventsHint")}</p>
                        <div className="setting-list">
                          {automation.webhooks.length === 0 && (
                            <div className="setting-row">
                              <div className="setting-info">
                                <span className="setting-desc">{t("settings.webhook.empty")}</span>
                              </div>
                            </div>
                          )}
                          {automation.webhooks.map((wh) => (
                            <div className="setting-row" key={wh.id}>
                              <div className="setting-info">
                                <span className="setting-name">{wh.name}</span>
                                <span className="setting-desc">{wh.url}</span>
                              </div>
                              <div className="inline-controls is-nowrap">
                                <Switch
                                  label={wh.name}
                                  checked={wh.enabled}
                                  onChange={(v) =>
                                    patchAutomation({
                                      ...automation,
                                      webhooks: automation.webhooks.map((item) =>
                                        item.id === wh.id ? { ...item, enabled: v } : item,
                                      ),
                                    })
                                  }
                                />
                                <button
                                  type="button"
                                  className="btn"
                                  onClick={() => {
                                    void TestWebhook(wh.id).then((res) => {
                                      showToast(
                                        res.ok
                                          ? t("settings.webhook.test")
                                          : res.error || t("toast.saveFailed", { err: "webhook" }),
                                        !res.ok,
                                      );
                                    });
                                  }}
                                >
                                  {t("settings.webhook.test")}
                                </button>
                                <button
                                  type="button"
                                  className={`btn${confirmDeleteWebhookId === wh.id ? " btn-danger" : " btn-danger-ghost"}`}
                                  onClick={() => handleDeleteWebhookClick(wh.id)}
                                >
                                  {confirmDeleteWebhookId === wh.id
                                    ? t("settings.webhook.deleteConfirm")
                                    : t("settings.webhook.delete")}
                                </button>
                              </div>
                            </div>
                          ))}
                          <div className="setting-row webhook-add-row">
                            <div className="webhook-add-grid">
                              <AccessibleField label={t("settings.webhook.name")} hideLabel>
                                {({ id }) => (
                                  <input
                                    id={id}
                                    type="text"
                                    className="tag-add-input"
                                    placeholder={t("settings.webhook.name")}
                                    value={webhookNameDraft}
                                    onChange={(e) => setWebhookNameDraft(e.target.value)}
                                  />
                                )}
                              </AccessibleField>
                              <AccessibleField label={t("settings.webhook.url")} hideLabel>
                                {({ id }) => (
                                  <input
                                    id={id}
                                    type="text"
                                    className="tag-add-input"
                                    placeholder={t("settings.webhook.url")}
                                    value={webhookUrlDraft}
                                    onChange={(e) => setWebhookUrlDraft(e.target.value)}
                                  />
                                )}
                              </AccessibleField>
                              <AccessibleField label={t("settings.webhook.secret")} hideLabel>
                                {({ id }) => (
                                  <input
                                    id={id}
                                    type="text"
                                    className="tag-add-input"
                                    placeholder={t("settings.webhook.secret")}
                                    value={webhookSecretDraft}
                                    onChange={(e) => setWebhookSecretDraft(e.target.value)}
                                  />
                                )}
                              </AccessibleField>
                              <button
                                type="button"
                                className="btn btn-primary"
                                disabled={!webhookUrlDraft.trim()}
                                onClick={() => {
                                  const url = webhookUrlDraft.trim();
                                  if (!url) return;
                                  const next: WebhookTarget = {
                                    id: `wh-${Date.now()}`,
                                    name: webhookNameDraft.trim() || url,
                                    url,
                                    enabled: true,
                                    secret: webhookSecretDraft.trim() || undefined,
                                  };
                                  patchAutomation({
                                    ...automation,
                                    webhooks: [...automation.webhooks, next],
                                  });
                                  setWebhookNameDraft("");
                                  setWebhookUrlDraft("");
                                  setWebhookSecretDraft("");
                                }}
                              >
                                {t("settings.webhook.add")}
                              </button>
                            </div>
                          </div>
                        </div>
                      </div>

                      {/* Local API & CLI */}
                      <div className="setting-list is-divided">
                        <div className="card-header">
                          <h3 className="card-title">
                            <span className="card-dot" />
                            {t("settings.localApi.title")}
                          </h3>
                          <span className="card-hint">{t("settings.localApi.hint")}</span>
                        </div>
                        <div className="setting-row">
                          <div className="setting-info">
                            <span className="setting-name">{t("settings.localApi.enabledName")}</span>
                            <span className="setting-desc">{t("settings.localApi.enabledDesc")}</span>
                          </div>
                          <Switch
                            label={t("settings.localApi.enabledName")}
                            checked={automation.localApi.enabled}
                            onChange={(v) =>
                              patchAutomation({
                                ...automation,
                                localApi: { ...automation.localApi, enabled: v },
                              })
                            }
                          />
                        </div>
                        {automation.localApi.enabled && (
                          <>
                            <AccessibleField
                              label={t("settings.localApi.portName")}
                              description={
                                <>
                                  {localApiStatus?.running ? t("settings.localApi.running") : t("settings.localApi.stopped")}
                                  {" · "}
                                  {t("settings.localApi.portDesc")}
                                  {localApiStatus?.error ? ` · ${localApiStatus.error}` : ""}
                                </>
                              }
                              className="setting-row"
                              labelWrapperClassName="setting-info"
                              labelClassName="setting-name"
                              descriptionClassName="setting-desc"
                            >
                              {({ id, descriptionId }) => (
                                <input
                                  id={id}
                                  type="number"
                                  className="tag-add-input local-api-port-input tabular-nums"
                                  aria-describedby={descriptionId}
                                  min={1024}
                                  max={65535}
                                  value={localPortDraft}
                                  onChange={(e) => setLocalPortDraft(e.target.value)}
                                  onBlur={() => {
                                    const port = Number(localPortDraft);
                                    if (!Number.isInteger(port) || port < 1024 || port > 65535) return;
                                    if (port !== automation.localApi.port) {
                                      patchAutomation({
                                        ...automation,
                                        localApi: { ...automation.localApi, port },
                                      });
                                    }
                                  }}
                                />
                              )}
                            </AccessibleField>
                            <div className="setting-row">
                              <div className="setting-info">
                                <span className="setting-name">{t("settings.localApi.tokenName")}</span>
                                <span className="setting-desc">{t("settings.localApi.tokenDesc")}</span>
                              </div>
                              <div className="inline-controls is-nowrap">
                                <button
                                  type="button"
                                  className="btn"
                                  disabled={!localApiStatus?.token}
                                  onClick={() => {
                                    const token = localApiStatus?.token;
                                    if (!token) return;
                                    void copyTextToClipboard(token);
                                  }}
                                >
                                  {t("settings.localApi.copyBtn")}
                                </button>
                                <button
                                  type="button"
                                  className={`btn${confirmRegenToken ? " btn-danger" : " btn-danger-ghost"}`}
                                  onClick={handleRegenTokenClick}
                                >
                                  {confirmRegenToken
                                    ? t("settings.localApi.regenConfirm")
                                    : t("settings.localApi.regenBtn")}
                                </button>
                              </div>
                            </div>
                          </>
                        )}
                      </div>

                      {/* Plugins */}
                      <div className="setting-list is-divided">
                        <div className="card-header">
                          <h3 className="card-title">
                            <span className="card-dot" />
                            {t("settings.plugin.title")}
                          </h3>
                          <span className="card-hint">{t("settings.plugin.hint")}</span>
                        </div>
                        {(plugins ?? []).length === 0 && (
                          <div className="setting-row">
                            <div className="setting-info">
                              <span className="setting-desc">{t("settings.plugin.empty")}</span>
                            </div>
                          </div>
                        )}
                        {(plugins ?? []).map((item) => {
                          const schema = item.manifest.settingsSchema ?? [];
                          const isEditing = editingPluginId === item.manifest.id;
                          return (
                            <div key={item.manifest.id}>
                              <div className="setting-row">
                                <div className="setting-info">
                                  <span className="setting-name">
                                    {item.manifest.name} {item.manifest.version}
                                  </span>
                                  <span className="setting-desc">
                                    {formatPluginStatus(item.status, item.enabled)}
                                    {item.manifest.permissions?.length
                                      ? ` · ${t("settings.plugin.permissions")}: ${item.manifest.permissions.join(", ")}`
                                      : ""}
                                    {item.lastError ? ` · ${item.lastError}` : ""}
                                  </span>
                                </div>
                                <div className="inline-controls is-nowrap">
                                  <Switch
                                    label={item.manifest.name}
                                    checked={item.enabled}
                                    onChange={(v) => {
                                      void SetPluginEnabled(item.manifest.id, v).then(() =>
                                        ListPlugins().then(setPlugins),
                                      );
                                    }}
                                  />
                                  {schema.length > 0 && (
                                    <button
                                      type="button"
                                      className="btn"
                                      onClick={() => {
                                        if (isEditing) {
                                          setEditingPluginId(null);
                                          setPluginSettingsDirty(false);
                                          return;
                                        }
                                        void GetPluginSettings(item.manifest.id).then((vals) => {
                                          setPluginSettingsDraft(vals ?? {});
                                          setPluginSettingsDirty(false);
                                          setEditingPluginId(item.manifest.id);
                                        });
                                      }}
                                    >
                                      {t("settings.plugin.configure")}
                                    </button>
                                  )}
                                  <button
                                    type="button"
                                    className="btn"
                                    disabled={!item.enabled}
                                    onClick={() => {
                                      void RestartPlugin(item.manifest.id).then(() =>
                                        ListPlugins().then(setPlugins),
                                      );
                                    }}
                                  >
                                    {t("settings.plugin.restart")}
                                  </button>
                                  <button
                                    type="button"
                                    className="btn"
                                    onClick={() => {
                                      void ReadPluginLog(item.manifest.id, 80).then(setPluginLog);
                                    }}
                                  >
                                    {t("settings.plugin.log")}
                                  </button>
                                </div>
                              </div>
                              {isEditing && schema.length > 0 && (
                                <div className="setting-list">
                                  {schema.map((field) => {
                                    const rawVal = pluginSettingsDraft[field.key] ?? field.default;
                                    if (field.type === "boolean") {
                                      return (
                                        <div className="setting-row" key={field.key}>
                                          <div className="setting-info">
                                            <span className="setting-name">{field.label || field.key}</span>
                                            {field.description && (
                                              <span className="setting-desc">{field.description}</span>
                                            )}
                                          </div>
                                          <Switch
                                            label={field.label || field.key}
                                            checked={Boolean(rawVal)}
                                            onChange={(v) => {
                                              setPluginSettingsDraft((prev) => ({ ...prev, [field.key]: v }));
                                              setPluginSettingsDirty(true);
                                            }}
                                          />
                                        </div>
                                      );
                                    }
                                    return (
                                      <AccessibleField
                                        key={field.key}
                                        label={field.label || field.key}
                                        description={field.description}
                                        className="setting-row"
                                        labelWrapperClassName="setting-info"
                                        labelClassName="setting-name"
                                        descriptionClassName="setting-desc"
                                      >
                                        {({ id, descriptionId }) => (
                                          <input
                                            id={id}
                                            type={
                                              field.type === "secret"
                                                ? "password"
                                                : field.type === "number"
                                                  ? "number"
                                                  : "text"
                                            }
                                            className="text-input"
                                            aria-describedby={descriptionId}
                                            placeholder={field.placeholder ?? ""}
                                            value={rawVal === undefined || rawVal === null ? "" : String(rawVal)}
                                            onChange={(e) => {
                                              const next =
                                                field.type === "number"
                                                  ? Number(e.target.value)
                                                  : e.target.value;
                                              setPluginSettingsDraft((prev) => ({ ...prev, [field.key]: next }));
                                              setPluginSettingsDirty(true);
                                            }}
                                          />
                                        )}
                                      </AccessibleField>
                                    );
                                  })}
                                  <div className="setting-row">
                                    <div className="setting-info">
                                      {pluginSettingsDirty && (
                                        <span className="unsaved-badge">{t("settings.plugin.unsavedHint")}</span>
                                      )}
                                    </div>
                                    <button
                                      type="button"
                                      className={`btn${pluginSettingsDirty ? " btn-primary" : ""}`}
                                      onClick={() => {
                                        void SetPluginSettings(item.manifest.id, pluginSettingsDraft).then(
                                          (saved) => {
                                            setPluginSettingsDraft(saved ?? {});
                                            setPluginSettingsDirty(false);
                                            showToast(t("common.saved"));
                                          },
                                        );
                                      }}
                                    >
                                      {t("settings.plugin.save")}
                                    </button>
                                  </div>
                                </div>
                              )}
                            </div>
                          );
                        })}
                        {pluginLog && (
                          <div className="setting-row">
                            <pre className="setting-desc">{pluginLog}</pre>
                          </div>
                        )}
                        <div className="setting-row">
                          <div className="setting-info">
                            <span className="setting-desc">{t("settings.plugin.dirDesc")}</span>
                          </div>
                          <button type="button" className="btn" onClick={() => void OpenPluginsDir()}>
                            {t("settings.plugin.openDir")}
                          </button>
                        </div>
                      </div>

                      {/* Theme Developer Tool */}
                      <div className="setting-list is-divided">
                        <div className="card-header">
                          <h3 className="card-title">
                            <span className="card-dot is-cyan" />
                            {t("settings.devTool.title")}
                          </h3>
                          <button
                            type="button"
                            className="btn"
                            aria-expanded={showMotionDebug}
                            onClick={() => setShowMotionDebug((v) => !v)}
                          >
                            {showMotionDebug ? t("settings.devTool.collapse") : t("settings.devTool.expand")}
                          </button>
                        </div>
                        <p className="dev-tool-desc">{t("settings.devTool.desc")}</p>
                        {showMotionDebug && (
                          <div className="dev-tool-body">
                            <Suspense fallback={null}>
                              <MotionDebugPanel
                                activeTheme={activeTheme}
                                themeVersion={themeVersion}
                                onToast={showToast}
                              />
                            </Suspense>
                          </div>
                        )}
                      </div>
                    </div>
                  )}
                </section>
              )}

              {/* Isolated Danger Zone */}
              {showCard("danger") && (
                <section className="settings-card is-danger-zone">
                  <div className="card-header">
                    <h2 className="card-title">
                      <span className="card-dot is-danger" />
                      {t("settings.danger.title")}
                    </h2>
                    <span className="card-hint">{t("settings.danger.hint")}</span>
                  </div>
                  <div className="setting-list">
                    <div className="setting-row">
                      <div className="setting-info">
                        <span className="setting-name">{t("settings.danger.resetAllName")}</span>
                        <span className="setting-desc">{t("settings.danger.resetAllDesc")}</span>
                      </div>
                      {confirmResetAll ? (
                        <div className="inline-controls is-nowrap">
                          <button
                            type="button"
                            className="btn"
                            onClick={() => setConfirmResetAll(false)}
                          >
                            {t("common.cancel")}
                          </button>
                          <button
                            type="button"
                            className="btn btn-danger"
                            onClick={() => void handleResetAllDefaults()}
                          >
                            {t("settings.danger.resetAllConfirm")}
                          </button>
                        </div>
                      ) : (
                        <button
                          type="button"
                          className="btn btn-danger-ghost"
                          onClick={() => {
                            setConfirmReplaceBackup(false);
                            setConfirmResetAll(true);
                          }}
                        >
                          {t("settings.danger.resetAllBtn")}
                        </button>
                      )}
                    </div>

                    <div className="setting-row">
                      <div className="setting-info">
                        <span className="setting-name">{t("settings.danger.replaceBackupName")}</span>
                        <span className="setting-desc">{t("settings.danger.replaceBackupDesc")}</span>
                      </div>
                      {confirmReplaceBackup ? (
                        <div className="inline-controls is-nowrap">
                          <button
                            type="button"
                            className="btn"
                            disabled={backupBusy}
                            onClick={() => setConfirmReplaceBackup(false)}
                          >
                            {t("common.cancel")}
                          </button>
                          <button
                            type="button"
                            className="btn btn-danger"
                            disabled={backupBusy}
                            onClick={() => {
                              setConfirmReplaceBackup(false);
                              void handleImportBackup("replace");
                            }}
                          >
                            {t("settings.danger.replaceBackupConfirm")}
                          </button>
                        </div>
                      ) : (
                        <button
                          type="button"
                          className="btn btn-danger-ghost"
                          disabled={backupBusy}
                          onClick={() => {
                            setConfirmResetAll(false);
                            setConfirmReplaceBackup(true);
                          }}
                        >
                          {t("settings.danger.replaceBackupBtn")}
                        </button>
                      )}
                    </div>
                  </div>
                </section>
              )}
            </main>
          </div>
        </div>
      ) : (
        <div
          id="settings-tabpanel-stats"
          role="tabpanel"
          aria-labelledby="settings-tab-stats"
          className="settings-scroll"
        >
          <main className="settings-content">
          <>
            {/* Companion Bond & Streak Card */}
            <section className="settings-card bond-card">
              <div className="bond-top">
                <div className="bond-identity">
                  <div className="bond-heading-row">
                    <span className="bond-name">{resolvedBondTitle}</span>
                    <span className="bond-level-tag tabular-nums">Lv.{bond.level}</span>
                  </div>
                  <span className="bond-sub tabular-nums">
                    {t("stats.bond.totalSub", {
                      duration: formatDuration(bond.totalFocusSec),
                      rounds: bond.totalRounds,
                    })}
                  </span>
                </div>

                <div className="bond-streak">
                  <div className="bond-streak-top">
                    <span className="bond-streak-label">{t("stats.bond.streakLabel")}</span>
                    <span className={`bond-checkin${bond.activeToday ? " is-done" : ""}`}>
                      <span className="bond-checkin-dot" aria-hidden="true" />
                      {bond.activeToday ? t("stats.bond.checkedToday") : t("stats.bond.uncheckedToday")}
                    </span>
                  </div>
                  <div className="bond-streak-row tabular-nums">
                    <div className="bond-streak-val">
                      {bond.currentStreak}
                      <span className="bond-streak-unit">{t("stats.bond.dayUnit")}</span>
                    </div>
                    <span className="bond-streak-best">
                      {t("stats.bond.longest", { days: bond.longestStreak })}
                    </span>
                  </div>
                </div>
              </div>

              <div className="bond-progress-block">
                <div className="bond-progress-meta tabular-nums">
                  <span className="bond-points">
                    {t("stats.bond.points")} <strong>{bond.points}</strong>
                    {!isMaxBond && <span className="bond-points-target"> / {bond.nextLevelPts}</span>}
                  </span>
                  <span className="bond-next-hint">
                    {isMaxBond
                      ? t("stats.bond.maxHint")
                      : t("stats.bond.nextHint", {
                          level: bond.level + 1,
                          points: Math.max(0, bond.nextLevelPts - bond.points),
                        })}
                  </span>
                </div>
                <div className="bond-progress-track">
                  <div className="bond-progress-fill" style={{ width: `${bondProgressPct}%` }} />
                </div>

                <div className="bond-milestones" role="list" aria-label={t("stats.bond.milestonesAria")}>
                  {[
                    { lv: 1, label: t("stats.bond.milestone1") },
                    { lv: 2, label: t("stats.bond.milestone2") },
                    { lv: 3, label: t("stats.bond.milestone2") },
                    { lv: 4, label: t("stats.bond.milestone2") },
                    { lv: 5, label: t("stats.bond.milestone5") },
                  ].map(({ lv, label }) => {
                    const unlocked = bond.level >= lv;
                    const isCurrent = bond.level === lv;
                    return (
                      <span
                        key={lv}
                        role="listitem"
                        className={`bond-milestone${unlocked ? " is-unlocked" : ""}${isCurrent ? " is-current" : ""}`}
                        title={
                          unlocked
                            ? t("stats.bond.milestoneUnlocked", { lv, label })
                            : t("stats.bond.milestoneLocked", { lv, label })
                        }
                      >
                        <span className="bond-milestone-dot" aria-hidden="true" />
                        <span className="bond-milestone-lv tabular-nums">Lv.{lv}</span>
                        <span className="bond-milestone-label">{label}</span>
                      </span>
                    );
                  })}
                </div>
              </div>
            </section>

            {achievements.length > 0 && (
            <section className="settings-card achievements-card">
              <div className="achievements-head">
                <h2 className="card-title">
                  <span className="card-dot" />
                  {t("stats.achievements.title")}
                </h2>
                <span className="achievements-count tabular-nums">
                  {t("stats.achievements.count", {
                    unlocked: unlockedAchievementCount,
                    total: achievements.length,
                  })}
                </span>
              </div>
              <div className="achievements-grid" role="list" aria-label={t("stats.achievements.aria")}>
                {achievements.map((badge) => {
                  const copy = ACHIEVEMENT_COPY[badge.id];
                  const title = copy ? t(copy.title) : badge.id;
                  const desc = copy ? t(copy.desc) : "";
                  return (
                    <article
                      key={badge.id}
                      role="listitem"
                      className={`achievement-badge${badge.unlocked ? " is-unlocked" : " is-locked"}`}
                    >
                      <div className="achievement-badge-top">
                        <span className="achievement-badge-icon">
                          <AchievementBadgeIcon id={badge.id} />
                        </span>
                        <div className="achievement-badge-copy">
                          <strong className="achievement-badge-title">{title}</strong>
                          <span className="achievement-badge-desc">{desc}</span>
                        </div>
                      </div>
                      {badge.unlocked && badge.unlockedAt ? (
                        <span className="achievement-badge-meta tabular-nums">
                          {t("stats.achievements.unlockedAt", { date: badge.unlockedAt })}
                        </span>
                      ) : (
                        <span className="achievement-badge-progress tabular-nums">
                          {t("stats.achievements.progress", {
                            progress: badge.progress,
                            target: badge.target,
                          })}
                        </span>
                      )}
                    </article>
                  );
                })}
              </div>
            </section>
            )}

            {/* Summary Metric Cards */}
            <section className="stats-cards">
              <div className="metric-card">
                <span className="metric-label">{t("stats.metric.todayRounds")}</span>
                <span className="metric-value tabular-nums">{todayRounds}</span>
                <span className="metric-sub tabular-nums">
                  {todayRounds > 0
                    ? t("stats.metric.avgPerRound", {
                        duration: formatDuration(Math.round(todayFocusSeconds / todayRounds)),
                      })
                    : t("stats.metric.noRoundsToday")}
                </span>
              </div>
              <div className="metric-card metric-card-goal">
                <div className="metric-goal-text">
                  <span className="metric-label">{t("stats.metric.todayFocusGoal")}</span>
                  <span className="metric-value tabular-nums">
                    {formatDuration(todayFocusSeconds)}
                  </span>
                  <span className={`metric-sub${dailyGoalReached ? " is-reached" : ""}`}>
                    {dailyGoalReached
                      ? t("stats.metric.goalReached")
                      : t("stats.metric.goalTarget", { mins: dailyGoalMinutes })}
                  </span>
                </div>
                <div className="goal-ring-wrap" role="img" aria-label={t("stats.metric.goalRingAria", { pct: dailyGoalPct })}>
                  <svg width="48" height="48" viewBox="0 0 48 48" aria-hidden="true">
                    <circle
                      cx="24"
                      cy="24"
                      r="19"
                      fill="none"
                      stroke="var(--bg-subtle)"
                      strokeWidth="4.5"
                    />
                    <circle
                      cx="24"
                      cy="24"
                      r="19"
                      fill="none"
                      stroke={dailyGoalReached ? "#2f9c69" : "var(--brand-pink)"}
                      strokeWidth="4.5"
                      strokeLinecap="round"
                      strokeDasharray={2 * Math.PI * 19}
                      strokeDashoffset={2 * Math.PI * 19 * (1 - dailyGoalPct / 100)}
                      transform="rotate(-90 24 24)"
                      style={{ transition: "stroke-dashoffset 320ms ease, stroke 200ms ease" }}
                    />
                  </svg>
                  <span className={`goal-ring-pct tabular-nums${dailyGoalReached ? " is-reached" : ""}`}>
                    {dailyGoalReached ? "✓" : `${dailyGoalPct}%`}
                  </span>
                </div>
              </div>
              <div className="metric-card">
                <span className="metric-label">{t("stats.metric.weekTotal")}</span>
                <span className="metric-value tabular-nums">
                  {formatDuration(weeklyTotalSeconds)}
                </span>
                <span className="metric-sub tabular-nums">
                  {t("stats.metric.dailyAvg", {
                    duration: formatDuration(Math.round(weeklyTotalSeconds / 7)),
                  })}
                </span>
              </div>
            </section>

            {/* Weekly 7-day Bar Chart */}
            <section className="settings-card">
              <div className="card-header">
                <h2 className="card-title">
                  <span className="card-dot" />
                  {t("stats.trend.title")}
                </h2>
                <span className="card-hint">{t("stats.trend.unit")}</span>
              </div>
              {weekly.length === 0 ? (
                <div className="empty-state">{t("stats.trend.empty")}</div>
              ) : (
                <div className="chart-wrap">
                  {weekly.map((day) => {
                    const pct = clamp(
                      Math.round((day.focusSeconds / weeklyMaxSeconds) * 100),
                      day.focusSeconds > 0 ? 6 : 2,
                      100,
                    );
                    const isToday = day.date === todayDateStr;
                    return (
                      <div
                        key={day.date}
                        className={`chart-col${isToday ? " is-today" : ""}`}
                        title={t("stats.trend.barTooltip", {
                          date: day.date,
                          duration: formatDuration(day.focusSeconds),
                          rounds: day.completedRounds,
                        })}
                      >
                        <span className="chart-val tabular-nums">
                          {day.focusSeconds > 0 ? formatMinutesCompact(day.focusSeconds) : "0m"}
                        </span>
                        <div className="chart-bar-track">
                          <div className="chart-bar-fill" style={{ height: `${pct}%` }} />
                        </div>
                        <span className="chart-day">{day.label || formatWeekday(day.date)}</span>
                      </div>
                    );
                  })}
                </div>
              )}
            </section>

            {/* Calendar-Week Review Card (This Week / Last Week + WoW Delta + Full Notes) */}
            <section className="settings-card weekly-review-card">
              <div className="card-header">
                <div className="weekly-review-title-group">
                  <h2 className="card-title">
                    <span className="card-dot is-cyan" />
                    {t("stats.weekly.title")}
                  </h2>
                  {weeklyReport && (
                    <span className="card-hint tabular-nums">
                      {weeklyReport.startDate.slice(5)} ~ {weeklyReport.endDate.slice(5)}
                    </span>
                  )}
                </div>
                <div className="inline-controls is-nowrap">
                  <div className="mode-segment is-nowrap" role="group" aria-label={t("stats.weekly.switchAria")}>
                    <button
                      type="button"
                      className={`mode-seg-btn${weekOffset === 0 ? " is-active" : ""}`}
                      {...toggleButtonAriaProps(weekOffset === 0)}
                      onClick={() => {
                        setWeekOffset(0);
                        setShowAllWeeklyNotes(false);
                      }}
                    >
                      {t("stats.weekly.thisWeek")}
                    </button>
                    <button
                      type="button"
                      className={`mode-seg-btn${weekOffset === -1 ? " is-active" : ""}`}
                      {...toggleButtonAriaProps(weekOffset === -1)}
                      onClick={() => {
                        setWeekOffset(-1);
                        setShowAllWeeklyNotes(false);
                      }}
                    >
                      {t("stats.weekly.lastWeek")}
                    </button>
                  </div>
                  <button
                    type="button"
                    className="btn"
                    title={t("stats.weekly.copyTitle")}
                    onClick={() => void handleCopyWeeklyMarkdown()}
                  >
                    {t("stats.weekly.copyBtn")}
                  </button>
                </div>
              </div>

              {weeklyReport && (
                <>
                  <div className="weekly-review-kpis">
                    <div className="weekly-kpi-box">
                      <span className="weekly-kpi-label">{t("stats.weekly.kpiTotal")}</span>
                      <span className="weekly-kpi-value tabular-nums">
                        {formatDuration(weeklyReport.totalFocusSec)}
                      </span>
                      <span
                        className={`weekly-wow-badge tabular-nums${
                          !weeklyReport.hasPrevData
                            ? " is-neutral"
                            : weeklyReport.deltaFocusSec > 0
                              ? " is-up"
                              : weeklyReport.deltaFocusSec < 0
                                ? " is-down"
                                : " is-neutral"
                        }`}
                      >
                        {!weeklyReport.hasPrevData
                          ? t("stats.weekly.wowNoPrev")
                          : weeklyReport.deltaFocusSec === 0
                            ? t("stats.weekly.wowFlat")
                            : t("stats.weekly.wowDelta", {
                                sign: weeklyReport.deltaFocusSec > 0 ? "+" : "-",
                                duration: formatDuration(Math.abs(weeklyReport.deltaFocusSec)),
                                pct:
                                  weeklyReport.deltaFocusPct > 0
                                    ? `+${weeklyReport.deltaFocusPct}`
                                    : weeklyReport.deltaFocusPct,
                              })}
                      </span>
                    </div>

                    <div className="weekly-kpi-box">
                      <span className="weekly-kpi-label">{t("stats.weekly.kpiRoundsAvg")}</span>
                      <span className="weekly-kpi-value tabular-nums">
                        {t("stats.weekly.roundsVal", { rounds: weeklyReport.completedRounds })}
                      </span>
                      <span className="weekly-kpi-sub tabular-nums">
                        {t("stats.weekly.avgSub", { duration: formatDuration(weeklyReport.avgDailySec) })}
                        {weeklyReport.hasPrevData && weeklyReport.deltaRounds !== 0
                          ? t("stats.weekly.roundsDelta", {
                              delta:
                                weeklyReport.deltaRounds > 0
                                  ? `+${weeklyReport.deltaRounds}`
                                  : weeklyReport.deltaRounds,
                            })
                          : ""}
                      </span>
                    </div>

                    <div className="weekly-kpi-box">
                      <span className="weekly-kpi-label">{t("stats.weekly.kpiActivePeak")}</span>
                      <span className="weekly-kpi-value tabular-nums">
                        {t("stats.weekly.activeDaysVal", { days: weeklyReport.activeDays })}
                      </span>
                      <span className="weekly-kpi-sub tabular-nums">
                        {weeklyReport.peakDayDate && weeklyReport.peakDayFocusSec > 0
                          ? t("stats.weekly.peakSub", {
                              weekday: formatWeekday(weeklyReport.peakDayDate),
                              duration: formatDuration(weeklyReport.peakDayFocusSec),
                            })
                          : t("stats.weekly.noFocusInWeek")}
                      </span>
                    </div>
                  </div>

                  {weeklyReport.tags.length > 0 && (
                    <div className="weekly-review-section">
                      <span className="weekly-section-title">{t("stats.weekly.tagDistTitle")}</span>
                      <div className="weekly-tag-pills">
                        {weeklyReport.tags.map((item) => {
                          const totalSec = weeklyReport.totalFocusSec || 1;
                          const pct = Math.round((item.focusSeconds / totalSec) * 100);
                          return (
                            <span
                              key={item.tag || "__untagged__"}
                              className="weekly-tag-pill tabular-nums"
                            >
                              <strong>{item.tag ? `#${item.tag}` : t("common.untagged")}</strong>
                              <span>
                                {formatDuration(item.focusSeconds)} ({pct}%)
                              </span>
                            </span>
                          );
                        })}
                      </div>
                    </div>
                  )}

                  <div className="weekly-review-section">
                    <div className="weekly-section-head">
                      <span className="weekly-section-title">
                        {t("stats.weekly.notesTitle", { count: weeklyReport.notes.length })}
                      </span>
                      {weeklyReport.notes.length > 5 && (
                        <button
                          type="button"
                          className="btn btn-xs"
                          onClick={() => setShowAllWeeklyNotes((v) => !v)}
                        >
                          {showAllWeeklyNotes
                            ? t("common.close")
                            : t("stats.weekly.expandAllNotes", { count: weeklyReport.notes.length })}
                        </button>
                      )}
                    </div>
                    {weeklyReport.notes.length === 0 ? (
                      <div className="weekly-notes-empty">
                        {t("stats.weekly.notesEmpty", {
                          weekLabel:
                            weekOffset === 0 ? t("stats.weekly.thisWeek") : t("stats.weekly.lastWeek"),
                        })}
                      </div>
                    ) : (
                      <ul className="weekly-notes-list">
                        {(showAllWeeklyNotes
                          ? weeklyReport.notes
                          : weeklyReport.notes.slice(0, 5)
                        ).map((item) => (
                          <li key={item.id} className="weekly-note-item">
                            <span className="weekly-note-time tabular-nums">
                              {formatDateTimeShort(item.startedAt)}
                            </span>
                            {item.tag && <span className="badge badge-tag">#{item.tag}</span>}
                            <span className="weekly-note-text">{item.note}</span>
                            <span className="weekly-note-dur tabular-nums">
                              {formatDuration(item.actualSeconds)}
                            </span>
                          </li>
                        ))}
                      </ul>
                    )}
                  </div>
                </>
              )}
            </section>

            {/* 90-Day GitHub-Style Focus Heatmap */}
            <section className="settings-card">
              <div className="card-header">
                <h2 className="card-title">
                  <span className="card-dot" />
                  {t("stats.heatmap.title")}
                </h2>
                <div className="heatmap-legend">
                  <span className="card-hint tabular-nums" aria-live="polite">
                    {hoveredHeatDay
                      ? t("stats.trend.barTooltip", {
                          date: hoveredHeatDay.date,
                          duration: formatDuration(hoveredHeatDay.focusSeconds),
                          rounds: hoveredHeatDay.completedRounds,
                        })
                      : t("stats.heatmap.activeDays", { days: heatmapActiveDays })}
                  </span>
                  <span className="heatmap-legend-text">{t("stats.heatmap.less")}</span>
                  {[0, 1, 2, 3, 4].map((lv) => (
                    <span key={lv} className={`heatmap-cell is-lv-${lv}`} aria-hidden="true" />
                  ))}
                  <span className="heatmap-legend-text">{t("stats.heatmap.more")}</span>
                </div>
              </div>
              {heatmapWeeks.length === 0 ? (
                <div className="empty-state">{t("stats.heatmap.empty")}</div>
              ) : (
                <div
                  className="heatmap-wrap"
                  onMouseLeave={() => setHoveredHeatDay(null)}
                  onBlur={(e) => {
                    if (!e.currentTarget.contains(e.relatedTarget as Node | null)) {
                      setHoveredHeatDay(null);
                    }
                  }}
                >
                  <div className="heatmap-weekdays" aria-hidden="true">
                    <span className="heatmap-month-spacer" />
                    <span>{t("weekday.short.1")}</span>
                    <span />
                    <span>{t("weekday.short.3")}</span>
                    <span />
                    <span>{t("weekday.short.5")}</span>
                    <span />
                    <span>{t("weekday.short.0")}</span>
                  </div>
                  <div className="heatmap-grid" role="grid" aria-label={t("stats.heatmap.title")}>
                    {heatmapWeeks.map((col, colIdx) => (
                      <div className="heatmap-col" role="row" key={colIdx}>
                        <span className="heatmap-month-label" aria-hidden="true">
                          {heatmapMonthLabels[colIdx] || ""}
                        </span>
                        {col.map((day, rowIdx) => {
                          if (!day) {
                            return <span key={rowIdx} className="heatmap-cell is-empty" aria-hidden="true" />;
                          }
                          const ratio = day.focusSeconds / Math.max(1, dailyGoalSeconds);
                          const lv =
                            day.focusSeconds <= 0
                              ? 0
                              : ratio >= 1
                                ? 4
                                : ratio >= 0.6
                                  ? 3
                                  : ratio >= 0.25
                                    ? 2
                                    : 1;
                          const isToday = day.date === todayDateStr;
                          const daySummary = t("stats.trend.barTooltip", {
                            date: day.date,
                            duration: formatDuration(day.focusSeconds),
                            rounds: day.completedRounds,
                          });
                          const isTabbable = day.date === defaultFocusedHeatDate;
                          return (
                            <button
                              key={day.date}
                              ref={(el) => {
                                if (el) {
                                  heatmapCellRefs.current.set(day.date, el);
                                } else {
                                  heatmapCellRefs.current.delete(day.date);
                                }
                              }}
                              type="button"
                              role="gridcell"
                              tabIndex={isTabbable ? 0 : -1}
                              className={`heatmap-cell is-lv-${lv}${isToday ? " is-today" : ""}`}
                              title={daySummary}
                              aria-label={daySummary}
                              onKeyDown={(e) => handleHeatmapKeyDown(colIdx, rowIdx, e)}
                              onFocus={() => {
                                setFocusedHeatDate(day.date);
                                setHoveredHeatDay({
                                  date: day.date,
                                  focusSeconds: day.focusSeconds,
                                  completedRounds: day.completedRounds,
                                });
                              }}
                              onMouseEnter={() =>
                                setHoveredHeatDay({
                                  date: day.date,
                                  focusSeconds: day.focusSeconds,
                                  completedRounds: day.completedRounds,
                                })
                              }
                            />
                          );
                        })}
                      </div>
                    ))}
                  </div>
                </div>
              )}
            </section>

            {/* 24-Hour & Weekday Focus Rhythm */}
            <section className="settings-card focus-rhythm-card">
              <div className="card-header">
                <h2 className="card-title">
                  <span className="card-dot" />
                  {t("stats.rhythm.title")}
                </h2>
                <div className="mode-segment is-nowrap" role="group" aria-label={t("stats.rhythm.rangeAria")}>
                  {RHYTHM_RANGE_OPTIONS.map((opt) => (
                    <button
                      key={opt.value}
                      type="button"
                      className={`mode-seg-btn${rhythmRange === opt.value ? " is-active" : ""}`}
                      {...toggleButtonAriaProps(rhythmRange === opt.value)}
                      onClick={() => setRhythmRange(opt.value)}
                    >
                      {t(opt.labelKey)}
                    </button>
                  ))}
                </div>
              </div>

              {focusRhythm && (focusRhythm.tags.length > 0 || rhythmTag !== "") && (
                <div className="record-filter-bar" role="group" aria-label={t("stats.rhythm.tagFilterAria")}>
                  <button
                    type="button"
                    className={`record-filter-pill${rhythmTag === "" ? " is-active" : ""}`}
                    {...toggleButtonAriaProps(rhythmTag === "")}
                    onClick={() => setRhythmTag("")}
                  >
                    {t("common.all")}
                  </button>
                  {focusRhythm.tags.map((item) => {
                    const key = item.tag ? item.tag : "__untagged__";
                    const label = item.tag ? `#${item.tag}` : t("common.untagged");
                    return (
                      <button
                        key={key}
                        type="button"
                        className={`record-filter-pill${rhythmTag === key ? " is-active" : ""}`}
                        {...toggleButtonAriaProps(rhythmTag === key)}
                        onClick={() => setRhythmTag((prev) => (prev === key ? "" : key))}
                      >
                        {label}
                      </button>
                    );
                  })}
                </div>
              )}

              {!focusRhythm || focusRhythm.totalFocusSec <= 0 ? (
                <div className="empty-state">
                  {rhythmTag ? t("stats.rhythm.emptyFiltered") : t("stats.rhythm.empty")}
                </div>
              ) : (
                <>
                  {focusRhythm.totalSessions > 0 && focusRhythm.totalSessions < 3 && (
                    <p className="rhythm-hint">{t("stats.rhythm.lowSample")}</p>
                  )}

                  <div className="rhythm-golden" role="group" aria-label={t("stats.rhythm.goldenTitle")}>
                    <div className="rhythm-golden-box is-peak">
                      <span className="rhythm-golden-label">{t("stats.rhythm.peakSlotLabel")}</span>
                      <span className="rhythm-golden-value">
                        {t("stats.rhythm.peakSlotValue", {
                          name: t(
                            RHYTHM_SLOT_I18N[focusRhythm.peakSlot] ?? "stats.rhythm.slot.morning",
                          ),
                          range: peakSlotRange
                            ? `${peakSlotRange.start}–${peakSlotRange.end}`
                            : "",
                          pct: focusRhythm.peakSlotSharePct,
                        })}
                      </span>
                    </div>
                    <div className="rhythm-golden-box">
                      <span className="rhythm-golden-label">{t("stats.rhythm.peakHourLabel")}</span>
                      <span className="rhythm-golden-value tabular-nums">
                        {padHourLabel(focusRhythm.peakHour)}:00–{padHourLabel(focusRhythm.peakHour)}:59
                      </span>
                    </div>
                    <div className="rhythm-golden-box">
                      <span className="rhythm-golden-label">{t("stats.rhythm.peakWeekdayLabel")}</span>
                      <span className="rhythm-golden-value">
                        {t(`weekday.${focusRhythm.peakWeekday}` as keyof Messages)}
                      </span>
                    </div>
                  </div>

                  <div className="rhythm-section">
                    <div className="rhythm-section-head">
                      <span className="weekly-section-title">{t("stats.rhythm.hourTitle")}</span>
                      {rhythmReadoutHour && (
                        <span className="rhythm-readout tabular-nums">
                          {t("stats.rhythm.hourTooltip", {
                            start: `${padHourLabel(rhythmReadoutHour.hour)}:00`,
                            end: `${padHourLabel(rhythmReadoutHour.hour)}:59`,
                            duration: formatDuration(rhythmReadoutHour.focusSeconds),
                            sessions: rhythmReadoutHour.sessions,
                          })}
                        </span>
                      )}
                    </div>
                    <div
                      className="rhythm-hour-chart"
                      role="img"
                      aria-label={t("stats.rhythm.hourAxisAria")}
                      onMouseLeave={() => setHoveredRhythmHour(null)}
                    >
                      {rhythmHours.map((bucket) => {
                        const pct =
                          rhythmHourMax > 0 && bucket.focusSeconds > 0
                            ? clamp(Math.round((bucket.focusSeconds / rhythmHourMax) * 100), 8, 100)
                            : 0;
                        const isPeak = bucket.hour === focusRhythm.peakHour;
                        const tooltip = t("stats.rhythm.hourTooltip", {
                          start: `${padHourLabel(bucket.hour)}:00`,
                          end: `${padHourLabel(bucket.hour)}:59`,
                          duration: formatDuration(bucket.focusSeconds),
                          sessions: bucket.sessions,
                        });
                        return (
                          <div
                            key={bucket.hour}
                            className={`rhythm-hour-col${isPeak ? " is-peak" : ""}${
                              bucket.focusSeconds <= 0 ? " is-zero" : ""
                            }`}
                            title={tooltip}
                            onMouseEnter={() => setHoveredRhythmHour(bucket.hour)}
                          >
                            <div className="rhythm-hour-track">
                              <div
                                className="rhythm-hour-fill"
                                style={{ height: `${pct}%` }}
                              />
                            </div>
                          </div>
                        );
                      })}
                    </div>
                    <div className="rhythm-hour-axis" aria-hidden="true">
                      {rhythmHours.map((bucket) => (
                        <span key={bucket.hour} className="rhythm-hour-tick">
                          {bucket.hour === 0 ||
                          bucket.hour === 6 ||
                          bucket.hour === 12 ||
                          bucket.hour === 18 ||
                          bucket.hour === 23
                            ? padHourLabel(bucket.hour)
                            : ""}
                        </span>
                      ))}
                    </div>

                    <div className="rhythm-slot-grid">
                      {focusRhythm.timeSlots.map((slot) => {
                        const nameKey = RHYTHM_SLOT_I18N[slot.key] ?? "stats.rhythm.slot.morning";
                        const range = slotClockRange(slot.startHour, slot.endHour);
                        const isPeak = slot.key === focusRhythm.peakSlot;
                        return (
                          <div
                            key={slot.key}
                            className={`rhythm-slot${isPeak ? " is-peak" : ""}`}
                            title={t("stats.rhythm.hourTooltip", {
                              start: range.start,
                              end: range.end,
                              duration: formatDuration(slot.focusSeconds),
                              sessions: slot.sessions,
                            })}
                          >
                            <span className="rhythm-slot-name">{t(nameKey)}</span>
                            <span className="rhythm-slot-range tabular-nums">
                              {range.start}–{range.end}
                            </span>
                            <span className="rhythm-slot-meta tabular-nums">
                              {t("stats.rhythm.slotMeta", {
                                duration: formatDuration(slot.focusSeconds),
                                pct: slot.sharePct,
                              })}
                            </span>
                          </div>
                        );
                      })}
                    </div>
                  </div>

                  <div className="rhythm-section">
                    <div className="rhythm-section-head">
                      <span className="weekly-section-title">{t("stats.rhythm.weekdayTitle")}</span>
                      <div
                        className="mode-segment is-nowrap"
                        role="group"
                        aria-label={t("stats.rhythm.weekdayModeAria")}
                      >
                        <button
                          type="button"
                          className={`mode-seg-btn${rhythmWeekdayMode === "total" ? " is-active" : ""}`}
                          {...toggleButtonAriaProps(rhythmWeekdayMode === "total")}
                          onClick={() => setRhythmWeekdayMode("total")}
                        >
                          {t("stats.rhythm.weekdayTotal")}
                        </button>
                        <button
                          type="button"
                          className={`mode-seg-btn${rhythmWeekdayMode === "avg" ? " is-active" : ""}`}
                          {...toggleButtonAriaProps(rhythmWeekdayMode === "avg")}
                          onClick={() => setRhythmWeekdayMode("avg")}
                        >
                          {t("stats.rhythm.weekdayAvg")}
                        </button>
                      </div>
                    </div>
                    <div className="chart-wrap rhythm-weekday-chart">
                      {rhythmWeekdays.map((day) => {
                        const value =
                          rhythmWeekdayMode === "avg" ? day.avgFocusSeconds : day.focusSeconds;
                        const pct =
                          rhythmWeekdayMax > 0 && value > 0
                            ? clamp(Math.round((value / rhythmWeekdayMax) * 100), 6, 100)
                            : 2;
                        const isPeak = day.weekday === rhythmWeekdayPeak;
                        return (
                          <div
                            key={day.weekday}
                            className={`chart-col${isPeak ? " is-peak" : ""}`}
                            title={t("stats.rhythm.weekdayTooltip", {
                              duration: formatDuration(day.focusSeconds),
                              avg: formatDuration(day.avgFocusSeconds),
                              activeDays: day.activeDays,
                              rounds: day.completedRounds,
                            })}
                          >
                            <span className="chart-val tabular-nums">
                              {value > 0 ? formatMinutesCompact(value) : "0m"}
                            </span>
                            <div className="chart-bar-track">
                              <div className="chart-bar-fill" style={{ height: `${pct}%` }} />
                            </div>
                            <span className="chart-day">
                              {t(`weekday.${day.weekday}` as keyof Messages)}
                            </span>
                          </div>
                        );
                      })}
                    </div>
                  </div>
                </>
              )}
            </section>

            {/* Weekly Tag Distribution */}
            <section className="settings-card">
              <div className="card-header">
                <h2 className="card-title">
                  <span className="card-dot is-cyan" />
                  {t("stats.tags.title")}
                </h2>
                <span className="card-hint">{t("stats.tags.hint")}</span>
              </div>
              {tagStats.length === 0 ? (
                <div className="empty-state">{t("stats.tags.empty")}</div>
              ) : (
                <div className="tag-stats-list">
                  {tagStats.map((item) => {
                    const ratio =
                      tagTotalSeconds > 0
                        ? clamp(Math.round((item.focusSeconds / tagTotalSeconds) * 100), 2, 100)
                        : 0;
                    const label = item.tag ? `#${item.tag}` : t("common.untagged");
                    const filterKey = item.tag || "__untagged__";
                    const isSelected = effectiveRecordTagFilter === filterKey;
                    return (
                      <button
                        type="button"
                        className={`tag-stat-row is-clickable${isSelected ? " is-selected" : ""}`}
                        key={filterKey}
                        title={
                          isSelected
                            ? t("stats.tags.clearFilterTitle")
                            : t("stats.tags.filterTitle", { label })
                        }
                        onClick={() =>
                          setRecordTagFilter((prev) => (prev === filterKey ? "__all__" : filterKey))
                        }
                      >
                        <div className="tag-stat-head">
                          <span className={`tag-stat-name${!item.tag ? " is-muted" : ""}`}>
                            {label}
                          </span>
                          <span className="tag-stat-meta tabular-nums">
                            {t("stats.tags.rowMeta", {
                              duration: formatDuration(item.focusSeconds),
                              rounds: item.completedRounds,
                              pct: ratio,
                            })}
                          </span>
                        </div>
                        <div className="tag-stat-track">
                          <div
                            className={`tag-stat-fill${!item.tag ? " is-muted" : ""}`}
                            style={{ width: `${ratio}%` }}
                          />
                        </div>
                      </button>
                    );
                  })}
                </div>
              )}
            </section>

            {/* Recent Records Table */}
            <section className="settings-card">
              <div className="card-header">
                <h2 className="card-title">
                  <span className="card-dot is-cyan" />
                  {t("stats.records.title")}
                </h2>
                <div className="inline-controls is-nowrap">
                  <button
                    type="button"
                    className={`btn${showManualForm ? " is-toggled" : ""}`}
                    onClick={handleToggleManualForm}
                  >
                    {showManualForm ? t("stats.records.collapseManual") : t("stats.records.addManual")}
                  </button>
                  <button
                    type="button"
                    className="btn"
                    title={t("stats.records.copyDailyTitle")}
                    onClick={() => void handleCopyDailyMarkdown()}
                  >
                    {t("stats.records.copyDailyBtn")}
                  </button>
                  <button
                    type="button"
                    className="btn"
                    title={t("stats.records.syncNoteTitle")}
                    disabled={syncingNote}
                    onClick={() => void handleSyncDailyNote()}
                  >
                    {syncingNote ? t("settings.noteSync.syncing") : t("stats.records.syncNoteBtn")}
                  </button>
                  <button
                    type="button"
                    className="btn"
                    title={t("stats.weekly.copyTitle")}
                    onClick={() => void handleCopyWeeklyMarkdown()}
                  >
                    {t("stats.weekly.copyBtn")}
                  </button>
                  <button
                    type="button"
                    className="btn btn-primary"
                    disabled={exporting}
                    onClick={() => void handleExportCSV()}
                  >
                    {exporting ? t("stats.records.exportingCsv") : t("stats.records.exportCsvBtn")}
                  </button>
                </div>
              </div>

              {showManualForm && (
                <form className="manual-record-form" onSubmit={(e) => void handleSubmitManualRecord(e)}>
                  <div className="manual-record-grid">
                    <label className="manual-field">
                      <span className="manual-field-label">{t("stats.records.manualEndedAt")}</span>
                      <input
                        type="datetime-local"
                        className="manual-input"
                        value={manualEndedAt}
                        onChange={(e) => setManualEndedAt(e.target.value)}
                        required
                      />
                    </label>
                    <label className="manual-field">
                      <span className="manual-field-label">{t("stats.records.manualMinutes")}</span>
                      <input
                        type="number"
                        className="manual-input tabular-nums"
                        min={1}
                        max={240}
                        value={manualMinutes}
                        onChange={(e) => setManualMinutes(e.target.value)}
                        required
                      />
                    </label>
                    <label className="manual-field">
                      <span className="manual-field-label">{t("stats.records.manualMode")}</span>
                      <select
                        className="manual-input manual-select"
                        value={manualMode}
                        onChange={(e) =>
                          setManualMode(e.target.value === "stopwatch" ? "stopwatch" : "countdown")
                        }
                      >
                        <option value="countdown">{t("stats.records.manualModeCountdown")}</option>
                        <option value="stopwatch">{t("stats.records.manualModeStopwatch")}</option>
                      </select>
                    </label>
                    <label className="manual-field">
                      <span className="manual-field-label">{t("stats.records.manualTag")}</span>
                      <select
                        className="manual-input manual-select"
                        value={manualTag}
                        onChange={(e) => setManualTag(e.target.value)}
                      >
                        <option value="">{t("common.noTag")}</option>
                        {(settings.tags ?? []).map((tag) => (
                          <option key={tag} value={tag}>
                            #{tag}
                          </option>
                        ))}
                      </select>
                    </label>
                  </div>
                  <div className="manual-note-row">
                    <AccessibleField label={t("stats.records.manualNoteLabel")} hideLabel>
                      {({ id }) => (
                        <input
                          id={id}
                          type="text"
                          className="tag-add-input"
                          maxLength={120}
                          placeholder={t("stats.records.manualNotePlaceholder")}
                          value={manualNote}
                          onChange={(e) => setManualNote(e.target.value)}
                        />
                      )}
                    </AccessibleField>
                    <button
                      type="button"
                      className="btn"
                      onClick={() => setShowManualForm(false)}
                    >
                      {t("common.cancel")}
                    </button>
                    <button
                      type="submit"
                      className="btn btn-primary"
                      disabled={savingManual}
                    >
                      {savingManual ? t("common.saving") : t("stats.records.saveManual")}
                    </button>
                  </div>
                </form>
              )}

              {recentRecords.length > 0 && recordFilterOptions.length > 1 && (
                <div className="record-filter-bar" role="group" aria-label={t("stats.records.filterAria")}>
                  <button
                    type="button"
                    className={`record-filter-pill${effectiveRecordTagFilter === "__all__" ? " is-active" : ""}`}
                    {...toggleButtonAriaProps(effectiveRecordTagFilter === "__all__")}
                    onClick={() => setRecordTagFilter("__all__")}
                  >
                    {t("stats.records.filterAll", { count: recentRecords.length })}
                  </button>
                  {recordFilterOptions.map((opt) => (
                    <button
                      key={opt.key}
                      type="button"
                      className={`record-filter-pill${effectiveRecordTagFilter === opt.key ? " is-active" : ""}`}
                      {...toggleButtonAriaProps(effectiveRecordTagFilter === opt.key)}
                      onClick={() =>
                        setRecordTagFilter((prev) => (prev === opt.key ? "__all__" : opt.key))
                      }
                    >
                      {t("stats.records.filterItem", { label: opt.label, count: opt.count })}
                    </button>
                  ))}
                </div>
              )}

              {recentRecords.length === 0 ? (
                <div className="empty-state">{t("stats.records.empty")}</div>
              ) : filteredRecentRecords.length === 0 ? (
                <div className="empty-state">{t("stats.records.emptyFiltered")}</div>
              ) : (
                <div className="records-table-wrap">
                  <table className="records-table">
                    <thead>
                      <tr>
                        <th>{t("stats.records.colPhase")}</th>
                        <th>{t("stats.records.colTag")}</th>
                        <th>{t("stats.records.colNote")}</th>
                        <th>{t("stats.records.colStart")}</th>
                        <th>{t("stats.records.colDuration")}</th>
                        <th>{t("stats.records.colStatus")}</th>
                        <th className="record-action-col">{t("stats.records.colActions")}</th>
                      </tr>
                    </thead>
                    <tbody>
                      {filteredRecentRecords.map((rec) => {
                        const isFlow = rec.mode === "stopwatch";
                        const isEditing = editingNoteId === rec.id;
                        return (
                          <tr key={rec.id}>
                            <td>
                              <span
                                className={`badge ${
                                  rec.phase !== "focus"
                                    ? "badge-break"
                                    : isFlow
                                      ? "badge-flow"
                                      : "badge-focus"
                                }`}
                              >
                                {phaseLabel(rec.phase, rec.mode)}
                              </span>
                            </td>
                            <td>
                              {rec.tag ? (
                                <span className="badge badge-tag">#{rec.tag}</span>
                              ) : (
                                <span className="table-muted">-</span>
                              )}
                            </td>
                            <td className="record-note-cell">
                              {rec.phase !== "focus" ? (
                                <span className="table-muted">-</span>
                              ) : isEditing ? (
                                <AccessibleField label={t("stats.records.noteInputAria")} hideLabel>
                                  {({ id }) => (
                                    <input
                                      id={id}
                                      type="text"
                                      className="record-note-input"
                                      maxLength={120}
                                      autoFocus
                                      placeholder={t("stats.records.noteInputPlaceholder")}
                                      value={editingNoteDraft}
                                      onChange={(e) => setEditingNoteDraft(e.target.value)}
                                      onBlur={() => void handleSaveRecordNote(rec.id)}
                                      onKeyDown={(e) => {
                                        if (e.key === "Enter") {
                                          e.preventDefault();
                                          void handleSaveRecordNote(rec.id);
                                        } else if (e.key === "Escape") {
                                          setEditingNoteId(null);
                                        }
                                      }}
                                    />
                                  )}
                                </AccessibleField>
                              ) : (
                                <button
                                  type="button"
                                  className={`record-note-btn${rec.note ? "" : " is-empty"}`}
                                  title={
                                    rec.note
                                      ? t("stats.records.editNoteTitle", { note: rec.note })
                                      : t("stats.records.addNoteTitle")
                                  }
                                  onClick={() => {
                                    setEditingNoteId(rec.id);
                                    setEditingNoteDraft(rec.note ?? "");
                                  }}
                                >
                                  {rec.note || t("stats.records.addNoteBtn")}
                                </button>
                              )}
                            </td>
                            <td className="tabular-nums">{formatDateTimeShort(rec.startedAt)}</td>
                            <td className="tabular-nums">
                              {isFlow
                                ? t("stats.records.flowDuration", {
                                    duration: formatDuration(rec.actualSeconds),
                                  })
                                : `${formatDuration(rec.actualSeconds)} / ${formatDuration(rec.plannedSeconds)}`}
                            </td>
                            <td>
                              <span
                                className={`record-status${rec.completed ? " is-done" : ""}`}
                              >
                                <span className="record-status-dot" aria-hidden="true" />
                                {rec.completed
                                  ? t("stats.records.statusDone")
                                  : t("stats.records.statusIncomplete")}
                              </span>
                            </td>
                            <td className="record-action-col">
                              <button
                                type="button"
                                className={`record-delete-btn${confirmDeleteId === rec.id ? " is-confirm" : ""}`}
                                aria-label={
                                  confirmDeleteId === rec.id
                                    ? t("stats.records.deleteConfirmAria")
                                    : t("stats.records.deleteAria")
                                }
                                onClick={() => void handleDeleteRecord(rec.id)}
                              >
                                {confirmDeleteId === rec.id ? t("common.confirm") : t("common.delete")}
                              </button>
                            </td>
                          </tr>
                        );
                      })}
                    </tbody>
                  </table>
                </div>
              )}
            </section>
          </>
          </main>
        </div>
      )}

      {toast && (
        <div
          className={`snackbar${toast.isError ? " is-error" : " is-saved"}`}
          role="status"
          aria-live="polite"
        >
          <span className="snackbar-dot" aria-hidden="true" />
          <span>{toast.text}</span>
        </div>
      )}
    </div>
  );
};

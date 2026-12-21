import React, { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  AddManualRecord,
  DeleteRecord,
  ExportBackupJSON,
  ExportCSV,
  GetWeeklyReport,
  ImportBackupJSON,
  ImportThemeZip,
  ListOpenWindows,
  OpenThemesDir,
  ResetPetPosition,
  SetScale,
  SettingsClose,
  SettingsMinimize,
  SettingsToggleMaximize,
  UpdateRecordNote,
  UpdateSettings,
  isMyGoRuntime,
} from "../bridge";
import { OctopusMark } from "../components/OctopusMark";
import type {
  AmbientSettings,
  AmbientTrackId,
  AppearanceMode,
  AppStatePayload,
  FocusGuardSettings,
  OpenWindowInfo,
  Settings,
  SettingsPatch,
  WeeklyReport,
} from "../types";
import {
  AMBIENT_PRESETS,
  AMBIENT_TRACK_META,
  DEFAULT_AMBIENT_SETTINGS,
  ambientMixer,
} from "../utils/ambient";
import {
  clamp,
  formatDateTimeShort,
  formatDurationZh,
  formatMinutesCompact,
  formatWeekdayZh,
  phaseLabelZh,
} from "../utils/format";
import { copyTextToClipboard } from "../utils/clipboard";
import { playThemeSound } from "../utils/sound";
import { MotionDebugPanel } from "../components/MotionDebugPanel";
import { buildAssetUrl, isVideoMedia } from "../utils/theme";
import "../styles/settings.css";

interface SettingsPageProps {
  state: AppStatePayload;
}

type ActiveTab = "settings" | "stats";
type SettingsSection = "focus" | "audio" | "appearance" | "advanced";
type HotkeyField = "hotkeyToggle" | "hotkeyVisibility" | "hotkeyClickThrough";

const DAILY_GOAL_PRESETS = [60, 100, 150, 240];

const DEFAULT_HOTKEYS: Record<HotkeyField, string> = {
  hotkeyToggle: "Ctrl+Alt+P",
  hotkeyVisibility: "Ctrl+Alt+H",
  hotkeyClickThrough: "Ctrl+Alt+T",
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
  label: string;
  sub: string;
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

const QUICK_GUARD_PROCESSES = [
  { label: "Steam", value: "steam.exe" },
  { label: "微信", value: "weixin.exe" },
  { label: "旧版微信", value: "wechat.exe" },
  { label: "QQ", value: "qq.exe" },
  { label: "网易云", value: "cloudmusic.exe" },
];

const QUICK_GUARD_KEYWORDS = ["哔哩哔哩", "抖音", "YouTube", "微博", "知乎", "小红书"];

const RHYTHM_PRESETS: RhythmPreset[] = [
  {
    id: "classic",
    label: "经典 25 / 5",
    sub: "长休 15m",
    focusMinutes: 25,
    shortBreakMinutes: 5,
    longBreakMinutes: 15,
  },
  {
    id: "deep",
    label: "深度 50 / 10",
    sub: "长休 20m",
    focusMinutes: 50,
    shortBreakMinutes: 10,
    longBreakMinutes: 20,
  },
  {
    id: "flow",
    label: "长流 90 / 20",
    sub: "长休 30m",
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
  const commit = (raw: number) => {
    if (Number.isNaN(raw)) return;
    const clamped = clamp(Math.round(raw), min, max);
    if (clamped !== value) onChange(clamped);
  };

  return (
    <div className="duration-item">
      <div>
        <div className="duration-label">{label}</div>
        <div className="duration-unit">{unit}</div>
      </div>
      <div className="stepper">
        <button
          type="button"
          className="stepper-btn"
          aria-label={`减少${label}`}
          onClick={() => commit(value - step)}
        >
          -
        </button>
        <input
          type="number"
          className="stepper-input tabular-nums"
          min={min}
          max={max}
          value={value}
          onChange={(e) => commit(Number(e.target.value))}
        />
        <button
          type="button"
          className="stepper-btn"
          aria-label={`增加${label}`}
          onClick={() => commit(value + step)}
        >
          +
        </button>
      </div>
    </div>
  );
}

export const SettingsPage: React.FC<SettingsPageProps> = ({ state }) => {
  const { settings, windowState, themes, activeTheme, stats, themeVersion } = state;

  const [tab, setTab] = useState<ActiveTab>("settings");
  const [section, setSection] = useState<SettingsSection>("focus");
  const [hoveredHeatDay, setHoveredHeatDay] = useState<{
    date: string;
    focusSeconds: number;
    completedRounds: number;
  } | null>(null);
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
  const [recordTagFilter, setRecordTagFilter] = useState<string>("__all__");
  const [weekOffset, setWeekOffset] = useState<number>(0);
  const [weeklyReport, setWeeklyReport] = useState<WeeklyReport | null>(null);
  const [showAllWeeklyNotes, setShowAllWeeklyNotes] = useState(false);
  const [newProcInput, setNewProcInput] = useState("");
  const [newKwInput, setNewKwInput] = useState("");
  const [openWindows, setOpenWindows] = useState<OpenWindowInfo[]>([]);
  const [windowFilter, setWindowFilter] = useState("");
  const [loadingWindows, setLoadingWindows] = useState(false);
  const [showWindowPicker, setShowWindowPicker] = useState(false);
  const [showAmbientTracks, setShowAmbientTracks] = useState(false);
  const [showGuardAdvanced, setShowGuardAdvanced] = useState(false);
  const [showMotionDebug, setShowMotionDebug] = useState(false);
  const [confirmReplaceBackup, setConfirmReplaceBackup] = useState(false);
  const [confirmResetAll, setConfirmResetAll] = useState(false);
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
    };
  }, []);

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
          showToast(`保存失败：${err instanceof Error ? err.message : String(err)}`, true);
        });
    },
    [showToast],
  );

  const tags = settings.tags ?? [];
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
    ambientMixer.sync(ambient, ambient.enabled);
  }, [ambient]);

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

  const handleApplyAmbientPreset = useCallback(
    (preset: (typeof AMBIENT_PRESETS)[number]) => {
      patchAmbient({
        enabled: true,
        master: ambient.master <= 0.01 ? 0.55 : ambient.master,
        tracks: { ...preset.tracks },
      });
      showToast(`已应用白噪音配方「${preset.label}」`);
    },
    [ambient.master, patchAmbient, showToast],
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
        showToast(`「${val}」已在分心应用名单中`);
        return;
      }
      if (focusGuard.processes.length >= 32) {
        showToast("分心应用最多可添加 32 项", true);
        return;
      }
      patchFocusGuard({ processes: [...focusGuard.processes, val] });
      setNewProcInput("");
    },
    [focusGuard.processes, patchFocusGuard, showToast],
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
        showToast(`「${val}」已在标题关键词名单中`);
        return;
      }
      if (focusGuard.titleKeywords.length >= 32) {
        showToast("标题关键词最多可添加 32 项", true);
        return;
      }
      patchFocusGuard({ titleKeywords: [...focusGuard.titleKeywords, val] });
      setNewKwInput("");
    },
    [focusGuard.titleKeywords, patchFocusGuard, showToast],
  );

  const handleRemoveGuardKeyword = useCallback(
    (kw: string) => {
      patchFocusGuard({ titleKeywords: focusGuard.titleKeywords.filter((k) => k !== kw) });
    },
    [focusGuard.titleKeywords, patchFocusGuard],
  );

  const handleRefreshOpenWindows = useCallback(async () => {
    if (loadingWindows) return;
    setLoadingWindows(true);
    setShowWindowPicker(true);
    try {
      const list = await ListOpenWindows();
      setOpenWindows(list ?? []);
    } catch (err) {
      showToast(`读取窗口列表失败：${err instanceof Error ? err.message : String(err)}`, true);
    } finally {
      setLoadingWindows(false);
    }
  }, [loadingWindows, showToast]);

  const handleApplyPreset = useCallback(
    (preset: RhythmPreset) => {
      patchSettings({
        timerMode: "countdown",
        focusMinutes: preset.focusMinutes,
        shortBreakMinutes: preset.shortBreakMinutes,
        longBreakMinutes: preset.longBreakMinutes,
      });
      showToast(
        isTimerActive
          ? `已切换为「${preset.label}」，将在下一轮生效`
          : `已切换为「${preset.label}」`,
      );
    },
    [isTimerActive, patchSettings, showToast],
  );

  const handleResetRhythmDefaults = useCallback(() => {
    patchSettings({
      timerMode: "countdown",
      ...DEFAULT_RHYTHM,
    });
    showToast(isTimerActive ? "已恢复默认番茄钟节奏，将在下一轮生效" : "已恢复默认番茄钟节奏");
  }, [isTimerActive, patchSettings, showToast]);

  const handleResetHotkeysDefaults = useCallback(() => {
    setRecordingField(null);
    patchSettings({ ...DEFAULT_HOTKEYS });
    showToast("已恢复默认全局快捷键");
  }, [patchSettings, showToast]);

  const handleAddTag = useCallback(() => {
    const cleaned = newTagInput.trim().slice(0, 20);
    if (!cleaned) return;
    if (tags.includes(cleaned)) {
      showToast(`标签「#${cleaned}」已存在`);
      setNewTagInput("");
      return;
    }
    if (tags.length >= 16) {
      showToast("最多可保存 16 个常用标签", true);
      return;
    }
    patchSettings({
      tags: [...tags, cleaned],
    });
    setNewTagInput("");
  }, [newTagInput, tags, patchSettings, showToast]);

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
        showToast("已清空快捷键");
        return;
      }

      const combo = formatKeyCombo(e);
      if (!combo) return;

      patchSettings({ [recordingField]: combo } as SettingsPatch);
      setRecordingField(null);
      showToast(`已更新快捷键：${combo}`);
    };

    const handleBlur = () => setRecordingField(null);

    window.addEventListener("keydown", handleKeyDown, true);
    window.addEventListener("blur", handleBlur);
    return () => {
      window.removeEventListener("keydown", handleKeyDown, true);
      window.removeEventListener("blur", handleBlur);
    };
  }, [recordingField, patchSettings, showToast]);

  const handlePreviewSound = useCallback(() => {
    void playThemeSound(
      activeTheme.id,
      "complete",
      themeVersion,
      settings.soundVolume,
      !isMyGoRuntime(),
    );
  }, [activeTheme.id, themeVersion, settings.soundVolume]);

  const handleOpenThemesDir = useCallback(() => {
    void OpenThemesDir().catch((err) => {
      showToast(`打开主题目录失败：${err instanceof Error ? err.message : String(err)}`, true);
    });
  }, [showToast]);

  const handleImportThemeZip = useCallback(async () => {
    if (importingTheme) return;
    setImportingTheme(true);
    try {
      const res = await ImportThemeZip();
      if (res?.canceled) return;
      if (res?.ok) {
        const names = res.imported?.length ? `（${res.imported.join("、")}）` : "";
        showToast(res.message || `主题包导入成功${names}`);
      } else {
        showToast(res?.message || "导入主题包失败", true);
      }
    } catch (err) {
      showToast(`导入主题包失败：${err instanceof Error ? err.message : String(err)}`, true);
    } finally {
      setImportingTheme(false);
    }
  }, [importingTheme, showToast]);

  const handleSaveRecordNote = useCallback(
    async (id: string) => {
      const cleaned = editingNoteDraft.trim().slice(0, 120);
      setEditingNoteId(null);
      try {
        await UpdateRecordNote(id, cleaned);
        showToast(cleaned ? "已保存专注小记" : "已清空小记");
      } catch (err) {
        showToast(`保存小记失败：${err instanceof Error ? err.message : String(err)}`, true);
      }
    },
    [editingNoteDraft, showToast],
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
        showToast("专注时长需在 1–240 分钟之间", true);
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
        showToast(`已补录 ${mins} 分钟专注记录`);
      } catch (err) {
        showToast(`补录失败：${err instanceof Error ? err.message : String(err)}`, true);
      } finally {
        setSavingManual(false);
      }
    },
    [savingManual, manualMinutes, manualEndedAt, manualMode, manualTag, manualNote, showToast],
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
        showToast("已删除该条记录");
      } catch (err) {
        showToast(`删除失败：${err instanceof Error ? err.message : String(err)}`, true);
      }
    },
    [confirmDeleteId, showToast],
  );

  const handleExportBackup = useCallback(async () => {
    if (backupBusy) return;
    setBackupBusy(true);
    try {
      const res = await ExportBackupJSON();
      if (res?.canceled) return;
      if (res?.ok) {
        showToast(res.message || "已导出 JSON 备份");
      } else {
        showToast(res?.message || "导出备份失败", true);
      }
    } catch (err) {
      showToast(`导出备份失败：${err instanceof Error ? err.message : String(err)}`, true);
    } finally {
      setBackupBusy(false);
    }
  }, [backupBusy, showToast]);

  const handleImportBackup = useCallback(
    async (mode: "merge" | "replace") => {
      if (backupBusy) return;
      setBackupBusy(true);
      try {
        const res = await ImportBackupJSON(mode);
        if (res?.canceled) return;
        if (res?.ok) {
          showToast(res.message || "已从备份恢复");
        } else {
          showToast(res?.message || "恢复备份失败", true);
        }
      } catch (err) {
        showToast(`恢复备份失败：${err instanceof Error ? err.message : String(err)}`, true);
      } finally {
        setBackupBusy(false);
      }
    },
    [backupBusy, showToast],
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
        showToast(res.message || (res.path ? `已导出至 ${res.path}` : "CSV 导出成功"));
      } else {
        showToast(res?.message || "CSV 导出失败", true);
      }
    } catch (err) {
      showToast(`CSV 导出失败：${err instanceof Error ? err.message : String(err)}`, true);
    } finally {
      setExporting(false);
    }
  }, [exporting, showToast]);

  // Weekly stats aggregation
  const weekly = stats.week ?? [];
  const tagStats = stats.tags ?? [];
  const bond = stats.bond ?? {
    level: 1,
    title: "初次见面",
    points: 0,
    currentLevelPts: 0,
    nextLevelPts: 60,
    totalFocusSec: 0,
    totalRounds: 0,
    currentStreak: 0,
    longestStreak: 0,
    activeToday: false,
  };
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
        return `${m}月`;
      }
      return "";
    });
  }, [heatmapWeeks]);
  const weeklyTotalSeconds = useMemo(
    () => weekly.reduce((acc, item) => acc + (item.focusSeconds || 0), 0),
    [weekly],
  );
  const weeklyMaxSeconds = useMemo(
    () => Math.max(1500, ...weekly.map((d) => d.focusSeconds || 0)),
    [weekly],
  );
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
    patchSettings({
      ...DEFAULT_RHYTHM,
      autoStartBreak: false,
      autoStartFocus: false,
      soundEnabled: true,
      soundVolume: 0.7,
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
      wellnessReminders: true,
      wheelScaleMode: "ctrl",
      petOpacity: 1.0,
    });
    try {
      await SetScale(1.0);
    } catch {
      // ignore scale reset error
    }
    showToast("已恢复全部默认设置（专注历史记录已保留）");
  }, [patchSettings, showToast]);

  const handleResetPetPosition = useCallback(async () => {
    try {
      await ResetPetPosition();
      showToast("已将桌宠位置重置到主屏右下角");
    } catch (err) {
      showToast(`重置桌宠位置失败：${err instanceof Error ? err.message : String(err)}`, true);
    }
  }, [showToast]);

  const handleSetPetScale = useCallback(
    async (nextScale: number, notify = false) => {
      const clamped = clamp(Number(nextScale.toFixed(2)), 0.6, 1.8);
      try {
        await SetScale(clamped);
        if (notify) {
          showToast(`桌宠大小已调整为 ${Math.round(clamped * 100)}%`);
        }
      } catch (err) {
        showToast(`调整桌宠大小失败：${err instanceof Error ? err.message : String(err)}`, true);
      }
    },
    [showToast],
  );

  const filteredOpenWindows = useMemo(() => {
    const q = windowFilter.trim().toLowerCase();
    if (!q) return openWindows;
    return openWindows.filter(
      (w) => w.processName.toLowerCase().includes(q) || w.title.toLowerCase().includes(q),
    );
  }, [openWindows, windowFilter]);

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
    items.sort((a, b) => b.count - a.count || a.label.localeCompare(b.label, "zh-CN"));
    if (untaggedCount > 0) {
      items.push({ key: "__untagged__", label: "未分类", count: untaggedCount });
    }
    return items;
  }, [recentRecords]);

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
    const dateLabel = todayDateStr || new Date().toISOString().slice(0, 10);
    const todayFocusRecords = recentRecords.filter((rec) => {
      if (rec.phase !== "focus") return false;
      const d = new Date(rec.endedAt || rec.startedAt);
      if (Number.isNaN(d.getTime())) return false;
      const key = `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
      return key === dateLabel;
    });

    const lines: string[] = [
      `## Maidoro 专注日报（${dateLabel}）`,
      "",
      `- **今日完成**：${todayRounds} 轮 · ${formatDurationZh(todayFocusSeconds)}（目标 ${dailyGoalMinutes} 分钟，${dailyGoalReached ? "已达标 ✓" : `${dailyGoalPct}%`}）`,
      `- **连续专注**：${bond.currentStreak} 天 · 羁绊 Lv.${bond.level}「${bond.title}」`,
    ];

    if (todayFocusRecords.length > 0) {
      lines.push("", "### 今日专注明细");
      for (const rec of [...todayFocusRecords].reverse()) {
        const tagPart = rec.tag ? ` \`#${rec.tag}\`` : "";
        const modePart = rec.mode === "stopwatch" ? "（心流）" : "";
        const statusPart = rec.completed ? "" : "（未完成）";
        const notePart = rec.note ? ` — ${rec.note}` : "";
        lines.push(
          `- ${formatDateTimeShort(rec.startedAt).slice(6)} · ${formatDurationZh(rec.actualSeconds)}${modePart}${statusPart}${tagPart}${notePart}`,
        );
      }
    }

    const ok = await copyTextToClipboard(lines.join("\n"));
    showToast(ok ? "已复制今日 Markdown 专注日报" : "复制失败，请检查剪贴板权限", !ok);
  }, [
    todayDateStr,
    recentRecords,
    todayRounds,
    todayFocusSeconds,
    dailyGoalMinutes,
    dailyGoalReached,
    dailyGoalPct,
    bond.currentStreak,
    bond.level,
    bond.title,
    showToast,
  ]);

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

  const handleCopyWeeklyMarkdown = useCallback(async () => {
    let rep = weeklyReport;
    if (!rep || rep.weekOffset !== weekOffset) {
      try {
        rep = await GetWeeklyReport(weekOffset);
        setWeeklyReport(rep);
      } catch {
        showToast("获取自然周数据失败", true);
        return;
      }
    }

    const weekTitle = rep.weekOffset === 0 ? "本周" : rep.weekOffset === -1 ? "上周" : `${rep.startDate} 所在周`;
    const rangeLabel = `${rep.startDate} ~ ${rep.endDate}`;
    const deltaSign = rep.deltaFocusSec > 0 ? "+" : rep.deltaFocusSec < 0 ? "-" : "";
    const deltaDurationText = formatDurationZh(Math.abs(rep.deltaFocusSec));
    const wowText = !rep.hasPrevData
      ? "上周无记录"
      : rep.deltaFocusSec === 0
        ? "与上周持平"
        : `较上周 ${deltaSign}${deltaDurationText}（${rep.deltaFocusPct > 0 ? `+${rep.deltaFocusPct}` : rep.deltaFocusPct}%）`;
    const roundsDeltaText = !rep.hasPrevData
      ? ""
      : rep.deltaRounds > 0
        ? `（较上周 +${rep.deltaRounds} 轮）`
        : rep.deltaRounds < 0
          ? `（较上周 ${rep.deltaRounds} 轮）`
          : "（与上周持平）";

    const lines: string[] = [
      `## Maidoro ${weekTitle}专注周报（${rangeLabel}）`,
      "",
      `- **总专注时长**：${formatDurationZh(rep.totalFocusSec)}（${wowText}）`,
      `- **完成轮数**：${rep.completedRounds} 轮${roundsDeltaText} · 日均 ${formatDurationZh(rep.avgDailySec)}`,
      `- **活跃天数**：${rep.activeDays} / 7 天${rep.peakDayDate && rep.peakDayFocusSec > 0 ? ` · 峰值 ${rep.peakDayDate.slice(5)}（${formatWeekdayZh(rep.peakDayDate)}）${formatDurationZh(rep.peakDayFocusSec)}` : ""}`,
      `- **连续专注**：${bond.currentStreak} 天（历史最长 ${bond.longestStreak} 天）· 羁绊 Lv.${bond.level}「${bond.title}」`,
    ];

    if (rep.days.length > 0) {
      lines.push("", "### 每日专注（周一 ~ 周日）");
      for (const d of rep.days) {
        const shortDate = d.date.slice(5);
        lines.push(
          `- ${shortDate}（${formatWeekdayZh(d.date)}）· ${d.completedRounds || 0} 轮 · ${formatDurationZh(d.focusSeconds || 0)}`,
        );
      }
    }

    if (rep.tags.length > 0) {
      const totalTagSec = rep.tags.reduce((acc, t) => acc + (t.focusSeconds || 0), 0);
      lines.push("", "### 标签分布");
      for (const item of rep.tags) {
        const pct = totalTagSec > 0 ? Math.round((item.focusSeconds / totalTagSec) * 100) : 0;
        const name = item.tag ? `#${item.tag}` : "未分类";
        lines.push(
          `- ${name}：${formatDurationZh(item.focusSeconds)} · ${item.completedRounds} 轮（${pct}%）`,
        );
      }
    }

    if (rep.notes.length > 0) {
      lines.push("", `### ${weekTitle}全部专注小记（共 ${rep.notes.length} 条）`);
      for (const item of rep.notes) {
        const tagPart = item.tag ? ` \`#${item.tag}\`` : "";
        const modePart = item.mode === "stopwatch" ? "（心流）" : "";
        lines.push(
          `- ${formatDateTimeShort(item.startedAt)} · ${formatDurationZh(item.actualSeconds)}${modePart}${tagPart} — ${item.note}`,
        );
      }
    }

    const ok = await copyTextToClipboard(lines.join("\n"));
    showToast(ok ? `已复制${weekTitle} Markdown 专注周报` : "复制失败，请检查剪贴板权限", !ok);
  }, [
    weeklyReport,
    weekOffset,
    bond.currentStreak,
    bond.longestStreak,
    bond.level,
    bond.title,
    showToast,
  ]);

  const hotkeyRows: Array<{
    field: HotkeyField;
    name: string;
    desc: string;
    defaultVal: string;
  }> = [
    {
      field: "hotkeyToggle",
      name: "开始 / 暂停",
      desc: "全局开始或暂停当前计时",
      defaultVal: DEFAULT_HOTKEYS.hotkeyToggle,
    },
    {
      field: "hotkeyVisibility",
      name: "显示 / 隐藏",
      desc: "快速呼出或隐藏桌宠悬浮窗",
      defaultVal: DEFAULT_HOTKEYS.hotkeyVisibility,
    },
    {
      field: "hotkeyClickThrough",
      name: "点击穿透",
      desc: "开启后桌宠半透明，鼠标点击将直接穿透",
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
            {row.desc}（默认 {row.defaultVal}）
          </span>
        </div>
        <div className="hotkey-group">
          <button
            type="button"
            className={`hotkey-btn${isRecording ? " is-recording" : ""}${!val && !isRecording ? " is-empty" : ""}`}
            onClick={() => setRecordingField(isRecording ? null : row.field)}
          >
            {isRecording ? "请按下组合键…" : val || "未设置"}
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
              清空
            </button>
          )}
        </div>
      </div>
    );
  };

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
            <span className="settings-subtitle">温柔陪伴型桌面番茄钟</span>
          </div>
        </div>

        <nav className="settings-tabs" role="tablist" aria-label="视图切换">
          <button
            type="button"
            role="tab"
            aria-selected={tab === "settings"}
            className={`settings-tab${tab === "settings" ? " is-active" : ""}`}
            onClick={() => setTab("settings")}
          >
            设置
          </button>
          <button
            type="button"
            role="tab"
            aria-selected={tab === "stats"}
            className={`settings-tab${tab === "stats" ? " is-active" : ""}`}
            onClick={() => setTab("stats")}
          >
            统计
          </button>
        </nav>

        <div className="window-controls" aria-label="窗口控制">
          <button
            type="button"
            className="win-ctrl-btn"
            title="最小化"
            aria-label="最小化"
            onClick={() => void SettingsMinimize().catch(() => {})}
          >
            <svg width="12" height="12" viewBox="0 0 12 12" fill="none" stroke="currentColor" strokeWidth="1.4" strokeLinecap="round" aria-hidden="true">
              <path d="M2.2 6h7.6" />
            </svg>
          </button>
          <button
            type="button"
            className="win-ctrl-btn"
            title="最大化 / 还原"
            aria-label="最大化或还原"
            onClick={() => void SettingsToggleMaximize().catch(() => {})}
          >
            <svg width="11" height="11" viewBox="0 0 12 12" fill="none" stroke="currentColor" strokeWidth="1.35" aria-hidden="true">
              <rect x="2.2" y="2.2" width="7.6" height="7.6" rx="1.6" />
            </svg>
          </button>
          <button
            type="button"
            className="win-ctrl-btn is-close"
            title="关闭窗口"
            aria-label="关闭窗口"
            onClick={() => void SettingsClose().catch(() => {})}
          >
            <svg width="11" height="11" viewBox="0 0 12 12" fill="none" stroke="currentColor" strokeWidth="1.45" strokeLinecap="round" aria-hidden="true">
              <path d="M2.6 2.6l6.8 6.8M9.4 2.6l-6.8 6.8" />
            </svg>
          </button>
        </div>
      </header>

      {tab === "settings" ? (
        <div className="settings-workspace">
          <aside className="settings-sidebar" aria-label="设置分类">
            {(
              [
                {
                  id: "focus",
                  label: "专注节奏",
                  dot: "",
                  icon: (
                    <svg width="15" height="15" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                      <circle cx="8" cy="8.5" r="5.5" />
                      <path d="M8 5.6v3l2 1.2M6.2 1.8h3.6" />
                    </svg>
                  ),
                },
                {
                  id: "audio",
                  label: "声音与防分心",
                  dot: ambient.enabled ? "is-cyan" : focusGuard.enabled ? "is-amber" : "",
                  icon: (
                    <svg width="15" height="15" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                      <path d="M3 9.5V8a5 5 0 0 1 10 0v1.5" />
                      <rect x="2.2" y="9" width="2.6" height="4.2" rx="1.2" />
                      <rect x="11.2" y="9" width="2.6" height="4.2" rx="1.2" />
                    </svg>
                  ),
                },
                {
                  id: "appearance",
                  label: "外观与桌宠",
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
                  id: "advanced",
                  label: "快捷键与高级",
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
                className={`sidebar-nav-btn${section === item.id ? " is-active" : ""}`}
                onClick={() => {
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
              className={`settings-content is-sectioned${section === "advanced" && showMotionDebug ? " is-wide" : ""}`}
            >
              {section === "focus" && (
                <>
            {/* Timer Durations & Mode Presets */}
            <section className="settings-card">
              <div className="card-header">
                <h2 className="card-title">
                  <span className="card-dot" />
                  番茄钟节奏
                </h2>
                <div className="inline-controls is-nowrap">
                  <span className="card-hint">
                    {isTimerActive ? "计时进行中，修改将在下一轮生效" : "修改后自动保存生效"}
                  </span>
                  {isRhythmModified && (
                    <button
                      type="button"
                      className="btn btn-xs"
                      onClick={handleResetRhythmDefaults}
                    >
                      恢复默认
                    </button>
                  )}
                </div>
              </div>

              {isTimerActive && (
                <div className="settings-inline-notice is-amber" role="status">
                  当前轮次正在进行或已暂停，调整时长与计时模式会立即保存，并在下一轮开始时生效。
                </div>
              )}

              {/* Mode Switcher */}
              <div className="mode-bar">
                <div className="mode-segment" role="group" aria-label="计时模式">
                  <button
                    type="button"
                    className={`mode-seg-btn${!isStopwatchMode ? " is-active" : ""}`}
                    onClick={() => patchSettings({ timerMode: "countdown" })}
                  >
                    经典倒计时
                  </button>
                  <button
                    type="button"
                    className={`mode-seg-btn${isStopwatchMode ? " is-active" : ""}`}
                    onClick={() => patchSettings({ timerMode: "stopwatch" })}
                  >
                    心流正计时
                  </button>
                </div>
                <span className="mode-hint">
                  {isStopwatchMode
                    ? "从 00:00 向上计时，随时点击「完成」结算并进入休息"
                    : "按预设或自定义时长倒计时，自动衔接短休与长休"}
                </span>
              </div>

              {/* Quick Rhythm Presets */}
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
                      onClick={() => handleApplyPreset(preset)}
                    >
                      <span className="preset-label">{preset.label}</span>
                      <span className="preset-sub">{preset.sub}</span>
                    </button>
                  );
                })}
              </div>

              <div className="duration-grid">
                <NumberStepper
                  label="专注时长"
                  unit={isStopwatchMode ? "分钟 / 进度环（默认 25）" : "分钟 / 轮（默认 25）"}
                  value={settings.focusMinutes}
                  min={1}
                  max={180}
                  onChange={(v) => patchSettings({ focusMinutes: v })}
                />
                <NumberStepper
                  label="短休时长"
                  unit="分钟（默认 5）"
                  value={settings.shortBreakMinutes}
                  min={1}
                  max={60}
                  onChange={(v) => patchSettings({ shortBreakMinutes: v })}
                />
                <NumberStepper
                  label="长休时长"
                  unit="分钟（默认 15）"
                  value={settings.longBreakMinutes}
                  min={1}
                  max={90}
                  onChange={(v) => patchSettings({ longBreakMinutes: v })}
                />
                <NumberStepper
                  label="长休轮次"
                  unit="每完成几轮进入长休（默认 4）"
                  value={settings.roundsBeforeLongBreak}
                  min={1}
                  max={12}
                  onChange={(v) => patchSettings({ roundsBeforeLongBreak: v })}
                />
                <div className="duration-item duration-item-wide">
                  <div>
                    <div className="duration-label">每日专注目标</div>
                    <div className="duration-unit">分钟 / 天（默认 100）</div>
                  </div>
                  <div className="goal-wide-controls">
                    <div className="goal-quick-pills">
                      {DAILY_GOAL_PRESETS.map((m) => (
                        <button
                          key={m}
                          type="button"
                          className={`goal-quick-pill${dailyGoalMinutes === m ? " is-active" : ""}`}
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
                        aria-label="减少每日专注目标"
                        onClick={() =>
                          patchSettings({ dailyGoalMinutes: clamp(dailyGoalMinutes - 5, 15, 720) })
                        }
                      >
                        -
                      </button>
                      <input
                        type="number"
                        className="stepper-input tabular-nums"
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
                        aria-label="增加每日专注目标"
                        onClick={() =>
                          patchSettings({ dailyGoalMinutes: clamp(dailyGoalMinutes + 5, 15, 720) })
                        }
                      >
                        +
                      </button>
                    </div>
                  </div>
                </div>
              </div>

              <div className="setting-list rhythm-flow-list">
                <div className="setting-row">
                  <div className="setting-info">
                    <span className="setting-name">自动开始休息</span>
                    <span className="setting-desc">专注结束后自动进入短休或长休倒计时（默认关闭）</span>
                  </div>
                  <Switch
                    label="自动开始休息"
                    checked={settings.autoStartBreak}
                    onChange={(v) => patchSettings({ autoStartBreak: v })}
                  />
                </div>
                <div className="setting-row">
                  <div className="setting-info">
                    <span className="setting-name">自动开始专注</span>
                    <span className="setting-desc">休息结束后自动开始下一轮专注（默认关闭）</span>
                  </div>
                  <Switch
                    label="自动开始专注"
                    checked={settings.autoStartFocus}
                    onChange={(v) => patchSettings({ autoStartFocus: v })}
                  />
                </div>
              </div>
            </section>

            {/* Focus Tags Library */}
            <section className="settings-card">
              <div className="card-header">
                <h2 className="card-title">
                  <span className="card-dot is-cyan" />
                  常用标签库
                </h2>
                <span className="card-hint">
                  共 {tags.length}/16 个 · 切换标签与填写小记请点桌宠胶囊
                </span>
              </div>

              <div className="tag-chip-list">
                {tags.length === 0 ? (
                  <span className="card-hint">暂无常用标签，在下方添加一个吧</span>
                ) : (
                  tags.map((tag) => (
                    <div key={tag} className="tag-chip-group">
                      <span className="tag-chip-static">#{tag}</span>
                      <button
                        type="button"
                        className="tag-chip-remove"
                        aria-label={`删除标签 ${tag}`}
                        title="删除标签"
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
                <input
                  type="text"
                  className="tag-add-input"
                  maxLength={20}
                  placeholder="输入新标签（如：写论文、复习、画画）…"
                  value={newTagInput}
                  onChange={(e) => setNewTagInput(e.target.value)}
                />
                <button
                  type="submit"
                  className="btn btn-primary"
                  disabled={!newTagInput.trim()}
                >
                  添加标签
                </button>
              </form>
            </section>
                </>
              )}

              {section === "audio" && (
                <>
            {/* Notification Sound */}
            <section className="settings-card">
              <div className="card-header">
                <h2 className="card-title">
                  <span className="card-dot" />
                  提示音
                </h2>
                <span className="card-hint">
                  {settings.soundEnabled ? "已开启" : "已静音"}
                </span>
              </div>
              <div className="setting-list">
                <div className="setting-row">
                  <div className="setting-info">
                    <span className="setting-name">启用提示音</span>
                    <span className="setting-desc">开始专注、进入休息或完成时播放柔和提示音（默认开启）</span>
                  </div>
                  <Switch
                    label="启用提示音"
                    checked={settings.soundEnabled}
                    onChange={(v) => patchSettings({ soundEnabled: v })}
                  />
                </div>

                <div className={`setting-row${!settings.soundEnabled ? " is-disabled" : ""}`}>
                  <div className="setting-info">
                    <span className="setting-name">提示音量</span>
                    <span className="setting-desc">
                      {settings.soundEnabled
                        ? "调节提示音音量，可随时试听（默认 70%）"
                        : "请先开启提示音后再调节音量"}
                    </span>
                  </div>
                  <div className="inline-controls is-nowrap">
                    <input
                      type="range"
                      aria-label="提示音量"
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
                      试听
                    </button>
                  </div>
                </div>
              </div>
            </section>

            {/* Ambient White-Noise Mixer */}
            <section className="settings-card">
              <div className="card-header">
                <h2 className="card-title">
                  <span className="card-dot is-cyan" />
                  环境白噪音
                </h2>
                <span className="card-hint">
                  {!ambient.enabled
                    ? "已关闭"
                    : ambient.followFocus && state.timer.state !== "focus"
                      ? "专注时自动淡入"
                      : "实时混音播放中"}
                </span>
              </div>

              <div className="setting-list">
                <div className="setting-row">
                  <div className="setting-info">
                    <span className="setting-name">启用环境白噪音</span>
                    <span className="setting-desc">纯本地实时合成，自由混搭多轨沉浸氛围（默认关闭）</span>
                  </div>
                  <Switch
                    label="启用环境白噪音"
                    checked={ambient.enabled}
                    onChange={(v) => {
                      const hasAny = Object.values(ambient.tracks).some((val) => val > 0.005);
                      patchAmbient({
                        enabled: v,
                        master: v && ambient.master <= 0.01 ? 0.55 : ambient.master,
                        tracks: v && !hasAny ? { ...ambient.tracks, rain: 0.65 } : ambient.tracks,
                      });
                    }}
                  />
                </div>

                <div className="setting-row">
                  <div className="setting-info">
                    <span className="setting-name">仅专注时自动播放</span>
                    <span className="setting-desc">开始专注时平滑淡入，休息或暂停时自动淡出（默认开启）</span>
                  </div>
                  <Switch
                    label="仅专注时自动播放"
                    checked={ambient.followFocus}
                    onChange={(v) => patchAmbient({ followFocus: v })}
                  />
                </div>

                <div className="setting-row">
                  <div className="setting-info">
                    <span className="setting-name">主音量</span>
                    <span className="setting-desc">统一调节所有白噪音轨道的音量（默认 55%）</span>
                  </div>
                  <div className="inline-controls is-nowrap">
                    <input
                      type="range"
                      className="volume-slider"
                      aria-label="白噪音主音量"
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

              {/* Scene Presets */}
              <div className="preset-row ambient-preset-row">
                {AMBIENT_PRESETS.map((preset) => {
                  const matched =
                    ambient.enabled &&
                    AMBIENT_TRACK_META.every(
                      (m) => Math.abs((ambient.tracks[m.id] ?? 0) - (preset.tracks[m.id] ?? 0)) < 0.03,
                    );
                  return (
                    <button
                      key={preset.id}
                      type="button"
                      className={`preset-btn${matched ? " is-active" : ""}`}
                      onClick={() => handleApplyAmbientPreset(preset)}
                    >
                      <span className="preset-label">{preset.label}</span>
                      <span className="preset-sub">{preset.desc}</span>
                    </button>
                  );
                })}
              </div>

              {/* Collapsible 5 Independent Tracks */}
              <div className="collapsible-bar">
                <button
                  type="button"
                  className="collapsible-toggle"
                  aria-expanded={showAmbientTracks}
                  onClick={() => setShowAmbientTracks((v) => !v)}
                >
                  <span>自定义 5 轨混音细节</span>
                  <span className="collapsible-chevron">{showAmbientTracks ? "收起 ▴" : "展开 ▾"}</span>
                </button>
              </div>

              {showAmbientTracks && (
                <div className="ambient-tracks">
                  {AMBIENT_TRACK_META.map((track) => {
                    const vol = clamp(ambient.tracks[track.id] ?? 0, 0, 1);
                    const pct = Math.round(vol * 100);
                    const isActive = pct > 0;
                    return (
                      <div
                        key={track.id}
                        className={`ambient-track-row${isActive ? " is-active" : ""}`}
                      >
                        <button
                          type="button"
                          className={`ambient-track-toggle${isActive ? " is-on" : ""}`}
                          title={isActive ? `静音 ${track.label}` : `开启 ${track.label}`}
                          aria-label={isActive ? `静音 ${track.label}` : `开启 ${track.label}`}
                          onClick={() => handleToggleTrackQuick(track.id)}
                        >
                          <span className="ambient-track-dot" />
                        </button>
                        <div className="ambient-track-info">
                          <span className="ambient-track-name">{track.label}</span>
                          <span className="ambient-track-desc">{track.desc}</span>
                        </div>
                        <input
                          type="range"
                          className="ambient-track-slider"
                          aria-label={`${track.label}音量`}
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
              )}
            </section>

            {/* Gentle Focus Guard (Window Awareness) */}
            <section className="settings-card">
              <div className="card-header">
                <h2 className="card-title">
                  <span className="card-dot is-amber" />
                  温和防分心
                </h2>
                <span className="card-hint">
                  {!focusGuard.enabled
                    ? "未开启 · 仅本地实时比对，不保存记录"
                    : state.guardSnoozed
                      ? "本轮已暂不提醒"
                      : "专注期间自动守护"}
                </span>
              </div>

              <div className="setting-list">
                <div className="setting-row">
                  <div className="setting-info">
                    <span className="setting-name">启用温和防分心</span>
                    <span className="setting-desc">
                      专注时停留在分心窗口超过宽限时间，桌宠会轻轻提醒（不锁屏、不记录历史，默认关闭）
                    </span>
                  </div>
                  <Switch
                    label="启用温和防分心"
                    checked={focusGuard.enabled}
                    onChange={(v) => patchFocusGuard({ enabled: v })}
                  />
                </div>
              </div>

              {focusGuard.enabled && (
                <>
                  {/* Pick from currently open desktop windows */}
                  <div className="guard-picker-bar">
                    <span className="guard-section-label">不知道进程名？从当前打开的窗口一键添加</span>
                    <div className="inline-controls">
                      {showWindowPicker && (
                        <button
                          type="button"
                          className="btn btn-ghost"
                          onClick={() => setShowWindowPicker(false)}
                        >
                          收起
                        </button>
                      )}
                      <button
                        type="button"
                        className="btn"
                        disabled={loadingWindows}
                        onClick={() => void handleRefreshOpenWindows()}
                      >
                        {loadingWindows ? "读取中…" : showWindowPicker ? "刷新窗口" : "读取当前窗口"}
                      </button>
                    </div>
                  </div>

                  {showWindowPicker && (
                    <div className="guard-window-panel">
                      <input
                        type="text"
                        className="tag-add-input guard-window-search"
                        placeholder="按进程名或窗口标题筛选（如：weixin、微信、chrome）…"
                        value={windowFilter}
                        onChange={(e) => setWindowFilter(e.target.value)}
                      />
                      <div className="guard-window-list">
                        {filteredOpenWindows.length === 0 ? (
                          <div className="guard-window-empty">
                            {openWindows.length === 0
                              ? "暂未检测到其他桌面窗口"
                              : "未找到匹配窗口，试试换个关键词"}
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
                                    {procAdded ? "已加进程" : "+ 进程"}
                                  </button>
                                  <button
                                    type="button"
                                    className="btn btn-xs"
                                    disabled={kwAdded || !kwCandidate}
                                    onClick={() => handleAddGuardKeyword(kwCandidate)}
                                  >
                                    {kwAdded ? "已加标题" : "+ 标题"}
                                  </button>
                                </div>
                              </div>
                            );
                          })
                        )}
                      </div>
                    </div>
                  )}

                  {/* Distracting Processes */}
                  <div className="guard-block">
                    <div className="guard-block-head">
                      <span className="guard-section-label">分心应用（进程名）</span>
                      <div className="guard-quick-row">
                        {QUICK_GUARD_PROCESSES.map((item) => {
                          const exists = focusGuard.processes.some(
                            (p) => p.toLowerCase() === item.value,
                          );
                          return (
                            <button
                              key={item.value}
                              type="button"
                              className={`guard-quick-btn${exists ? " is-added" : ""}`}
                              disabled={exists}
                              onClick={() => handleAddGuardProcess(item.value)}
                            >
                              {exists ? "✓" : "+"} {item.label}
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
                            aria-label={`移除进程 ${proc}`}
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
                      <input
                        type="text"
                        className="tag-add-input"
                        maxLength={64}
                        placeholder="输入进程名（如：steam.exe、wechat.exe）…"
                        value={newProcInput}
                        onChange={(e) => setNewProcInput(e.target.value)}
                      />
                      <button type="submit" className="btn" disabled={!newProcInput.trim()}>
                        添加进程
                      </button>
                    </form>
                  </div>

                  {/* Distracting Title Keywords */}
                  <div className="guard-block">
                    <div className="guard-block-head">
                      <span className="guard-section-label">分心网页（窗口标题关键词）</span>
                      <div className="guard-quick-row">
                        {QUICK_GUARD_KEYWORDS.map((kw) => {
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
                            aria-label={`移除关键词 ${kw}`}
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
                      <input
                        type="text"
                        className="tag-add-input"
                        maxLength={32}
                        placeholder="输入网页/窗口标题关键词（如：哔哩哔哩、抖音）…"
                        value={newKwInput}
                        onChange={(e) => setNewKwInput(e.target.value)}
                      />
                      <button type="submit" className="btn" disabled={!newKwInput.trim()}>
                        添加关键词
                      </button>
                    </form>
                  </div>

                  {/* Collapsible Guard Advanced Parameters */}
                  <div className="collapsible-bar">
                    <button
                      type="button"
                      className="collapsible-toggle"
                      aria-expanded={showGuardAdvanced}
                      onClick={() => setShowGuardAdvanced((v) => !v)}
                    >
                      <span>
                        高级参数（宽限 {focusGuard.graceSeconds}s · 冷却 {focusGuard.cooldownSeconds}s）
                      </span>
                      <span className="collapsible-chevron">{showGuardAdvanced ? "收起 ▴" : "展开 ▾"}</span>
                    </button>
                  </div>

                  {showGuardAdvanced && (
                    <div className="collapsible-body">
                      <div className="duration-grid">
                        <NumberStepper
                          label="宽限时间"
                          unit="秒（短瞄不误报，默认 10）"
                          value={focusGuard.graceSeconds}
                          min={5}
                          max={60}
                          onChange={(v) => patchFocusGuard({ graceSeconds: v })}
                        />
                        <NumberStepper
                          label="提醒冷却"
                          unit="秒（避免频繁打扰，默认 90）"
                          value={focusGuard.cooldownSeconds}
                          min={30}
                          max={300}
                          onChange={(v) => patchFocusGuard({ cooldownSeconds: v })}
                        />
                      </div>

                      <div className="setting-list guard-advanced-list">
                        <div className={`setting-row${!settings.soundEnabled ? " is-disabled" : ""}`}>
                          <div className="setting-info">
                            <span className="setting-name">分心时附带轻提示音</span>
                            <span className="setting-desc">
                              {settings.soundEnabled
                                ? "默认仅气泡提醒，开启后附带柔和提示音"
                                : "需先开启上方全局提示音才可生效"}
                            </span>
                          </div>
                          <Switch
                            label="分心时附带轻提示音"
                            checked={focusGuard.soundAlert}
                            disabled={!settings.soundEnabled}
                            onChange={(v) => patchFocusGuard({ soundAlert: v })}
                          />
                        </div>
                      </div>
                    </div>
                  )}
                </>
              )}
            </section>
                </>
              )}

              {section === "appearance" && (
                <>
            {/* Appearance & Pet */}
            <section className="settings-card">
              <div className="card-header">
                <h2 className="card-title">
                  <span className="card-dot" />
                  外观与桌宠
                </h2>
              </div>
              <div className="setting-list">
                <div className="setting-row">
                  <div className="setting-info">
                    <span className="setting-name">界面外观</span>
                    <span className="setting-desc">切换设置与统计窗口的深浅色主题（默认跟随系统）</span>
                  </div>
                  <div className="mode-segment" role="group" aria-label="界面外观">
                    {(
                      [
                        { value: "system", label: "跟随系统" },
                        { value: "light", label: "浅色" },
                        { value: "dark", label: "深色" },
                      ] as const
                    ).map((opt) => (
                      <button
                        key={opt.value}
                        type="button"
                        className={`mode-seg-btn${appearance === opt.value ? " is-active" : ""}`}
                        onClick={() => patchSettings({ appearance: opt.value })}
                      >
                        {opt.label}
                      </button>
                    ))}
                  </div>
                </div>

                <div className="setting-row">
                  <div className="setting-info">
                    <span className="setting-name">桌宠大小</span>
                    <span className="setting-desc">
                      {windowState?.miniMode
                        ? `当前处于迷你模式，退出后按此比例显示（默认 ${defaultPetScalePct}%）`
                        : `调节缩放比例（60%–180%，默认 ${defaultPetScalePct}%；桌宠上可 Ctrl + 滚轮微调）`}
                    </span>
                  </div>
                  <div className="inline-controls is-nowrap">
                    <input
                      type="range"
                      aria-label="桌宠大小滑块"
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
                      重置
                    </button>
                  </div>
                </div>

                <div className="setting-row">
                  <div className="setting-info">
                    <span className="setting-name">桌宠不透明度</span>
                    <span className="setting-desc">调节桌宠不透明度（60%–100%，默认 100%）</span>
                  </div>
                  <div className="inline-controls is-nowrap">
                    <input
                      type="range"
                      aria-label="桌宠不透明度滑块"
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
                      重置
                    </button>
                  </div>
                </div>

                <div className="setting-row theme-picker-row">
                  <div className="theme-picker-head">
                    <div className="setting-info">
                      <span className="setting-name">角色主题包</span>
                      <span className="setting-desc">点击卡片切换，支持导入 .zip 并即时生效</span>
                    </div>
                    <div className="inline-controls">
                      <button
                        type="button"
                        className="btn btn-primary"
                        disabled={importingTheme}
                        onClick={() => void handleImportThemeZip()}
                      >
                        {importingTheme ? "导入中…" : "导入 .zip"}
                      </button>
                      <button type="button" className="btn" onClick={handleOpenThemesDir}>
                        主题目录
                      </button>
                    </div>
                  </div>

                  <div className="theme-card-grid" role="radiogroup" aria-label="选择角色主题包">
                    {themes.map((t) => {
                      const isActive = settings.activeTheme === t.id;
                      const previewUrl = t.preview
                        ? buildAssetUrl(t.id, t.preview, themeVersion)
                        : "";
                      const isVid = t.preview ? isVideoMedia(t.preview) : false;
                      const accent = t.primaryColor || "var(--brand-pink)";
                      const isCustom = Boolean(
                        t.source && t.source !== "builtin" && t.source !== "embedded",
                      );
                      return (
                        <button
                          key={t.id}
                          type="button"
                          role="radio"
                          aria-checked={isActive}
                          className={`theme-card${isActive ? " is-active" : ""}`}
                          onClick={() => {
                            if (!isActive) {
                              patchSettings({ activeTheme: t.id });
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
                                  muted
                                  playsInline
                                  preload="metadata"
                                />
                              ) : (
                                <img
                                  className="theme-card-img"
                                  src={previewUrl}
                                  alt={t.name}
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
                              <span
                                className="theme-card-dot"
                                style={{ background: accent }}
                                aria-hidden="true"
                              />
                              <span className="theme-card-name">{t.name}</span>
                              {isActive ? (
                                <span className="theme-card-badge is-active">使用中</span>
                              ) : (
                                <span className="theme-card-badge">
                                  {isCustom ? "自定义" : "内置"}
                                </span>
                              )}
                            </div>
                            <span className="theme-card-desc">
                              {t.description || "支持自定义角色与台词的主题包"}
                            </span>
                            <span className="theme-card-author">by {t.author || "Maidoro"}</span>
                          </div>
                        </button>
                      );
                    })}
                  </div>
                </div>
              </div>
            </section>
                </>
              )}

              {section === "advanced" && (
                <>
            {/* Global Hotkeys */}
            <section className="settings-card">
              <div className="card-header">
                <h2 className="card-title">
                  <span className="card-dot is-cyan" />
                  全局快捷键
                </h2>
                <div className="inline-controls is-nowrap">
                  <span className="card-hint">点击录制，Esc 取消、Backspace 清空</span>
                  {isHotkeysModified && (
                    <button
                      type="button"
                      className="btn btn-xs"
                      onClick={handleResetHotkeysDefaults}
                    >
                      恢复默认
                    </button>
                  )}
                </div>
              </div>
              <div className="setting-list">{hotkeyRows.map(renderHotkeyRow)}</div>
            </section>

            {/* Startup & Safe Data Backup */}
            <section className="settings-card">
              <div className="card-header">
                <h2 className="card-title">
                  <span className="card-dot" />
                  启动与数据备份
                </h2>
                <span className="card-hint">包含设置、窗口状态与全部记录</span>
              </div>
              <div className="setting-list">
                <div className="setting-row">
                  <div className="setting-info">
                    <span className="setting-name">开机自启</span>
                    <span className="setting-desc">登录系统时自动启动桌宠陪伴（默认关闭）</span>
                  </div>
                  <Switch
                    label="开机自启"
                    checked={settings.openAtLogin}
                    onChange={(v) => patchSettings({ openAtLogin: v })}
                  />
                </div>
                <div className="setting-row">
                  <div className="setting-info">
                    <span className="setting-name">导出 JSON 备份</span>
                    <span className="setting-desc">导出单个备份文件，方便换机或重装前留档</span>
                  </div>
                  <button
                    type="button"
                    className="btn btn-primary"
                    disabled={backupBusy}
                    onClick={() => void handleExportBackup()}
                  >
                    {backupBusy ? "处理中…" : "导出备份"}
                  </button>
                </div>
                <div className="setting-row">
                  <div className="setting-info">
                    <span className="setting-name">合并恢复备份</span>
                    <span className="setting-desc">保留现有专注记录，仅补充备份中的历史数据</span>
                  </div>
                  <button
                    type="button"
                    className="btn"
                    disabled={backupBusy}
                    onClick={() => void handleImportBackup("merge")}
                  >
                    合并恢复
                  </button>
                </div>
              </div>
            </section>

            {/* Collapsible Developer Tool: Motion & Transition Debug Panel */}
            <section className="settings-card">
              <div className="card-header">
                <h2 className="card-title">
                  <span className="card-dot is-cyan" />
                  主题开发者工具
                </h2>
                <button
                  type="button"
                  className="btn"
                  aria-expanded={showMotionDebug}
                  onClick={() => setShowMotionDebug((v) => !v)}
                >
                  {showMotionDebug ? "收起动作调试台" : "展开动作调试台"}
                </button>
              </div>
              <p className="dev-tool-desc">
                用于主题包作者预览状态过渡、检查脚底锚点与帧对齐；调试参数仅作临时预览，不会写入设置。
              </p>
              {showMotionDebug && (
                <div className="dev-tool-body">
                  <MotionDebugPanel
                    activeTheme={activeTheme}
                    themeVersion={themeVersion}
                    onToast={showToast}
                  />
                </div>
              )}
            </section>

            {/* Isolated Maintenance & Danger Zone */}
            <section className="settings-card is-danger-zone">
              <div className="card-header">
                <h2 className="card-title">
                  <span className="card-dot is-danger" />
                  维护与危险操作
                </h2>
                <span className="card-hint">重置或覆盖类操作请谨慎确认</span>
              </div>
              <div className="setting-list">
                <div className="setting-row">
                  <div className="setting-info">
                    <span className="setting-name">重置桌宠位置</span>
                    <span className="setting-desc">多屏切换或拖到边缘找不到桌宠时，一键召回至主屏右下角</span>
                  </div>
                  <button
                    type="button"
                    className="btn"
                    onClick={() => void handleResetPetPosition()}
                  >
                    重置位置
                  </button>
                </div>

                <div className="setting-row">
                  <div className="setting-info">
                    <span className="setting-name">恢复全部默认设置</span>
                    <span className="setting-desc">将时长、声音、防分心、外观与快捷键重置为出厂默认值（保留专注历史）</span>
                  </div>
                  {confirmResetAll ? (
                    <div className="inline-controls is-nowrap">
                      <button
                        type="button"
                        className="btn"
                        onClick={() => setConfirmResetAll(false)}
                      >
                        取消
                      </button>
                      <button
                        type="button"
                        className="btn btn-danger"
                        onClick={() => void handleResetAllDefaults()}
                      >
                        确认恢复默认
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
                      恢复默认设置
                    </button>
                  )}
                </div>

                <div className="setting-row">
                  <div className="setting-info">
                    <span className="setting-name">覆盖恢复 JSON 备份</span>
                    <span className="setting-desc">
                      不可逆操作：将用备份文件完全替换当前的全部历史记录、设置与窗口状态
                    </span>
                  </div>
                  {confirmReplaceBackup ? (
                    <div className="inline-controls is-nowrap">
                      <button
                        type="button"
                        className="btn"
                        disabled={backupBusy}
                        onClick={() => setConfirmReplaceBackup(false)}
                      >
                        取消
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
                        确认覆盖全部历史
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
                      覆盖恢复…
                    </button>
                  )}
                </div>
              </div>
            </section>
                </>
              )}
            </main>
          </div>
        </div>
      ) : (
        <div className="settings-scroll">
          <main className="settings-content">
          <>
            {/* Companion Bond & Streak Card */}
            <section className="settings-card bond-card">
              <div className="bond-top">
                <div className="bond-identity">
                  <div className="bond-heading-row">
                    <span className="bond-name">{bond.title}</span>
                    <span className="bond-level-tag tabular-nums">Lv.{bond.level}</span>
                  </div>
                  <span className="bond-sub tabular-nums">
                    累计专注 {formatDurationZh(bond.totalFocusSec)} · 共 {bond.totalRounds} 轮
                  </span>
                </div>

                <div className="bond-streak">
                  <div className="bond-streak-top">
                    <span className="bond-streak-label">连续专注</span>
                    <span className={`bond-checkin${bond.activeToday ? " is-done" : ""}`}>
                      <span className="bond-checkin-dot" aria-hidden="true" />
                      {bond.activeToday ? "今日已打卡" : "今日待打卡"}
                    </span>
                  </div>
                  <div className="bond-streak-row tabular-nums">
                    <div className="bond-streak-val">
                      {bond.currentStreak}
                      <span className="bond-streak-unit">天</span>
                    </div>
                    <span className="bond-streak-best">最长 {bond.longestStreak} 天</span>
                  </div>
                </div>
              </div>

              <div className="bond-progress-block">
                <div className="bond-progress-meta tabular-nums">
                  <span className="bond-points">
                    羁绊值 <strong>{bond.points}</strong>
                    {!isMaxBond && <span className="bond-points-target"> / {bond.nextLevelPts}</span>}
                  </span>
                  <span className="bond-next-hint">
                    {isMaxBond
                      ? "已达满级 · 全部专属台词已解锁"
                      : `距离 Lv.${bond.level + 1} 还差 ${Math.max(0, bond.nextLevelPts - bond.points)} 点`}
                  </span>
                </div>
                <div className="bond-progress-track">
                  <div className="bond-progress-fill" style={{ width: `${bondProgressPct}%` }} />
                </div>

                <div className="bond-milestones" role="list" aria-label="羁绊等级解锁进度">
                  {[
                    { lv: 1, label: "全时段问候" },
                    { lv: 2, label: "彩蛋台词" },
                    { lv: 3, label: "彩蛋台词" },
                    { lv: 4, label: "彩蛋台词" },
                    { lv: 5, label: "专属台词" },
                  ].map(({ lv, label }) => {
                    const unlocked = bond.level >= lv;
                    const isCurrent = bond.level === lv;
                    return (
                      <span
                        key={lv}
                        role="listitem"
                        className={`bond-milestone${unlocked ? " is-unlocked" : ""}${isCurrent ? " is-current" : ""}`}
                        title={unlocked ? `Lv.${lv} 已解锁：${label}` : `达到 Lv.${lv} 解锁：${label}`}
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

            {/* Summary Metric Cards */}
            <section className="stats-cards">
              <div className="metric-card">
                <span className="metric-label">今日完成轮数</span>
                <span className="metric-value tabular-nums">{todayRounds}</span>
                <span className="metric-sub tabular-nums">
                  {todayRounds > 0
                    ? `平均 ${formatDurationZh(Math.round(todayFocusSeconds / todayRounds))} / 轮`
                    : "今日尚未完成"}
                </span>
              </div>
              <div className="metric-card metric-card-goal">
                <div className="metric-goal-text">
                  <span className="metric-label">今日专注与目标</span>
                  <span className="metric-value tabular-nums">
                    {formatDurationZh(todayFocusSeconds)}
                  </span>
                  <span className={`metric-sub${dailyGoalReached ? " is-reached" : ""}`}>
                    {dailyGoalReached ? "今日目标已达成 ✓" : `目标 ${dailyGoalMinutes} 分钟`}
                  </span>
                </div>
                <div className="goal-ring-wrap" aria-label={`今日目标进度 ${dailyGoalPct}%`}>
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
                <span className="metric-label">近 7 天专注总时长</span>
                <span className="metric-value tabular-nums">
                  {formatDurationZh(weeklyTotalSeconds)}
                </span>
                <span className="metric-sub tabular-nums">
                  日均 {formatDurationZh(Math.round(weeklyTotalSeconds / 7))}
                </span>
              </div>
            </section>

            {/* Weekly 7-day Bar Chart */}
            <section className="settings-card">
              <div className="card-header">
                <h2 className="card-title">
                  <span className="card-dot" />
                  近 7 天专注趋势
                </h2>
                <span className="card-hint">单位：分钟</span>
              </div>
              {weekly.length === 0 ? (
                <div className="empty-state">暂无近 7 天统计数据</div>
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
                        title={`${day.date} · ${formatDurationZh(day.focusSeconds)}（${day.completedRounds} 轮）`}
                      >
                        <span className="chart-val tabular-nums">
                          {day.focusSeconds > 0 ? formatMinutesCompact(day.focusSeconds) : "0m"}
                        </span>
                        <div className="chart-bar-track">
                          <div className="chart-bar-fill" style={{ height: `${pct}%` }} />
                        </div>
                        <span className="chart-day">{day.label || formatWeekdayZh(day.date)}</span>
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
                    自然周复盘
                  </h2>
                  {weeklyReport && (
                    <span className="card-hint tabular-nums">
                      {weeklyReport.startDate.slice(5)} ~ {weeklyReport.endDate.slice(5)}
                    </span>
                  )}
                </div>
                <div className="inline-controls is-nowrap">
                  <div className="mode-segment is-nowrap" role="group" aria-label="切换自然周">
                    <button
                      type="button"
                      className={`mode-seg-btn${weekOffset === 0 ? " is-active" : ""}`}
                      onClick={() => {
                        setWeekOffset(0);
                        setShowAllWeeklyNotes(false);
                      }}
                    >
                      本周
                    </button>
                    <button
                      type="button"
                      className={`mode-seg-btn${weekOffset === -1 ? " is-active" : ""}`}
                      onClick={() => {
                        setWeekOffset(-1);
                        setShowAllWeeklyNotes(false);
                      }}
                    >
                      上周
                    </button>
                  </div>
                  <button
                    type="button"
                    className="btn"
                    title="复制 Markdown 格式专注周报"
                    onClick={() => void handleCopyWeeklyMarkdown()}
                  >
                    复制周报
                  </button>
                </div>
              </div>

              {weeklyReport && (
                <>
                  <div className="weekly-review-kpis">
                    <div className="weekly-kpi-box">
                      <span className="weekly-kpi-label">总专注时长</span>
                      <span className="weekly-kpi-value tabular-nums">
                        {formatDurationZh(weeklyReport.totalFocusSec)}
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
                          ? "上周无记录"
                          : weeklyReport.deltaFocusSec === 0
                            ? "与上周持平"
                            : `较上周 ${weeklyReport.deltaFocusSec > 0 ? "+" : "-"}${formatDurationZh(Math.abs(weeklyReport.deltaFocusSec))} (${weeklyReport.deltaFocusPct > 0 ? `+${weeklyReport.deltaFocusPct}` : weeklyReport.deltaFocusPct}%)`}
                      </span>
                    </div>

                    <div className="weekly-kpi-box">
                      <span className="weekly-kpi-label">完成轮数 · 日均</span>
                      <span className="weekly-kpi-value tabular-nums">
                        {weeklyReport.completedRounds} 轮
                      </span>
                      <span className="weekly-kpi-sub tabular-nums">
                        日均 {formatDurationZh(weeklyReport.avgDailySec)}
                        {weeklyReport.hasPrevData && weeklyReport.deltaRounds !== 0
                          ? ` · 较上周 ${weeklyReport.deltaRounds > 0 ? `+${weeklyReport.deltaRounds}` : weeklyReport.deltaRounds} 轮`
                          : ""}
                      </span>
                    </div>

                    <div className="weekly-kpi-box">
                      <span className="weekly-kpi-label">活跃天数 · 峰值</span>
                      <span className="weekly-kpi-value tabular-nums">
                        {weeklyReport.activeDays} / 7 天
                      </span>
                      <span className="weekly-kpi-sub tabular-nums">
                        {weeklyReport.peakDayDate && weeklyReport.peakDayFocusSec > 0
                          ? `峰值 ${formatWeekdayZh(weeklyReport.peakDayDate)} ${formatDurationZh(weeklyReport.peakDayFocusSec)}`
                          : "该周暂无专注记录"}
                      </span>
                    </div>
                  </div>

                  {weeklyReport.tags.length > 0 && (
                    <div className="weekly-review-section">
                      <span className="weekly-section-title">该周标签分布</span>
                      <div className="weekly-tag-pills">
                        {weeklyReport.tags.map((item) => {
                          const totalSec = weeklyReport.totalFocusSec || 1;
                          const pct = Math.round((item.focusSeconds / totalSec) * 100);
                          return (
                            <span
                              key={item.tag || "__untagged__"}
                              className="weekly-tag-pill tabular-nums"
                            >
                              <strong>{item.tag ? `#${item.tag}` : "未分类"}</strong>
                              <span>
                                {formatDurationZh(item.focusSeconds)} ({pct}%)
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
                        该周全部专注小记（{weeklyReport.notes.length} 条）
                      </span>
                      {weeklyReport.notes.length > 5 && (
                        <button
                          type="button"
                          className="btn btn-xs"
                          onClick={() => setShowAllWeeklyNotes((v) => !v)}
                        >
                          {showAllWeeklyNotes ? "收起" : `展开全部 ${weeklyReport.notes.length} 条`}
                        </button>
                      )}
                    </div>
                    {weeklyReport.notes.length === 0 ? (
                      <div className="weekly-notes-empty">
                        {weekOffset === 0 ? "本周" : "上周"}还没有专注小记，可在桌宠胶囊的标签菜单或「近期记录」中补充。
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
                              {formatDurationZh(item.actualSeconds)}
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
                  近 90 天专注热力图
                </h2>
                <div className="heatmap-legend">
                  <span className="card-hint tabular-nums">
                    {hoveredHeatDay
                      ? `${hoveredHeatDay.date} · ${formatDurationZh(hoveredHeatDay.focusSeconds)}（${hoveredHeatDay.completedRounds} 轮）`
                      : `活跃 ${heatmapActiveDays} 天`}
                  </span>
                  <span className="heatmap-legend-text">少</span>
                  {[0, 1, 2, 3, 4].map((lv) => (
                    <span key={lv} className={`heatmap-cell is-lv-${lv}`} aria-hidden="true" />
                  ))}
                  <span className="heatmap-legend-text">多</span>
                </div>
              </div>
              {heatmapWeeks.length === 0 ? (
                <div className="empty-state">暂无历史专注数据</div>
              ) : (
                <div
                  className="heatmap-wrap"
                  onMouseLeave={() => setHoveredHeatDay(null)}
                >
                  <div className="heatmap-weekdays" aria-hidden="true">
                    <span className="heatmap-month-spacer" />
                    <span>一</span>
                    <span />
                    <span>三</span>
                    <span />
                    <span>五</span>
                    <span />
                    <span>日</span>
                  </div>
                  <div className="heatmap-grid" role="grid" aria-label="近 90 天专注热力图">
                    {heatmapWeeks.map((col, colIdx) => (
                      <div className="heatmap-col" key={colIdx}>
                        <span className="heatmap-month-label" aria-hidden="true">
                          {heatmapMonthLabels[colIdx] || ""}
                        </span>
                        {col.map((day, rowIdx) => {
                          if (!day) {
                            return <span key={rowIdx} className="heatmap-cell is-empty" />;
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
                          return (
                            <span
                              key={day.date}
                              className={`heatmap-cell is-lv-${lv}${isToday ? " is-today" : ""}`}
                              title={`${day.date} · ${formatDurationZh(day.focusSeconds)}（${day.completedRounds} 轮）`}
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

            {/* Weekly Tag Distribution */}
            <section className="settings-card">
              <div className="card-header">
                <h2 className="card-title">
                  <span className="card-dot is-cyan" />
                  近 7 天标签分布
                </h2>
                <span className="card-hint">按有效专注时长排序</span>
              </div>
              {tagStats.length === 0 ? (
                <div className="empty-state">近 7 天暂无专注标签数据</div>
              ) : (
                <div className="tag-stats-list">
                  {tagStats.map((item) => {
                    const ratio =
                      tagTotalSeconds > 0
                        ? clamp(Math.round((item.focusSeconds / tagTotalSeconds) * 100), 2, 100)
                        : 0;
                    const label = item.tag ? `#${item.tag}` : "未分类";
                    const filterKey = item.tag || "__untagged__";
                    const isSelected = effectiveRecordTagFilter === filterKey;
                    return (
                      <button
                        type="button"
                        className={`tag-stat-row is-clickable${isSelected ? " is-selected" : ""}`}
                        key={filterKey}
                        title={isSelected ? "点击取消筛选近期记录" : `点击筛选「${label}」的近期记录`}
                        onClick={() =>
                          setRecordTagFilter((prev) => (prev === filterKey ? "__all__" : filterKey))
                        }
                      >
                        <div className="tag-stat-head">
                          <span className={`tag-stat-name${!item.tag ? " is-muted" : ""}`}>
                            {label}
                          </span>
                          <span className="tag-stat-meta tabular-nums">
                            {formatDurationZh(item.focusSeconds)} · {item.completedRounds} 轮（{ratio}%）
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
                  近期记录
                </h2>
                <div className="inline-controls is-nowrap">
                  <button
                    type="button"
                    className={`btn${showManualForm ? " is-toggled" : ""}`}
                    onClick={handleToggleManualForm}
                  >
                    {showManualForm ? "收起补录" : "+ 补录"}
                  </button>
                  <button
                    type="button"
                    className="btn"
                    title="复制 Markdown 格式今日专注日报"
                    onClick={() => void handleCopyDailyMarkdown()}
                  >
                    复制日报
                  </button>
                  <button
                    type="button"
                    className="btn"
                    title="复制 Markdown 格式专注周报"
                    onClick={() => void handleCopyWeeklyMarkdown()}
                  >
                    复制周报
                  </button>
                  <button
                    type="button"
                    className="btn btn-primary"
                    disabled={exporting}
                    onClick={() => void handleExportCSV()}
                  >
                    {exporting ? "导出中…" : "导出 CSV"}
                  </button>
                </div>
              </div>

              {showManualForm && (
                <form className="manual-record-form" onSubmit={(e) => void handleSubmitManualRecord(e)}>
                  <div className="manual-record-grid">
                    <label className="manual-field">
                      <span className="manual-field-label">结束时间</span>
                      <input
                        type="datetime-local"
                        className="manual-input"
                        value={manualEndedAt}
                        onChange={(e) => setManualEndedAt(e.target.value)}
                        required
                      />
                    </label>
                    <label className="manual-field">
                      <span className="manual-field-label">时长（分钟）</span>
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
                      <span className="manual-field-label">模式</span>
                      <select
                        className="manual-input"
                        value={manualMode}
                        onChange={(e) =>
                          setManualMode(e.target.value === "stopwatch" ? "stopwatch" : "countdown")
                        }
                      >
                        <option value="countdown">倒计时专注</option>
                        <option value="stopwatch">心流正计时</option>
                      </select>
                    </label>
                    <label className="manual-field">
                      <span className="manual-field-label">标签</span>
                      <select
                        className="manual-input"
                        value={manualTag}
                        onChange={(e) => setManualTag(e.target.value)}
                      >
                        <option value="">无标签</option>
                        {(settings.tags ?? []).map((t) => (
                          <option key={t} value={t}>
                            #{t}
                          </option>
                        ))}
                      </select>
                    </label>
                  </div>
                  <div className="manual-note-row">
                    <input
                      type="text"
                      className="tag-add-input"
                      maxLength={120}
                      placeholder="可选：补充一句这次专注完成的内容…"
                      value={manualNote}
                      onChange={(e) => setManualNote(e.target.value)}
                    />
                    <button
                      type="button"
                      className="btn"
                      onClick={() => setShowManualForm(false)}
                    >
                      取消
                    </button>
                    <button
                      type="submit"
                      className="btn btn-primary"
                      disabled={savingManual}
                    >
                      {savingManual ? "保存中…" : "保存补录"}
                    </button>
                  </div>
                </form>
              )}

              {recentRecords.length > 0 && recordFilterOptions.length > 1 && (
                <div className="record-filter-bar" role="group" aria-label="按标签筛选近期记录">
                  <button
                    type="button"
                    className={`record-filter-pill${effectiveRecordTagFilter === "__all__" ? " is-active" : ""}`}
                    onClick={() => setRecordTagFilter("__all__")}
                  >
                    全部（{recentRecords.length}）
                  </button>
                  {recordFilterOptions.map((opt) => (
                    <button
                      key={opt.key}
                      type="button"
                      className={`record-filter-pill${effectiveRecordTagFilter === opt.key ? " is-active" : ""}`}
                      onClick={() =>
                        setRecordTagFilter((prev) => (prev === opt.key ? "__all__" : opt.key))
                      }
                    >
                      {opt.label}（{opt.count}）
                    </button>
                  ))}
                </div>
              )}

              {recentRecords.length === 0 ? (
                <div className="empty-state">还没有专注记录，去开启第一轮专注吧。</div>
              ) : filteredRecentRecords.length === 0 ? (
                <div className="empty-state">该标签下暂无近期记录</div>
              ) : (
                <div className="records-table-wrap">
                  <table className="records-table">
                    <thead>
                      <tr>
                        <th>阶段</th>
                        <th>标签</th>
                        <th>小记</th>
                        <th>开始时间</th>
                        <th>实际 / 计划</th>
                        <th>状态</th>
                        <th className="record-action-col">操作</th>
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
                                {phaseLabelZh(rec.phase, rec.mode)}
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
                                <input
                                  type="text"
                                  className="record-note-input"
                                  maxLength={120}
                                  autoFocus
                                  placeholder="输入专注小记，回车保存…"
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
                              ) : (
                                <button
                                  type="button"
                                  className={`record-note-btn${rec.note ? "" : " is-empty"}`}
                                  title={rec.note ? `${rec.note}（点击编辑）` : "点击补充一句专注小记"}
                                  onClick={() => {
                                    setEditingNoteId(rec.id);
                                    setEditingNoteDraft(rec.note ?? "");
                                  }}
                                >
                                  {rec.note || "+ 添加小记"}
                                </button>
                              )}
                            </td>
                            <td className="tabular-nums">{formatDateTimeShort(rec.startedAt)}</td>
                            <td className="tabular-nums">
                              {isFlow
                                ? `${formatDurationZh(rec.actualSeconds)}（心流）`
                                : `${formatDurationZh(rec.actualSeconds)} / ${formatDurationZh(rec.plannedSeconds)}`}
                            </td>
                            <td>
                              <span
                                className={`record-status${rec.completed ? " is-done" : ""}`}
                              >
                                <span className="record-status-dot" aria-hidden="true" />
                                {rec.completed ? "已完成" : "未完成"}
                              </span>
                            </td>
                            <td className="record-action-col">
                              <button
                                type="button"
                                className={`record-delete-btn${confirmDeleteId === rec.id ? " is-confirm" : ""}`}
                                aria-label={confirmDeleteId === rec.id ? "确认删除记录" : "删除记录"}
                                onClick={() => void handleDeleteRecord(rec.id)}
                              >
                                {confirmDeleteId === rec.id ? "确认" : "删除"}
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

      {(toast || saveStatus !== "idle") && (
        <div
          className={`snackbar${
            toast
              ? toast.isError
                ? " is-error"
                : " is-saved"
              : ` is-${saveStatus}`
          }`}
          role="status"
          aria-live="polite"
        >
          <span className="snackbar-dot" aria-hidden="true" />
          <span>
            {toast
              ? toast.text
              : saveStatus === "saving"
                ? "正在保存…"
                : saveStatus === "saved"
                  ? "设置已保存并生效"
                  : "保存失败"}
          </span>
        </div>
      )}
    </div>
  );
};

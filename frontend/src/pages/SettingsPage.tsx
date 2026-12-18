import React, { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { ExportCSV, ImportThemeZip, OpenThemesDir, UpdateSettings, isMyGoRuntime } from "../bridge";
import type { AppStatePayload, Settings, SettingsPatch } from "../types";
import {
  clamp,
  formatDateTimeShort,
  formatDurationZh,
  formatMinutesCompact,
  formatWeekdayZh,
  phaseLabelZh,
} from "../utils/format";
import { playThemeSound } from "../utils/sound";
import "../styles/settings.css";

interface SettingsPageProps {
  state: AppStatePayload;
}

type ActiveTab = "settings" | "stats";
type HotkeyField = "hotkeyToggle" | "hotkeyVisibility" | "hotkeyClickThrough";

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
}: {
  checked: boolean;
  onChange: (next: boolean) => void;
  label: string;
}) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={label}
      className={`switch-btn${checked ? " is-on" : ""}`}
      onClick={() => onChange(!checked)}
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
  onChange,
}: {
  label: string;
  unit: string;
  value: number;
  min: number;
  max: number;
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
          onClick={() => commit(value - 1)}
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
          onClick={() => commit(value + 1)}
        >
          +
        </button>
      </div>
    </div>
  );
}

export const SettingsPage: React.FC<SettingsPageProps> = ({ state }) => {
  const { settings, themes, activeTheme, stats, themeVersion } = state;

  const [tab, setTab] = useState<ActiveTab>("settings");
  const [recordingField, setRecordingField] = useState<HotkeyField | null>(null);
  const [exporting, setExporting] = useState(false);
  const [importingTheme, setImportingTheme] = useState(false);
  const [toast, setToast] = useState<{ text: string; isError?: boolean } | null>(null);
  const toastTimerRef = useRef<number | null>(null);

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
    };
  }, []);

  const patchSettings = useCallback(
    (patch: SettingsPatch) => {
      void UpdateSettings(patch).catch((err) => {
        showToast(`保存失败：${err instanceof Error ? err.message : String(err)}`, true);
      });
    },
    [showToast],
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
  const recentRecords = stats.recent ?? [];
  const todayRounds = stats.today?.completedRounds ?? 0;
  const todayFocusSeconds = stats.today?.focusSeconds ?? 0;
  const weeklyTotalSeconds = useMemo(
    () => weekly.reduce((acc, item) => acc + (item.focusSeconds || 0), 0),
    [weekly],
  );
  const weeklyMaxSeconds = useMemo(
    () => Math.max(1500, ...weekly.map((d) => d.focusSeconds || 0)),
    [weekly],
  );
  const todayDateStr = stats.today?.date || (weekly.length > 0 ? weekly[weekly.length - 1].date : "");

  const hotkeyRows: Array<{ field: HotkeyField; name: string; desc: string }> = [
    { field: "hotkeyToggle", name: "开始 / 暂停", desc: "全局切换番茄钟运行或暂停" },
    { field: "hotkeyVisibility", name: "显示 / 隐藏", desc: "快速呼出或隐藏桌宠悬浮窗" },
    { field: "hotkeyClickThrough", name: "点击穿透", desc: "开启后桌宠半透明并穿透鼠标点击" },
  ];

  const renderHotkeyRow = (row: { field: HotkeyField; name: string; desc: string }) => {
    const val = (settings[row.field] as Settings[HotkeyField]) || "";
    const isRecording = recordingField === row.field;
    return (
      <div className="setting-row" key={row.field}>
        <div className="setting-info">
          <span className="setting-name">{row.name}</span>
          <span className="setting-desc">{row.desc}</span>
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
    <div className="settings-shell">
      <header className="settings-header">
        <div className="settings-brand">
          <div className="settings-logo" aria-hidden="true">
            <svg width="20" height="20" viewBox="0 0 24 24" fill="currentColor">
              <circle cx="12" cy="11" r="6.2" />
              <circle cx="7.4" cy="17.2" r="1.7" />
              <circle cx="10.4" cy="18.3" r="1.7" />
              <circle cx="13.6" cy="18.3" r="1.7" />
              <circle cx="16.6" cy="17.2" r="1.7" />
              <circle cx="9.8" cy="10.8" r="1.15" fill="#263056" />
              <circle cx="14.2" cy="10.8" r="1.15" fill="#263056" />
            </svg>
          </div>
          <div>
            <h1 className="settings-title">Maidoro</h1>
            <p className="settings-subtitle">温柔陪伴型桌面番茄钟</p>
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
      </header>

      <main className="settings-content">
        {tab === "settings" ? (
          <>
            {/* Timer Durations */}
            <section className="settings-card">
              <div className="card-header">
                <h2 className="card-title">
                  <span className="card-dot" />
                  番茄钟节奏
                </h2>
                <span className="card-hint">修改即时保存生效</span>
              </div>
              <div className="duration-grid">
                <NumberStepper
                  label="专注时长"
                  unit="分钟 / 轮"
                  value={settings.focusMinutes}
                  min={1}
                  max={180}
                  onChange={(v) => patchSettings({ focusMinutes: v })}
                />
                <NumberStepper
                  label="短休时长"
                  unit="分钟"
                  value={settings.shortBreakMinutes}
                  min={1}
                  max={60}
                  onChange={(v) => patchSettings({ shortBreakMinutes: v })}
                />
                <NumberStepper
                  label="长休时长"
                  unit="分钟"
                  value={settings.longBreakMinutes}
                  min={1}
                  max={90}
                  onChange={(v) => patchSettings({ longBreakMinutes: v })}
                />
                <NumberStepper
                  label="长休轮次"
                  unit="每完成 N 轮触发长休"
                  value={settings.roundsBeforeLongBreak}
                  min={1}
                  max={12}
                  onChange={(v) => patchSettings({ roundsBeforeLongBreak: v })}
                />
              </div>
            </section>

            {/* Automation & Startup */}
            <section className="settings-card">
              <div className="card-header">
                <h2 className="card-title">
                  <span className="card-dot is-cyan" />
                  流程与系统
                </h2>
              </div>
              <div className="setting-list">
                <div className="setting-row">
                  <div className="setting-info">
                    <span className="setting-name">自动开始休息</span>
                    <span className="setting-desc">专注结束后自动进入短休或长休倒计时</span>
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
                    <span className="setting-desc">休息结束后自动开始下一轮专注</span>
                  </div>
                  <Switch
                    label="自动开始专注"
                    checked={settings.autoStartFocus}
                    onChange={(v) => patchSettings({ autoStartFocus: v })}
                  />
                </div>
                <div className="setting-row">
                  <div className="setting-info">
                    <span className="setting-name">开机自启</span>
                    <span className="setting-desc">登录系统时自动在桌面召唤女仆陪伴</span>
                  </div>
                  <Switch
                    label="开机自启"
                    checked={settings.openAtLogin}
                    onChange={(v) => patchSettings({ openAtLogin: v })}
                  />
                </div>
              </div>
            </section>

            {/* Audio & Theme */}
            <section className="settings-card">
              <div className="card-header">
                <h2 className="card-title">
                  <span className="card-dot" />
                  提示音与外观主题
                </h2>
              </div>
              <div className="setting-list">
                <div className="setting-row">
                  <div className="setting-info">
                    <span className="setting-name">启用提示音</span>
                    <span className="setting-desc">开始专注、进入休息或完成时播放柔和提示音</span>
                  </div>
                  <Switch
                    label="启用提示音"
                    checked={settings.soundEnabled}
                    onChange={(v) => patchSettings({ soundEnabled: v })}
                  />
                </div>

                <div className="setting-row">
                  <div className="setting-info">
                    <span className="setting-name">提示音量</span>
                    <span className="setting-desc">调节提示音播放音量，可随时试听</span>
                  </div>
                  <div className="inline-controls">
                    <input
                      type="range"
                      className="volume-slider"
                      min={0}
                      max={100}
                      step={5}
                      value={Math.round(clamp(settings.soundVolume, 0, 1) * 100)}
                      onChange={(e) =>
                        patchSettings({ soundVolume: Number(e.target.value) / 100 })
                      }
                    />
                    <span className="volume-value tabular-nums">
                      {Math.round(clamp(settings.soundVolume, 0, 1) * 100)}%
                    </span>
                    <button type="button" className="btn" onClick={handlePreviewSound}>
                      试听
                    </button>
                  </div>
                </div>

                <div className="setting-row">
                  <div className="setting-info">
                    <span className="setting-name">角色主题包</span>
                    <span className="setting-desc">
                      {activeTheme.description || "支持自定义主题包，放入目录即热加载"}
                    </span>
                  </div>
                  <div className="inline-controls">
                    <select
                      className="select-control"
                      aria-label="选择主题"
                      value={settings.activeTheme}
                      onChange={(e) => patchSettings({ activeTheme: e.target.value })}
                    >
                      {themes.map((t) => (
                        <option key={t.id} value={t.id}>
                          {t.name}
                        </option>
                      ))}
                    </select>
                    <button
                      type="button"
                      className="btn btn-primary"
                      disabled={importingTheme}
                      onClick={() => void handleImportThemeZip()}
                    >
                      {importingTheme ? "导入中…" : "导入主题包 (.zip)"}
                    </button>
                    <button type="button" className="btn" onClick={handleOpenThemesDir}>
                      打开主题文件夹
                    </button>
                  </div>
                </div>
              </div>
            </section>

            {/* Global Hotkeys */}
            <section className="settings-card">
              <div className="card-header">
                <h2 className="card-title">
                  <span className="card-dot is-cyan" />
                  全局快捷键
                </h2>
                <span className="card-hint">点击输入框录制，Esc 取消</span>
              </div>
              <div className="setting-list">{hotkeyRows.map(renderHotkeyRow)}</div>
            </section>
          </>
        ) : (
          <>
            {/* Summary Metric Cards */}
            <section className="stats-cards">
              <div className="metric-card">
                <span className="metric-label">今日完成轮数</span>
                <span className="metric-value is-pink tabular-nums">{todayRounds}</span>
                <span className="metric-sub">稳步积累每一颗番茄</span>
              </div>
              <div className="metric-card">
                <span className="metric-label">今日专注总时长</span>
                <span className="metric-value tabular-nums">
                  {formatDurationZh(todayFocusSeconds)}
                </span>
                <span className="metric-sub">仅统计有效专注时长</span>
              </div>
              <div className="metric-card">
                <span className="metric-label">近 7 天专注总时长</span>
                <span className="metric-value is-cyan tabular-nums">
                  {formatDurationZh(weeklyTotalSeconds)}
                </span>
                <span className="metric-sub">最近 7 日累计投入</span>
              </div>
            </section>

            {/* Weekly 7-day Bar Chart */}
            <section className="settings-card">
              <div className="card-header">
                <h2 className="card-title">
                  <span className="card-dot" />
                  本周 7 天专注趋势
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

            {/* Recent Records Table */}
            <section className="settings-card">
              <div className="card-header">
                <h2 className="card-title">
                  <span className="card-dot is-cyan" />
                  近期记录
                </h2>
                <button
                  type="button"
                  className="btn btn-primary"
                  disabled={exporting}
                  onClick={() => void handleExportCSV()}
                >
                  {exporting ? "导出中…" : "导出 CSV"}
                </button>
              </div>

              {recentRecords.length === 0 ? (
                <div className="empty-state">还没有番茄记录，去开始第一轮专注吧~</div>
              ) : (
                <div className="records-table-wrap">
                  <table className="records-table">
                    <thead>
                      <tr>
                        <th>阶段</th>
                        <th>开始时间</th>
                        <th>实际 / 计划</th>
                        <th>状态</th>
                      </tr>
                    </thead>
                    <tbody>
                      {recentRecords.map((rec) => (
                        <tr key={rec.id}>
                          <td>
                            <span
                              className={`badge ${rec.phase === "focus" ? "badge-focus" : "badge-break"}`}
                            >
                              {phaseLabelZh(rec.phase)}
                            </span>
                          </td>
                          <td className="tabular-nums">{formatDateTimeShort(rec.startedAt)}</td>
                          <td className="tabular-nums">
                            {formatDurationZh(rec.actualSeconds)} / {formatDurationZh(rec.plannedSeconds)}
                          </td>
                          <td>
                            <span
                              className={`badge ${rec.completed ? "badge-done" : "badge-incomplete"}`}
                            >
                              {rec.completed ? "已完成" : "未完成"}
                            </span>
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </section>
          </>
        )}
      </main>

      {toast && (
        <div className={`toast-banner${toast.isError ? " is-error" : ""}`} role="status">
          {toast.text}
        </div>
      )}
    </div>
  );
};

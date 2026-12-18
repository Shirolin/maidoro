import type { Phase, TimerMode } from "../types";

export function formatMMSS(totalSeconds: number): string {
  const safe = Math.max(0, Math.floor(totalSeconds));
  if (safe >= 3600) {
    const h = Math.floor(safe / 3600);
    const m = Math.floor((safe % 3600) / 60);
    const s = safe % 60;
    return `${h}:${String(m).padStart(2, "0")}:${String(s).padStart(2, "0")}`;
  }
  const m = Math.floor(safe / 60);
  const s = safe % 60;
  return `${String(m).padStart(2, "0")}:${String(s).padStart(2, "0")}`;
}

export function formatDurationZh(totalSeconds: number): string {
  const safe = Math.max(0, Math.floor(totalSeconds));
  const hours = Math.floor(safe / 3600);
  const mins = Math.floor((safe % 3600) / 60);
  const secs = safe % 60;
  if (hours > 0) {
    return mins > 0 ? `${hours} 小时 ${mins} 分钟` : `${hours} 小时`;
  }
  if (mins > 0) {
    return `${mins} 分钟`;
  }
  return `${secs} 秒`;
}

export function formatMinutesCompact(totalSeconds: number): string {
  const mins = Math.round(Math.max(0, totalSeconds) / 60);
  return `${mins}m`;
}

export function formatDateTimeShort(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  const month = String(d.getMonth() + 1).padStart(2, "0");
  const day = String(d.getDate()).padStart(2, "0");
  const hh = String(d.getHours()).padStart(2, "0");
  const mm = String(d.getMinutes()).padStart(2, "0");
  return `${month}-${day} ${hh}:${mm}`;
}

export function formatWeekdayZh(dateStr: string): string {
  const parts = dateStr.split("-").map(Number);
  if (parts.length !== 3 || parts.some(Number.isNaN)) return dateStr;
  const d = new Date(parts[0], parts[1] - 1, parts[2]);
  const map = ["周日", "周一", "周二", "周三", "周四", "周五", "周六"];
  return map[d.getDay()] ?? dateStr;
}

export function phaseLabelZh(phase: Phase, mode?: TimerMode): string {
  switch (phase) {
    case "focus":
      return mode === "stopwatch" ? "心流" : "专注";
    case "shortBreak":
      return "短休";
    case "longBreak":
      return "长休";
    default:
      return "专注";
  }
}

export function clamp(value: number, min: number, max: number): number {
  return Math.min(max, Math.max(min, value));
}

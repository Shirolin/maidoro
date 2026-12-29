import type {
  AppStatePayload,
  AutoHideSettings,
  BackupResult,
  BreakGuideKind,
  CustomAudioResult,
  BreakGuideMode,
  BreakGuideSettings,
  AutoPauseSettings,
  DailyStat,
  DirPickResult,
  ExportCSVResult,
  LocalAPIStatus,
  MediaState,
  PluginInfo,
  WebhookDeliveryResult,
  NoteSyncResult,
  FocusProfile,
  ImportThemeResult,
  InputRect,
  ManualRecordInput,
  OpenWindowInfo,
  PetVisualState,
  Phase,
  RecordItem,
  Settings,
  SettingsPatch,
  TagStat,
  TaskInput,
  TaskItem,
  TaskPatch,
  TaskQueue,
  ThemeManifest,
  ThemeSummary,
  TimerMode,
  TimerState,
  WeeklyNoteItem,
  WeeklyReport,
  FocusRhythm,
  FocusRhythmRange,
  HourBucket,
  TimeSlotBucket,
  WeekdayBucket,
} from "./types";
import { clamp } from "./utils/format";
import { formatBondTitle, resolveLocale, translate } from "./i18n";
import type {
  MotionDebugCommandPayload,
  MotionDebugReportPayload,
} from "./utils/transitionAudit";

/**
 * MyGo Go service name bound via `mygo.Bind(&App{})` or `mygo.BindAs("App", svc)`.
 * Every method is invoked as `window.mygo.call("App.<MethodName>", ...args)`.
 */
export const MYGO_SERVICE_NAME = "App";
export const STATE_UPDATE_EVENT = "state:update";
export const TIMER_TICK_EVENT = "timer:tick";
export const MOTION_COMMAND_EVENT = "motion:command";
export const MOTION_REPORT_EVENT = "motion:report";
export const SETTINGS_NAVIGATE_EVENT = "settings:navigate";

export function isMyGoRuntime(): boolean {
  return typeof window !== "undefined" && typeof window.mygo?.call === "function";
}

function invoke<T = void>(method: string, ...args: unknown[]): Promise<T> {
  if (!window.mygo) {
    return Promise.reject(new Error("window.mygo is unavailable"));
  }
  return window.mygo.call<T>(`${MYGO_SERVICE_NAME}.${method}`, ...args);
}

/* -------------------------------------------------------------------------- */
/*  Browser Mock Runtime (used when opened outside MyGo WebView for preview)  */
/* -------------------------------------------------------------------------- */

function makeMockSpriteSvg(label: string, accent: string, mood: "happy" | "focus" | "sleep" | "poke" | "drag" | "celebrate"): string {
  const eyeLeft =
    mood === "sleep"
      ? `<path d="M52 66 Q58 72 64 66" stroke="#263056" stroke-width="3" fill="none" stroke-linecap="round"/>`
      : mood === "poke"
        ? `<path d="M52 62 L63 68 L52 74" stroke="#263056" stroke-width="3" fill="none" stroke-linecap="round" stroke-linejoin="round"/>`
        : `<circle cx="58" cy="66" r="5" fill="#263056"/><circle cx="60" cy="64" r="1.8" fill="#FFF"/>`;
  const eyeRight =
    mood === "sleep"
      ? `<path d="M80 66 Q86 72 92 66" stroke="#263056" stroke-width="3" fill="none" stroke-linecap="round"/>`
      : mood === "poke"
        ? `<path d="M92 62 L81 68 L92 74" stroke="#263056" stroke-width="3" fill="none" stroke-linecap="round" stroke-linejoin="round"/>`
        : `<circle cx="86" cy="66" r="5" fill="#263056"/><circle cx="88" cy="64" r="1.8" fill="#FFF"/>`;
  const mouth =
    mood === "celebrate"
      ? `<path d="M66 78 Q72 88 78 78 Z" fill="#F27B9B" stroke="#263056" stroke-width="2"/>`
      : mood === "poke"
        ? `<circle cx="72" cy="80" r="4" fill="#F27B9B"/>`
        : mood === "focus"
          ? `<path d="M67 79 Q72 82 77 79" stroke="#263056" stroke-width="2.5" fill="none" stroke-linecap="round"/>`
          : `<path d="M66 77 Q72 84 78 77" stroke="#263056" stroke-width="2.5" fill="none" stroke-linecap="round"/>`;

  const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="144" height="164" viewBox="0 0 144 164">
    <g>
      <!-- Hair back -->
      <ellipse cx="72" cy="70" rx="44" ry="42" fill="#F7A1B8"/>
      <!-- Maid headdress -->
      <path d="M36 42 Q72 18 108 42 Q98 50 72 46 Q46 50 36 42 Z" fill="#FFFFFF" stroke="#F27B9B" stroke-width="2.5"/>
      <circle cx="72" cy="30" r="6" fill="${accent}"/>
      <!-- Body / Dress -->
      <path d="M48 104 L96 104 L106 154 Q72 160 38 154 Z" fill="#263056"/>
      <path d="M56 106 L88 106 L94 152 Q72 156 50 152 Z" fill="#FFFFFF"/>
      <path d="M62 108 L72 120 L82 108" fill="${accent}"/>
      <!-- Face -->
      <circle cx="72" cy="68" r="32" fill="#FFF5F0"/>
      <!-- Bangs -->
      <path d="M40 60 Q52 38 72 42 Q92 38 104 60 Q92 48 80 56 Q72 44 64 56 Q52 48 40 60 Z" fill="#F27B9B"/>
      <!-- Blush -->
      <ellipse cx="49" cy="75" rx="6" ry="3.5" fill="#F6A6BC" opacity="0.65"/>
      <ellipse cx="95" cy="75" rx="6" ry="3.5" fill="#F6A6BC" opacity="0.65"/>
      ${eyeLeft}
      ${eyeRight}
      ${mouth}
      <!-- Badge -->
      <rect x="44" y="132" width="56" height="16" rx="8" fill="${accent}" opacity="0.92"/>
      <text x="72" y="143" text-anchor="middle" font-size="9" font-family="sans-serif" fill="#FFFFFF" font-weight="700">${label}</text>
    </g>
  </svg>`;
  return `data:image/svg+xml;charset=utf-8,${encodeURIComponent(svg)}`;
}

function createMockThemes(): { list: ThemeSummary[]; manifests: Record<string, ThemeManifest> } {
  const pinkMaid: ThemeManifest = {
    id: "pink-maid",
    name: "Pink Maid（章鱼女仆）",
    author: "希落凛",
    version: "0.3.18",
    description: "默认陪伴主题：粉发章鱼女仆装扮，配有完整状态过渡动画与专属泡茶陪伴台词",
    vfxEnabled: true,
    colors: {
      primary: "#F27B9B",
      primaryLight: "#F6A6BC",
      secondary: "#263056",
      accent: "#49C6C6",
      bubble: "#FFFFFF",
      bubbleBg: "#FFFFFF",
      bubbleBorder: "#F6A6BC",
      text: "#263056",
      bubbleText: "#263056",
    },
    defaultScale: 1.0,
    anchor: { x: 0.5, y: 0.92 },
    canvas: { width: 512, height: 512, anchor: "50% 92%", miniSize: 256 },
    states: {
      idle: { image: makeMockSpriteSvg("IDLE", "#F27B9B", "happy"), floatAmp: 4, floatSpeed: 3.2, tiltDeg: 1.5, breathe: 0.02, badge: "none" },
      focus: { image: makeMockSpriteSvg("FOCUS", "#F27B9B", "focus"), floatAmp: 2, floatSpeed: 4.2, tiltDeg: 0.8, breathe: 0.015, badge: "sparkle" },
      "focus-end": { image: makeMockSpriteSvg("ALMOST!", "#F27B9B", "focus"), floatAmp: 5, floatSpeed: 2.0, tiltDeg: 2.5, breathe: 0.025, badge: "sweat" },
      break: { image: makeMockSpriteSvg("BREAK", "#49C6C6", "sleep"), floatAmp: 6, floatSpeed: 3.6, tiltDeg: 2.8, breathe: 0.03, badge: "tea" },
      "long-break": { image: makeMockSpriteSvg("TEA TIME", "#49C6C6", "sleep"), floatAmp: 7, floatSpeed: 4.8, tiltDeg: 2.5, breathe: 0.032, badge: "zzz" },
      paused: { image: makeMockSpriteSvg("PAUSED", "#E5A14B", "sleep"), floatAmp: 1, floatSpeed: 5.5, tiltDeg: 0.5, breathe: 0.01, badge: "pause", filter: "" },
      celebrate: { image: makeMockSpriteSvg("YAY!", "#F27B9B", "celebrate"), floatAmp: 8, floatSpeed: 1.2, tiltDeg: 4.5, breathe: 0.04, badge: "none" },
      drag: { image: makeMockSpriteSvg("HOLD ON", "#F27B9B", "drag"), floatAmp: 0, floatSpeed: 2.0, tiltDeg: 6.0, breathe: 0.0, badge: "none" },
      poke: { image: makeMockSpriteSvg("EHH?!", "#F27B9B", "poke"), floatAmp: 5, floatSpeed: 0.9, tiltDeg: 3.5, breathe: 0.032, badge: "exclaim" },
      mini: { image: makeMockSpriteSvg("MINI", "#F27B9B", "happy"), floatAmp: 2, floatSpeed: 3.6, tiltDeg: 1.0, breathe: 0.015, badge: "none" },
    },
  };

  const pinkCasual: ThemeManifest = {
    id: "pink-casual",
    name: "Pink Casual（日常装）",
    author: "希落凛",
    version: "0.4.8",
    description: "轻盈舒适的日常便服主题：藏青卫衣搭米色针织衫，风格更轻松自在",
    vfxEnabled: true,
    colors: {
      primary: "#F27B9B",
      primaryLight: "#F6A6BC",
      secondary: "#263056",
      accent: "#49C6C6",
      bubble: "#FFFFFF",
      bubbleBg: "#FFFFFF",
      bubbleBorder: "#F6A6BC",
      text: "#263056",
      bubbleText: "#263056",
    },
    defaultScale: 1.0,
    anchor: { x: 0.5, y: 0.92 },
    canvas: { width: 512, height: 512, anchor: "50% 92%", miniSize: 256 },
    states: Object.fromEntries(
      (Object.keys(pinkMaid.states) as PetVisualState[]).map((k) => [
        k,
        {
          ...pinkMaid.states[k],
          image: makeMockSpriteSvg(k.toUpperCase(), "#49C6C6", k === "poke" ? "poke" : k === "celebrate" ? "celebrate" : "happy"),
        },
      ]),
    ) as Record<PetVisualState, ThemeManifest["states"][PetVisualState]>,
  };

  return {
    list: [
      {
        id: pinkMaid.id,
        name: pinkMaid.name,
        author: pinkMaid.author,
        description: pinkMaid.description,
        preview: pinkMaid.states.mini.image,
        primaryColor: pinkMaid.colors.primary,
        source: "builtin",
      },
      {
        id: pinkCasual.id,
        name: pinkCasual.name,
        author: pinkCasual.author,
        description: pinkCasual.description,
        preview: pinkCasual.states.mini.image,
        primaryColor: pinkCasual.colors.primary,
        source: "builtin",
      },
    ],
    manifests: {
      [pinkMaid.id]: pinkMaid,
      [pinkCasual.id]: pinkCasual,
    },
  };
}

function createMockWeekly(): DailyStat[] {
  const now = new Date();
  const sampleMins = [50, 75, 25, 100, 75, 50, 75];
  const result: DailyStat[] = [];
  for (let i = 6; i >= 0; i--) {
    const d = new Date(now.getFullYear(), now.getMonth(), now.getDate() - i);
    const yyyy = d.getFullYear();
    const mm = String(d.getMonth() + 1).padStart(2, "0");
    const dd = String(d.getDate()).padStart(2, "0");
    const mins = sampleMins[6 - i] ?? 25;
    result.push({
      date: `${yyyy}-${mm}-${dd}`,
      focusSeconds: mins * 60,
      completedRounds: Math.floor(mins / 25),
    });
  }
  return result;
}

function createMockHeatmap(weekly: DailyStat[]): DailyStat[] {
  const now = new Date();
  const pattern = [0, 25, 50, 100, 75, 0, 125, 50, 0, 25, 75, 100, 50, 0];
  const out: DailyStat[] = [];
  for (let i = 90; i >= 7; i--) {
    const d = new Date(now.getFullYear(), now.getMonth(), now.getDate() - i);
    const yyyy = d.getFullYear();
    const mm = String(d.getMonth() + 1).padStart(2, "0");
    const dd = String(d.getDate()).padStart(2, "0");
    const mins = pattern[(90 - i) % pattern.length];
    out.push({
      date: `${yyyy}-${mm}-${dd}`,
      focusSeconds: mins * 60,
      completedRounds: Math.floor(mins / 25),
    });
  }
  return [...out, ...weekly.map((w) => ({ ...w }))];
}

function createMockRecords(): RecordItem[] {
  const now = Date.now();
  return [
    {
      id: "mock-1",
      startedAt: new Date(now - 95 * 60_000).toISOString(),
      endedAt: new Date(now - 70 * 60_000).toISOString(),
      phase: "focus",
      plannedSeconds: 1500,
      actualSeconds: 1500,
      completed: true,
      mode: "countdown",
      tag: "编码",
      note: "完成设置页左侧分类导航与渐变滑块重构",
    },
    {
      id: "mock-2",
      startedAt: new Date(now - 68 * 60_000).toISOString(),
      endedAt: new Date(now - 63 * 60_000).toISOString(),
      phase: "shortBreak",
      plannedSeconds: 300,
      actualSeconds: 300,
      completed: true,
      mode: "countdown",
    },
    {
      id: "mock-3",
      startedAt: new Date(now - 55 * 60_000).toISOString(),
      endedAt: new Date(now - 42 * 60_000).toISOString(),
      phase: "focus",
      plannedSeconds: 1500,
      actualSeconds: 780,
      completed: false,
      mode: "countdown",
      tag: "阅读",
    },
    {
      id: "mock-4",
      startedAt: new Date(now - 38 * 60_000).toISOString(),
      endedAt: new Date(now - 5 * 60_000).toISOString(),
      phase: "focus",
      plannedSeconds: 0,
      actualSeconds: 1980,
      completed: true,
      mode: "stopwatch",
      tag: "编码",
      note: "梳理 v0.5.0 专注小记与 Markdown 日报方案",
    },
  ];
}

function computeMockTagStats(records: RecordItem[]): TagStat[] {
  const map = new Map<string, TagStat>();
  for (const r of records) {
    if (r.phase !== "focus" || r.actualSeconds <= 0) continue;
    const tag = (r.tag || "").trim();
    const cur = map.get(tag) ?? { tag, completedRounds: 0, focusSeconds: 0 };
    cur.focusSeconds += r.actualSeconds;
    if (r.completed) cur.completedRounds += 1;
    map.set(tag, cur);
  }
  return Array.from(map.values()).sort((a, b) => b.focusSeconds - a.focusSeconds);
}

const MOCK_RHYTHM_SLOTS: Array<{ key: string; startHour: number; endHour: number }> = [
  { key: "earlyMorning", startHour: 5, endHour: 9 },
  { key: "morning", startHour: 9, endHour: 12 },
  { key: "afternoon", startHour: 12, endHour: 17 },
  { key: "evening", startHour: 17, endHour: 20 },
  { key: "night", startHour: 20, endHour: 23 },
  { key: "lateNight", startHour: 23, endHour: 5 },
];

const MOCK_RHYTHM_WEEKDAY_ORDER = [1, 2, 3, 4, 5, 6, 0];

function normalizeMockRhythmRange(range?: string): FocusRhythmRange {
  if (range === "90d" || range === "all") return range;
  return "30d";
}

function mockHourToSlot(hour: number): number {
  if (hour >= 5 && hour < 9) return 0;
  if (hour >= 9 && hour < 12) return 1;
  if (hour >= 12 && hour < 17) return 2;
  if (hour >= 17 && hour < 20) return 3;
  if (hour >= 20 && hour < 23) return 4;
  return 5;
}

function mockRecordStart(r: RecordItem): Date | null {
  const started = r.startedAt ? new Date(r.startedAt) : null;
  if (started && !Number.isNaN(started.getTime())) return started;
  const ended = r.endedAt ? new Date(r.endedAt) : null;
  if (ended && !Number.isNaN(ended.getTime())) {
    return new Date(ended.getTime() - Math.max(0, r.actualSeconds) * 1000);
  }
  return null;
}

function mockLocalMidnight(d: Date): Date {
  return new Date(d.getFullYear(), d.getMonth(), d.getDate());
}

function mockCountWeekdays(start: Date, end: Date): number[] {
  const counts = [0, 0, 0, 0, 0, 0, 0];
  const cur = mockLocalMidnight(start);
  const last = mockLocalMidnight(end);
  while (cur.getTime() <= last.getTime()) {
    counts[cur.getDay()] += 1;
    cur.setDate(cur.getDate() + 1);
  }
  return counts;
}

function mockDayKey(d: Date): string {
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
}

function createMockRhythmHistory(now: Date): RecordItem[] {
  const recs: RecordItem[] = [];
  const tags = ["编码", "工作", "阅读", "", "学习"];
  const weekdayHours = [
    [21, 22],
    [9, 10, 14, 21],
    [10, 11, 15, 20],
    [9, 14, 16, 21],
    [10, 15, 20],
    [9, 11, 16],
    [11, 16, 22],
  ];
  for (let ago = 1; ago <= 90; ago++) {
    const d = new Date(now.getFullYear(), now.getMonth(), now.getDate() - ago);
    if (ago % 11 === 0) continue;
    const hours = weekdayHours[d.getDay()] ?? [10];
    hours.forEach((h, idx) => {
      if (ago > 30 && idx > 1 && ago % 2 === 0) return;
      const start = new Date(d.getFullYear(), d.getMonth(), d.getDate(), h, 8);
      const mins = 20 + ((ago + h) % 16);
      const sec = mins * 60;
      const tag = tags[(ago + h) % tags.length];
      recs.push({
        id: `rhythm-hist-${ago}-${h}`,
        startedAt: start.toISOString(),
        endedAt: new Date(start.getTime() + sec * 1000).toISOString(),
        phase: "focus",
        plannedSeconds: 1500,
        actualSeconds: sec,
        completed: mins >= 15,
        mode: "countdown",
        tag: tag || undefined,
      });
    });
  }
  return recs;
}

function buildMockFocusRhythm(
  records: RecordItem[],
  now: Date,
  rangeKey: FocusRhythmRange,
  tagFilter: string,
): FocusRhythm {
  const today = mockLocalMidnight(now);
  const todayEnd = new Date(today);
  todayEnd.setDate(todayEnd.getDate() + 1);
  const windowDays = rangeKey === "90d" ? 90 : rangeKey === "30d" ? 30 : 0;
  const windowStart = new Date(today);
  if (windowDays > 0) windowStart.setDate(windowStart.getDate() - (windowDays - 1));

  const hours: HourBucket[] = Array.from({ length: 24 }, (_, hour) => ({
    hour,
    focusSeconds: 0,
    sessions: 0,
    completedRounds: 0,
  }));
  const timeSlots: TimeSlotBucket[] = MOCK_RHYTHM_SLOTS.map((s) => ({
    key: s.key,
    startHour: s.startHour,
    endHour: s.endHour,
    focusSeconds: 0,
    sessions: 0,
    completedRounds: 0,
    sharePct: 0,
  }));
  const wdFocus = Array(7).fill(0);
  const wdSessions = Array(7).fill(0);
  const wdRounds = Array(7).fill(0);
  const wdActive = Array.from({ length: 7 }, () => new Set<string>());
  const allActive = new Set<string>();
  const tagMap = new Map<string, TagStat>();

  let minDay: Date | null = null;
  let maxDay: Date | null = null;
  let totalFocusSec = 0;
  let totalSessions = 0;
  let completedRounds = 0;

  const inWindow = (start: Date) => {
    if (rangeKey === "all") return true;
    const t = start.getTime();
    return t >= windowStart.getTime() && t < todayEnd.getTime();
  };

  for (const rec of records) {
    if (rec.phase !== "focus" || rec.actualSeconds <= 0) continue;
    const start = mockRecordStart(rec);
    if (!start) continue;
    if (!inWindow(start)) continue;

    const tag = (rec.tag || "").trim();
    const tagEntry = tagMap.get(tag) ?? { tag, completedRounds: 0, focusSeconds: 0 };
    tagEntry.focusSeconds += rec.actualSeconds;
    if (rec.completed) tagEntry.completedRounds += 1;
    tagMap.set(tag, tagEntry);

    const matches =
      tagFilter === ""
        ? true
        : tagFilter === "__untagged__"
          ? tag === ""
          : tag === tagFilter;
    if (!matches) continue;

    const hour = start.getHours();
    const wd = start.getDay();
    const day = mockLocalMidnight(start);
    const dayKey = mockDayKey(day);

    hours[hour].focusSeconds += rec.actualSeconds;
    hours[hour].sessions += 1;
    if (rec.completed) hours[hour].completedRounds += 1;

    const si = mockHourToSlot(hour);
    timeSlots[si].focusSeconds += rec.actualSeconds;
    timeSlots[si].sessions += 1;
    if (rec.completed) timeSlots[si].completedRounds += 1;

    wdFocus[wd] += rec.actualSeconds;
    wdSessions[wd] += 1;
    if (rec.completed) wdRounds[wd] += 1;
    wdActive[wd].add(dayKey);
    allActive.add(dayKey);

    totalFocusSec += rec.actualSeconds;
    totalSessions += 1;
    if (rec.completed) completedRounds += 1;

    if (!minDay || day.getTime() < minDay.getTime()) minDay = day;
    if (!maxDay || day.getTime() > maxDay.getTime()) maxDay = day;
  }

  let weekdayTotals = [0, 0, 0, 0, 0, 0, 0];
  if (windowDays > 0) {
    weekdayTotals = mockCountWeekdays(windowStart, today);
  } else if (minDay) {
    const spanEnd = maxDay && maxDay.getTime() > today.getTime() ? maxDay : today;
    weekdayTotals = mockCountWeekdays(minDay, spanEnd);
  }

  if (totalFocusSec > 0) {
    for (const slot of timeSlots) {
      slot.sharePct = Math.floor((slot.focusSeconds * 100) / totalFocusSec);
    }
  }

  const weekdays: WeekdayBucket[] = MOCK_RHYTHM_WEEKDAY_ORDER.map((weekday) => {
    const totalDays = weekdayTotals[weekday] ?? 0;
    return {
      weekday,
      focusSeconds: wdFocus[weekday],
      avgFocusSeconds: totalDays > 0 ? Math.floor(wdFocus[weekday] / totalDays) : 0,
      activeDays: wdActive[weekday].size,
      totalDays,
      sessions: wdSessions[weekday],
      completedRounds: wdRounds[weekday],
    };
  });

  const tags = Array.from(tagMap.values()).sort((a, b) => {
    if (a.focusSeconds !== b.focusSeconds) return b.focusSeconds - a.focusSeconds;
    if (a.completedRounds !== b.completedRounds) return b.completedRounds - a.completedRounds;
    if (a.tag === "") return 1;
    if (b.tag === "") return -1;
    return a.tag.localeCompare(b.tag);
  });

  const out: FocusRhythm = {
    range: rangeKey,
    tag: tagFilter,
    totalFocusSec,
    totalSessions,
    completedRounds,
    activeDays: allActive.size,
    peakHour: -1,
    peakHourFocusSec: 0,
    peakSlot: "",
    peakSlotFocusSec: 0,
    peakSlotSharePct: 0,
    peakWeekday: -1,
    peakWeekdayFocusSec: 0,
    hours,
    timeSlots,
    weekdays,
    tags,
  };

  if (totalFocusSec <= 0) return out;

  let peakHour = 0;
  for (let h = 1; h < 24; h++) {
    const cur = hours[h];
    const best = hours[peakHour];
    if (cur.focusSeconds > best.focusSeconds || (cur.focusSeconds === best.focusSeconds && cur.sessions > best.sessions)) {
      peakHour = h;
    }
  }
  out.peakHour = peakHour;
  out.peakHourFocusSec = hours[peakHour].focusSeconds;

  let peakSlot = 0;
  for (let i = 1; i < timeSlots.length; i++) {
    const cur = timeSlots[i];
    const best = timeSlots[peakSlot];
    if (cur.focusSeconds > best.focusSeconds || (cur.focusSeconds === best.focusSeconds && cur.sessions > best.sessions)) {
      peakSlot = i;
    }
  }
  out.peakSlot = timeSlots[peakSlot].key;
  out.peakSlotFocusSec = timeSlots[peakSlot].focusSeconds;
  out.peakSlotSharePct = timeSlots[peakSlot].sharePct;

  let peakWd = 0;
  for (let i = 1; i < weekdays.length; i++) {
    const cur = weekdays[i];
    const best = weekdays[peakWd];
    if (
      cur.focusSeconds > best.focusSeconds ||
      (cur.focusSeconds === best.focusSeconds && cur.avgFocusSeconds > best.avgFocusSeconds)
    ) {
      peakWd = i;
    }
  }
  out.peakWeekday = weekdays[peakWd].weekday;
  out.peakWeekdayFocusSec = weekdays[peakWd].focusSeconds;
  return out;
}

const MOCK_DIALOGUES: Record<string, string[]> = {
  focusStart: ["主人，这一轮专注我陪你一起。", "计时开始啦，我在桌角安静守着你。"],
  focusHalf: ["已经过半啦，主人的节奏很稳呢。", "我给主人续杯热茶，后半段继续加油。"],
  focusEnd: ["快到终点啦，再坚持一下下。", "最后一分钟，漂亮收尾吧！"],
  breakStart: ["时间到啦，起来活动活动，我给你倒茶。", "休息时间到，给眼睛也放个小假吧。"],
  breakEnd: ["休息结束啦，随时准备好就可以继续。"],
  complete: ["完成一轮！主人今天超棒的。", "叮咚~ 又替主人收下一颗饱满的番茄！"],
  overtimeStart: ["预定时间到啦，已进入加时续跑。准备好了再结算哦。"],
  paused: ["先暂停一下，忙完手头的事我再等你回来。"],
  poke: ["欸？！主人快专心啦。", "呀，会痒的啦~ 我在认真帮你看时间呢！", "戳我也要先把这一轮做完哦。"],
};

const DEFAULT_MOCK_BREAK_GUIDE: BreakGuideSettings = {
  mode: "off",
  kind: "breathing",
};

const DEFAULT_MOCK_AUTO_PAUSE: AutoPauseSettings = {
  pauseOnLock: true,
  pauseOnIdle: true,
  idlePauseMinutes: 5,
};

const MAX_FOCUS_PROFILES = 16;
const AMBIENT_TRACK_IDS = ["rain", "fireplace", "wind", "cafe", "pink"] as const;

function emptyAmbientTracks(): FocusProfile["ambient"]["tracks"] {
  return { rain: 0, fireplace: 0, wind: 0, cafe: 0, pink: 0 };
}

function cloneProfileTracks(
  src?: Partial<Record<string, number>> | null,
): FocusProfile["ambient"]["tracks"] {
  const tracks = emptyAmbientTracks();
  for (const id of AMBIENT_TRACK_IDS) {
    const v = src?.[id];
    tracks[id] = typeof v === "number" && Number.isFinite(v) ? clamp(v, 0, 1) : 0;
  }
  return tracks;
}

export const DEFAULT_FOCUS_PROFILES: FocusProfile[] = [
  {
    id: "builtin-coding",
    name: "深度编码",
    timerMode: "countdown",
    focusMinutes: 50,
    shortBreakMinutes: 10,
    longBreakMinutes: 20,
    roundsBeforeLongBreak: 4,
    tag: "编码",
    ambient: {
      enabled: true,
      tracks: { rain: 0.65, fireplace: 0, wind: 0, cafe: 0, pink: 0 },
      tickingEnabled: false,
    },
    focusGuardEnabled: true,
  },
  {
    id: "builtin-reading",
    name: "静心阅读",
    timerMode: "countdown",
    focusMinutes: 25,
    shortBreakMinutes: 5,
    longBreakMinutes: 15,
    roundsBeforeLongBreak: 4,
    tag: "阅读",
    ambient: {
      enabled: true,
      tracks: { rain: 0, fireplace: 0.6, wind: 0, cafe: 0, pink: 0 },
      tickingEnabled: false,
    },
    focusGuardEnabled: false,
  },
  {
    id: "builtin-flow",
    name: "心流冲刺",
    timerMode: "stopwatch",
    focusMinutes: 25,
    shortBreakMinutes: 5,
    longBreakMinutes: 15,
    roundsBeforeLongBreak: 4,
    tag: "工作",
    ambient: {
      enabled: true,
      tracks: { rain: 0, fireplace: 0, wind: 0, cafe: 0.55, pink: 0 },
      tickingEnabled: false,
    },
    focusGuardEnabled: true,
  },
];

function normalizeMockProfile(input: FocusProfile): FocusProfile {
  const name = (input.name ?? "").trim().slice(0, 32);
  const id = (input.id ?? "").trim().slice(0, 48);
  const tag = (input.tag ?? "").trim().slice(0, 20);
  const clampMin = (v: number, defVal: number, maxVal: number) => {
    if (!Number.isFinite(v) || v <= 0) return defVal;
    return Math.min(Math.round(v), maxVal);
  };
  return {
    id,
    name,
    timerMode: input.timerMode === "stopwatch" ? "stopwatch" : "countdown",
    focusMinutes: clampMin(input.focusMinutes, 25, 180),
    shortBreakMinutes: clampMin(input.shortBreakMinutes, 5, 60),
    longBreakMinutes: clampMin(input.longBreakMinutes, 15, 90),
    roundsBeforeLongBreak: clampMin(input.roundsBeforeLongBreak, 4, 12),
    tag,
    ambient: {
      enabled: Boolean(input.ambient?.enabled),
      tracks: cloneProfileTracks(input.ambient?.tracks),
      tickingEnabled: Boolean(input.ambient?.tickingEnabled),
    },
    focusGuardEnabled: Boolean(input.focusGuardEnabled),
  };
}

const DEFAULT_MOCK_AUTO_HIDE: AutoHideSettings = {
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

class MockBackend {
  private themes = createMockThemes();
  private listeners = new Set<(payload: AppStatePayload) => void>();
  private tickListeners = new Set<(snapshot: TimerState) => void>();
  private tickHandle: number | null = null;
  private seq = 1;
  private pokeIdx = 0;
  private userHidden = false;
  private autoHidden = false;
  private autoHideSuppressed = false;
  private autoMute = false;
  private autoHideSimReason: "" | "fullscreen" | "process" = "";
  private breakGuideSnoozeHandle: number | null = null;
  private breakGuideReturnHash = "#/pet";

  private state: AppStatePayload;

  constructor() {
    const settings: Settings = {
      focusMinutes: 25,
      shortBreakMinutes: 5,
      longBreakMinutes: 15,
      roundsBeforeLongBreak: 4,
      autoStartBreak: false,
      autoStartFocus: false,
      soundEnabled: true,
      soundVolume: 0.7,
      soundFadeIn: false,
      soundFadeInSec: 2.0,
      activeTheme: "pink-maid",
      openAtLogin: false,
      hotkeyToggle: "Ctrl+Alt+P",
      hotkeyVisibility: "Ctrl+Alt+H",
      hotkeyClickThrough: "Ctrl+Alt+T",
      timerMode: "countdown",
      tags: ["工作", "学习", "编码", "阅读"],
      activeTag: "编码",
      activeNote: "",
      appearance: "system",
      ambient: {
        enabled: false,
        followFocus: true,
        master: 0.55,
        tickingEnabled: false,
        tickingVolume: 0.35,
        customTrackPath: "",
        customTrackName: "",
        customTrackVolume: 0.6,
        tracks: {
          rain: 0.65,
          fireplace: 0,
          wind: 0,
          cafe: 0,
          pink: 0,
        },
      },
      focusGuard: {
        enabled: false,
        soundAlert: false,
        graceSeconds: 10,
        cooldownSeconds: 90,
        processes: ["steam.exe", "weixin.exe", "wechat.exe", "qq.exe"],
        titleKeywords: ["哔哩哔哩", "bilibili", "抖音", "youtube"],
      },
      autoHide: {
        ...DEFAULT_MOCK_AUTO_HIDE,
        whitelistProcesses: [...DEFAULT_MOCK_AUTO_HIDE.whitelistProcesses],
      },
      dailyGoalMinutes: 100,
      wellnessReminders: true,
      overtimeEnabled: false,
      breakGuide: { ...DEFAULT_MOCK_BREAK_GUIDE },
      autoPause: { ...DEFAULT_MOCK_AUTO_PAUSE },
      wheelScaleMode: "ctrl",
      petOpacity: 1.0,
      language: "system",
      profiles: DEFAULT_FOCUS_PROFILES.map((p) => ({
        ...p,
        ambient: { ...p.ambient, tracks: { ...p.ambient.tracks } },
      })),
      activeProfileId: "",
      noteSync: { enabled: false, dir: "", filenameTemplate: "YYYY-MM-DD.md" },
      automation: { webhooks: [], localApi: { enabled: false, port: 38421 } },
      mediaSync: {
        enabled: false,
        playOnFocus: true,
        pauseOnBreak: true,
        pauseOnTimerStop: true,
        resumeAfterBreak: true,
      },
    };

    const weekly = createMockWeekly();
    const heatmap = createMockHeatmap(weekly);
    const today = weekly[weekly.length - 1];
    const mockRecords = createMockRecords();

    this.state = {
      timer: {
        state: "idle",
        phase: "focus",
        nextPhase: "focus",
        mode: settings.timerMode,
        activeTag: settings.activeTag,
        remainingSeconds: settings.focusMinutes * 60,
        totalSeconds: settings.focusMinutes * 60,
        elapsedSeconds: 0,
        completedFocusRounds: 2,
        roundsBeforeLongBreak: settings.roundsBeforeLongBreak,
        progress: 0,
        nearEnd: false,
        overtime: false,
        overtimeSeconds: 0,
      },
      settings,
      windowState: {
        x: 100,
        y: 100,
        hasPosition: true,
        scale: 1.0,
        locked: false,
        miniMode: false,
        clickThrough: false,
      },
      activeTheme: this.themes.manifests[settings.activeTheme],
      themes: this.themes.list,
      stats: {
        today: { ...today },
        week: weekly,
        heatmap,
        tags: computeMockTagStats(mockRecords),
        bond: {
          level: 2,
          title: "默契搭档",
          points: 145,
          currentLevelPts: 60,
          nextLevelPts: 240,
          totalFocusSec: 7200,
          totalRounds: 5,
          currentStreak: 4,
          longestStreak: 7,
          activeToday: true,
        },
        achievements: [
          { id: "first_focus", unlocked: true, unlockedAt: "2026-12-10", progress: 1, target: 1 },
          { id: "morning_reader", unlocked: false, progress: 2, target: 5 },
          { id: "night_owl", unlocked: true, unlockedAt: "2026-12-18", progress: 1, target: 1 },
          { id: "deep_flow", unlocked: false, progress: 25, target: 60 },
          { id: "streak_7", unlocked: true, unlockedAt: "2026-12-16", progress: 7, target: 7 },
          { id: "century_focus", unlocked: false, progress: 12, target: 100 },
        ],
        recent: mockRecords,
      },
      tasks: {
        activeTaskId: "task-1",
        tasks: [
          {
            id: "task-1",
            title: "写今日待办队列",
            estimatedPomodoros: 3,
            completedPomodoros: 1,
            tag: "编码",
            done: false,
            createdAt: new Date().toISOString(),
          },
          {
            id: "task-2",
            title: "读一章文档",
            estimatedPomodoros: 2,
            completedPomodoros: 0,
            tag: "阅读",
            done: false,
            createdAt: new Date().toISOString(),
          },
          {
            id: "task-3",
            title: "整理桌面",
            estimatedPomodoros: 1,
            completedPomodoros: 1,
            done: true,
            createdAt: new Date().toISOString(),
            completedAt: new Date().toISOString(),
          },
        ],
      },
      dialogue: {
        id: "init-1",
        trigger: "focusStart",
        text: "主人，随时可以开始今天的新一轮专注哦~",
        timestamp: Date.now(),
      },
      sound: null,
      themeVersion: 1,
      effectiveLanguage: resolveLocale("system"),
      guardSnoozed: false,
      petVisible: true,
      autoHideActive: false,
      autoMuteActive: false,
      autoHideReason: "",
      breakGuide: null,
    };
  }

  private normalizeBreakGuide(raw?: BreakGuideSettings | null): BreakGuideSettings {
    const mode: BreakGuideMode = raw?.mode === "card" || raw?.mode === "mask" ? raw.mode : "off";
    const kind: BreakGuideKind = raw?.kind === "eyeRest" ? "eyeRest" : "breathing";
    return { mode, kind };
  }

  private clearBreakGuideSnooze(): void {
    if (this.breakGuideSnoozeHandle !== null) {
      window.clearTimeout(this.breakGuideSnoozeHandle);
      this.breakGuideSnoozeHandle = null;
    }
  }

  private leaveBreakGuideRoute(): void {
    if (window.location.hash.startsWith("#/break-guide")) {
      window.location.hash = this.breakGuideReturnHash || "#/pet";
    }
  }

  private showMockBreakGuide(mode: BreakGuideMode, kind: BreakGuideKind, preview: boolean): void {
    this.clearBreakGuideSnooze();
    const resolvedMode: BreakGuideMode = mode === "mask" ? "mask" : "card";
    const resolvedKind: BreakGuideKind = kind === "eyeRest" ? "eyeRest" : "breathing";
    if (!window.location.hash.startsWith("#/break-guide")) {
      this.breakGuideReturnHash = window.location.hash || "#/pet";
      window.location.hash = "#/break-guide";
    }
    this.state.breakGuide = {
      active: true,
      sessionId: this.nextId("bg"),
      mode: resolvedMode,
      kind: resolvedKind,
      preview,
      snoozed: false,
    };
  }

  private dismissMockBreakGuide(clearSnooze: boolean, leaveRoute = true): void {
    if (clearSnooze) this.clearBreakGuideSnooze();
    const current = this.state.breakGuide;
    if (!current?.active && !current?.preview && (!current?.snoozed || !clearSnooze)) {
      return;
    }
    this.state.breakGuide = {
      active: false,
      sessionId: current?.sessionId,
      mode: current?.mode ?? "card",
      kind: current?.kind ?? "breathing",
      preview: false,
      snoozed: clearSnooze ? false : Boolean(current?.snoozed),
    };
    if (leaveRoute) this.leaveBreakGuideRoute();
  }

  private autoHideSettings(): AutoHideSettings {
    const ah = this.state.settings.autoHide;
    return {
      ...DEFAULT_MOCK_AUTO_HIDE,
      ...(ah ?? {}),
      whitelistProcesses: ah?.whitelistProcesses
        ? [...ah.whitelistProcesses]
        : [...DEFAULT_MOCK_AUTO_HIDE.whitelistProcesses],
    };
  }

  private applySimulatedAutoHide(): void {
    const ah = this.autoHideSettings();
    const effectiveTriggered =
      (ah.hidePet || ah.muteSound) &&
      (this.autoHideSimReason === "process" ||
        (this.autoHideSimReason === "fullscreen" && ah.detectFullscreen));
    if (!effectiveTriggered) {
      this.autoHidden = false;
      this.autoMute = false;
      this.autoHideSuppressed = false;
    } else {
      this.autoHidden = ah.hidePet;
      this.autoMute = ah.muteSound;
      if (!ah.hidePet) this.autoHideSuppressed = false;
    }
    this.syncVisibilityPayload();
  }

  private syncVisibilityPayload(): void {
    const ah = this.autoHideSettings();
    const effectiveTriggered =
      (ah.hidePet || ah.muteSound) &&
      (this.autoHideSimReason === "process" ||
        (this.autoHideSimReason === "fullscreen" && ah.detectFullscreen));
    this.state.petVisible = !this.userHidden && (!this.autoHidden || this.autoHideSuppressed);
    this.state.autoHideActive = this.autoHidden && !this.autoHideSuppressed;
    this.state.autoMuteActive = this.autoMute;
    this.state.autoHideReason = effectiveTriggered ? this.autoHideSimReason : "";
  }

  simulateAutoHide(reason: "" | "fullscreen" | "process"): void {
    this.autoHideSimReason = reason;
    this.applySimulatedAutoHide();
    this.emit();
  }

  toggleMockUserHidden(): void {
    const visible = !this.userHidden && (!this.autoHidden || this.autoHideSuppressed);
    if (visible) {
      this.userHidden = true;
      this.autoHideSuppressed = false;
    } else {
      this.userHidden = false;
      if (this.autoHidden) this.autoHideSuppressed = true;
    }
    this.syncVisibilityPayload();
    this.emit();
  }

  private modeForPhase(phase: Phase): TimerMode {
    return phase === "focus" && this.state.settings.timerMode === "stopwatch"
      ? "stopwatch"
      : "countdown";
  }

  private phaseSeconds(phase: Phase): number {
    const s = this.state.settings;
    if (phase === "shortBreak") return s.shortBreakMinutes * 60;
    if (phase === "longBreak") return s.longBreakMinutes * 60;
    return s.focusMinutes * 60;
  }

  private nextId(prefix: string): string {
    this.seq += 1;
    return `${prefix}-${this.seq}`;
  }

  private pickDialogue(trigger: string): string {
    const list = MOCK_DIALOGUES[trigger] ?? MOCK_DIALOGUES.poke;
    this.pokeIdx = (this.pokeIdx + 1) % list.length;
    return list[this.pokeIdx];
  }

  private cloneTasks(): TaskQueue {
    const q = this.state.tasks ?? { tasks: [] };
    return {
      activeTaskId: q.activeTaskId,
      tasks: q.tasks.map((t) => ({ ...t })),
    };
  }

  private ensureTasks(): TaskQueue {
    if (!this.state.tasks) {
      this.state.tasks = { tasks: [] };
    }
    if (!this.state.tasks.tasks) {
      this.state.tasks.tasks = [];
    }
    return this.state.tasks;
  }

  private activeTask(): TaskItem | undefined {
    const q = this.state.tasks;
    if (!q?.activeTaskId) return undefined;
    return q.tasks.find((t) => t.id === q.activeTaskId && !t.done);
  }

  private applyActiveTaskToRecord(rec: RecordItem, increment: boolean): void {
    const task = this.activeTask();
    if (!task) return;
    if (increment) {
      task.completedPomodoros += 1;
    }
    if (task.tag) {
      rec.tag = task.tag;
    }
    const note = rec.note ?? "";
    if (!note) {
      rec.note = task.title;
    } else if (note !== task.title) {
      rec.note = `${task.title} · ${note}`.replace(/\s+/g, " ").trim().slice(0, 120);
    }
  }

  private taskCompleteText(title: string): string {
    const loc = resolveLocale(this.state.settings.language, this.state.effectiveLanguage);
    switch (loc) {
      case "zh-CN":
      case "zh-TW":
        return `太棒啦！完成了「${title}」✨`;
      case "ja":
        return `すごい！「${title}」を完了しました ✨`;
      case "ko":
        return `대단해요! "${title}" 완료했어요 ✨`;
      default:
        return `Awesome! Completed "${title}" ✨`;
    }
  }

  private emit(dialogueTrigger?: string, soundName?: string, dialogueText?: string): void {
    const next: AppStatePayload = {
      ...this.state,
      timer: { ...this.state.timer },
      settings: { ...this.state.settings },
      windowState: { ...this.state.windowState },
      stats: {
        today: { ...this.state.stats.today },
        week: this.state.stats.week.map((w) => ({ ...w })),
        heatmap: this.state.stats.heatmap?.map((h) => ({ ...h })),
        tags: computeMockTagStats(this.state.stats.recent),
        bond: this.state.stats.bond ? { ...this.state.stats.bond } : undefined,
        achievements: this.state.stats.achievements?.map((item) => ({ ...item })),
        recent: [...this.state.stats.recent],
      },
      tasks: this.cloneTasks(),
      dialogue: dialogueTrigger
        ? {
            id: this.nextId("dlg"),
            trigger: dialogueTrigger,
            text: dialogueText ?? this.pickDialogue(dialogueTrigger),
            timestamp: Date.now(),
          }
        : undefined,
      sound: soundName
        ? {
            id: this.nextId("snd"),
            name: soundName,
            timestamp: Date.now(),
          }
        : undefined,
    };
    this.state = {
      ...next,
      dialogue: next.dialogue ?? null,
      sound: next.sound ?? null,
    };
    this.listeners.forEach((fn) => fn(next));
  }

  private emitTick(): void {
    const snap: TimerState = { ...this.state.timer };
    this.tickListeners.forEach((fn) => fn(snap));
  }

  private startLoop(): void {
    if (this.tickHandle !== null) return;
    this.tickHandle = window.setInterval(() => {
      const t = this.state.timer;
      if (t.state !== "focus" && t.state !== "shortBreak" && t.state !== "longBreak") {
        this.stopLoop();
        return;
      }
      if (t.mode === "stopwatch") {
        t.elapsedSeconds += 1;
        const cycle = Math.max(60, this.state.settings.focusMinutes * 60);
        t.progress = (t.elapsedSeconds % cycle) / cycle;
        t.nearEnd = false;
        this.emitTick();
        return;
      }

      if (t.overtime) {
        const cap = Math.max(0, 12 * 3600 - t.totalSeconds);
        t.overtimeSeconds = Math.min(cap, (t.overtimeSeconds ?? 0) + 1);
        t.elapsedSeconds = t.totalSeconds + t.overtimeSeconds;
        t.remainingSeconds = 0;
        t.progress = 1;
        t.nearEnd = false;
        this.emitTick();
        return;
      }

      t.remainingSeconds = Math.max(0, t.remainingSeconds - 1);
      t.elapsedSeconds += 1;
      t.progress = t.totalSeconds > 0 ? clamp(t.elapsedSeconds / t.totalSeconds, 0, 1) : 0;
      t.nearEnd = t.state === "focus" && t.remainingSeconds > 0 && t.remainingSeconds <= 60;

      if (t.state === "focus" && t.remainingSeconds === 60) {
        this.emit("focusEnd");
        return;
      }

      if (t.remainingSeconds <= 0) {
        if (t.state === "focus" && this.state.settings.overtimeEnabled) {
          t.overtime = true;
          t.overtimeSeconds = 0;
          t.remainingSeconds = 0;
          t.progress = 1;
          t.nearEnd = false;
          t.elapsedSeconds = t.totalSeconds;
          this.emit("overtimeStart", "overtime");
          return;
        }
        this.completeCurrentRound();
        return;
      }
      this.emitTick();
    }, 1000);
  }

  private stopLoop(): void {
    if (this.tickHandle !== null) {
      window.clearInterval(this.tickHandle);
      this.tickHandle = null;
    }
  }

  private completeCurrentRound(actualOverride?: number): void {
    this.stopLoop();
    const t = this.state.timer;
    const finishedPhase = t.phase;
    const finishedMode = t.mode;
    const actualSeconds = actualOverride ?? t.totalSeconds;
    const plannedSeconds = finishedMode === "stopwatch" ? 0 : t.totalSeconds;
    const now = new Date();
    const rec: RecordItem = {
      id: this.nextId("rec"),
      startedAt: new Date(now.getTime() - actualSeconds * 1000).toISOString(),
      endedAt: now.toISOString(),
      phase: finishedPhase,
      plannedSeconds,
      actualSeconds,
      completed: true,
      mode: finishedMode,
      tag: finishedPhase === "focus" ? this.state.settings.activeTag || undefined : undefined,
      note: finishedPhase === "focus" ? this.state.settings.activeNote || undefined : undefined,
    };
    if (finishedPhase === "focus") {
      this.applyActiveTaskToRecord(rec, true);
    }
    this.state.stats.recent.unshift(rec);

    let nextPhase: Phase = "focus";
    if (finishedPhase === "focus") {
      t.completedFocusRounds += 1;
      this.state.stats.today.completedRounds += 1;
      this.state.stats.today.focusSeconds += actualSeconds;
      const today = this.state.stats.week[this.state.stats.week.length - 1];
      if (today) {
        today.completedRounds += 1;
        today.focusSeconds += actualSeconds;
      }
      nextPhase =
        t.completedFocusRounds % Math.max(1, this.state.settings.roundsBeforeLongBreak) === 0
          ? "longBreak"
          : "shortBreak";
    }

    t.phase = nextPhase;
    t.nextPhase = nextPhase;
    t.mode = this.modeForPhase(nextPhase);
    t.state = "idle";
    t.totalSeconds = t.mode === "stopwatch" ? 0 : this.phaseSeconds(nextPhase);
    t.remainingSeconds = t.totalSeconds;
    t.elapsedSeconds = 0;
    t.progress = 0;
    t.nearEnd = false;
    t.overtime = false;
    t.overtimeSeconds = 0;

    if (!(this.state.breakGuide?.active && this.state.breakGuide.preview)) {
      this.dismissMockBreakGuide(true, finishedPhase !== "focus");
    }
    this.emit("complete", "complete");

    if (
      (finishedPhase === "focus" && this.state.settings.autoStartBreak) ||
      (finishedPhase !== "focus" && this.state.settings.autoStartFocus)
    ) {
      window.setTimeout(() => {
        void this.timerStart();
      }, 1500);
    }
  }

  subscribe(listener: (payload: AppStatePayload) => void): () => void {
    this.listeners.add(listener);
    return () => {
      this.listeners.delete(listener);
    };
  }

  subscribeTick(listener: (snapshot: TimerState) => void): () => void {
    this.tickListeners.add(listener);
    return () => {
      this.tickListeners.delete(listener);
    };
  }

  async getBootstrap(): Promise<AppStatePayload> {
    return { ...this.state, tasks: this.cloneTasks() };
  }

  async timerStart(): Promise<void> {
    const t = this.state.timer;
    const isFresh = t.state === "idle";
    const phase = t.state === "idle" ? t.nextPhase : t.phase;
    t.phase = phase;
    t.state = phase;
    if (isFresh) {
      t.mode = this.modeForPhase(phase);
      t.totalSeconds = t.mode === "stopwatch" ? 0 : this.phaseSeconds(phase);
      t.remainingSeconds = t.totalSeconds;
      t.elapsedSeconds = 0;
      t.progress = 0;
      t.nearEnd = false;
      t.overtime = false;
      t.overtimeSeconds = 0;
    }
    this.startLoop();
    if (isFresh && (phase === "shortBreak" || phase === "longBreak")) {
      const bg = this.normalizeBreakGuide(this.state.settings.breakGuide);
      if (bg.mode !== "off") {
        this.showMockBreakGuide(bg.mode, bg.kind, false);
      }
    } else if (isFresh && phase === "focus") {
      this.dismissMockBreakGuide(true);
    }
    this.emit(
      isFresh ? (phase === "focus" ? "focusStart" : "breakStart") : undefined,
      isFresh ? (phase === "focus" ? "start" : "break") : undefined,
    );
  }

  async timerPause(): Promise<void> {
    if (this.state.timer.state === "idle" || this.state.timer.state === "paused") return;
    this.stopLoop();
    this.state.timer.state = "paused";
    this.emit("paused");
  }

  async timerToggle(): Promise<void> {
    const s = this.state.timer.state;
    if (s === "focus" || s === "shortBreak" || s === "longBreak") {
      await this.timerPause();
    } else {
      await this.timerStart();
    }
  }

  async timerSkip(): Promise<void> {
    this.dismissMockBreakGuide(true);
    this.stopLoop();
    const t = this.state.timer;
    if (t.elapsedSeconds >= 60) {
      const now = new Date();
      const skipped: RecordItem = {
        id: this.nextId("rec"),
        startedAt: new Date(now.getTime() - t.elapsedSeconds * 1000).toISOString(),
        endedAt: now.toISOString(),
        phase: t.phase,
        plannedSeconds: t.mode === "stopwatch" ? 0 : t.totalSeconds,
        actualSeconds: t.elapsedSeconds,
        completed: false,
        mode: t.mode,
        tag: t.phase === "focus" ? this.state.settings.activeTag || undefined : undefined,
        note: t.phase === "focus" ? this.state.settings.activeNote || undefined : undefined,
      };
      if (t.phase === "focus") {
        this.applyActiveTaskToRecord(skipped, false);
      }
      this.state.stats.recent.unshift(skipped);
    }
    const nextPhase: Phase = t.phase === "focus" ? "shortBreak" : "focus";
    t.phase = nextPhase;
    t.nextPhase = nextPhase;
    t.mode = this.modeForPhase(nextPhase);
    t.state = "idle";
    t.totalSeconds = t.mode === "stopwatch" ? 0 : this.phaseSeconds(nextPhase);
    t.remainingSeconds = t.totalSeconds;
    t.elapsedSeconds = 0;
    t.progress = 0;
    t.nearEnd = false;
    t.overtime = false;
    t.overtimeSeconds = 0;
    this.emit();
  }

  async timerFinish(): Promise<void> {
    const t = this.state.timer;
    if (
      t.phase !== "focus" ||
      (t.state !== "focus" && t.state !== "paused") ||
      (t.mode !== "stopwatch" && !t.overtime)
    ) {
      return;
    }
    if (t.elapsedSeconds < 60 && !t.overtime) {
      await this.timerReset();
      return;
    }
    this.completeCurrentRound(t.elapsedSeconds);
  }

  async timerExtend(minutes = 5): Promise<void> {
    const t = this.state.timer;
    if (minutes <= 0) minutes = 5;
    if (
      t.mode !== "countdown" ||
      t.phase !== "focus" ||
      (t.state !== "focus" && t.state !== "paused")
    ) {
      return;
    }
    const maxSec = 12 * 3600;
    const delta = minutes * 60;
    if (t.overtime) {
      const elapsedSoFar = t.totalSeconds + (t.overtimeSeconds ?? 0);
      if (elapsedSoFar >= maxSec) return;
      const nextTotal = Math.min(maxSec, elapsedSoFar + delta);
      t.overtime = false;
      t.overtimeSeconds = 0;
      t.totalSeconds = nextTotal;
      t.elapsedSeconds = elapsedSoFar;
      t.remainingSeconds = nextTotal - elapsedSoFar;
      t.progress = nextTotal > 0 ? clamp(elapsedSoFar / nextTotal, 0, 1) : 0;
      t.nearEnd = t.remainingSeconds > 0 && t.remainingSeconds <= 60;
      this.emit();
      return;
    }
    if (t.totalSeconds >= maxSec) return;
    const add = Math.min(delta, maxSec - t.totalSeconds);
    t.totalSeconds += add;
    t.remainingSeconds += add;
    t.elapsedSeconds = t.totalSeconds - t.remainingSeconds;
    t.progress = t.totalSeconds > 0 ? clamp(t.elapsedSeconds / t.totalSeconds, 0, 1) : 0;
    t.nearEnd = t.state === "focus" && t.remainingSeconds > 0 && t.remainingSeconds <= 60;
    this.emit();
  }

  async timerReset(): Promise<void> {
    this.dismissMockBreakGuide(true);
    this.stopLoop();
    const t = this.state.timer;
    t.state = "idle";
    t.mode = this.modeForPhase(t.phase);
    t.totalSeconds = t.mode === "stopwatch" ? 0 : this.phaseSeconds(t.phase);
    t.remainingSeconds = t.totalSeconds;
    t.elapsedSeconds = 0;
    t.progress = 0;
    t.nearEnd = false;
    t.overtime = false;
    t.overtimeSeconds = 0;
    this.emit();
  }

  async updateSettings(patch: SettingsPatch): Promise<void> {
    const nextSettings = { ...this.state.settings, ...patch };
    if (patch.autoHide) {
      const prev = this.autoHideSettings();
      nextSettings.autoHide = {
        ...prev,
        ...patch.autoHide,
        whitelistProcesses: patch.autoHide.whitelistProcesses
          ? [...patch.autoHide.whitelistProcesses]
          : [...prev.whitelistProcesses],
      };
    }
    if (patch.breakGuide) {
      nextSettings.breakGuide = this.normalizeBreakGuide(patch.breakGuide);
    }
    if (patch.autoPause) {
      nextSettings.autoPause = {
        ...DEFAULT_MOCK_AUTO_PAUSE,
        ...(this.state.settings.autoPause ?? {}),
        ...patch.autoPause,
      };
    }
    this.state.settings = nextSettings;
    if (patch.breakGuide && nextSettings.breakGuide?.mode === "off") {
      this.dismissMockBreakGuide(true);
    } else if (patch.breakGuide && this.state.breakGuide?.active) {
      this.state.breakGuide = {
        ...this.state.breakGuide,
        mode: nextSettings.breakGuide?.mode === "mask" ? "mask" : "card",
        kind: nextSettings.breakGuide?.kind === "eyeRest" ? "eyeRest" : "breathing",
      };
    }
    if (patch.autoHide) {
      this.applySimulatedAutoHide();
    }
    if (patch.language !== undefined) {
      const nextLoc = resolveLocale(patch.language);
      this.state.effectiveLanguage = nextLoc;
      if (this.state.stats.bond) {
        this.state.stats.bond.title = formatBondTitle(nextLoc, this.state.stats.bond.level);
      }
    }
    if (patch.activeTheme && this.themes.manifests[patch.activeTheme]) {
      this.state.activeTheme = this.themes.manifests[patch.activeTheme];
      this.state.themeVersion += 1;
    }
    this.state.timer.roundsBeforeLongBreak = this.state.settings.roundsBeforeLongBreak;
    this.state.timer.activeTag = this.state.settings.activeTag;
    if (this.state.timer.state === "idle") {
      this.state.timer.mode = this.modeForPhase(this.state.timer.phase);
      const secs =
        this.state.timer.mode === "stopwatch" ? 0 : this.phaseSeconds(this.state.timer.phase);
      this.state.timer.totalSeconds = secs;
      this.state.timer.remainingSeconds = secs;
    }
    this.emit();
  }

  private syncIdleTimerFromSettings(): void {
    this.state.timer.roundsBeforeLongBreak = this.state.settings.roundsBeforeLongBreak;
    this.state.timer.activeTag = this.state.settings.activeTag;
    if (this.state.timer.state === "idle") {
      this.state.timer.mode = this.modeForPhase(this.state.timer.phase);
      const secs =
        this.state.timer.mode === "stopwatch" ? 0 : this.phaseSeconds(this.state.timer.phase);
      this.state.timer.totalSeconds = secs;
      this.state.timer.remainingSeconds = secs;
    }
  }

  async saveFocusProfile(input: FocusProfile): Promise<FocusProfile> {
    const name = (input.name ?? "").trim();
    if (!name) {
      throw new Error("profile name is required");
    }
    const profiles = [...(this.state.settings.profiles ?? [])];
    let id = (input.id ?? "").trim();
    if (!id) {
      id = `profile-${Date.now()}`;
      let n = 2;
      while (profiles.some((p) => p.id === id)) {
        id = `profile-${Date.now()}-${n}`;
        n += 1;
      }
    }
    const saved = normalizeMockProfile({ ...input, id, name });
    const idx = profiles.findIndex((p) => p.id === saved.id);
    if (idx >= 0) {
      profiles[idx] = saved;
    } else {
      if (profiles.length >= MAX_FOCUS_PROFILES) {
        throw new Error("maximum of 16 focus profiles");
      }
      profiles.push(saved);
    }
    this.state.settings = { ...this.state.settings, profiles };
    this.emit();
    return saved;
  }

  async deleteFocusProfile(id: string): Promise<void> {
    const target = (id ?? "").trim();
    const profiles = (this.state.settings.profiles ?? []).filter((p) => p.id !== target);
    const activeProfileId =
      this.state.settings.activeProfileId === target ? "" : this.state.settings.activeProfileId;
    this.state.settings = { ...this.state.settings, profiles, activeProfileId };
    this.emit();
  }

  async applyFocusProfile(id: string): Promise<void> {
    const target = (id ?? "").trim();
    const profiles = this.state.settings.profiles ?? [];
    const prof = profiles.find((p) => p.id === target);
    if (!prof) {
      throw new Error(`focus profile not found: ${id}`);
    }
    const prev = this.state.settings;
    const tags = [...(prev.tags ?? [])];
    const tag = (prof.tag ?? "").trim();
    if (tag && !tags.includes(tag) && tags.length < 16) {
      tags.push(tag);
    }
    const tracks = cloneProfileTracks(prof.ambient.tracks);
    let master = prev.ambient.master;
    if (prof.ambient.enabled && master <= 0.01) {
      master = 0.55;
    }
    this.state.settings = {
      ...prev,
      activeProfileId: prof.id,
      timerMode: prof.timerMode,
      focusMinutes: prof.focusMinutes,
      shortBreakMinutes: prof.shortBreakMinutes,
      longBreakMinutes: prof.longBreakMinutes,
      roundsBeforeLongBreak: prof.roundsBeforeLongBreak,
      tags,
      activeTag: tag,
      ambient: {
        ...prev.ambient,
        enabled: prof.ambient.enabled,
        tracks,
        tickingEnabled: Boolean(prof.ambient.tickingEnabled),
        master,
      },
      focusGuard: {
        ...prev.focusGuard,
        enabled: prof.focusGuardEnabled,
      },
    };
    this.syncIdleTimerFromSettings();
    this.emit();
  }

  async moveWindowBy(dx: number, dy: number): Promise<void> {
    this.state.windowState.x += Math.round(dx);
    this.state.windowState.y += Math.round(dy);
  }

  async setWindowPos(x: number, y: number): Promise<void> {
    this.state.windowState.x = Math.round(x);
    this.state.windowState.y = Math.round(y);
    this.state.windowState.hasPosition = true;
  }

  async setScale(scale: number): Promise<void> {
    this.state.windowState.scale = clamp(Number(scale.toFixed(2)), 0.6, 1.8);
    this.emit();
  }

  async setInputRegions(_rects: InputRect[]): Promise<void> {
    // No-op in browser preview.
  }

  async toggleLock(): Promise<void> {
    this.state.windowState.locked = !this.state.windowState.locked;
    this.emit();
  }

  async toggleMiniMode(): Promise<void> {
    this.state.windowState.miniMode = !this.state.windowState.miniMode;
    this.emit();
  }

  async toggleClickThrough(): Promise<void> {
    this.state.windowState.clickThrough = !this.state.windowState.clickThrough;
    this.emit();
  }

  async openSettings(): Promise<void> {
    window.location.hash = "#/settings";
  }

  async openThemesDir(): Promise<void> {
    console.info("[MockBridge] OpenThemesDir()");
  }

  async importThemeZip(): Promise<ImportThemeResult> {
    const loc = resolveLocale(this.state.settings.language, this.state.effectiveLanguage);
    return {
      ok: true,
      imported: ["pink-casual"],
      activeTheme: "pink-casual",
      message: translate(loc, "mock.importTheme"),
    };
  }

  async selectCustomAmbientAudio(): Promise<CustomAudioResult> {
    return { ok: false, canceled: true };
  }

  async exportCSV(): Promise<ExportCSVResult> {
    const loc = resolveLocale(this.state.settings.language, this.state.effectiveLanguage);
    return {
      ok: true,
      path: "maidoro-records-preview.csv",
      message: translate(loc, "mock.exportCsv", { count: this.state.stats.recent.length }),
    };
  }

  async getDailyMarkdown(): Promise<string> {
    return "## Maidoro\n\n- Preview mode (no local files are written)";
  }

  async syncDailyNote(): Promise<NoteSyncResult> {
    const noteSync = this.state.settings.noteSync;
    if (!noteSync?.dir) {
      const loc = resolveLocale(this.state.settings.language, this.state.effectiveLanguage);
      return { ok: false, message: translate(loc, "settings.noteSync.dirDesc") };
    }
    return { ok: true, path: `${noteSync.dir}\\preview.md`, message: noteSync.dir };
  }

  async selectNoteSyncDir(): Promise<DirPickResult> {
    return { ok: false, canceled: true };
  }

  async testWebhook(id: string): Promise<WebhookDeliveryResult> {
    return {
      at: new Date().toISOString(),
      targetId: id,
      targetName: id,
      eventType: "settings.changed",
      ok: true,
      status: 204,
    };
  }

  async getWebhookLogs(): Promise<WebhookDeliveryResult[]> {
    return [];
  }

  async getLocalAPIStatus(): Promise<LocalAPIStatus> {
    const local = this.state.settings.automation?.localApi;
    return {
      enabled: Boolean(local?.enabled),
      running: Boolean(local?.enabled),
      port: local?.port ?? 38421,
      token: local?.enabled ? "preview-token" : "",
    };
  }

  async regenerateLocalAPIToken(): Promise<string> {
    return "preview-token";
  }

  async getMediaState(): Promise<MediaState> {
    return { available: true, status: "stopped" };
  }

  async testMediaToggle(): Promise<void> {}

  async listPlugins(): Promise<PluginInfo[]> {
    return [];
  }

  async setPluginEnabled(_id: string, _enabled: boolean): Promise<void> {}

  async restartPlugin(_id: string): Promise<void> {}

  async readPluginLog(_id: string, _tailLines = 80): Promise<string> {
    return "";
  }

  async getPluginSettings(_id: string): Promise<Record<string, unknown>> {
    return {};
  }

  async setPluginSettings(_id: string, values: Record<string, unknown>): Promise<Record<string, unknown>> {
    return values;
  }

  async openPluginsDir(): Promise<void> {}

  async poke(): Promise<void> {
    this.emit("poke");
  }

  async snoozeFocusGuard(): Promise<void> {
    this.state.guardSnoozed = true;
    this.emit();
  }

  async dismissBreakGuide(): Promise<void> {
    this.dismissMockBreakGuide(true);
    this.emit();
  }

  async snoozeBreakGuide(seconds = 120): Promise<void> {
    const ms = Math.min(600, Math.max(10, seconds || 120)) * 1000;
    this.clearBreakGuideSnooze();
    const current = this.state.breakGuide;
    this.state.breakGuide = {
      active: false,
      sessionId: current?.sessionId,
      mode: current?.mode ?? "card",
      kind: current?.kind ?? "breathing",
      preview: false,
      snoozed: true,
    };
    this.leaveBreakGuideRoute();
    this.breakGuideSnoozeHandle = window.setTimeout(() => {
      this.breakGuideSnoozeHandle = null;
      const t = this.state.timer;
      const bg = this.normalizeBreakGuide(this.state.settings.breakGuide);
      const stillBreak = t.state === "shortBreak" || t.state === "longBreak";
      if (stillBreak && bg.mode !== "off") {
        this.showMockBreakGuide(bg.mode, bg.kind, false);
      } else if (this.state.breakGuide) {
        this.state.breakGuide = { ...this.state.breakGuide, snoozed: false };
      }
      this.emit();
    }, ms);
    this.emit();
  }

  async previewBreakGuide(): Promise<void> {
    const bg = this.normalizeBreakGuide(this.state.settings.breakGuide);
    this.showMockBreakGuide(bg.mode === "off" ? "card" : bg.mode, bg.kind, true);
    this.emit();
  }

  async setBreakGuideInputRegions(_rects: InputRect[]): Promise<void> {
    // No-op in browser preview.
  }

  async listOpenWindows(): Promise<OpenWindowInfo[]> {
    return [
      { processName: "chrome.exe", title: "哔哩哔哩 (゜-゜)つロ 干杯~-bilibili - Google Chrome" },
      { processName: "steam.exe", title: "Steam" },
      { processName: "weixin.exe", title: "微信" },
      { processName: "wemeetapp.exe", title: "腾讯会议" },
      { processName: "obs64.exe", title: "OBS Studio" },
      { processName: "code.exe", title: "maidoro - Visual Studio Code" },
    ];
  }

  async updateRecordNote(id: string, note: string): Promise<void> {
    const cleaned = note.replace(/\r?\n/g, " ").trim().slice(0, 120);
    const rec = this.state.stats.recent.find((r) => r.id === id);
    if (rec) {
      rec.note = cleaned || undefined;
      this.emit();
    }
  }

  private recomputeMockStats(): void {
    const recs = this.state.stats.recent;
    this.state.stats.tags = computeMockTagStats(recs);
    const now = new Date();
    const todayKey = `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, "0")}-${String(now.getDate()).padStart(2, "0")}`;
    let focusSec = 0;
    let rounds = 0;
    for (const r of recs) {
      if (r.phase !== "focus") continue;
      const d = new Date(r.endedAt || r.startedAt);
      if (Number.isNaN(d.getTime())) continue;
      const key = `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
      if (key === todayKey) {
        focusSec += r.actualSeconds;
        if (r.completed) rounds += 1;
      }
    }
    this.state.stats.today = {
      ...this.state.stats.today,
      date: todayKey,
      focusSeconds: focusSec,
      completedRounds: rounds,
    };
    if (this.state.stats.week.length > 0) {
      const last = this.state.stats.week[this.state.stats.week.length - 1];
      if (last.date === todayKey) {
        last.focusSeconds = focusSec;
        last.completedRounds = rounds;
      }
    }
  }

  async addManualRecord(input: ManualRecordInput): Promise<void> {
    const mins = Math.max(1, Math.min(240, Math.round(input.actualMinutes || 0)));
    const ended = input.endedAt ? new Date(input.endedAt) : new Date();
    const endedAt = Number.isNaN(ended.getTime()) ? new Date() : ended;
    const actualSeconds = mins * 60;
    const startedAt = new Date(endedAt.getTime() - actualSeconds * 1000);
    const mode: TimerMode = input.mode === "stopwatch" ? "stopwatch" : "countdown";
    const note = (input.note || "").replace(/\s+/g, " ").trim().slice(0, 120);
    this.state.stats.recent.push({
      id: `manual-${Date.now()}-${this.state.stats.recent.length + 1}`,
      startedAt: startedAt.toISOString(),
      endedAt: endedAt.toISOString(),
      phase: "focus",
      plannedSeconds: mode === "stopwatch" ? 0 : actualSeconds,
      actualSeconds,
      completed: true,
      mode,
      tag: (input.tag || "").trim() || undefined,
      note: note || undefined,
    });
    this.state.stats.recent.sort(
      (a, b) => new Date(b.endedAt).getTime() - new Date(a.endedAt).getTime(),
    );
    this.recomputeMockStats();
    this.emit();
  }

  async deleteRecord(id: string): Promise<void> {
    const idx = this.state.stats.recent.findIndex((r) => r.id === id);
    if (idx >= 0) {
      this.state.stats.recent.splice(idx, 1);
      this.recomputeMockStats();
      this.emit();
    }
  }

  async exportBackupJSON(): Promise<BackupResult> {
    const count = this.state.stats.recent.length;
    const loc = resolveLocale(this.state.settings.language, this.state.effectiveLanguage);
    return {
      ok: true,
      path: "maidoro-backup-preview.json",
      count,
      message: translate(loc, "mock.exportBackup", { count }),
    };
  }

  async importBackupJSON(mode: "merge" | "replace"): Promise<BackupResult> {
    const count = this.state.stats.recent.length;
    const loc = resolveLocale(this.state.settings.language, this.state.effectiveLanguage);
    return {
      ok: true,
      path: "maidoro-backup-preview.json",
      count,
      added: mode === "merge" ? 0 : count,
      message:
        mode === "replace"
          ? translate(loc, "mock.importBackupReplace", { count })
          : translate(loc, "mock.importBackupMerge", { count }),
    };
  }

  async getWeeklyReport(weekOffset: number): Promise<WeeklyReport> {
    const offset = Math.max(-52, Math.min(0, Math.round(weekOffset || 0)));
    const now = new Date();
    const today = new Date(now.getFullYear(), now.getMonth(), now.getDate());
    const weekdayIdx = (today.getDay() + 6) % 7; // Mon=0..Sun=6
    const thisMonday = new Date(today);
    thisMonday.setDate(today.getDate() - weekdayIdx);
    const targetMonday = new Date(thisMonday);
    targetMonday.setDate(thisMonday.getDate() + offset * 7);

    const fmtDate = (d: Date) =>
      `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;

    const patternThis = [75, 100, 50, 125, 75, 50, 0];
    const patternPrev = [50, 75, 75, 50, 100, 25, 0];
    const pattern = offset === 0 ? patternThis : patternPrev;

    const days: DailyStat[] = [];
    let totalFocusSec = 0;
    let completedRounds = 0;
    let activeDays = 0;
    let peakDayDate = "";
    let peakDayFocusSec = 0;

    for (let i = 0; i < 7; i++) {
      const d = new Date(targetMonday);
      d.setDate(targetMonday.getDate() + i);
      const isFuture = offset === 0 && i > weekdayIdx;
      const mins = isFuture ? 0 : pattern[i] ?? 0;
      const sec = mins * 60;
      const rounds = Math.floor(mins / 25);
      const dateStr = fmtDate(d);
      days.push({ date: dateStr, focusSeconds: sec, completedRounds: rounds });
      totalFocusSec += sec;
      completedRounds += rounds;
      if (sec >= 60) activeDays += 1;
      if (sec > peakDayFocusSec) {
        peakDayFocusSec = sec;
        peakDayDate = dateStr;
      }
    }

    const prevFocusSec = offset === 0 ? 375 * 60 : 325 * 60;
    const prevRounds = offset === 0 ? 15 : 13;
    const deltaFocusSec = totalFocusSec - prevFocusSec;
    const deltaRounds = completedRounds - prevRounds;
    const deltaFocusPct = prevFocusSec > 0 ? Math.trunc((deltaFocusSec * 100) / prevFocusSec) : 0;
    const elapsedDays = offset === 0 ? weekdayIdx + 1 : 7;

    const notes: WeeklyNoteItem[] =
      offset === 0
        ? this.state.stats.recent
            .filter((r) => r.phase === "focus" && Boolean(r.note))
            .map((r) => ({
              id: r.id,
              startedAt: r.startedAt,
              endedAt: r.endedAt,
              actualSeconds: r.actualSeconds,
              mode: r.mode,
              tag: r.tag,
              note: r.note || "",
            }))
        : [
            {
              id: "mock-prev-1",
              startedAt: new Date(targetMonday.getTime() + 10 * 3600_000).toISOString(),
              endedAt: new Date(targetMonday.getTime() + 10.5 * 3600_000).toISOString(),
              actualSeconds: 1800,
              mode: "countdown",
              tag: "编码",
              note: "完成温和防分心窗口感知与黑名单联调",
            },
            {
              id: "mock-prev-2",
              startedAt: new Date(targetMonday.getTime() + 3 * 86400_000 + 15 * 3600_000).toISOString(),
              endedAt: new Date(targetMonday.getTime() + 3 * 86400_000 + 15.8 * 3600_000).toISOString(),
              actualSeconds: 2700,
              mode: "stopwatch",
              tag: "阅读",
              note: "整理 MyGo 官方字体与深浅色主题同步笔记",
            },
          ];

    const tags: TagStat[] =
      offset === 0
        ? this.state.stats.tags ?? []
        : [
            { tag: "编码", focusSeconds: 225 * 60, completedRounds: 9 },
            { tag: "阅读", focusSeconds: 100 * 60, completedRounds: 4 },
            { tag: "工作", focusSeconds: 50 * 60, completedRounds: 2 },
          ];

    return {
      weekOffset: offset,
      startDate: days[0].date,
      endDate: days[6].date,
      totalFocusSec,
      completedRounds,
      activeDays,
      avgDailySec: Math.round(totalFocusSec / Math.max(1, elapsedDays)),
      prevFocusSec,
      prevRounds,
      deltaFocusSec,
      deltaRounds,
      deltaFocusPct,
      hasPrevData: true,
      peakDayDate,
      peakDayFocusSec,
      days,
      tags,
      notes,
    };
  }

  async getFocusRhythm(range?: FocusRhythmRange, tag?: string): Promise<FocusRhythm> {
    const rangeKey = normalizeMockRhythmRange(range);
    const tagFilter = tag === "__untagged__" ? "__untagged__" : (tag ?? "").trim();
    const history = createMockRhythmHistory(new Date());
    const recs = [...history, ...this.state.stats.recent];
    return buildMockFocusRhythm(recs, new Date(), rangeKey, tagFilter);
  }

  async addTask(input: TaskInput): Promise<void> {
    const title = input.title.replace(/\s+/g, " ").trim().slice(0, 80);
    if (!title) {
      throw new Error("task title is empty");
    }
    const q = this.ensureTasks();
    if (q.tasks.length >= 64) {
      throw new Error("task queue is full");
    }
    const est = Math.min(20, Math.max(1, Math.round(input.estimatedPomodoros) || 1));
    const tag = (input.tag ?? "").trim().slice(0, 20);
    let id = this.nextId("task");
    while (q.tasks.some((t) => t.id === id)) {
      id = this.nextId("task");
    }
    q.tasks = [
      ...q.tasks,
      {
        id,
        title,
        estimatedPomodoros: est,
        completedPomodoros: 0,
        tag: tag || undefined,
        done: false,
        createdAt: new Date().toISOString(),
      },
    ];
    this.emit();
  }

  async updateTask(id: string, patch: TaskPatch): Promise<void> {
    const q = this.ensureTasks();
    const idx = q.tasks.findIndex((t) => t.id === id);
    if (idx < 0) {
      this.emit();
      return;
    }
    const next = { ...q.tasks[idx] };
    if (patch.title !== undefined) {
      const title = patch.title.replace(/\s+/g, " ").trim().slice(0, 80);
      if (!title) {
        throw new Error("task title is empty");
      }
      next.title = title;
    }
    if (patch.estimatedPomodoros !== undefined) {
      next.estimatedPomodoros = Math.min(20, Math.max(1, Math.round(patch.estimatedPomodoros) || 1));
    }
    if (patch.tag !== undefined) {
      next.tag = patch.tag.trim().slice(0, 20) || undefined;
    }
    q.tasks = q.tasks.map((t, i) => (i === idx ? next : t));
    this.emit();
  }

  async toggleTaskDone(id: string): Promise<void> {
    const q = this.ensureTasks();
    const idx = q.tasks.findIndex((t) => t.id === id);
    if (idx < 0) {
      this.emit();
      return;
    }
    const next = { ...q.tasks[idx], done: !q.tasks[idx].done };
    if (next.done) {
      next.completedAt = new Date().toISOString();
      if (q.activeTaskId === next.id) {
        q.activeTaskId = undefined;
      }
    } else {
      next.completedAt = undefined;
    }
    q.tasks = q.tasks.map((t, i) => (i === idx ? next : t));
    if (next.done) {
      this.emit("taskComplete", undefined, this.taskCompleteText(next.title));
      return;
    }
    this.emit();
  }

  async deleteTask(id: string): Promise<void> {
    const q = this.ensureTasks();
    q.tasks = q.tasks.filter((t) => t.id !== id);
    if (q.activeTaskId === id) {
      q.activeTaskId = undefined;
    }
    this.emit();
  }

  async reorderTasks(ids: string[]): Promise<void> {
    const q = this.ensureTasks();
    const byId = new Map(q.tasks.map((t) => [t.id, t]));
    const seen = new Set<string>();
    const ordered: TaskItem[] = [];
    for (const id of ids) {
      const task = byId.get(id);
      if (!task || seen.has(id)) continue;
      seen.add(id);
      ordered.push(task);
    }
    for (const task of q.tasks) {
      if (!seen.has(task.id)) ordered.push(task);
    }
    q.tasks = ordered;
    this.emit();
  }

  async clearCompletedTasks(): Promise<void> {
    const q = this.ensureTasks();
    q.tasks = q.tasks.filter((t) => !t.done);
    this.emit();
  }

  async selectActiveTask(id: string): Promise<void> {
    const q = this.ensureTasks();
    if (!id) {
      q.activeTaskId = undefined;
      this.emit();
      return;
    }
    const found = q.tasks.find((t) => t.id === id && !t.done);
    if (found) {
      q.activeTaskId = found.id;
    }
    this.emit();
  }

  async resetPetPosition(): Promise<void> {
    this.state.windowState.x = 100;
    this.state.windowState.y = 100;
    this.state.windowState.hasPosition = true;
    this.userHidden = false;
    if (this.autoHidden) this.autoHideSuppressed = true;
    this.syncVisibilityPayload();
    this.emit();
  }

  async showContextMenu(x: number, y: number): Promise<void> {
    console.info("[MockBridge] ShowContextMenu", { x, y });
  }

  async quit(): Promise<void> {
    console.info("[MockBridge] Quit()");
  }
}

const mockBackend = new MockBackend();

/* -------------------------------------------------------------------------- */
/*  Public Bridge API                                                         */
/* -------------------------------------------------------------------------- */

export function GetBootstrap(): Promise<AppStatePayload> {
  return isMyGoRuntime() ? invoke<AppStatePayload>("GetBootstrap") : mockBackend.getBootstrap();
}

export function TimerStart(): Promise<void> {
  return isMyGoRuntime() ? invoke<void>("TimerStart") : mockBackend.timerStart();
}

export function TimerPause(): Promise<void> {
  return isMyGoRuntime() ? invoke<void>("TimerPause") : mockBackend.timerPause();
}

export function TimerToggle(): Promise<void> {
  return isMyGoRuntime() ? invoke<void>("TimerToggle") : mockBackend.timerToggle();
}

export function TimerSkip(): Promise<void> {
  return isMyGoRuntime() ? invoke<void>("TimerSkip") : mockBackend.timerSkip();
}

export function TimerFinish(): Promise<void> {
  return isMyGoRuntime() ? invoke<void>("TimerFinish") : mockBackend.timerFinish();
}

export function TimerExtend(minutes = 5): Promise<void> {
  return isMyGoRuntime() ? invoke<void>("TimerExtend", minutes) : mockBackend.timerExtend(minutes);
}

export function TimerReset(): Promise<void> {
  return isMyGoRuntime() ? invoke<void>("TimerReset") : mockBackend.timerReset();
}

export function UpdateSettings(patch: SettingsPatch): Promise<void> {
  return isMyGoRuntime() ? invoke<void>("UpdateSettings", patch) : mockBackend.updateSettings(patch);
}

export function SaveFocusProfile(input: FocusProfile): Promise<FocusProfile> {
  return isMyGoRuntime()
    ? invoke<FocusProfile>("SaveFocusProfile", input)
    : mockBackend.saveFocusProfile(input);
}

export function DeleteFocusProfile(id: string): Promise<void> {
  return isMyGoRuntime()
    ? invoke<void>("DeleteFocusProfile", id)
    : mockBackend.deleteFocusProfile(id);
}

export function ApplyFocusProfile(id: string): Promise<void> {
  return isMyGoRuntime()
    ? invoke<void>("ApplyFocusProfile", id)
    : mockBackend.applyFocusProfile(id);
}

export function MoveWindowBy(dx: number, dy: number): Promise<void> {
  return isMyGoRuntime() ? invoke<void>("MoveWindowBy", dx, dy) : mockBackend.moveWindowBy(dx, dy);
}

export function SetWindowPos(x: number, y: number): Promise<void> {
  return isMyGoRuntime() ? invoke<void>("SetWindowPos", x, y) : mockBackend.setWindowPos(x, y);
}

export function SetScale(scale: number): Promise<void> {
  return isMyGoRuntime() ? invoke<void>("SetScale", scale) : mockBackend.setScale(scale);
}

export function SetInputRegions(rects: InputRect[]): Promise<void> {
  return isMyGoRuntime() ? invoke<void>("SetInputRegions", rects) : mockBackend.setInputRegions(rects);
}

export function ToggleLock(): Promise<void> {
  return isMyGoRuntime() ? invoke<void>("ToggleLock") : mockBackend.toggleLock();
}

export function ToggleMiniMode(): Promise<void> {
  return isMyGoRuntime() ? invoke<void>("ToggleMiniMode") : mockBackend.toggleMiniMode();
}

export function ToggleClickThrough(): Promise<void> {
  return isMyGoRuntime() ? invoke<void>("ToggleClickThrough") : mockBackend.toggleClickThrough();
}

export function ResetPetPosition(): Promise<void> {
  return isMyGoRuntime() ? invoke<void>("ResetPetPosition") : mockBackend.resetPetPosition();
}

export function OpenSettings(): Promise<void> {
  return isMyGoRuntime() ? invoke<void>("OpenSettings") : mockBackend.openSettings();
}

export function OpenSettingsTarget(target: string): Promise<void> {
  const clean = target.trim();
  if (isMyGoRuntime()) {
    return clean ? invoke<void>("OpenSettingsTarget", clean) : invoke<void>("OpenSettings");
  }
  if (typeof window !== "undefined") {
    window.location.hash = clean ? `#/settings?target=${encodeURIComponent(clean)}` : "#/settings";
  }
  return Promise.resolve();
}

export function OpenNoteFlyout(anchor: InputRect): Promise<void> {
  return isMyGoRuntime() ? invoke<void>("OpenNoteFlyout", anchor) : Promise.resolve();
}

export function CloseNoteFlyout(): Promise<void> {
  return isMyGoRuntime() ? invoke<void>("CloseNoteFlyout") : Promise.resolve();
}

export function OpenTaskFlyout(anchor: InputRect): Promise<void> {
  return isMyGoRuntime() ? invoke<void>("OpenTaskFlyout", anchor) : Promise.resolve();
}

export function CloseTaskFlyout(): Promise<void> {
  return isMyGoRuntime() ? invoke<void>("CloseTaskFlyout") : Promise.resolve();
}

export function AddTask(input: TaskInput): Promise<void> {
  return isMyGoRuntime() ? invoke<void>("AddTask", input) : mockBackend.addTask(input);
}

export function UpdateTask(id: string, patch: TaskPatch): Promise<void> {
  return isMyGoRuntime() ? invoke<void>("UpdateTask", id, patch) : mockBackend.updateTask(id, patch);
}

export function ToggleTaskDone(id: string): Promise<void> {
  return isMyGoRuntime() ? invoke<void>("ToggleTaskDone", id) : mockBackend.toggleTaskDone(id);
}

export function DeleteTask(id: string): Promise<void> {
  return isMyGoRuntime() ? invoke<void>("DeleteTask", id) : mockBackend.deleteTask(id);
}

export function ReorderTasks(ids: string[]): Promise<void> {
  return isMyGoRuntime() ? invoke<void>("ReorderTasks", ids) : mockBackend.reorderTasks(ids);
}

export function ClearCompletedTasks(): Promise<void> {
  return isMyGoRuntime() ? invoke<void>("ClearCompletedTasks") : mockBackend.clearCompletedTasks();
}

export function SelectActiveTask(id: string): Promise<void> {
  return isMyGoRuntime() ? invoke<void>("SelectActiveTask", id) : mockBackend.selectActiveTask(id);
}

export function SettingsMinimize(): Promise<void> {
  return isMyGoRuntime() ? invoke<void>("SettingsMinimize") : Promise.resolve();
}

export function SettingsToggleMaximize(): Promise<void> {
  return isMyGoRuntime() ? invoke<void>("SettingsToggleMaximize") : Promise.resolve();
}

export function SettingsClose(): Promise<void> {
  return isMyGoRuntime() ? invoke<void>("SettingsClose") : Promise.resolve();
}

export function OpenThemesDir(): Promise<void> {
  return isMyGoRuntime() ? invoke<void>("OpenThemesDir") : mockBackend.openThemesDir();
}

export function ImportThemeZip(): Promise<ImportThemeResult> {
  return isMyGoRuntime() ? invoke<ImportThemeResult>("ImportThemeZip") : mockBackend.importThemeZip();
}

export function SelectCustomAmbientAudio(): Promise<CustomAudioResult> {
  return isMyGoRuntime()
    ? invoke<CustomAudioResult>("SelectCustomAmbientAudio")
    : mockBackend.selectCustomAmbientAudio();
}

export function ExportCSV(): Promise<ExportCSVResult> {
  return isMyGoRuntime() ? invoke<ExportCSVResult>("ExportCSV") : mockBackend.exportCSV();
}

export function GetDailyMarkdown(): Promise<string> {
  return isMyGoRuntime() ? invoke<string>("GetDailyMarkdown") : mockBackend.getDailyMarkdown();
}

export function SyncDailyNote(): Promise<NoteSyncResult> {
  return isMyGoRuntime() ? invoke<NoteSyncResult>("SyncDailyNote") : mockBackend.syncDailyNote();
}

export function SelectNoteSyncDir(): Promise<DirPickResult> {
  return isMyGoRuntime() ? invoke<DirPickResult>("SelectNoteSyncDir") : mockBackend.selectNoteSyncDir();
}

export function TestWebhook(id: string): Promise<WebhookDeliveryResult> {
  return isMyGoRuntime() ? invoke<WebhookDeliveryResult>("TestWebhook", id) : mockBackend.testWebhook(id);
}

export function GetWebhookLogs(): Promise<WebhookDeliveryResult[]> {
  return isMyGoRuntime() ? invoke<WebhookDeliveryResult[]>("GetWebhookLogs") : mockBackend.getWebhookLogs();
}

export function GetLocalAPIStatus(): Promise<LocalAPIStatus> {
  return isMyGoRuntime() ? invoke<LocalAPIStatus>("GetLocalAPIStatus") : mockBackend.getLocalAPIStatus();
}

export function RegenerateLocalAPIToken(): Promise<string> {
  return isMyGoRuntime() ? invoke<string>("RegenerateLocalAPIToken") : mockBackend.regenerateLocalAPIToken();
}

export function GetMediaState(): Promise<MediaState> {
  return isMyGoRuntime() ? invoke<MediaState>("GetMediaState") : mockBackend.getMediaState();
}

export function TestMediaToggle(): Promise<void> {
  return isMyGoRuntime() ? invoke<void>("TestMediaToggle") : mockBackend.testMediaToggle();
}

export function ListPlugins(): Promise<PluginInfo[]> {
  return isMyGoRuntime() ? invoke<PluginInfo[]>("ListPlugins") : mockBackend.listPlugins();
}

export function SetPluginEnabled(id: string, enabled: boolean): Promise<void> {
  return isMyGoRuntime() ? invoke<void>("SetPluginEnabled", id, enabled) : mockBackend.setPluginEnabled(id, enabled);
}

export function RestartPlugin(id: string): Promise<void> {
  return isMyGoRuntime() ? invoke<void>("RestartPlugin", id) : mockBackend.restartPlugin(id);
}

export function ReadPluginLog(id: string, tailLines = 80): Promise<string> {
  return isMyGoRuntime() ? invoke<string>("ReadPluginLog", id, tailLines) : mockBackend.readPluginLog(id, tailLines);
}

export function GetPluginSettings(id: string): Promise<Record<string, unknown>> {
  return isMyGoRuntime() ? invoke<Record<string, unknown>>("GetPluginSettings", id) : mockBackend.getPluginSettings(id);
}

export function SetPluginSettings(id: string, values: Record<string, unknown>): Promise<Record<string, unknown>> {
  return isMyGoRuntime()
    ? invoke<Record<string, unknown>>("SetPluginSettings", id, values)
    : mockBackend.setPluginSettings(id, values);
}

export function OpenPluginsDir(): Promise<void> {
  return isMyGoRuntime() ? invoke<void>("OpenPluginsDir") : mockBackend.openPluginsDir();
}

export function Poke(): Promise<void> {
  return isMyGoRuntime() ? invoke<void>("Poke") : mockBackend.poke();
}

export function SnoozeFocusGuard(): Promise<void> {
  return isMyGoRuntime() ? invoke<void>("SnoozeFocusGuard") : mockBackend.snoozeFocusGuard();
}

export function DismissBreakGuide(): Promise<void> {
  return isMyGoRuntime() ? invoke<void>("DismissBreakGuide") : mockBackend.dismissBreakGuide();
}

export function SnoozeBreakGuide(seconds = 120): Promise<void> {
  return isMyGoRuntime()
    ? invoke<void>("SnoozeBreakGuide", seconds)
    : mockBackend.snoozeBreakGuide(seconds);
}

export function PreviewBreakGuide(): Promise<void> {
  return isMyGoRuntime() ? invoke<void>("PreviewBreakGuide") : mockBackend.previewBreakGuide();
}

export function SetBreakGuideInputRegions(rects: InputRect[]): Promise<void> {
  return isMyGoRuntime()
    ? invoke<void>("SetBreakGuideInputRegions", rects)
    : mockBackend.setBreakGuideInputRegions(rects);
}

export function ListOpenWindows(): Promise<OpenWindowInfo[]> {
  return isMyGoRuntime() ? invoke<OpenWindowInfo[]>("ListOpenWindows") : mockBackend.listOpenWindows();
}

export function SimulateAutoHide(reason: "" | "fullscreen" | "process"): void {
  if (isMyGoRuntime()) return;
  mockBackend.simulateAutoHide(reason);
}

export function ToggleMockUserHidden(): void {
  if (isMyGoRuntime()) return;
  mockBackend.toggleMockUserHidden();
}

export function UpdateRecordNote(id: string, note: string): Promise<void> {
  return isMyGoRuntime() ? invoke<void>("UpdateRecordNote", id, note) : mockBackend.updateRecordNote(id, note);
}

export function AddManualRecord(input: ManualRecordInput): Promise<void> {
  return isMyGoRuntime() ? invoke<void>("AddManualRecord", input) : mockBackend.addManualRecord(input);
}

export function DeleteRecord(id: string): Promise<void> {
  return isMyGoRuntime() ? invoke<void>("DeleteRecord", id) : mockBackend.deleteRecord(id);
}

export function ExportBackupJSON(): Promise<BackupResult> {
  return isMyGoRuntime() ? invoke<BackupResult>("ExportBackupJSON") : mockBackend.exportBackupJSON();
}

export function ImportBackupJSON(mode: "merge" | "replace"): Promise<BackupResult> {
  return isMyGoRuntime() ? invoke<BackupResult>("ImportBackupJSON", mode) : mockBackend.importBackupJSON(mode);
}

export function GetWeeklyReport(weekOffset = 0): Promise<WeeklyReport> {
  return isMyGoRuntime() ? invoke<WeeklyReport>("GetWeeklyReport", weekOffset) : mockBackend.getWeeklyReport(weekOffset);
}

export function GetFocusRhythm(range: FocusRhythmRange = "30d", tag = ""): Promise<FocusRhythm> {
  return isMyGoRuntime()
    ? invoke<FocusRhythm>("GetFocusRhythm", range, tag)
    : mockBackend.getFocusRhythm(range, tag);
}

export function ShowContextMenu(x: number, y: number): Promise<void> {
  return isMyGoRuntime() ? invoke<void>("ShowContextMenu", x, y) : mockBackend.showContextMenu(x, y);
}

export function Quit(): Promise<void> {
  return isMyGoRuntime() ? invoke<void>("Quit") : mockBackend.quit();
}

/* -------------------------------------------------------------------------- */
/*  Motion Debug Passthrough (MyGo RPC/Events + Browser BroadcastChannel)     */
/* -------------------------------------------------------------------------- */

const MOTION_DEBUG_CHANNEL_NAME = "maidoro-motion-debug";

type MotionChannelEnvelope =
  | { kind: "command"; payload: MotionDebugCommandPayload }
  | { kind: "report"; payload: MotionDebugReportPayload };

const localMotionCommandListeners = new Set<(cmd: MotionDebugCommandPayload) => void>();
const localMotionReportListeners = new Set<(report: MotionDebugReportPayload) => void>();
let motionBroadcastChannel: BroadcastChannel | null = null;

function ensureMotionBroadcastChannel(): BroadcastChannel | null {
  if (typeof window === "undefined" || typeof BroadcastChannel === "undefined") {
    return null;
  }
  if (!motionBroadcastChannel) {
    try {
      motionBroadcastChannel = new BroadcastChannel(MOTION_DEBUG_CHANNEL_NAME);
      motionBroadcastChannel.onmessage = (ev: MessageEvent<MotionChannelEnvelope>) => {
        const msg = ev.data;
        if (!msg || typeof msg !== "object") return;
        if (msg.kind === "command") {
          localMotionCommandListeners.forEach((fn) => fn(msg.payload));
        } else if (msg.kind === "report") {
          localMotionReportListeners.forEach((fn) => fn(msg.payload));
        }
      };
    } catch {
      return null;
    }
  }
  return motionBroadcastChannel;
}

export function MotionDebugCommand(cmd: MotionDebugCommandPayload): Promise<void> {
  if (isMyGoRuntime()) {
    return invoke<void>("MotionDebugCommand", cmd);
  }
  const ch = ensureMotionBroadcastChannel();
  try {
    ch?.postMessage({ kind: "command", payload: cmd } satisfies MotionChannelEnvelope);
  } catch {
    // ignore BroadcastChannel failures
  }
  queueMicrotask(() => {
    localMotionCommandListeners.forEach((fn) => fn(cmd));
  });
  return Promise.resolve();
}

export function MotionDebugReport(report: MotionDebugReportPayload): Promise<void> {
  if (isMyGoRuntime()) {
    return invoke<void>("MotionDebugReport", report);
  }
  const ch = ensureMotionBroadcastChannel();
  try {
    ch?.postMessage({ kind: "report", payload: report } satisfies MotionChannelEnvelope);
  } catch {
    // ignore BroadcastChannel failures
  }
  queueMicrotask(() => {
    localMotionReportListeners.forEach((fn) => fn(report));
  });
  return Promise.resolve();
}

export function onMotionCommand(
  listener: (cmd: MotionDebugCommandPayload) => void,
): () => void {
  if (isMyGoRuntime() && window.mygo) {
    return window.mygo.on<MotionDebugCommandPayload>(MOTION_COMMAND_EVENT, listener);
  }
  ensureMotionBroadcastChannel();
  localMotionCommandListeners.add(listener);
  return () => {
    localMotionCommandListeners.delete(listener);
  };
}

export function onMotionReport(
  listener: (report: MotionDebugReportPayload) => void,
): () => void {
  if (isMyGoRuntime() && window.mygo) {
    return window.mygo.on<MotionDebugReportPayload>(MOTION_REPORT_EVENT, listener);
  }
  ensureMotionBroadcastChannel();
  localMotionReportListeners.add(listener);
  return () => {
    localMotionReportListeners.delete(listener);
  };
}

export function onStateUpdate(listener: (payload: AppStatePayload) => void): () => void {
  if (isMyGoRuntime() && window.mygo) {
    return window.mygo.on<AppStatePayload>(STATE_UPDATE_EVENT, listener);
  }
  return mockBackend.subscribe(listener);
}

export function onTimerTick(listener: (snapshot: TimerState) => void): () => void {
  if (isMyGoRuntime() && window.mygo) {
    return window.mygo.on<TimerState>(TIMER_TICK_EVENT, listener);
  }
  return mockBackend.subscribeTick(listener);
}

export function onSettingsNavigate(listener: (target: string) => void): () => void {
  if (isMyGoRuntime() && window.mygo) {
    return window.mygo.on<string>(SETTINGS_NAVIGATE_EVENT, listener);
  }
  return () => {};
}

export const bridge = {
  GetBootstrap,
  TimerStart,
  TimerPause,
  TimerToggle,
  TimerSkip,
  TimerFinish,
  TimerExtend,
  TimerReset,
  UpdateSettings,
  SaveFocusProfile,
  DeleteFocusProfile,
  ApplyFocusProfile,
  MoveWindowBy,
  SetWindowPos,
  SetScale,
  SetInputRegions,
  ToggleLock,
  ToggleMiniMode,
  ToggleClickThrough,
  ResetPetPosition,
  OpenSettings,
  OpenNoteFlyout,
  CloseNoteFlyout,
  OpenTaskFlyout,
  CloseTaskFlyout,
  AddTask,
  UpdateTask,
  ToggleTaskDone,
  DeleteTask,
  ReorderTasks,
  ClearCompletedTasks,
  SelectActiveTask,
  SettingsMinimize,
  SettingsToggleMaximize,
  SettingsClose,
  OpenThemesDir,
  ImportThemeZip,
  SelectCustomAmbientAudio,
  ExportCSV,
  GetDailyMarkdown,
  SyncDailyNote,
  SelectNoteSyncDir,
  Poke,
  SnoozeFocusGuard,
  DismissBreakGuide,
  SnoozeBreakGuide,
  PreviewBreakGuide,
  SetBreakGuideInputRegions,
  ListOpenWindows,
  SimulateAutoHide,
  ToggleMockUserHidden,
  UpdateRecordNote,
  AddManualRecord,
  DeleteRecord,
  ExportBackupJSON,
  ImportBackupJSON,
  GetWeeklyReport,
  GetFocusRhythm,
  ShowContextMenu,
  Quit,
  MotionDebugCommand,
  MotionDebugReport,
  onMotionCommand,
  onMotionReport,
  onStateUpdate,
  onTimerTick,
  isMyGoRuntime,
};

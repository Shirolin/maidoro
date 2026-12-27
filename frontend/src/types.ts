export type Phase = "focus" | "shortBreak" | "longBreak";

export type TimerMode = "countdown" | "stopwatch";

export type AppearanceMode = "system" | "light" | "dark";

export type LanguageMode = "system" | "en" | "zh-CN" | "zh-TW" | "ja" | "ko";

export type WheelScaleMode = "direct" | "ctrl" | "off";

export type AmbientTrackId = "rain" | "fireplace" | "wind" | "cafe" | "pink";

export interface AmbientSettings {
  enabled: boolean;
  followFocus: boolean;
  master: number;
  tracks: Record<AmbientTrackId, number>;
  tickingEnabled?: boolean;
  tickingVolume?: number;
  customTrackPath?: string;
  customTrackName?: string;
  customTrackVolume?: number;
}

export interface FocusProfileAmbient {
  enabled: boolean;
  tracks: Record<AmbientTrackId, number>;
  tickingEnabled?: boolean;
}

export interface FocusProfile {
  id: string;
  name: string;
  timerMode: TimerMode;
  focusMinutes: number;
  shortBreakMinutes: number;
  longBreakMinutes: number;
  roundsBeforeLongBreak: number;
  tag?: string;
  ambient: FocusProfileAmbient;
  focusGuardEnabled: boolean;
}

export interface FocusGuardSettings {
  enabled: boolean;
  soundAlert: boolean;
  graceSeconds: number;
  cooldownSeconds: number;
  processes: string[];
  titleKeywords: string[];
}

export interface AutoHideSettings {
  hidePet: boolean;
  muteSound: boolean;
  detectFullscreen: boolean;
  whitelistProcesses: string[];
}

export type BreakGuideMode = "off" | "card" | "mask";

export type BreakGuideKind = "breathing" | "eyeRest";

export interface BreakGuideSettings {
  mode: BreakGuideMode;
  kind: BreakGuideKind;
}

export interface AutoPauseSettings {
  pauseOnLock: boolean;
  pauseOnIdle: boolean;
  idlePauseMinutes: number;
}

export interface BreakGuideState {
  active: boolean;
  sessionId?: string;
  mode: BreakGuideMode;
  kind: BreakGuideKind;
  preview?: boolean;
  snoozed?: boolean;
}

export interface OpenWindowInfo {
  processName: string;
  title: string;
}

export type TimerStatus = "idle" | "focus" | "shortBreak" | "longBreak" | "paused";

export type PetVisualState =
  | "idle"
  | "focus"
  | "focus-end"
  | "break"
  | "long-break"
  | "paused"
  | "celebrate"
  | "drag"
  | "poke"
  | "mini";

export interface TimerState {
  state: TimerStatus;
  phase: Phase;
  nextPhase: Phase;
  mode: TimerMode;
  activeTag?: string;
  remainingSeconds: number;
  totalSeconds: number;
  elapsedSeconds: number;
  completedFocusRounds: number;
  roundsBeforeLongBreak: number;
  progress?: number;
  nearEnd?: boolean;
  overtime?: boolean;
  overtimeSeconds?: number;
}

export interface Settings {
  focusMinutes: number;
  shortBreakMinutes: number;
  longBreakMinutes: number;
  roundsBeforeLongBreak: number;
  autoStartBreak: boolean;
  autoStartFocus: boolean;
  soundEnabled: boolean;
  soundVolume: number;
  activeTheme: string;
  openAtLogin: boolean;
  hotkeyToggle: string;
  hotkeyVisibility: string;
  hotkeyClickThrough: string;
  timerMode: TimerMode;
  tags: string[];
  activeTag: string;
  activeNote?: string;
  appearance: AppearanceMode;
  ambient: AmbientSettings;
  focusGuard: FocusGuardSettings;
  autoHide?: AutoHideSettings;
  dailyGoalMinutes: number;
  wellnessReminders: boolean;
  overtimeEnabled?: boolean;
  breakGuide?: BreakGuideSettings;
  autoPause?: AutoPauseSettings;
  wheelScaleMode?: WheelScaleMode;
  petOpacity?: number;
  language?: LanguageMode;
  soundFadeIn?: boolean;
  soundFadeInSec?: number;
  profiles?: FocusProfile[];
  activeProfileId?: string;
  noteSync?: NoteSyncSettings;
  automation?: AutomationSettings;
  mediaSync?: MediaSyncSettings;
}

export interface MediaSyncSettings {
  enabled: boolean;
  playOnFocus: boolean;
  pauseOnBreak: boolean;
  pauseOnTimerStop: boolean;
  resumeAfterBreak: boolean;
}

export interface MediaState {
  available: boolean;
  appId?: string;
  status: "unknown" | "playing" | "paused" | "stopped";
}

export interface PluginSettingField {
  key: string;
  label: string;
  type: "string" | "secret" | "boolean" | "number";
  description?: string;
  placeholder?: string;
  default?: string | number | boolean;
}

export interface PluginManifest {
  schemaVersion: number;
  id: string;
  name: string;
  version: string;
  description?: string;
  command: string;
  args?: string[];
  events?: string[];
  permissions?: string[];
  settingsSchema?: PluginSettingField[];
}

export interface PluginInfo {
  manifest: PluginManifest;
  enabled: boolean;
  status: string;
  lastError?: string;
  pid?: number;
  startedAt?: string;
}

export interface WebhookTarget {
  id: string;
  name: string;
  url: string;
  enabled: boolean;
  events?: string[];
  secret?: string;
}

export interface LocalAPISettings {
  enabled: boolean;
  port: number;
}

export interface AutomationSettings {
  webhooks: WebhookTarget[];
  localApi: LocalAPISettings;
}

export interface WebhookDeliveryResult {
  at: string;
  targetId: string;
  targetName: string;
  eventType: string;
  status?: number;
  ok: boolean;
  error?: string;
}

export interface LocalAPIStatus {
  enabled: boolean;
  running: boolean;
  port: number;
  token?: string;
  error?: string;
}

export interface NoteSyncSettings {
  enabled: boolean;
  dir?: string;
  filenameTemplate: string;
}

export interface NoteSyncResult {
  ok: boolean;
  path?: string;
  message?: string;
}

export interface DirPickResult {
  ok: boolean;
  canceled?: boolean;
  path?: string;
  message?: string;
}

export type SettingsPatch = Partial<Settings>;

export interface WindowState {
  x: number;
  y: number;
  hasPosition: boolean;
  scale: number;
  locked: boolean;
  miniMode: boolean;
  clickThrough: boolean;
}

export type VfxBadge =
  | "none"
  | "sparkle"
  | "sweat"
  | "tea"
  | "zzz"
  | "music"
  | "pause"
  | "exclaim"
  | "bell"
  | "hourglass"
  | "game"
  | "book";

export interface ThemeColors {
  primary: string;
  primaryLight?: string;
  secondary: string;
  accent: string;
  bubble?: string;
  bubbleBg?: string;
  bubbleBorder: string;
  text?: string;
  bubbleText?: string;
}

export interface ThemeAnchor {
  x: number;
  y: number;
}

export interface ThemeCanvas {
  width?: number;
  height?: number;
  anchor?: string; // e.g. "50% 92%"
  miniSize?: number;
}

export type MotionMode = "native" | "procedural";

export interface ThemeVariant {
  image: string;
  durationMs?: number;
  weight?: number;
  minBondLevel?: number;
  festival?: string;
}

export interface ThemeStateTransitions {
  enter?: string;
  exit?: string;
  enterMs?: number;
  exitMs?: number;
}

export interface ThemeStateConfig {
  image: string;
  static?: string;
  floatAmp: number;
  floatSpeed: number;
  tiltDeg: number;
  breathe: number;
  badge?: VfxBadge | string;
  filter?: string;
  motionMode?: MotionMode;
  loop?: boolean;
  variantIntervalSec?: number[];
  variants?: ThemeVariant[];
  transitions?: ThemeStateTransitions;
}

export interface ThemeManifest {
  id: string;
  name: string;
  author: string;
  version?: string;
  description?: string;
  vfxEnabled?: boolean;
  colors: ThemeColors;
  defaultScale: number;
  anchor: ThemeAnchor;
  canvas?: ThemeCanvas;
  states: Record<PetVisualState, ThemeStateConfig>;
}

export interface ThemeSummary {
  id: string;
  name: string;
  author: string;
  description?: string;
  preview?: string;
  primaryColor?: string;
  source?: string;
}

export interface DailyStat {
  date: string; // YYYY-MM-DD
  label?: string;
  completedRounds: number;
  focusSeconds: number;
  totalRecords?: number;
}

export interface RecordItem {
  id: string;
  startedAt: string; // ISO-8601
  endedAt: string; // ISO-8601
  phase: Phase;
  plannedSeconds: number;
  actualSeconds: number;
  completed: boolean;
  mode?: TimerMode;
  tag?: string;
  note?: string;
}

export interface TagStat {
  tag: string;
  completedRounds: number;
  focusSeconds: number;
}

export interface BondSummary {
  level: number;
  title: string;
  points: number;
  currentLevelPts: number;
  nextLevelPts: number;
  totalFocusSec: number;
  totalRounds: number;
  currentStreak: number;
  longestStreak: number;
  activeToday: boolean;
}

export interface WeeklyNoteItem {
  id: string;
  startedAt: string;
  endedAt: string;
  actualSeconds: number;
  mode?: TimerMode;
  tag?: string;
  note: string;
}

export interface WeeklyReport {
  weekOffset: number;
  startDate: string;
  endDate: string;
  totalFocusSec: number;
  completedRounds: number;
  activeDays: number;
  avgDailySec: number;
  prevFocusSec: number;
  prevRounds: number;
  deltaFocusSec: number;
  deltaRounds: number;
  deltaFocusPct: number;
  hasPrevData: boolean;
  peakDayDate?: string;
  peakDayFocusSec: number;
  days: DailyStat[];
  tags: TagStat[];
  notes: WeeklyNoteItem[];
}

export type FocusRhythmRange = "30d" | "90d" | "all";

export interface HourBucket {
  hour: number;
  focusSeconds: number;
  sessions: number;
  completedRounds: number;
}

export interface TimeSlotBucket {
  key: string;
  startHour: number;
  endHour: number;
  focusSeconds: number;
  sessions: number;
  completedRounds: number;
  sharePct: number;
}

export interface WeekdayBucket {
  weekday: number;
  focusSeconds: number;
  avgFocusSeconds: number;
  activeDays: number;
  totalDays: number;
  sessions: number;
  completedRounds: number;
}

export interface FocusRhythm {
  range: FocusRhythmRange | string;
  tag: string;
  totalFocusSec: number;
  totalSessions: number;
  completedRounds: number;
  activeDays: number;
  peakHour: number;
  peakHourFocusSec: number;
  peakSlot: string;
  peakSlotFocusSec: number;
  peakSlotSharePct: number;
  peakWeekday: number;
  peakWeekdayFocusSec: number;
  hours: HourBucket[];
  timeSlots: TimeSlotBucket[];
  weekdays: WeekdayBucket[];
  tags: TagStat[];
}

export interface Achievement {
  id: string;
  unlocked: boolean;
  unlockedAt?: string;
  progress: number;
  target: number;
}

export interface StatsSummary {
  today: DailyStat;
  week: DailyStat[];
  heatmap?: DailyStat[];
  tags?: TagStat[];
  bond?: BondSummary;
  recent: RecordItem[];
  achievements?: Achievement[];
}

export interface DialogueEvent {
  id: string;
  trigger: string;
  text: string;
  timestamp?: number;
}

export interface SoundEvent {
  id: string;
  name: "start" | "break" | "complete" | string;
  timestamp?: number;
}

export interface InputRect {
  x: number;
  y: number;
  width: number;
  height: number;
}

export interface ExportCSVResult {
  ok: boolean;
  path?: string;
  message?: string;
  canceled?: boolean;
}

export interface ManualRecordInput {
  endedAt: string; // "YYYY-MM-DDTHH:mm" or ISO-8601
  actualMinutes: number; // 1..240
  mode?: TimerMode;
  tag?: string;
  note?: string;
}

export interface BackupResult {
  ok: boolean;
  path?: string;
  count?: number;
  added?: number;
  message?: string;
  canceled?: boolean;
}

export interface ImportThemeResult {
  ok: boolean;
  imported?: string[];
  activeTheme?: string;
  message?: string;
  canceled?: boolean;
}

export interface CustomAudioResult {
  ok: boolean;
  path?: string;
  name?: string;
  message?: string;
  canceled?: boolean;
}

export interface TaskItem {
  id: string;
  title: string;
  estimatedPomodoros: number;
  completedPomodoros: number;
  tag?: string;
  done: boolean;
  createdAt: string;
  completedAt?: string;
}

export interface TaskQueue {
  activeTaskId?: string;
  tasks: TaskItem[];
}

export interface TaskInput {
  title: string;
  estimatedPomodoros: number;
  tag?: string;
}

export interface TaskPatch {
  title?: string;
  estimatedPomodoros?: number;
  tag?: string;
}

export interface AppStatePayload {
  timer: TimerState;
  settings: Settings;
  windowState: WindowState;
  activeTheme: ThemeManifest;
  themes: ThemeSummary[];
  stats: StatsSummary;
  dialogue?: DialogueEvent | null;
  sound?: SoundEvent | null;
  themeVersion: number;
  effectiveDark?: boolean;
  effectiveLanguage?: string;
  guardSnoozed?: boolean;
  petVisible?: boolean;
  autoHideActive?: boolean;
  autoMuteActive?: boolean;
  autoHideReason?: "" | "fullscreen" | "process";
  tasks?: TaskQueue;
  breakGuide?: BreakGuideState | null;
  customAudioMissing?: boolean;
  platform?: string;
  mediaBaseUrl?: string;
}

export interface MyGoRuntime {
  call<T = unknown>(method: string, ...args: unknown[]): Promise<T>;
  on<T = unknown>(event: string, listener: (payload: T) => void): () => void;
  once?<T = unknown>(event: string, listener: (payload: T) => void): () => void;
}

declare global {
  interface Window {
    mygo?: MyGoRuntime;
  }
}

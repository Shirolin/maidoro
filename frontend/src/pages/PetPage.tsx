import React, { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import {
  ApplyFocusProfile,
  MotionDebugReport,
  MoveWindowBy,
  OpenNoteFlyout,
  OpenSettingsTarget,
  OpenTaskFlyout,
  Poke,
  SetInputRegions,
  SetScale,
  ShowContextMenu,
  SnoozeFocusGuard,
  TimerExtend,
  TimerFinish,
  TimerReset,
  TimerSkip,
  TimerToggle,
  UpdateSettings,
  isMyGoRuntime,
  onMotionCommand,
} from "../bridge";
import { OctopusMark } from "../components/OctopusMark";
import { popoverTriggerAriaProps, toggleButtonAriaProps } from "../components/AriaWidgets";
import { PetMediaCrossfade, type MediaDebugOptions } from "../components/PetMediaCrossfade";
import { PetVfxLayer, type VfxBurstEvent, type VfxBurstKind } from "../components/PetVfxLayer";
import type { AppearanceMode, AppStatePayload, InputRect, PetVisualState, ThemeVariant, VfxBadge } from "../types";
import { useI18n } from "../i18n";
import { selectPetDisplayTimeText, selectTimerProgress, useTimerSelector } from "../stores/timerStore";
import { clamp } from "../utils/format";
import { DEFAULT_AMBIENT_SETTINGS, ambientMixer } from "../utils/ambient";
import { playThemeSound } from "../utils/sound";
import type { MotionScenarioId, RuntimeProbeHandle } from "../utils/transitionAudit";
import {
  buildAssetUrl,
  isVfxEnabled,
  isVideoMedia,
  filterEligibleVariants,
  pickWeightedVariant,
  resolveAnchorOrigin,
  resolveStateBadge,
  resolveStateConfig,
  resolveStateFilter,
  resolveStateMedia,
  resolveStateTransitions,
  resolveThemeColors,
  resolveVariantIntervalMs,
} from "../utils/theme";
import { usePetTransition } from "../utils/usePetTransition";
import { usePrefersReducedMotion } from "../utils/usePrefersReducedMotion";
import "../styles/pet.css";

interface PetPageProps {
  state: AppStatePayload;
}

const BASE_SPRITE_SIZE = 164;
const DRAG_THRESHOLD_PX = 5;
const POKE_DURATION_MS = 1200;
const NATIVE_VIDEO_FALLBACK_TIMEOUT_MS = 8000;
const RAPID_POKE_WINDOW_MS = 3000;
const CELEBRATE_DURATION_MS = 4500;
const BUBBLE_DURATION_MS = 5000;
const BUBBLE_FADE_MS = 320;

type ActionAnimClass =
  | ""
  | "pet-action-swap"
  | "pet-action-fallback-squash"
  | "pet-action-shake"
  | "pet-action-pause-pop"
  | "pet-action-land"
  | "pet-action-poke"
  | "pet-action-poke-rapid"
  | "pet-action-celebrate";

function OctopusProgressBadge({
  ringColor,
  size = 30,
}: {
  ringColor: string;
  size?: number;
}) {
  const progress = useTimerSelector(selectTimerProgress);
  const r = 12.5;
  const circumference = 2 * Math.PI * r;
  const clamped = clamp(progress, 0, 1);
  const dashOffset = circumference * (1 - clamped);

  return (
    <svg width={size} height={size} viewBox="0 0 30 30" aria-hidden="true">
      <circle cx="15" cy="15" r={r} fill="none" stroke="rgba(242, 123, 155, 0.18)" strokeWidth="2.4" />
      <circle
        cx="15"
        cy="15"
        r={r}
        fill="none"
        stroke={ringColor}
        strokeWidth="2.4"
        strokeLinecap="round"
        strokeDasharray={circumference}
        strokeDashoffset={dashOffset}
        transform="rotate(-90 15 15)"
        style={{ transition: "stroke-dashoffset 280ms ease, stroke 200ms ease" }}
      />
      <OctopusMark
        x={6.6}
        y={6.8}
        width={16.8}
        height={16.8}
        style={{ color: ringColor, transition: "color 200ms ease" }}
      />
    </svg>
  );
}

function PetMiniProgressRing({ ringColor }: { ringColor: string }) {
  const progress = useTimerSelector(selectTimerProgress);
  const circumference = 2 * Math.PI * 17;
  return (
    <svg className="pet-mini-ring" width="38" height="38" viewBox="0 0 38 38" aria-hidden="true">
      <circle cx="19" cy="19" r="17" fill="none" stroke="rgba(242, 123, 155, 0.18)" strokeWidth="2.2" />
      <circle
        cx="19"
        cy="19"
        r="17"
        fill="none"
        stroke={ringColor}
        strokeWidth="2.2"
        strokeLinecap="round"
        strokeDasharray={circumference}
        strokeDashoffset={circumference * (1 - progress)}
        transform="rotate(-90 19 19)"
      />
    </svg>
  );
}

function PetTimerReadout({ className }: { className: string }) {
  const displayTimeText = useTimerSelector(selectPetDisplayTimeText);
  return <span className={className}>{displayTimeText}</span>;
}

function PlayIcon() {
  return (
    <svg width="12" height="12" viewBox="0 0 16 16" fill="currentColor" aria-hidden="true">
      <path d="M4.2 2.8a.9.9 0 0 1 1.35-.78l8.1 4.9a.9.9 0 0 1 0 1.56l-8.1 4.9A.9.9 0 0 1 4.2 12.6V2.8z" />
    </svg>
  );
}

function PauseIcon() {
  return (
    <svg width="12" height="12" viewBox="0 0 16 16" fill="currentColor" aria-hidden="true">
      <rect x="3.5" y="2.8" width="3.2" height="10.4" rx="1.2" />
      <rect x="9.3" y="2.8" width="3.2" height="10.4" rx="1.2" />
    </svg>
  );
}

function MotionToggleIcon({ paused }: { paused: boolean }) {
  return (
    <svg
      width="12"
      height="12"
      viewBox="0 0 16 16"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.5"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <circle cx="8" cy="8" r="5.5" />
      {paused ? (
        <path d="M6.8 5.6L10.6 8l-3.8 2.4V5.6z" fill="currentColor" stroke="none" />
      ) : (
        <>
          <line x1="6.4" y1="5.6" x2="6.4" y2="10.4" />
          <line x1="9.6" y1="5.6" x2="9.6" y2="10.4" />
        </>
      )}
    </svg>
  );
}

function SkipIcon() {
  return (
    <svg width="12" height="12" viewBox="0 0 16 16" fill="currentColor" aria-hidden="true">
      <path d="M2.8 3.2a.8.8 0 0 1 1.22-.68l5.8 3.8a.8.8 0 0 1 0 1.36l-5.8 3.8A.8.8 0 0 1 2.8 10.8V3.2z" />
      <rect x="11.2" y="2.8" width="2" height="8.4" rx="1" />
    </svg>
  );
}

function ResetIcon() {
  return (
    <svg width="12" height="12" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <path d="M3.2 7.8a4.9 4.9 0 1 1 1.3 3.6" />
      <path d="M3.2 4.2v3.6h3.6" />
    </svg>
  );
}

function LockIcon() {
  return (
    <svg width="10" height="10" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <rect x="3.5" y="7.5" width="9" height="6.5" rx="1.8" />
      <path d="M5.5 7.5V5.4a2.5 2.5 0 0 1 5 0v2.1" />
    </svg>
  );
}

function CheckIcon() {
  return (
    <svg width="12" height="12" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="2.1" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <path d="M3.2 8.4l3.1 3.1 6.5-6.8" />
    </svg>
  );
}

function TagIcon() {
  return (
    <svg width="12" height="12" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <path d="M2.5 8.2V3.5a1 1 0 0 1 1-1h4.7l5.3 5.3a1 1 0 0 1 0 1.4l-4.3 4.3a1 1 0 0 1-1.4 0L2.5 8.2z" />
      <circle cx="5.6" cy="5.6" r="0.9" fill="currentColor" stroke="none" />
    </svg>
  );
}

function TaskListIcon() {
  return (
    <svg width="12" height="12" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <path d="M3.2 4.2h9.6" />
      <path d="M3.2 8h9.6" />
      <path d="M3.2 11.8h6.2" />
    </svg>
  );
}

function AmbientIcon() {
  return (
    <svg width="12" height="12" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <path d="M3 9.5V8a5 5 0 0 1 10 0v1.5" />
      <rect x="2.2" y="9" width="2.6" height="4.2" rx="1.2" />
      <rect x="11.2" y="9" width="2.6" height="4.2" rx="1.2" />
    </svg>
  );
}

export const PetPage: React.FC<PetPageProps> = ({ state }) => {
  const { t, phaseLabel } = useI18n();
  const tRef = useRef(t);
  tRef.current = t;
  const { timer, settings, windowState, activeTheme, dialogue, sound, themeVersion, tasks, stats } = state;

  const viewportRef = useRef<HTMLDivElement | null>(null);
  const stageRef = useRef<HTMLDivElement | null>(null);
  const spriteWrapRef = useRef<HTMLDivElement | null>(null);
  const actionWrapRef = useRef<HTMLDivElement | null>(null);
  const mediaStackRef = useRef<HTMLDivElement | null>(null);
  const shadowRef = useRef<HTMLDivElement | null>(null);
  const capsuleRef = useRef<HTMLDivElement | null>(null);

  // Live rehearsal session driven by Settings -> Motion Debug panel (zero overhead when null)
  const [rehearsal, setRehearsal] = useState<{
    runId: string;
    scenario: MotionScenarioId;
    state: PetVisualState;
    dissolve: "staggered" | "linear";
    blendMs: number;
  } | null>(null);
  const rehearsalActiveRef = useRef<{
    runId: string;
    scenario: MotionScenarioId;
    timers: number[];
    probe: RuntimeProbeHandle | null;
  } | null>(null);
  const miniModeRef = useRef(windowState.miniMode);
  miniModeRef.current = windowState.miniMode;
  const visualStateRef = useRef<PetVisualState>("idle");

  const [hovered, setHovered] = useState(false);
  const [hoverBarFocused, setHoverBarFocused] = useState(false);
  const [capsuleHovered, setCapsuleHovered] = useState(false);
  const [capsuleFocused, setCapsuleFocused] = useState(false);
  const [tooltipHovered, setTooltipHovered] = useState(false);
  const [tooltipDismissed, setTooltipDismissed] = useState(false);
  const tooltipLeaveTimerRef = useRef<number | null>(null);
  const [tagPickerOpen, setTagPickerOpen] = useState(false);
  const tagPopoverRef = useRef<HTMLDivElement | null>(null);
  const tagPopoverReturnFocusRef = useRef<HTMLElement | null>(null);
  const prefersReducedMotion = usePrefersReducedMotion();
  const [motionPaused, setMotionPaused] = useState(false);
  const isMotionReduced = prefersReducedMotion || motionPaused;
  const [isDragging, setIsDragging] = useState(false);
  const [isPoked, setIsPoked] = useState(false);
  const [pokePlaybackSeq, setPokePlaybackSeq] = useState(0);
  const [isCelebrating, setIsCelebrating] = useState(false);
  const [activeVariant, setActiveVariant] = useState<ThemeVariant | null>(null);

  // Layer 4 burst event + action keyframe state
  const burstSeqRef = useRef(0);
  const [burstEvent, setBurstEvent] = useState<VfxBurstEvent | null>(null);
  const [actionAnim, setActionAnim] = useState<{ id: number; cls: ActionAnimClass }>({
    id: 0,
    cls: "",
  });
  const actionClearTimerRef = useRef<number | null>(null);

  // Dialogue bubble state
  const [bubbleText, setBubbleText] = useState<string | null>(null);
  const [bubbleTrigger, setBubbleTrigger] = useState<string | null>(null);
  const [bubbleFading, setBubbleFading] = useState(false);
  const [isDistracted, setIsDistracted] = useState(false);
  const lastDialogueIdRef = useRef<string | null>(null);
  const bubbleTimerRef = useRef<number | null>(null);
  const bubbleFadeTimerRef = useRef<number | null>(null);
  const distractedTimerRef = useRef<number | null>(null);

  // Sound dedupe & celebrate dedupe
  const lastSoundIdRef = useRef<string | null>(null);
  const lastCustomAudioWarnPathRef = useRef("");

  // Timers & rapid-poke tracking
  const pokeTimerRef = useRef<number | null>(null);
  const pokeTimestampsRef = useRef<number[]>([]);
  const celebrateTimerRef = useRef<number | null>(null);
  const [scaleHud, setScaleHud] = useState<string | null>(null);
  const scaleHudTimerRef = useRef<number | null>(null);

  // Physical drag pendulum state (read inside rAF loop without re-rendering)
  const dragTiltCurrentRef = useRef(0);
  const dragTiltTargetRef = useRef(0);

  // Track window visibility so idle rAF & video decoding pause when hidden
  const [documentHidden, setDocumentHidden] = useState<boolean>(() => document.hidden);
  const miniVideoRef = useRef<HTMLVideoElement | null>(null);
  useEffect(() => {
    const onVisibilityChange = () => setDocumentHidden(document.hidden);
    document.addEventListener("visibilitychange", onVisibilityChange);
    return () => document.removeEventListener("visibilitychange", onVisibilityChange);
  }, []);
  const isPetHidden = state.petVisible === false || documentHidden;

  // Drag tracking
  const dragRef = useRef<{
    pointerId: number;
    startX: number;
    startY: number;
    lastX: number;
    lastY: number;
    moved: boolean;
    pendingDx: number;
    pendingDy: number;
    rafId: number | null;
  } | null>(null);

  const colors = useMemo(() => resolveThemeColors(activeTheme), [activeTheme]);
  const vfxEnabled = useMemo(() => isVfxEnabled(activeTheme), [activeTheme]);
  const anchorOrigin = useMemo(() => resolveAnchorOrigin(activeTheme), [activeTheme]);
  const scale = clamp(windowState.scale || activeTheme.defaultScale || 1, 0.6, 1.8);
  const isRunning =
    timer.state === "focus" || timer.state === "shortBreak" || timer.state === "longBreak";
  const isStopwatch = timer.mode === "stopwatch";
  const isOvertime = Boolean(timer.overtime);
  const canFinish =
    (isStopwatch || isOvertime) &&
    timer.phase === "focus" &&
    (timer.state === "focus" || timer.state === "paused");
  const canExtendFocus =
    !isStopwatch && timer.phase === "focus" && (timer.state === "focus" || timer.state === "paused");
  const showCapsuleExtend = canExtendFocus && (Boolean(timer.nearEnd) || isOvertime);
  const activeTag = timer.activeTag ?? settings.activeTag ?? "";
  const activeNote = (settings.activeNote ?? "").trim();
  const petOpacity = clamp(settings.petOpacity ?? 1, 0.6, 1);
  const effectiveOpacity = windowState.clickThrough
    ? Math.min(Number((petOpacity * 0.65).toFixed(2)), 0.55)
    : petOpacity;
  const showNoteTooltip =
    (capsuleHovered || capsuleFocused || tooltipHovered) &&
    !tooltipDismissed &&
    Boolean(activeNote) &&
    !tagPickerOpen &&
    !scaleHud &&
    !windowState.clickThrough;
  const hoverBarVisible = (hovered || hoverBarFocused) && !isDragging;

  const clearTooltipLeaveTimer = useCallback(() => {
    if (tooltipLeaveTimerRef.current !== null) {
      window.clearTimeout(tooltipLeaveTimerRef.current);
      tooltipLeaveTimerRef.current = null;
    }
  }, []);

  const handleCapsulePointerEnter = useCallback(() => {
    clearTooltipLeaveTimer();
    setTooltipDismissed(false);
    setCapsuleHovered(true);
  }, [clearTooltipLeaveTimer]);

  const handleCapsulePointerLeave = useCallback(() => {
    clearTooltipLeaveTimer();
    tooltipLeaveTimerRef.current = window.setTimeout(() => {
      tooltipLeaveTimerRef.current = null;
      setCapsuleHovered(false);
    }, 120);
  }, [clearTooltipLeaveTimer]);

  const handleTooltipPointerEnter = useCallback(() => {
    clearTooltipLeaveTimer();
    setTooltipHovered(true);
  }, [clearTooltipLeaveTimer]);

  const handleTooltipPointerLeave = useCallback(() => {
    clearTooltipLeaveTimer();
    tooltipLeaveTimerRef.current = window.setTimeout(() => {
      tooltipLeaveTimerRef.current = null;
      setTooltipHovered(false);
    }, 120);
  }, [clearTooltipLeaveTimer]);

  const handleCapsuleFocus = useCallback(() => {
    setTooltipDismissed(false);
    setCapsuleFocused(true);
  }, []);

  const handleCapsuleBlur = useCallback(() => {
    setCapsuleFocused(false);
  }, []);

  useEffect(() => {
    if (!capsuleHovered && !capsuleFocused && !tooltipHovered) {
      setTooltipDismissed(false);
    }
  }, [capsuleHovered, capsuleFocused, tooltipHovered]);

  useEffect(() => {
    return () => clearTooltipLeaveTimer();
  }, [clearTooltipLeaveTimer]);

  useEffect(() => {
    if (!showNoteTooltip) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        e.preventDefault();
        setTooltipDismissed(true);
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [showNoteTooltip]);

  const toggleTagPicker = useCallback((triggerEl: HTMLElement | null) => {
    setTagPickerOpen((prev) => {
      if (!prev) {
        tagPopoverReturnFocusRef.current = triggerEl;
      }
      return !prev;
    });
  }, []);

  const closeTagPicker = useCallback((restoreFocus = false) => {
    setTagPickerOpen(false);
    if (restoreFocus) {
      window.requestAnimationFrame(() => {
        tagPopoverReturnFocusRef.current?.focus();
      });
    }
  }, []);

  useEffect(() => {
    if (!tagPickerOpen) return;
    const rafId = window.requestAnimationFrame(() => {
      const firstFocusable =
        tagPopoverRef.current?.querySelector<HTMLElement>("button:not(:disabled)") ??
        tagPopoverRef.current;
      firstFocusable?.focus();
    });
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        e.preventDefault();
        e.stopPropagation();
        closeTagPicker(true);
      }
    };
    window.addEventListener("keydown", onKeyDown, true);
    return () => {
      window.cancelAnimationFrame(rafId);
      window.removeEventListener("keydown", onKeyDown, true);
    };
  }, [tagPickerOpen, closeTagPicker]);
  const capsuleTitle = activeNote
    ? t("pet.capsuleTitleWithNote", { note: activeNote })
    : t("pet.capsuleTitle");
  const availableTags = settings.tags ?? [];
  const ambient = settings.ambient ?? DEFAULT_AMBIENT_SETTINGS;
  const shouldPlayAmbient = ambient.enabled && (!ambient.followFocus || timer.state === "focus");

  useEffect(() => {
    ambientMixer.sync(ambient, shouldPlayAmbient, {
      isFocusing: timer.state === "focus",
      muted: Boolean(state.autoMuteActive),
    });
  }, [ambient, shouldPlayAmbient, timer.state, state.autoMuteActive]);

  useEffect(() => {
    return () => {
      ambientMixer.stop();
      if (scaleHudTimerRef.current !== null) {
        window.clearTimeout(scaleHudTimerRef.current);
      }
    };
  }, []);

  const handleToggleAmbient = useCallback(() => {
    const cur = settings.ambient ?? DEFAULT_AMBIENT_SETTINGS;
    const nextEnabled = !cur.enabled;
    const hasCustom =
      Boolean((cur.customTrackPath ?? "").trim()) && (cur.customTrackVolume ?? 0) > 0.005;
    const hasAnyTrack = Object.values(cur.tracks ?? {}).some((v) => v > 0.005) || hasCustom;
    const nextTracks =
      nextEnabled && !hasAnyTrack
        ? { ...DEFAULT_AMBIENT_SETTINGS.tracks, rain: 0.65 }
        : { ...DEFAULT_AMBIENT_SETTINGS.tracks, ...(cur.tracks ?? {}) };
    const nextMaster = nextEnabled && (cur.master ?? 0) <= 0.005 ? 0.55 : cur.master ?? 0.55;
    void UpdateSettings({
      ambient: {
        ...cur,
        enabled: nextEnabled,
        master: nextMaster,
        tracks: nextTracks,
      },
    }).catch(() => {});
  }, [settings.ambient]);

  useEffect(() => {
    if (windowState.miniMode || windowState.clickThrough) {
      setTagPickerOpen(false);
    }
  }, [windowState.miniMode, windowState.clickThrough]);

  const handleSelectTag = useCallback((tag: string) => {
    setTagPickerOpen(false);
    void UpdateSettings({ activeTag: tag }).catch(() => {});
  }, []);

  const handleSwitchMode = useCallback((mode: "countdown" | "stopwatch") => {
    setTagPickerOpen(false);
    void UpdateSettings({ timerMode: mode }).catch(() => {});
  }, []);

  const handleOpenNoteFlyout = useCallback(() => {
    setTagPickerOpen(false);
    const rect = capsuleRef.current?.getBoundingClientRect();
    const anchor: InputRect = rect
      ? {
          x: Math.round(rect.left),
          y: Math.round(rect.top),
          width: Math.round(rect.width),
          height: Math.round(rect.height),
        }
      : { x: 40, y: 180, width: 160, height: 46 };
    void OpenNoteFlyout(anchor).catch(() => {});
  }, []);

  const handleOpenTaskFlyout = useCallback(() => {
    setTagPickerOpen(false);
    const rect = capsuleRef.current?.getBoundingClientRect();
    const anchor: InputRect = rect
      ? {
          x: Math.round(rect.left),
          y: Math.round(rect.top),
          width: Math.round(rect.width),
          height: Math.round(rect.height),
        }
      : { x: 40, y: 180, width: 160, height: 46 };
    void OpenTaskFlyout(anchor).catch(() => {});
  }, []);

  const activeTask = useMemo(() => {
    const q = tasks;
    if (!q?.activeTaskId) return undefined;
    return q.tasks.find((item) => item.id === q.activeTaskId && !item.done);
  }, [tasks]);

  const visualState: PetVisualState = useMemo(() => {
    if (windowState.miniMode) return "mini";
    if (isDragging) return "drag";
    if (isPoked) return "poke";
    if (isCelebrating) return "celebrate";
    if (timer.state === "paused") return "paused";
    if (
      !isStopwatch &&
      !isOvertime &&
      timer.state === "focus" &&
      (timer.nearEnd || (timer.remainingSeconds > 0 && timer.remainingSeconds <= 60))
    ) {
      return "focus-end";
    }
    if (timer.state === "focus") return "focus";
    if (timer.state === "longBreak") return "long-break";
    if (timer.state === "shortBreak") return "break";
    return "idle";
  }, [
    windowState.miniMode,
    isDragging,
    isPoked,
    isCelebrating,
    isStopwatch,
    isOvertime,
    timer.state,
    timer.nearEnd,
    timer.remainingSeconds,
  ]);

  const stateConfig = useMemo(
    () => resolveStateConfig(activeTheme, visualState),
    [activeTheme, visualState],
  );
  const stateBadge = useMemo<VfxBadge>(() => {
    if (!vfxEnabled) return "none";
    const base = resolveStateBadge(activeTheme, visualState);
    if (
      isDistracted &&
      visualState !== "poke" &&
      visualState !== "drag" &&
      visualState !== "celebrate" &&
      visualState !== "paused"
    ) {
      return "bell";
    }
    if (visualState === "focus" && isOvertime) {
      return "hourglass";
    }
    if (base === "none" && visualState === "idle" && shouldPlayAmbient && !state.autoMuteActive) {
      return "music";
    }
    return base;
  }, [
    vfxEnabled,
    activeTheme,
    visualState,
    isDistracted,
    isOvertime,
    shouldPlayAmbient,
    state.autoMuteActive,
  ]);
  const stateFilter = useMemo(
    () => resolveStateFilter(activeTheme, visualState),
    [activeTheme, visualState],
  );

  // Transition routing layer downstream of visualState (enter/exit clips, interrupts, fallback)
  visualStateRef.current = visualState;
  const effectiveVisualState: PetVisualState = rehearsal ? rehearsal.state : visualState;
  const transition = usePetTransition(effectiveVisualState, activeTheme, themeVersion);

  const finishRehearsal = useCallback(
    (opts?: { aborted?: boolean; reason?: string; silent?: boolean }) => {
      const active = rehearsalActiveRef.current;
      if (!active) return;
      rehearsalActiveRef.current = null;
      for (const id of active.timers) {
        window.clearTimeout(id);
      }
      const summary = active.probe?.stop(
        opts?.aborted ? { aborted: true, reason: opts.reason } : undefined,
      );
      setRehearsal(null);
      if (!opts?.silent) {
        void MotionDebugReport({
          ok: true,
          runId: active.runId,
          scenario: active.scenario,
          aborted: opts?.aborted,
          reason: opts?.reason,
          summary,
        }).catch(() => {});
      }
    },
    [],
  );

  // Subscribe to motion:command from Settings panel / CLI audit harness
  useEffect(() => {
    let mounted = true;
    const off = onMotionCommand((cmd) => {
      if (!cmd || !cmd.action) return;
      if (cmd.action === "abort") {
        const cur = rehearsalActiveRef.current;
        if (cur && (!cmd.runId || cur.runId === cmd.runId)) {
          finishRehearsal({ aborted: true, reason: "aborted-by-command" });
        }
        return;
      }
      if (cmd.action !== "run-scenario") return;

      if (miniModeRef.current) {
        void MotionDebugReport({
          ok: false,
          runId: cmd.runId,
          scenario: cmd.scenario,
          reason: tRef.current("pet.rehearsalMiniBlocked"),
        }).catch(() => {});
        return;
      }
      if (document.hidden) {
        void MotionDebugReport({
          ok: false,
          runId: cmd.runId,
          scenario: cmd.scenario,
          reason: tRef.current("pet.rehearsalHiddenBlocked"),
        }).catch(() => {});
        return;
      }

      void import("../utils/transitionAudit").then(({ MOTION_SCENARIOS, createRuntimeProbe }) => {
        if (!mounted) return;
        const scenarioId = cmd.scenario;
        const scenarioDef = scenarioId ? MOTION_SCENARIOS[scenarioId] : undefined;
        if (!scenarioId || !scenarioDef || scenarioDef.steps.length === 0) {
          void MotionDebugReport({
            ok: false,
            runId: cmd.runId,
            scenario: scenarioId,
            reason: tRef.current("pet.rehearsalUnknownScenario"),
          }).catch(() => {});
          return;
        }

        if (rehearsalActiveRef.current) {
          finishRehearsal({ aborted: true, reason: "superseded" });
        }

        const dissolve: "staggered" | "linear" =
          cmd.dissolve === "linear" ? "linear" : "staggered";
        const blendMs =
          typeof cmd.blendMs === "number" && Number.isFinite(cmd.blendMs) && cmd.blendMs >= 0
            ? Math.round(cmd.blendMs)
            : 75;

        const stackEl = mediaStackRef.current;
        const probe = stackEl
          ? createRuntimeProbe(stackEl, {
              scenarioId,
              dissolve,
              blendMs,
            })
          : null;

        const timers: number[] = [];
        rehearsalActiveRef.current = {
          runId: cmd.runId,
          scenario: scenarioId,
          timers,
          probe,
        };

        const firstStep = scenarioDef.steps[0];
        const initialState: PetVisualState =
          firstStep.delayMs <= 0 ? firstStep.state : visualStateRef.current;

        setRehearsal({
          runId: cmd.runId,
          scenario: scenarioId,
          state: initialState,
          dissolve,
          blendMs,
        });

        let elapsed = 0;
        scenarioDef.steps.forEach((step, idx) => {
          elapsed += Math.max(0, step.delayMs);
          if (idx === 0 && step.delayMs <= 0) return;
          const tid = window.setTimeout(() => {
            if (rehearsalActiveRef.current?.runId !== cmd.runId) return;
            setRehearsal((prev) =>
              prev && prev.runId === cmd.runId ? { ...prev, state: step.state } : prev,
            );
          }, elapsed);
          timers.push(tid);
        });

        const doneTid = window.setTimeout(() => {
          if (rehearsalActiveRef.current?.runId !== cmd.runId) return;
          finishRehearsal();
        }, elapsed + 120);
        timers.push(doneTid);
      });
    });

    return () => {
      mounted = false;
      off();
      finishRehearsal({ aborted: true, reason: "unmounted", silent: true });
    };
  }, [finishRehearsal]);

  const rehearsalDebugOptions = useMemo<MediaDebugOptions | undefined>(() => {
    if (!rehearsal) return undefined;
    return {
      blendMs: rehearsal.blendMs,
      dissolve: rehearsal.dissolve,
      onSwap: (e) => {
        rehearsalActiveRef.current?.probe?.recordSwap(e);
      },
    };
  }, [rehearsal]);

  const miniMedia = useMemo(
    () => resolveStateMedia(activeTheme, "mini", themeVersion),
    [activeTheme, themeVersion],
  );

  const pokeMedia = useMemo(
    () => resolveStateMedia(activeTheme, "poke", themeVersion),
    [activeTheme, themeVersion],
  );

  const celebrateMedia = useMemo(
    () => resolveStateMedia(activeTheme, "celebrate", themeVersion),
    [activeTheme, themeVersion],
  );

  const celebrateTransitions = useMemo(
    () => resolveStateTransitions(activeTheme, "celebrate", themeVersion),
    [activeTheme, themeVersion],
  );

  // Occasional variant scheduler (paused during rehearsal / transitions / drag / poke / celebrate / paused / mini)
  const variantBlocked =
    windowState.miniMode ||
    Boolean(rehearsal) ||
    transition.isTransitioning ||
    visualState === "drag" ||
    visualState === "poke" ||
    visualState === "celebrate" ||
    visualState === "paused";

  useEffect(() => {
    setActiveVariant(null);
  }, [visualState, activeTheme.id, themeVersion, variantBlocked]);

  const bondLevel = stats.bond?.level ?? 1;
  const todayDate = stats.today?.date ?? "";
  const eligibleVariants = useMemo(
    () => filterEligibleVariants(stateConfig.variants, bondLevel),
    [stateConfig.variants, bondLevel, todayDate],
  );

  useEffect(() => {
    if (variantBlocked) return;
    const variants = eligibleVariants;
    if (!variants || variants.length === 0) return;

    let cancelled = false;
    let triggerTimer: number | null = null;
    let endTimer: number | null = null;

    const clearAll = () => {
      if (triggerTimer !== null) {
        window.clearTimeout(triggerTimer);
        triggerTimer = null;
      }
      if (endTimer !== null) {
        window.clearTimeout(endTimer);
        endTimer = null;
      }
    };

    if (!activeVariant) {
      const waitMs = resolveVariantIntervalMs(stateConfig.variantIntervalSec);
      triggerTimer = window.setTimeout(() => {
        if (cancelled) return;
        const chosen = pickWeightedVariant(variants);
        if (chosen) {
          setActiveVariant(chosen);
        }
      }, waitMs);
    } else {
      const isVid = isVideoMedia(activeVariant.image);
      const fallbackDurationMs =
        activeVariant.durationMs && activeVariant.durationMs > 0
          ? activeVariant.durationMs
          : isVid
            ? 15000
            : 3000;
      endTimer = window.setTimeout(() => {
        if (!cancelled) {
          setActiveVariant(null);
        }
      }, fallbackDurationMs);
    }

    return () => {
      cancelled = true;
      clearAll();
    };
  }, [variantBlocked, activeVariant, eligibleVariants, stateConfig.variantIntervalSec]);

  const effectiveMedia = useMemo(() => {
    if (transition.isTransitioning) {
      return transition.displayMedia;
    }
    if (activeVariant && !variantBlocked) {
      const variantUrl = buildAssetUrl(activeTheme.id, activeVariant.image, themeVersion);
      const isVid = isVideoMedia(activeVariant.image);
      return {
        url: variantUrl,
        fallbackStaticUrl: transition.displayMedia.fallbackStaticUrl,
        isVideo: isVid,
        motionMode: isVid ? ("native" as const) : transition.displayMedia.motionMode,
        loop: false,
      };
    }
    return transition.displayMedia;
  }, [
    transition.isTransitioning,
    transition.displayMedia,
    activeVariant,
    variantBlocked,
    activeTheme.id,
    themeVersion,
  ]);

  const handleMediaEnded = useCallback(
    (endedClipSeq?: number) => {
      if (transition.isTransitioning) {
        transition.handleClipEnded(endedClipSeq);
        return;
      }
      if (activeVariant) {
        setActiveVariant(null);
        return;
      }
      if (isPoked && pokeMedia.isVideo && !pokeMedia.loop) {
        if (pokeTimerRef.current !== null) {
          window.clearTimeout(pokeTimerRef.current);
          pokeTimerRef.current = null;
        }
        setIsPoked(false);
        return;
      }
      if (isCelebrating && celebrateMedia.isVideo && !celebrateMedia.loop) {
        if (celebrateTimerRef.current !== null) {
          window.clearTimeout(celebrateTimerRef.current);
          celebrateTimerRef.current = null;
        }
        setIsCelebrating(false);
      }
    },
    [
      transition.isTransitioning,
      transition.handleClipEnded,
      activeVariant,
      isPoked,
      pokeMedia.isVideo,
      pokeMedia.loop,
      isCelebrating,
      celebrateMedia.isVideo,
      celebrateMedia.loop,
    ],
  );

  const triggerBurst = useCallback(
    (kind: VfxBurstKind, extra?: Omit<VfxBurstEvent, "id" | "kind">) => {
      if (!vfxEnabled || rehearsalActiveRef.current) return;
      burstSeqRef.current += 1;
      setBurstEvent({ id: burstSeqRef.current, kind, ...extra });
    },
    [vfxEnabled],
  );

  const triggerActionAnim = useCallback((cls: ActionAnimClass, durationMs: number) => {
    if (actionClearTimerRef.current !== null) {
      window.clearTimeout(actionClearTimerRef.current);
      actionClearTimerRef.current = null;
    }
    setActionAnim((prev) => ({ id: prev.id + 1, cls }));
    if (cls && durationMs > 0) {
      actionClearTimerRef.current = window.setTimeout(() => {
        setActionAnim((prev) => (prev.cls === cls ? { id: prev.id, cls: "" } : prev));
      }, durationMs);
    }
  }, []);

  // Restart CSS keyframe animation cleanly without remounting PetMediaCrossfade
  useLayoutEffect(() => {
    const el = actionWrapRef.current;
    if (!el || !actionAnim.cls) return;
    el.style.animation = "none";
    void el.offsetWidth;
    el.style.animation = "";
  }, [actionAnim.id, actionAnim.cls]);

  const lastFallbackSquashSeqRef = useRef(0);
  useEffect(() => {
    if (transition.fallbackSquashSeq === lastFallbackSquashSeqRef.current) return;
    lastFallbackSquashSeqRef.current = transition.fallbackSquashSeq;
    if (windowState.miniMode) return;
    setActionAnim((prev) => {
      if (
        prev.cls === "pet-action-poke" ||
        prev.cls === "pet-action-poke-rapid" ||
        prev.cls === "pet-action-land" ||
        prev.cls === "pet-action-celebrate" ||
        prev.cls === "pet-action-shake"
      ) {
        return prev;
      }
      return { id: prev.id + 1, cls: "pet-action-fallback-squash" };
    });
    if (actionClearTimerRef.current !== null) {
      window.clearTimeout(actionClearTimerRef.current);
    }
    actionClearTimerRef.current = window.setTimeout(() => {
      setActionAnim((prev) =>
        prev.cls === "pet-action-fallback-squash" ? { id: prev.id, cls: "" } : prev,
      );
    }, 260);
  }, [transition.fallbackSquashSeq, windowState.miniMode]);

  const handleMediaSwapped = useCallback(() => {
    if (transition.isTransitioning || effectiveMedia.motionMode === "native") return;
    setActionAnim((prev) => {
      if (
        prev.cls === "pet-action-fallback-squash" ||
        prev.cls === "pet-action-poke" ||
        prev.cls === "pet-action-poke-rapid" ||
        prev.cls === "pet-action-land" ||
        prev.cls === "pet-action-celebrate" ||
        prev.cls === "pet-action-shake"
      ) {
        return prev;
      }
      return { id: prev.id + 1, cls: "pet-action-swap" };
    });
  }, [transition.isTransitioning, effectiveMedia.motionMode]);

  // Trigger state-entry VFX bursts & micro-animations
  const prevVisualStateRef = useRef<PetVisualState | null>(null);
  useEffect(() => {
    const prev = prevVisualStateRef.current;
    prevVisualStateRef.current = visualState;
    if (prev === null || prev === visualState) return;

    if (visualState === "focus" && prev !== "focus-end") {
      triggerBurst("focus-start");
    } else if (visualState === "focus-end") {
      if (!transition.isTransitioning && effectiveMedia.motionMode !== "native") {
        triggerActionAnim("pet-action-shake", 280);
      }
    } else if (visualState === "break") {
      triggerBurst("break-start");
    } else if (visualState === "long-break") {
      triggerBurst("long-break-start");
    } else if (visualState === "paused") {
      triggerActionAnim("pet-action-pause-pop", 220);
    }
  }, [
    visualState,
    transition.isTransitioning,
    effectiveMedia.motionMode,
    triggerBurst,
    triggerActionAnim,
  ]);

  const triggerCelebrate = useCallback((durationMs: number = CELEBRATE_DURATION_MS) => {
    setIsCelebrating(true);
    const isOneShotCelebrateVideo = celebrateMedia.isVideo && !celebrateMedia.loop;
    const celebrateEnterMs = celebrateTransitions.enter?.durationMs ?? 0;
    const prevExitMs =
      resolveStateTransitions(activeTheme, transition.displayState, themeVersion).exit?.durationMs ??
      resolveStateTransitions(activeTheme, "focus", themeVersion).exit?.durationMs ??
      0;
    const celebrateDurationMs =
      celebrateEnterMs > 0
        ? Math.max(durationMs, prevExitMs + celebrateEnterMs + 3750)
        : durationMs;

    if (windowState.miniMode) {
      triggerBurst("mini-celebrate");
    } else {
      triggerBurst("celebrate");
      if (celebrateMedia.motionMode !== "native") {
        triggerActionAnim("pet-action-celebrate", celebrateDurationMs);
      }
    }
    if (celebrateTimerRef.current !== null) {
      window.clearTimeout(celebrateTimerRef.current);
    }
    celebrateTimerRef.current = window.setTimeout(
      () => {
        celebrateTimerRef.current = null;
        setIsCelebrating(false);
      },
      isOneShotCelebrateVideo
        ? Math.max(NATIVE_VIDEO_FALLBACK_TIMEOUT_MS, celebrateDurationMs)
        : celebrateDurationMs,
    );
  }, [
    activeTheme,
    themeVersion,
    transition.displayState,
    windowState.miniMode,
    celebrateMedia.isVideo,
    celebrateMedia.loop,
    celebrateMedia.motionMode,
    celebrateTransitions.enter?.durationMs,
    triggerBurst,
    triggerActionAnim,
  ]);

  const clearBubbleTimers = useCallback(() => {
    if (bubbleTimerRef.current !== null) {
      window.clearTimeout(bubbleTimerRef.current);
      bubbleTimerRef.current = null;
    }
    if (bubbleFadeTimerRef.current !== null) {
      window.clearTimeout(bubbleFadeTimerRef.current);
      bubbleFadeTimerRef.current = null;
    }
  }, []);

  const dismissBubble = useCallback(() => {
    clearBubbleTimers();
    setBubbleFading(true);
    bubbleTimerRef.current = window.setTimeout(() => {
      setBubbleText(null);
      setBubbleFading(false);
    }, BUBBLE_FADE_MS);
  }, [clearBubbleTimers]);

  const showLocalBubble = useCallback(
    (text: string, trigger: string) => {
      if (rehearsalActiveRef.current) return;
      clearBubbleTimers();
      setBubbleText(text);
      setBubbleTrigger(trigger);
      setBubbleFading(false);
      bubbleFadeTimerRef.current = window.setTimeout(() => {
        setBubbleFading(true);
      }, BUBBLE_DURATION_MS - BUBBLE_FADE_MS);
      bubbleTimerRef.current = window.setTimeout(() => {
        setBubbleText(null);
        setBubbleTrigger(null);
        setBubbleFading(false);
      }, BUBBLE_DURATION_MS);
    },
    [clearBubbleTimers],
  );

  useEffect(() => {
    const path = (ambient.customTrackPath ?? "").trim();
    if (!path) {
      lastCustomAudioWarnPathRef.current = "";
    }
    return ambientMixer.onCustomTrackStatus((status) => {
      if (status !== "error") return;
      const broken = (ambient.customTrackPath ?? "").trim();
      if (!broken || lastCustomAudioWarnPathRef.current === broken) return;
      lastCustomAudioWarnPathRef.current = broken;
      showLocalBubble(t("pet.customAudioMissing"), "customAudio");
    });
  }, [ambient.customTrackPath, showLocalBubble, t]);

  // Dialogue & celebrate on incoming dialogue events
  useEffect(() => {
    if (!dialogue || !dialogue.text || dialogue.id === lastDialogueIdRef.current) return;
    lastDialogueIdRef.current = dialogue.id;
    if (rehearsalActiveRef.current) return;

    clearBubbleTimers();
    setBubbleText(dialogue.text);
    setBubbleTrigger(dialogue.trigger);
    setBubbleFading(false);

    bubbleFadeTimerRef.current = window.setTimeout(() => {
      setBubbleFading(true);
    }, BUBBLE_DURATION_MS - BUBBLE_FADE_MS);

    bubbleTimerRef.current = window.setTimeout(() => {
      setBubbleText(null);
      setBubbleTrigger(null);
      setBubbleFading(false);
    }, BUBBLE_DURATION_MS);

    if (dialogue.trigger === "complete" || dialogue.trigger === "achievement") {
      triggerCelebrate();
    } else if (dialogue.trigger === "taskComplete") {
      triggerCelebrate(2400);
    } else if (dialogue.trigger === "distracted") {
      if (!windowState.miniMode) {
        triggerActionAnim("pet-action-shake", 320);
      }
      setIsDistracted(true);
      if (distractedTimerRef.current !== null) {
        window.clearTimeout(distractedTimerRef.current);
      }
      distractedTimerRef.current = window.setTimeout(() => {
        distractedTimerRef.current = null;
        setIsDistracted(false);
      }, 4500);
    }
  }, [dialogue, clearBubbleTimers, triggerCelebrate, triggerActionAnim, windowState.miniMode]);

  // Audio playback & celebrate on incoming sound events
  useEffect(() => {
    if (!sound || !sound.name || sound.id === lastSoundIdRef.current) return;
    lastSoundIdRef.current = sound.id;
    if (rehearsalActiveRef.current) return;

    if (sound.name === "complete") {
      triggerCelebrate();
    }

    if (settings.soundEnabled && !state.autoMuteActive) {
      void playThemeSound(
        activeTheme.id,
        sound.name,
        themeVersion,
        settings.soundVolume,
        !isMyGoRuntime(),
        {
          fadeIn: Boolean(settings.soundFadeIn),
          fadeInSec: settings.soundFadeInSec ?? 2.0,
        },
      );
    }
  }, [
    sound,
    settings.soundEnabled,
    settings.soundVolume,
    settings.soundFadeIn,
    settings.soundFadeInSec,
    state.autoMuteActive,
    activeTheme.id,
    themeVersion,
    triggerCelebrate,
  ]);

  useEffect(() => {
    return () => {
      clearBubbleTimers();
      if (pokeTimerRef.current !== null) window.clearTimeout(pokeTimerRef.current);
      if (celebrateTimerRef.current !== null) window.clearTimeout(celebrateTimerRef.current);
      if (actionClearTimerRef.current !== null) window.clearTimeout(actionClearTimerRef.current);
      if (distractedTimerRef.current !== null) window.clearTimeout(distractedTimerRef.current);
    };
  }, [clearBubbleTimers]);

  // Pause/resume mini-mode video decoding when pet window is hidden or reduced motion is active
  useEffect(() => {
    if (!windowState.miniMode || !miniMedia.isVideo) return;
    const video = miniVideoRef.current;
    if (!video) return;
    if (isPetHidden || isMotionReduced) {
      if (!video.paused) video.pause();
    } else if (video.paused) {
      void video.play().catch(() => {});
    }
  }, [isPetHidden, isMotionReduced, windowState.miniMode, miniMedia.isVideo, miniMedia.url]);

  // Procedural animation loop: float, breathe, tilt, drag pendulum & linked ground shadow.
  // In "native" motionMode or when reduced/paused motion is active, automatic float/breathe/tilt
  // are disabled and rAF stops completely when idle (runs only during drag or post-drag relaxation).
  useEffect(() => {
    if (windowState.miniMode || isPetHidden) return;

    const isNativeMotion = effectiveMedia.motionMode === "native";
    const skipIdleLoop = isNativeMotion || isMotionReduced;
    if (skipIdleLoop && !isDragging && Math.abs(dragTiltCurrentRef.current) <= 0.05) {
      dragTiltCurrentRef.current = 0;
      dragTiltTargetRef.current = 0;
      if (spriteWrapRef.current) {
        spriteWrapRef.current.style.transform = "translate3d(0, 0px, 0) rotate(0deg) scale(1, 1)";
      }
      if (shadowRef.current) {
        shadowRef.current.style.transform = "scale(1)";
        shadowRef.current.style.opacity = "1";
      }
      return;
    }

    let rafId = 0;
    const startTime = performance.now();

    const baseAmp = skipIdleLoop ? 0 : stateConfig.floatAmp ?? 0;
    const baseSpeed = Math.max(0.45, stateConfig.floatSpeed || 3.2);
    const baseTilt = skipIdleLoop ? 0 : stateConfig.tiltDeg ?? 0;
    const baseBreathe = skipIdleLoop ? 0 : stateConfig.breathe ?? 0;

    // Respect click-through calm mode
    const motionFactor = windowState.clickThrough ? 0.35 : 1;
    const amp = baseAmp * motionFactor;
    const tiltMax = baseTilt * motionFactor;
    const breatheAmp = baseBreathe;
    const omega = (Math.PI * 2) / (windowState.clickThrough ? Math.max(baseSpeed, 4.5) : baseSpeed);

    const frame = (now: number) => {
      const elapsed = (now - startTime) / 1000;

      if (isDragging) {
        // Damped physical pendulum tilt driven by horizontal drag velocity
        dragTiltCurrentRef.current += (dragTiltTargetRef.current - dragTiltCurrentRef.current) * 0.2;
        dragTiltTargetRef.current *= 0.86;

        if (spriteWrapRef.current) {
          spriteWrapRef.current.style.transform = `translate3d(0, -6px, 0) rotate(${dragTiltCurrentRef.current.toFixed(2)}deg) scale(1, 1)`;
        }
        if (shadowRef.current) {
          shadowRef.current.style.transform = "scale(0.72)";
          shadowRef.current.style.opacity = "0.35";
        }
      } else {
        // Smoothly relax residual drag tilt back to 0
        dragTiltCurrentRef.current *= 0.82;
        dragTiltTargetRef.current = 0;

        if (skipIdleLoop && Math.abs(dragTiltCurrentRef.current) <= 0.05) {
          dragTiltCurrentRef.current = 0;
          if (spriteWrapRef.current) {
            spriteWrapRef.current.style.transform = "translate3d(0, 0px, 0) rotate(0deg) scale(1, 1)";
          }
          if (shadowRef.current) {
            shadowRef.current.style.transform = "scale(1)";
            shadowRef.current.style.opacity = "1";
          }
          rafId = 0;
          return;
        }

        const wave = Math.sin(elapsed * omega);
        const tiltWave = Math.sin(elapsed * omega * 0.65);

        const floatOffset = ((wave + 1) * 0.5) * amp; // positive upward distance in px
        const y = -floatOffset;
        const tilt = tiltWave * tiltMax + dragTiltCurrentRef.current;
        const scaleY = 1 + wave * breatheAmp;
        const scaleX = 1 - wave * breatheAmp * 0.45;

        if (spriteWrapRef.current) {
          spriteWrapRef.current.style.transform = `translate3d(0, ${y.toFixed(2)}px, 0) rotate(${tilt.toFixed(2)}deg) scale(${scaleX.toFixed(4)}, ${scaleY.toFixed(4)})`;
        }

        if (shadowRef.current) {
          // Spec formula: shadowScale = 1 - floatOffset * 0.018, shadowOpacity = 1 - floatOffset * 0.03
          const shadowScale = clamp(1 - floatOffset * 0.018, 0.62, 1.04);
          const shadowOpacity = clamp(1 - floatOffset * 0.03, 0.45, 1);
          shadowRef.current.style.transform = `scale(${shadowScale.toFixed(3)})`;
          shadowRef.current.style.opacity = shadowOpacity.toFixed(3);
        }
      }

      rafId = window.requestAnimationFrame(frame);
    };

    rafId = window.requestAnimationFrame(frame);
    return () => {
      if (rafId) window.cancelAnimationFrame(rafId);
    };
  }, [
    windowState.miniMode,
    windowState.clickThrough,
    isPetHidden,
    isMotionReduced,
    isDragging,
    effectiveMedia.motionMode,
    stateConfig.floatAmp,
    stateConfig.floatSpeed,
    stateConfig.tiltDeg,
    stateConfig.breathe,
  ]);

  // Sync interactive input regions (DIPs) to Go with debounce & dedupe
  const lastRectsKeyRef = useRef<string>("");
  const syncTimerRef = useRef<number | null>(null);

  const scheduleSyncInputRegions = useCallback(() => {
    if (syncTimerRef.current !== null) {
      window.clearTimeout(syncTimerRef.current);
    }
    syncTimerRef.current = window.setTimeout(() => {
      syncTimerRef.current = null;
      const root = viewportRef.current;
      if (!root) return;
      const nodes = root.querySelectorAll<HTMLElement>('[data-input-region="true"]');
      const rects: InputRect[] = [];
      nodes.forEach((el) => {
        const style = window.getComputedStyle(el);
        if (style.display === "none" || style.visibility === "hidden" || style.pointerEvents === "none") {
          return;
        }
        const r = el.getBoundingClientRect();
        if (r.width <= 0 || r.height <= 0) return;
        const pad = 2;
        rects.push({
          x: Math.max(0, Math.floor(r.left - pad)),
          y: Math.max(0, Math.floor(r.top - pad)),
          width: Math.ceil(r.width + pad * 2),
          height: Math.ceil(r.height + pad * 2),
        });
      });

      const key = JSON.stringify(rects);
      if (key === lastRectsKeyRef.current) return;
      lastRectsKeyRef.current = key;
      void SetInputRegions(rects).catch(() => {});
    }, 40);
  }, []);

  useEffect(() => {
    const root = viewportRef.current;
    if (!root) return;

    if (!windowState.clickThrough && state.petVisible !== false) {
      lastRectsKeyRef.current = "";
    }
    scheduleSyncInputRegions();

    const ro = new ResizeObserver(() => scheduleSyncInputRegions());
    ro.observe(root);

    const mo = new MutationObserver(() => scheduleSyncInputRegions());
    mo.observe(root, { childList: true, subtree: true, attributes: true, attributeFilter: ["class", "style"] });

    window.addEventListener("resize", scheduleSyncInputRegions);
    return () => {
      ro.disconnect();
      mo.disconnect();
      window.removeEventListener("resize", scheduleSyncInputRegions);
      if (syncTimerRef.current !== null) {
        window.clearTimeout(syncTimerRef.current);
      }
    };
  }, [
    scheduleSyncInputRegions,
    bubbleText,
    hovered,
    hoverBarFocused,
    showNoteTooltip,
    tagPickerOpen,
    scale,
    windowState.miniMode,
    windowState.clickThrough,
    state.petVisible,
  ]);

  // Trigger poke visual + rapid-poke easter egg + IPC
  const triggerPoke = useCallback(
    (clientX?: number, clientY?: number) => {
      if (rehearsalActiveRef.current) {
        finishRehearsal({ aborted: true, reason: "user-interaction" });
      }
      const now = Date.now();
      const recent = pokeTimestampsRef.current.filter((t) => now - t <= RAPID_POKE_WINDOW_MS);
      recent.push(now);
      pokeTimestampsRef.current = recent;
      const isRapidPoke = recent.length >= 3;

      let originX = 50;
      let originY = 45;
      if (stageRef.current && typeof clientX === "number" && typeof clientY === "number") {
        const rect = stageRef.current.getBoundingClientRect();
        if (rect.width > 0 && rect.height > 0) {
          originX = clamp(((clientX - rect.left) / rect.width) * 100, 15, 85);
          originY = clamp(((clientY - rect.top) / rect.height) * 100, 15, 85);
        }
      }

      const isOneShotPokeVideo = pokeMedia.isVideo && !pokeMedia.loop;
      setIsPoked(true);
      if (isOneShotPokeVideo) {
        setPokePlaybackSeq((s) => s + 1);
      }
      if (!windowState.miniMode) {
        triggerActionAnim(
          isRapidPoke ? "pet-action-poke-rapid" : "pet-action-poke",
          isRapidPoke ? 600 : 520,
        );
        triggerBurst("poke", { originX, originY, rapidPoke: isRapidPoke });
      }

      if (pokeTimerRef.current !== null) {
        window.clearTimeout(pokeTimerRef.current);
      }
      pokeTimerRef.current = window.setTimeout(
        () => {
          pokeTimerRef.current = null;
          setIsPoked(false);
        },
        isOneShotPokeVideo ? NATIVE_VIDEO_FALLBACK_TIMEOUT_MS : POKE_DURATION_MS,
      );

      void Poke().catch(() => {});
    },
    [
      finishRehearsal,
      windowState.miniMode,
      pokeMedia.isVideo,
      pokeMedia.loop,
      triggerActionAnim,
      triggerBurst,
    ],
  );

  // Pointer drag / poke handlers
  const useNativeWindowDrag = state.platform === "linux";

  const handlePointerDown = useCallback(
    (e: React.PointerEvent<HTMLElement>) => {
      if (e.button !== 0) return;
      if ((e.target as HTMLElement).closest("button")) return;

      if (useNativeWindowDrag) {
        dragRef.current = {
          pointerId: e.pointerId,
          startX: e.clientX,
          startY: e.clientY,
          lastX: e.clientX,
          lastY: e.clientY,
          moved: false,
          pendingDx: 0,
          pendingDy: 0,
          rafId: null,
        };
        return;
      }

      e.currentTarget.setPointerCapture(e.pointerId);
      dragRef.current = {
        pointerId: e.pointerId,
        startX: e.screenX,
        startY: e.screenY,
        lastX: e.screenX,
        lastY: e.screenY,
        moved: false,
        pendingDx: 0,
        pendingDy: 0,
        rafId: null,
      };
    },
    [useNativeWindowDrag, windowState.locked],
  );

  const handlePointerMove = useCallback(
    (e: React.PointerEvent<HTMLElement>) => {
      const drag = dragRef.current;
      if (!drag || drag.pointerId !== e.pointerId) return;
      if (windowState.locked) return;

      if (useNativeWindowDrag) {
        const totalDist = Math.hypot(e.clientX - drag.startX, e.clientY - drag.startY);
        if (!drag.moved && totalDist > DRAG_THRESHOLD_PX) {
          drag.moved = true;
        }
        return;
      }

      const totalDist = Math.hypot(e.screenX - drag.startX, e.screenY - drag.startY);
      if (!drag.moved && totalDist > DRAG_THRESHOLD_PX) {
        drag.moved = true;
        if (rehearsalActiveRef.current) {
          finishRehearsal({ aborted: true, reason: "user-interaction" });
        }
        setIsDragging(true);
        if (!windowState.miniMode) {
          triggerBurst("drag-start");
        }
      }

      if (drag.moved) {
        const dx = e.screenX - drag.lastX;
        const dy = e.screenY - drag.lastY;
        drag.lastX = e.screenX;
        drag.lastY = e.screenY;
        drag.pendingDx += dx;
        drag.pendingDy += dy;

        // Horizontal velocity drives damped pendulum tilt (-10° ~ +10°)
        if (dx !== 0) {
          dragTiltTargetRef.current = clamp(dragTiltTargetRef.current + dx * 0.55, -10, 10);
        }

        if (drag.rafId === null) {
          drag.rafId = window.requestAnimationFrame(() => {
            const cur = dragRef.current;
            if (!cur) return;
            cur.rafId = null;
            const moveX = cur.pendingDx;
            const moveY = cur.pendingDy;
            cur.pendingDx = 0;
            cur.pendingDy = 0;
            if (moveX !== 0 || moveY !== 0) {
              void MoveWindowBy(moveX, moveY).catch(() => {});
            }
          });
        }
      }
    },
    [finishRehearsal, useNativeWindowDrag, windowState.locked, windowState.miniMode, triggerBurst],
  );

  const finishPointer = useCallback(
    (e: React.PointerEvent<HTMLElement>, canceled: boolean) => {
      const drag = dragRef.current;
      if (!drag || drag.pointerId !== e.pointerId) return;

      if (drag.rafId !== null) {
        window.cancelAnimationFrame(drag.rafId);
      }
      if (e.currentTarget.hasPointerCapture(e.pointerId)) {
        e.currentTarget.releasePointerCapture(e.pointerId);
      }
      const wasDragging = drag.moved;
      dragRef.current = null;
      setIsDragging(false);

      if (wasDragging) {
        if (!windowState.miniMode) {
          triggerActionAnim("pet-action-land", 360);
        }
      } else if (!canceled) {
        triggerPoke(e.clientX, e.clientY);
      }
    },
    [windowState.miniMode, triggerActionAnim, triggerPoke],
  );

  // Wheel scale (0.6x - 1.8x, step 5%, respects wheelScaleMode & lock/mini state)
  // Bound via native non-passive listener so Ctrl+Wheel prevents WebView2 page zoom cleanly.
  const wheelStateRef = useRef({
    scale,
    wheelMode: settings.wheelScaleMode || "ctrl",
    locked: windowState.locked,
    miniMode: windowState.miniMode,
  });
  wheelStateRef.current = {
    scale,
    wheelMode: settings.wheelScaleMode || "ctrl",
    locked: windowState.locked,
    miniMode: windowState.miniMode,
  };

  useEffect(() => {
    const el = viewportRef.current;
    if (!el) return;
    const onNativeWheel = (e: WheelEvent) => {
      const { scale: curScale, wheelMode, locked, miniMode } = wheelStateRef.current;
      if (locked || miniMode) return;
      if (wheelMode === "off") return;
      if (wheelMode === "ctrl" && !e.ctrlKey) return;

      e.preventDefault();
      const delta = e.deltaY < 0 ? 0.05 : -0.05;
      const next = clamp(Math.round((curScale + delta) * 20) / 20, 0.6, 1.8);
      setScaleHud(`${Math.round(next * 100)}%`);
      if (scaleHudTimerRef.current !== null) {
        window.clearTimeout(scaleHudTimerRef.current);
      }
      scaleHudTimerRef.current = window.setTimeout(() => {
        setScaleHud(null);
      }, 900);
      if (next !== curScale) {
        void SetScale(next).catch(() => {});
      }
    };
    el.addEventListener("wheel", onNativeWheel, { passive: false });
    return () => {
      el.removeEventListener("wheel", onNativeWheel);
    };
  }, []);

  const handleContextMenu = useCallback((e: React.MouseEvent<HTMLElement>) => {
    e.preventDefault();
    void ShowContextMenu(Math.round(e.clientX), Math.round(e.clientY)).catch(() => {});
  }, []);

  // Timer ring color
  const ringColor =
    timer.state === "paused"
      ? "#E5A14B"
      : timer.phase === "focus"
        ? colors.primary
        : colors.accent;

  const totalRoundDots = Math.max(1, timer.roundsBeforeLongBreak || settings.roundsBeforeLongBreak || 4);
  const completedFocus = timer.completedFocusRounds || 0;
  const activeRoundCount = completedFocus % totalRoundDots;
  const filledDots =
    completedFocus > 0 && activeRoundCount === 0 && timer.phase === "longBreak"
      ? totalRoundDots
      : activeRoundCount;

  const phaseTagClass =
    timer.state === "paused"
      ? "pet-phase-tag is-paused"
      : timer.phase !== "focus"
        ? "pet-phase-tag is-break"
        : isOvertime
          ? "pet-phase-tag is-overtime"
          : isStopwatch
            ? "pet-phase-tag is-stopwatch"
            : "pet-phase-tag";

  const capsuleMoodClass =
    visualState === "celebrate"
      ? " is-celebrate"
      : isDistracted
        ? " is-distracted"
        : visualState === "focus-end"
          ? " is-focus-end"
          : timer.phase !== "focus"
            ? " is-break"
            : isOvertime
              ? " is-overtime"
              : isStopwatch
                ? " is-stopwatch"
                : "";

  const phaseText =
    timer.state === "paused"
      ? t("phase.paused")
      : isOvertime
        ? t("phase.overtime")
        : phaseLabel(timer.phase, timer.mode);

  const anchorY = useMemo(() => {
    const parts = anchorOrigin.trim().split(/\s+/);
    const yToken = parts[1] ?? "";
    if (yToken.endsWith("%")) {
      const pct = Number.parseFloat(yToken);
      if (Number.isFinite(pct)) return clamp(pct / 100, 0.5, 1);
    }
    if (typeof activeTheme.anchor?.y === "number" && Number.isFinite(activeTheme.anchor.y)) {
      return clamp(activeTheme.anchor.y, 0.5, 1);
    }
    return 0.92;
  }, [anchorOrigin, activeTheme.anchor?.y]);

  const rootStyle = {
    "--pet-primary": colors.primary,
    "--pet-secondary": colors.secondary,
    "--pet-accent": colors.accent,
    "--pet-bubble-bg": colors.bubbleBg,
    "--pet-bubble-border": colors.bubbleBorder,
    "--pet-bubble-text": colors.bubbleText,
    "--pet-anchor": anchorOrigin,
    "--pet-anchor-y": String(anchorY),
    "--pet-opacity": String(effectiveOpacity),
    "--pet-scale": String(scale),
  } as React.CSSProperties;

  const [systemDark, setSystemDark] = useState<boolean>(
    () => window.matchMedia("(prefers-color-scheme: dark)").matches,
  );
  useEffect(() => {
    const mql = window.matchMedia("(prefers-color-scheme: dark)");
    const onChange = (e: MediaQueryListEvent) => setSystemDark(e.matches);
    setSystemDark(mql.matches);
    mql.addEventListener("change", onChange);
    return () => mql.removeEventListener("change", onChange);
  }, []);
  const appearance: AppearanceMode = settings.appearance ?? "system";
  const effectiveDark =
    appearance === "dark"
      ? true
      : appearance === "light"
        ? false
        : isMyGoRuntime() && typeof state.effectiveDark === "boolean"
          ? state.effectiveDark
          : systemDark;

  const spriteDim = Math.round(BASE_SPRITE_SIZE * scale);
  const spriteFilterStyle = stateFilter
    ? `${stateFilter} drop-shadow(0 4px 10px rgba(38, 48, 86, 0.14))`
    : undefined;

  return (
    <div
      className="pet-viewport"
      ref={viewportRef}
      data-appearance={effectiveDark ? "dark" : "light"}
      data-reduced-motion={isMotionReduced ? "true" : undefined}
      data-native-drag={useNativeWindowDrag && !windowState.locked ? "true" : undefined}
    >
      <div
        className={`pet-root${windowState.clickThrough ? " is-click-through" : ""}`}
        style={rootStyle}
      >
        {/* Layer 5: Dialogue Bubble */}
        <div className="pet-bubble-slot">
          {bubbleText && (
            <div
              className={`pet-bubble${bubbleFading ? " is-fading" : ""}${bubbleTrigger === "distracted" ? " is-distracted" : ""}${bubbleTrigger === "achievement" ? " is-achievement" : ""}`}
              data-input-region="true"
              onContextMenu={handleContextMenu}
            >
              <button
                type="button"
                className="pet-bubble-dismiss"
                onClick={dismissBubble}
                title={t("pet.bubbleDismiss")}
              >
                {bubbleText}
              </button>
              {bubbleTrigger === "distracted" && (
                <button
                  type="button"
                  className="pet-bubble-snooze"
                  onClick={(e) => {
                    e.stopPropagation();
                    dismissBubble();
                    setIsDistracted(false);
                    void SnoozeFocusGuard().catch(() => {});
                  }}
                >
                  {t("pet.snoozeRound")}
                </button>
              )}
            </div>
          )}
        </div>

        {windowState.miniMode ? (
          /* Compact Mini Mode */
          <div
            className={`pet-mini${windowState.locked ? " is-locked" : ""}${isDragging ? " is-dragging" : ""}`}
            data-input-region="true"
            title={capsuleTitle}
            onMouseEnter={handleCapsulePointerEnter}
            onMouseLeave={handleCapsulePointerLeave}
            onPointerDown={handlePointerDown}
            onPointerMove={handlePointerMove}
            onPointerUp={(e) => finishPointer(e, false)}
            onPointerCancel={(e) => finishPointer(e, true)}
            onContextMenu={handleContextMenu}
          >
            {showNoteTooltip && (
              <div
                id="pet-note-tooltip"
                className="pet-note-tooltip is-mini"
                role="tooltip"
                data-input-region="true"
                onMouseEnter={handleTooltipPointerEnter}
                onMouseLeave={handleTooltipPointerLeave}
              >
                {activeTag && <span className="pet-note-tooltip-tag">#{activeTag}</span>}
                <span className="pet-note-tooltip-text">{activeNote}</span>
              </div>
            )}
            <PetVfxLayer
              visualState="mini"
              badge="none"
              vfxEnabled={vfxEnabled}
              clickThrough={windowState.clickThrough}
              burst={burstEvent}
              miniMode
            />

            <div className="pet-mini-avatar-wrap">
              <PetMiniProgressRing ringColor={ringColor} />
              {miniMedia.isVideo ? (
                <video
                  ref={miniVideoRef}
                  className="pet-mini-avatar"
                  src={miniMedia.url}
                  autoPlay={!isPetHidden && !isMotionReduced}
                  muted
                  playsInline
                  loop
                  style={{ background: "transparent" }}
                />
              ) : (
                <img className="pet-mini-avatar" src={miniMedia.url} alt={activeTheme.name} draggable={false} />
              )}
            </div>

            <div className="pet-mini-info">
              <PetTimerReadout className="pet-mini-time tabular-nums" />
              <span className="pet-mini-sub">
                {activeTag && timer.phase === "focus" ? `${phaseText} · #${activeTag}` : phaseText}
              </span>
            </div>

            <button
              type="button"
              className="pet-mini-toggle"
              aria-label={isRunning ? t("common.pause") : t("common.start")}
              aria-describedby={showNoteTooltip ? "pet-note-tooltip" : undefined}
              title={isRunning ? t("common.pause") : t("common.start")}
              onFocus={handleCapsuleFocus}
              onBlur={handleCapsuleBlur}
              onClick={(e) => {
                e.stopPropagation();
                void TimerToggle().catch(() => {});
              }}
            >
              {isRunning ? <PauseIcon /> : <PlayIcon />}
            </button>
          </div>
        ) : (
          <>
            {/* Layers 1-4: Character Stage */}
            <div
              ref={stageRef}
              className={`pet-stage${windowState.locked ? " is-locked" : ""}${isDragging ? " is-dragging" : ""}`}
              data-input-region="true"
              onMouseEnter={() => setHovered(true)}
              onMouseLeave={() => setHovered(false)}
              onPointerDown={handlePointerDown}
              onPointerMove={handlePointerMove}
              onPointerUp={(e) => finishPointer(e, false)}
              onPointerCancel={(e) => finishPointer(e, true)}
              onContextMenu={handleContextMenu}
            >
              <div
                className="pet-character-box"
                style={{ width: `${spriteDim}px`, height: `${spriteDim}px` }}
              >
                {/* Layers 3 & 4: Persistent Badges + One-Shot VFX */}
                <PetVfxLayer
                  visualState={visualState}
                  badge={stateBadge}
                  vfxEnabled={vfxEnabled}
                  clickThrough={windowState.clickThrough}
                  burst={burstEvent}
                />

                {/* Layer 1: Ground Elliptical Shadow */}
                <div className="pet-shadow" ref={shadowRef} />

                {/* Layer 2: Character Sprite (rAF loop + action keyframes + 180ms dual-layer crossfade) */}
                <div className="pet-sprite-wrap" ref={spriteWrapRef}>
                  <div
                    ref={actionWrapRef}
                    className={`pet-action-wrap${actionAnim.cls ? ` ${actionAnim.cls}` : ""}`}
                  >
                    <PetMediaCrossfade
                      ref={mediaStackRef}
                      src={effectiveMedia.url}
                      fallbackSrc={effectiveMedia.fallbackStaticUrl}
                      isVideo={effectiveMedia.isVideo}
                      loop={effectiveMedia.loop}
                      playbackKey={
                        transition.isTransitioning
                          ? transition.clipSeq
                          : visualState === "poke"
                            ? pokePlaybackSeq
                            : 0
                      }
                      clipSeq={transition.clipSeq}
                      transitionMode={
                        activeVariant && !transition.isTransitioning
                          ? "crossfade"
                          : transition.transitionMode
                      }
                      preloadUrls={transition.preloadUrls}
                      nextSrc={transition.nextClipUrl}
                      alt={activeTheme.name}
                      filterStyle={spriteFilterStyle}
                      paused={isPetHidden || isMotionReduced}
                      debug={rehearsalDebugOptions}
                      onMediaEnded={
                        transition.isTransitioning ||
                        activeVariant ||
                        (visualState === "poke" && !effectiveMedia.loop) ||
                        (visualState === "celebrate" && !effectiveMedia.loop)
                          ? handleMediaEnded
                          : undefined
                      }
                      onMediaError={transition.isTransitioning ? transition.handleClipError : undefined}
                      onSwapped={handleMediaSwapped}
                    />
                  </div>
                </div>
              </div>

              {scaleHud && (
                <div className="pet-scale-hud tabular-nums" aria-live="polite">
                  {scaleHud}
                </div>
              )}

              {/* Hover Quick Action Bar */}
              <div
                className={`pet-hover-bar${hoverBarVisible ? " is-visible" : ""}`}
                data-input-region={hoverBarVisible ? "true" : undefined}
                onFocus={() => setHoverBarFocused(true)}
                onBlur={(e) => {
                  if (!e.currentTarget.contains(e.relatedTarget as Node | null)) {
                    setHoverBarFocused(false);
                  }
                }}
                onPointerDown={(e) => e.stopPropagation()}
              >
                <button
                  type="button"
                  className="pet-ctrl-btn is-primary"
                  title={isRunning ? t("common.pause") : t("common.start")}
                  aria-label={isRunning ? t("common.pause") : t("common.start")}
                  onClick={() => void TimerToggle().catch(() => {})}
                >
                  {isRunning ? <PauseIcon /> : <PlayIcon />}
                </button>
                {canFinish && (
                  <button
                    type="button"
                    className="pet-ctrl-btn is-finish"
                    title={t("pet.finishFlowTitle")}
                    aria-label={t("pet.finishFlowAria")}
                    onClick={() => void TimerFinish().catch(() => {})}
                  >
                    <CheckIcon />
                  </button>
                )}
                {canExtendFocus && (
                  <button
                    type="button"
                    className="pet-ctrl-btn is-extend"
                    title={t("pet.extend5MinTitle")}
                    aria-label={t("pet.extend5MinAria")}
                    onClick={() => void TimerExtend(5).catch(() => {})}
                  >
                    +5m
                  </button>
                )}
                <button
                  type="button"
                  className="pet-ctrl-btn"
                  title={t("pet.skipPhase")}
                  aria-label={t("pet.skipPhase")}
                  onClick={() => void TimerSkip().catch(() => {})}
                >
                  <SkipIcon />
                </button>
                <button
                  type="button"
                  className="pet-ctrl-btn"
                  title={t("pet.resetPhase")}
                  aria-label={t("pet.resetPhase")}
                  onClick={() => void TimerReset().catch(() => {})}
                >
                  <ResetIcon />
                </button>
                <button
                  type="button"
                  className="pet-ctrl-btn"
                  title={t("pet.openTasksTitle")}
                  aria-label={t("pet.openTasksAria")}
                  onClick={handleOpenTaskFlyout}
                >
                  <TaskListIcon />
                </button>
                <button
                  type="button"
                  className={`pet-ctrl-btn${tagPickerOpen ? " is-active" : ""}`}
                  title={t("pet.toggleTagMode")}
                  aria-label={t("pet.toggleTagMode")}
                  {...popoverTriggerAriaProps(tagPickerOpen, "pet-tag-popover")}
                  onClick={(e) => toggleTagPicker(e.currentTarget)}
                >
                  <TagIcon />
                </button>
                <button
                  type="button"
                  className={`pet-ctrl-btn${ambient.enabled ? " is-ambient-on" : ""}`}
                  title={
                    ambient.enabled
                      ? ambient.followFocus && timer.state !== "focus"
                        ? t("pet.ambientOnFollowFocus")
                        : t("pet.ambientOff")
                      : t("pet.ambientOn")
                  }
                  aria-label={ambient.enabled ? t("pet.ambientOff") : t("pet.ambientOn")}
                  {...toggleButtonAriaProps(ambient.enabled)}
                  onClick={handleToggleAmbient}
                >
                  <AmbientIcon />
                </button>
                <button
                  type="button"
                  className={`pet-ctrl-btn${motionPaused ? " is-active" : ""}`}
                  title={motionPaused ? t("pet.resumeMotion") : t("pet.pauseMotion")}
                  aria-label={motionPaused ? t("pet.resumeMotion") : t("pet.pauseMotion")}
                  {...toggleButtonAriaProps(motionPaused)}
                  onClick={() => setMotionPaused((v) => !v)}
                >
                  <MotionToggleIcon paused={motionPaused} />
                </button>
              </div>
            </div>

            {/* Layer 5: Footer Timer Capsule & Quick Tag/Mode Popover */}
            <div className="pet-capsule-wrap">
              {tagPickerOpen && (
                <div
                  id="pet-tag-popover"
                  ref={tagPopoverRef}
                  role="dialog"
                  aria-label={t("pet.toggleTagMode")}
                  tabIndex={-1}
                  className="pet-tag-popover"
                  data-input-region="true"
                  onClick={(e) => e.stopPropagation()}
                  onPointerDown={(e) => e.stopPropagation()}
                >
                  {(settings.profiles?.length ?? 0) > 0 && (
                    <div className="pet-popover-profiles" role="group" aria-label={t("pet.profilesLabel")}>
                      {(settings.profiles ?? []).map((profile) => {
                        const isActive = profile.id === (settings.activeProfileId ?? "");
                        const displayName =
                          profile.id === "builtin-coding" && profile.name === "深度编码"
                            ? t("settings.profiles.builtin.coding")
                            : profile.id === "builtin-reading" && profile.name === "静心阅读"
                              ? t("settings.profiles.builtin.reading")
                              : profile.id === "builtin-flow" && profile.name === "心流冲刺"
                                ? t("settings.profiles.builtin.flow")
                                : profile.name;
                        return (
                          <button
                            key={profile.id}
                            type="button"
                            className={`pet-popover-profile${isActive ? " is-active" : ""}`}
                            {...toggleButtonAriaProps(isActive)}
                            title={displayName}
                            onClick={() => {
                              closeTagPicker(true);
                              void ApplyFocusProfile(profile.id).catch(() => {});
                            }}
                          >
                            {displayName}
                          </button>
                        );
                      })}
                    </div>
                  )}
                  <div className="pet-popover-mode" role="group">
                    <button
                      type="button"
                      className={`pet-popover-mode-btn${settings.timerMode !== "stopwatch" ? " is-active" : ""}`}
                      {...toggleButtonAriaProps(settings.timerMode !== "stopwatch")}
                      title={t("pet.modeCountdownTitle")}
                      onClick={() => handleSwitchMode("countdown")}
                    >
                      {t("pet.modeCountdownShort")}
                    </button>
                    <button
                      type="button"
                      className={`pet-popover-mode-btn${settings.timerMode === "stopwatch" ? " is-active" : ""}`}
                      {...toggleButtonAriaProps(settings.timerMode === "stopwatch")}
                      title={t("pet.modeStopwatchTitle")}
                      onClick={() => handleSwitchMode("stopwatch")}
                    >
                      {t("pet.modeStopwatch")}
                    </button>
                  </div>
                  <div className="pet-popover-tags" role="group">
                    <button
                      type="button"
                      className={`pet-popover-tag${!activeTag ? " is-active" : ""}`}
                      {...toggleButtonAriaProps(!activeTag)}
                      onClick={() => handleSelectTag("")}
                    >
                      {t("common.noTag")}
                    </button>
                    {availableTags.map((tag) => (
                      <button
                        key={tag}
                        type="button"
                        className={`pet-popover-tag${activeTag === tag ? " is-active" : ""}`}
                        {...toggleButtonAriaProps(activeTag === tag)}
                        onClick={() => handleSelectTag(tag)}
                      >
                        #{tag}
                      </button>
                    ))}
                    <button
                      type="button"
                      className="pet-popover-tag is-manage"
                      onClick={() => {
                        closeTagPicker(false);
                        void OpenSettingsTarget("tags").catch(() => {});
                      }}
                    >
                      {t("pet.manageTags")}
                    </button>
                  </div>
                  <button
                    type="button"
                    className={`pet-popover-note-btn${activeNote ? " has-note" : ""}`}
                    title={
                      activeNote
                        ? t("pet.editNoteTitle", { note: activeNote })
                        : t("pet.addNoteTitle")
                    }
                    onClick={handleOpenNoteFlyout}
                  >
                    <span className="pet-popover-note-icon" aria-hidden="true">✎</span>
                    <span className="pet-popover-note-text">
                      {activeNote || t("pet.addNotePlaceholder")}
                    </span>
                  </button>
                </div>
              )}

              {showNoteTooltip && (
                <div
                  id="pet-note-tooltip"
                  className="pet-note-tooltip"
                  role="tooltip"
                  data-input-region="true"
                  onMouseEnter={handleTooltipPointerEnter}
                  onMouseLeave={handleTooltipPointerLeave}
                >
                  {activeTag && <span className="pet-note-tooltip-tag">#{activeTag}</span>}
                  <span className="pet-note-tooltip-text">{activeNote}</span>
                </div>
              )}

              <div
                ref={capsuleRef}
                className={`pet-capsule${capsuleMoodClass}`}
                data-input-region="true"
                onMouseEnter={handleCapsulePointerEnter}
                onMouseLeave={handleCapsulePointerLeave}
                onContextMenu={handleContextMenu}
              >
                <button
                  type="button"
                  className="pet-capsule-main"
                  title={capsuleTitle}
                  aria-describedby={showNoteTooltip ? "pet-note-tooltip" : undefined}
                  onFocus={handleCapsuleFocus}
                  onBlur={handleCapsuleBlur}
                  onClick={() => {
                    if (tagPickerOpen) {
                      closeTagPicker(false);
                      return;
                    }
                    void TimerToggle().catch(() => {});
                  }}
                >
                  <span className="pet-octo-ring">
                    <OctopusProgressBadge ringColor={ringColor} />
                  </span>

                  <span className="pet-capsule-body">
                    <span className="pet-capsule-top">
                      <PetTimerReadout className="pet-time-text tabular-nums" />
                      <span className={phaseTagClass}>{phaseText}</span>
                    </span>
                    <span
                      className="pet-rounds-row"
                      role="group"
                      aria-label={t("pet.roundsAria", { done: filledDots, total: totalRoundDots })}
                    >
                      {Array.from({ length: totalRoundDots }).map((_, i) => (
                        <span
                          key={i}
                          className={`pet-round-dot${i < filledDots ? " is-done" : ""}`}
                        />
                      ))}
                    </span>
                  </span>
                </button>

                <div className="pet-capsule-extras">
                  {(showCapsuleExtend || isOvertime) && (
                    <span
                      className="pet-capsule-actions"
                      onClick={(e) => e.stopPropagation()}
                      onPointerDown={(e) => e.stopPropagation()}
                    >
                      {showCapsuleExtend && (
                        <button
                          type="button"
                          className="pet-capsule-action is-extend"
                          title={t("pet.extend5MinTitle")}
                          aria-label={t("pet.extend5MinAria")}
                          onClick={(e) => {
                            e.stopPropagation();
                            void TimerExtend(5).catch(() => {});
                          }}
                        >
                          +5m
                        </button>
                      )}
                      {isOvertime && (
                        <button
                          type="button"
                          className="pet-capsule-action is-finish"
                          title={t("pet.finishFlowTitle")}
                          aria-label={t("pet.finishFlowAria")}
                          onClick={(e) => {
                            e.stopPropagation();
                            void TimerFinish().catch(() => {});
                          }}
                        >
                          <CheckIcon />
                        </button>
                      )}
                    </span>
                  )}

                  <span className="pet-capsule-meta-actions">
                    {activeTask ? (
                      <button
                        type="button"
                        className="pet-task-pill"
                        data-input-region="true"
                        title={t("pet.activeTaskTitle", {
                          title: activeTask.title,
                          done: activeTask.completedPomodoros,
                          est: activeTask.estimatedPomodoros,
                        })}
                        onClick={(e) => {
                          e.stopPropagation();
                          handleOpenTaskFlyout();
                        }}
                      >
                        <span className="pet-task-pill-icon" aria-hidden="true">
                          <svg width="11" height="11" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round">
                            <path d="M8 4.4c-3.1 0-5.4 2-5.4 4.9 0 2.7 2.2 4.5 5.4 4.5s5.4-1.8 5.4-4.5c0-2.9-2.3-4.9-5.4-4.9Z" fill="currentColor" fillOpacity="0.18" />
                            <path d="M8 4.4V2.4M6.1 3.3c.7.4 1.3.7 1.9 1.1.6-.4 1.2-.7 1.9-1.1" />
                          </svg>
                        </span>
                        <span className="pet-task-pill-title">{activeTask.title}</span>
                        <span className="pet-task-pill-count tabular-nums">
                          {activeTask.completedPomodoros}/{activeTask.estimatedPomodoros}
                        </span>
                      </button>
                    ) : (
                      <button
                        type="button"
                        className="pet-task-btn"
                        data-input-region="true"
                        title={t("pet.openTasksTitle")}
                        aria-label={t("pet.openTasksAria")}
                        onClick={(e) => {
                          e.stopPropagation();
                          handleOpenTaskFlyout();
                        }}
                      >
                        <TaskListIcon />
                      </button>
                    )}
                    {activeTag && (
                      <button
                        type="button"
                        className="pet-tag-pill"
                        title={t("pet.switchTagTitle")}
                        {...popoverTriggerAriaProps(tagPickerOpen, "pet-tag-popover")}
                        onClick={(e) => {
                          e.stopPropagation();
                          toggleTagPicker(e.currentTarget);
                        }}
                      >
                        #{activeTag}
                      </button>
                    )}
                    {windowState.locked && (
                      <span className="pet-lock-badge" title={t("pet.lockedTitle")}>
                        <LockIcon />
                      </span>
                    )}
                  </span>
                </div>
              </div>
            </div>
          </>
        )}
      </div>
    </div>
  );
};

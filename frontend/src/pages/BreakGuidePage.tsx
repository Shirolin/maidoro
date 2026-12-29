import React, { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  DismissBreakGuide,
  SetBreakGuideInputRegions,
  SnoozeBreakGuide,
  isMyGoRuntime,
} from "../bridge";
import { useI18n, type Messages } from "../i18n";
import { useTimerSelector } from "../stores/timerStore";
import type { AppearanceMode, AppStatePayload, BreakGuideKind, BreakGuideMode } from "../types";
import {
  BREATHING_TOTAL_MS,
  EYE_REST_TOTAL_MS,
  computeBreakGuideFrame,
  type BreakGuidePhase,
} from "../utils/breakGuide";
import { formatMMSS } from "../utils/format";
import { resolveThemeColors } from "../utils/theme";
import "../styles/break-guide.css";

interface BreakGuidePageProps {
  state: AppStatePayload;
}

const DEFAULT_KIND: BreakGuideKind = "breathing";
const DEFAULT_MODE: BreakGuideMode = "card";
const RING_RADIUS = 52;
const RING_CIRCUMFERENCE = 2 * Math.PI * RING_RADIUS;

function phaseCopyKey(kind: BreakGuideKind, phase: BreakGuidePhase): keyof Messages {
  if (phase === "done") {
    return kind === "eyeRest" ? "breakGuide.copy.doneEyeRest" : "breakGuide.copy.doneBreathing";
  }
  switch (phase) {
    case "inhale":
      return "breakGuide.copy.inhale";
    case "hold":
      return "breakGuide.copy.hold";
    case "exhale":
      return "breakGuide.copy.exhale";
    default:
      return "breakGuide.copy.lookAway";
  }
}

function phaseLabelKey(phase: BreakGuidePhase): keyof Messages {
  switch (phase) {
    case "inhale":
      return "breakGuide.phase.inhale";
    case "hold":
      return "breakGuide.phase.hold";
    case "exhale":
      return "breakGuide.phase.exhale";
    case "lookAway":
      return "breakGuide.phase.lookAway";
    default:
      return "breakGuide.phase.done";
  }
}

// Pick whichever ink (#2b1c35 or #ffffff) yields the higher WCAG 2.2 contrast ratio on the filled action button.
function relativeLuminance(hex6: string): number {
  const linear = (channel: string) => {
    const c = parseInt(channel, 16) / 255;
    return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  };
  return (
    0.2126 * linear(hex6.slice(0, 2)) +
    0.7152 * linear(hex6.slice(2, 4)) +
    0.0722 * linear(hex6.slice(4, 6))
  );
}

const DARK_INK_LUMINANCE = relativeLuminance("2b1c35");

function contrastRatio(l1: number, l2: number): number {
  const lighter = Math.max(l1, l2);
  const darker = Math.min(l1, l2);
  return (lighter + 0.05) / (darker + 0.05);
}

function buttonInk(primary: string): string {
  const hex = primary.trim().replace(/^#/, "");
  const full =
    hex.length === 3
      ? hex
          .split("")
          .map((c) => c + c)
          .join("")
      : hex;
  if (!/^[0-9a-fA-F]{6}$/.test(full)) return "#2b1c35";
  const bgLuminance = relativeLuminance(full);
  const darkContrast = contrastRatio(bgLuminance, DARK_INK_LUMINANCE);
  const lightContrast = contrastRatio(bgLuminance, 1);
  return darkContrast >= lightContrast ? "#2b1c35" : "#ffffff";
}

function KindIcon({ kind }: { kind: BreakGuideKind }) {
  return (
    <svg viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" aria-hidden="true">
      {kind === "eyeRest" ? (
        <>
          <path d="M1.7 8s2.5-4.1 6.3-4.1S14.3 8 14.3 8s-2.5 4.1-6.3 4.1S1.7 8 1.7 8Z" />
          <circle cx="8" cy="8" r="1.9" />
        </>
      ) : (
        <>
          <path d="M2.4 6.4h7.4a2.2 2.2 0 1 0-2.2-2.2" />
          <path d="M2.4 9.6h9.2a2.3 2.3 0 1 1-2.3 2.3" />
          <path d="M4.6 12.6h3.6" />
        </>
      )}
    </svg>
  );
}

function CheckIcon() {
  return (
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.4" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <path d="M5.5 12.4l4.1 4.1 8.9-9.1" />
    </svg>
  );
}

const BreakGuideRemainingPill: React.FC<{ preview: boolean; paused: boolean }> = ({
  preview,
  paused,
}) => {
  const { t } = useI18n();
  const breakRemaining = useTimerSelector((timer) =>
    !preview && (timer.state === "shortBreak" || timer.state === "longBreak" || timer.state === "paused")
      ? formatMMSS(timer.remainingSeconds)
      : "",
  );
  if (!breakRemaining) return null;
  return (
    <span
      className="break-guide-remaining tabular-nums"
      title={t("breakGuide.breakRemaining")}
      aria-label={`${t("breakGuide.breakRemaining")} ${breakRemaining}`}
    >
      {paused && <span className="break-guide-paused">{t("phase.paused")}</span>}
      <span className="break-guide-remaining-label">{t("breakGuide.breakRemaining")}</span>
      <span className="break-guide-remaining-time">{breakRemaining}</span>
    </span>
  );
};

export const BreakGuidePage: React.FC<BreakGuidePageProps> = ({ state }) => {
  const { t } = useI18n();
  const { settings, activeTheme, timer } = state;
  const guide = state.breakGuide;
  const preview = Boolean(guide?.preview);
  const kind: BreakGuideKind = guide?.kind === "eyeRest" ? "eyeRest" : DEFAULT_KIND;
  const mode: BreakGuideMode = guide?.mode === "mask" ? "mask" : DEFAULT_MODE;
  const sessionId = guide?.sessionId ?? "";
  const active = Boolean(guide?.active);

  const [elapsedMs, setElapsedMs] = useState(0);
  const [systemDark, setSystemDark] = useState<boolean>(
    () => window.matchMedia("(prefers-color-scheme: dark)").matches,
  );
  const [reduceMotion, setReduceMotion] = useState<boolean>(
    () => window.matchMedia("(prefers-reduced-motion: reduce)").matches,
  );
  const rootRef = useRef<HTMLDivElement | null>(null);
  const lastRectsKeyRef = useRef("");
  const syncTimerRef = useRef<number | null>(null);
  const completedTimerRef = useRef<number | null>(null);
  const pausedRef = useRef(false);
  pausedRef.current = !preview && timer.state === "paused";

  useEffect(() => {
    const darkMql = window.matchMedia("(prefers-color-scheme: dark)");
    const motionMql = window.matchMedia("(prefers-reduced-motion: reduce)");
    const onDark = (e: MediaQueryListEvent) => setSystemDark(e.matches);
    const onMotion = (e: MediaQueryListEvent) => setReduceMotion(e.matches);
    setSystemDark(darkMql.matches);
    setReduceMotion(motionMql.matches);
    darkMql.addEventListener("change", onDark);
    motionMql.addEventListener("change", onMotion);
    return () => {
      darkMql.removeEventListener("change", onDark);
      motionMql.removeEventListener("change", onMotion);
    };
  }, []);

  useEffect(() => {
    setElapsedMs(0);
    if (!active) return;
    const totalMs = kind === "eyeRest" ? EYE_REST_TOTAL_MS : BREATHING_TOTAL_MS;
    let raf = 0;
    let acc = 0;
    let last = performance.now();
    const tick = (now: number) => {
      const dt = now - last;
      last = now;
      if (!pausedRef.current) acc += dt;
      if (acc >= totalMs) {
        setElapsedMs(totalMs);
        return;
      }
      setElapsedMs(acc);
      raf = window.requestAnimationFrame(tick);
    };
    raf = window.requestAnimationFrame(tick);
    return () => window.cancelAnimationFrame(raf);
  }, [active, sessionId, kind]);

  useEffect(() => {
    if (!active) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        e.preventDefault();
        void DismissBreakGuide().catch(() => {});
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [active]);

  const frame = useMemo(() => computeBreakGuideFrame(kind, elapsedMs), [kind, elapsedMs]);

  useEffect(() => {
    if (completedTimerRef.current !== null) {
      window.clearTimeout(completedTimerRef.current);
      completedTimerRef.current = null;
    }
    if (!active || !frame.completed) return;
    completedTimerRef.current = window.setTimeout(() => {
      completedTimerRef.current = null;
      void DismissBreakGuide().catch(() => {});
    }, 3000);
    return () => {
      if (completedTimerRef.current !== null) {
        window.clearTimeout(completedTimerRef.current);
        completedTimerRef.current = null;
      }
    };
  }, [active, frame.completed, sessionId]);

  const scheduleSyncInputRegions = useCallback(() => {
    if (syncTimerRef.current !== null) {
      window.clearTimeout(syncTimerRef.current);
    }
    syncTimerRef.current = window.setTimeout(() => {
      syncTimerRef.current = null;
      const root = rootRef.current;
      if (!root) return;
      const nodes = root.querySelectorAll<HTMLElement>('[data-guide-input-region="true"]');
      const rects = Array.from(nodes).flatMap((el) => {
        const style = window.getComputedStyle(el);
        if (style.display === "none" || style.visibility === "hidden") return [];
        const r = el.getBoundingClientRect();
        if (r.width <= 0 || r.height <= 0) return [];
        const pad = 2;
        return [
          {
            x: Math.max(0, Math.floor(r.left - pad)),
            y: Math.max(0, Math.floor(r.top - pad)),
            width: Math.ceil(r.width + pad * 2),
            height: Math.ceil(r.height + pad * 2),
          },
        ];
      });
      const key = JSON.stringify(rects);
      if (key === lastRectsKeyRef.current) return;
      lastRectsKeyRef.current = key;
      void SetBreakGuideInputRegions(rects).catch(() => {});
    }, 40);
  }, []);

  useEffect(() => {
    const root = rootRef.current;
    if (!root) return;
    scheduleSyncInputRegions();
    const ro = new ResizeObserver(() => scheduleSyncInputRegions());
    ro.observe(root);
    const mo = new MutationObserver(() => scheduleSyncInputRegions());
    mo.observe(root, {
      childList: true,
      subtree: true,
      attributes: true,
      attributeFilter: ["class", "style"],
    });
    window.addEventListener("resize", scheduleSyncInputRegions);
    return () => {
      ro.disconnect();
      mo.disconnect();
      window.removeEventListener("resize", scheduleSyncInputRegions);
      if (syncTimerRef.current !== null) {
        window.clearTimeout(syncTimerRef.current);
      }
    };
  }, [scheduleSyncInputRegions, mode, kind, frame.completed, preview]);

  const appearance: AppearanceMode = settings.appearance ?? "system";
  const effectiveDark =
    appearance === "dark"
      ? true
      : appearance === "light"
        ? false
        : isMyGoRuntime() && typeof state.effectiveDark === "boolean"
          ? state.effectiveDark
          : systemDark;
  const colors = useMemo(() => resolveThemeColors(activeTheme), [activeTheme]);
  const orbScale = reduceMotion ? 1 : frame.orbScale;
  const progress = clamp01Display(frame.progress);
  const paused = !preview && timer.state === "paused";
  const kindLabel = kind === "eyeRest" ? t("breakGuide.kind.eyeRest") : t("breakGuide.kind.breathing");
  const phaseLabel = t(phaseLabelKey(frame.phase));

  const handleDismiss = useCallback(() => {
    void DismissBreakGuide().catch(() => {});
  }, []);
  const handleSnooze = useCallback(() => {
    void SnoozeBreakGuide(120).catch(() => {});
  }, []);

  return (
    <div
      ref={rootRef}
      className={`break-guide-shell${reduceMotion ? " is-reduced" : ""}${paused ? " is-paused" : ""}`}
      data-appearance={effectiveDark ? "dark" : "light"}
      data-mode={mode}
      style={
        {
          "--pet-primary": colors.primary,
          "--pet-accent": colors.accent,
          "--pet-bubble-border": colors.bubbleBorder,
          "--btn-ink": buttonInk(colors.primary),
        } as React.CSSProperties
      }
    >
      {mode === "mask" && <div className="break-guide-veil" aria-hidden="true" />}
      <div className="break-guide-card" data-guide-input-region="true" role="dialog" aria-label={kindLabel}>
        <header className="break-guide-head">
          <div className="break-guide-title">
            <span className="break-guide-title-icon">
              <KindIcon kind={kind} />
            </span>
            <span>{kindLabel}</span>
          </div>
          <div className="break-guide-head-meta">
            {preview && (
              <span className="break-guide-preview-pill">
                <span className="break-guide-preview-dot" aria-hidden="true" />
                {t("breakGuide.badge.preview")}
              </span>
            )}
            <BreakGuideRemainingPill preview={preview} paused={paused} />
          </div>
        </header>

        <div className={`break-guide-visual is-${kind}${frame.completed ? " is-done" : ""}`}>
          <div className="break-guide-stage">
            <svg className="break-guide-ring" viewBox="0 0 120 120" aria-hidden="true">
              <defs>
                <linearGradient id="break-guide-ring-grad" x1="112" y1="60" x2="8" y2="60" gradientUnits="userSpaceOnUse">
                  <stop className="break-guide-ring-grad-start" offset="0%" />
                  <stop className="break-guide-ring-grad-end" offset="100%" />
                </linearGradient>
              </defs>
              <circle className="break-guide-ring-track" cx="60" cy="60" r={RING_RADIUS} />
              <circle
                className="break-guide-ring-value"
                cx="60"
                cy="60"
                r={RING_RADIUS}
                style={{
                  strokeDasharray: RING_CIRCUMFERENCE,
                  strokeDashoffset: RING_CIRCUMFERENCE * (1 - progress),
                }}
              />
            </svg>
            {frame.completed ? (
              <div className="break-guide-complete">
                <CheckIcon />
              </div>
            ) : kind === "eyeRest" ? (
              <div className="break-guide-eye" style={{ ["--orb-scale" as string]: String(orbScale) }}>
                <svg className="break-guide-eye-icon" viewBox="0 0 120 120" aria-hidden="true">
                  <path className="break-guide-eye-lid" d="M16 64 Q60 26 104 64" />
                  <path className="break-guide-eye-lid" d="M16 64 Q60 94 104 64" />
                  <circle className="break-guide-eye-iris" cx="60" cy="62" r="12" />
                  <circle className="break-guide-eye-glint" cx="55.5" cy="57.5" r="3.2" />
                </svg>
              </div>
            ) : (
              <div className="break-guide-orb" style={{ ["--orb-scale" as string]: String(orbScale) }}>
                <span className="break-guide-orb-halo" aria-hidden="true" />
                <span className="break-guide-orb-core" aria-hidden="true" />
              </div>
            )}
          </div>

          <div
            className={`break-guide-readout${frame.completed ? " is-done" : ""}`}
            aria-live={frame.completed ? "polite" : "off"}
          >
            <span className="break-guide-phase-label">{phaseLabel}</span>
            {!frame.completed && (
              <span className="break-guide-phase-count tabular-nums">{frame.phaseRemainingSeconds}</span>
            )}
          </div>

          {kind === "breathing" && (
            <div
              className="break-guide-cycles"
              role="img"
              aria-label={t("breakGuide.cycle", { current: frame.cycleIndex, total: frame.totalCycles })}
            >
              {Array.from({ length: frame.totalCycles }).map((_, i) => {
                const done = frame.completed || i < frame.cycleIndex - 1;
                const active = !frame.completed && i === frame.cycleIndex - 1;
                return (
                  <span
                    key={i}
                    aria-hidden="true"
                    className={`break-guide-cycle-dot${done ? " is-done" : ""}${active ? " is-active" : ""}`}
                  />
                );
              })}
            </div>
          )}

          <p key={`${kind}-${frame.phase}`} className="break-guide-copy">
            {t(phaseCopyKey(kind, frame.phase))}
          </p>
        </div>

        <div className="break-guide-actions">
          {frame.completed ? (
            <button type="button" className="break-guide-btn is-primary" onClick={handleDismiss}>
              {t("breakGuide.done")}
            </button>
          ) : preview ? (
            <button type="button" className="break-guide-btn is-soft-primary" onClick={handleDismiss}>
              {t("breakGuide.closePreview")}
            </button>
          ) : (
            <>
              <button type="button" className="break-guide-btn is-ghost" onClick={handleDismiss}>
                {t("breakGuide.skip")}
              </button>
              <button type="button" className="break-guide-btn is-primary" onClick={handleSnooze}>
                {t("breakGuide.snooze")}
              </button>
            </>
          )}
        </div>
      </div>
    </div>
  );
};

function clamp01Display(n: number): number {
  if (n <= 0) return 0;
  if (n >= 1) return 1;
  return n;
}

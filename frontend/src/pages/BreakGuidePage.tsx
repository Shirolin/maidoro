import React, { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  DismissBreakGuide,
  SetBreakGuideInputRegions,
  SnoozeBreakGuide,
  isMyGoRuntime,
} from "../bridge";
import { useI18n, type Messages } from "../i18n";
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
  const ringPct = Math.round(clamp01Display(frame.progress) * 100);
  const breakRemaining =
    !preview && (timer.state === "shortBreak" || timer.state === "longBreak" || timer.state === "paused")
      ? formatMMSS(timer.remainingSeconds)
      : "";

  const handleDismiss = useCallback(() => {
    void DismissBreakGuide().catch(() => {});
  }, []);
  const handleSnooze = useCallback(() => {
    void SnoozeBreakGuide(120).catch(() => {});
  }, []);

  return (
    <div
      ref={rootRef}
      className={`break-guide-shell${reduceMotion ? " is-reduced" : ""}`}
      data-appearance={effectiveDark ? "dark" : "light"}
      data-mode={mode}
      style={
        {
          "--pet-primary": colors.primary,
          "--pet-accent": colors.accent,
          "--pet-bubble-border": colors.bubbleBorder,
        } as React.CSSProperties
      }
    >
      {mode === "mask" && <div className="break-guide-veil" aria-hidden="true" />}
      <div className="break-guide-card" data-guide-input-region="true">
        <header className="break-guide-head">
          <div className="break-guide-badges">
            <span className="break-guide-badge">
              {kind === "eyeRest" ? t("breakGuide.kind.eyeRest") : t("breakGuide.kind.breathing")}
            </span>
            <span className="break-guide-badge is-mode">
              {mode === "mask" ? t("breakGuide.badge.mask") : t("breakGuide.badge.card")}
            </span>
            {preview && <span className="break-guide-badge is-preview">{t("breakGuide.badge.preview")}</span>}
          </div>
          {breakRemaining && (
            <span className="break-guide-remaining tabular-nums" title={t("breakGuide.breakRemaining")}>
              {breakRemaining}
            </span>
          )}
        </header>

        <div className={`break-guide-visual is-${kind}`}>
          {kind === "eyeRest" ? (
            <div className="break-guide-ring-wrap" style={{ ["--orb-scale" as string]: String(orbScale) }}>
              <svg className="break-guide-ring" viewBox="0 0 120 120" aria-hidden="true">
                <circle className="break-guide-ring-track" cx="60" cy="60" r="46" />
                <circle
                  className="break-guide-ring-value"
                  cx="60"
                  cy="60"
                  r="46"
                  style={{ strokeDashoffset: `${289.027 * (1 - clamp01Display(frame.progress))}` }}
                />
                <g className="break-guide-horizon" fill="none" stroke="currentColor" strokeLinecap="round">
                  <path d="M28 68 C44 52, 76 52, 92 68" strokeWidth="2.4" />
                  <circle cx="60" cy="54" r="8" strokeWidth="2.2" />
                  <path d="M48 54 Q60 62 72 54" strokeWidth="1.8" />
                </g>
              </svg>
            </div>
          ) : (
            <div className="break-guide-orb" style={{ ["--orb-scale" as string]: String(orbScale) }}>
              <span className="break-guide-orb-core" />
              <span className="break-guide-orb-glow" />
            </div>
          )}
          <div className="break-guide-phase">
            <span className="break-guide-phase-label">{t(phaseLabelKey(frame.phase))}</span>
            <span className="break-guide-phase-count tabular-nums">
              {frame.completed ? "0" : String(frame.phaseRemainingSeconds)}
            </span>
            {kind === "breathing" && (
              <span className="break-guide-cycle tabular-nums">
                {t("breakGuide.cycle", { current: frame.cycleIndex, total: frame.totalCycles })}
              </span>
            )}
          </div>
          <p className="break-guide-copy">{t(phaseCopyKey(kind, frame.phase))}</p>
          {kind === "eyeRest" && !frame.completed && (
            <span className="break-guide-progress-hint tabular-nums">{ringPct}%</span>
          )}
        </div>

        <div className="break-guide-actions">
          {frame.completed ? (
            <button type="button" className="break-guide-btn is-primary" onClick={handleDismiss}>
              {t("breakGuide.done")}
            </button>
          ) : preview ? (
            <button type="button" className="break-guide-btn is-primary" onClick={handleDismiss}>
              {t("breakGuide.closePreview")}
            </button>
          ) : (
            <>
              <button type="button" className="break-guide-btn is-primary" onClick={handleDismiss}>
                {t("breakGuide.skip")}
              </button>
              <button type="button" className="break-guide-btn" onClick={handleSnooze}>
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

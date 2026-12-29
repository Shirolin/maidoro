import React, { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { MotionDebugCommand, onMotionReport } from "../bridge";
import { useI18n, type Messages } from "../i18n";
import type { PetVisualState, ThemeManifest } from "../types";
import {
  MOTION_SCENARIOS,
  auditThemeTransitionsApprox,
  createRuntimeProbe,
  type AlignmentBoundaryResult,
  type AlphaBBox,
  type AuditGrade,
  type MotionDebugReportPayload,
  type MotionScenarioId,
  type RuntimeProbeHandle,
  type RuntimeProbeSummary,
} from "../utils/transitionAudit";
import {
  buildAssetUrl,
  isVideoMedia,
  resolveAnchorOrigin,
  resolveStateMedia,
  resolveStateTransitions,
} from "../utils/theme";
import { copyTextToClipboard } from "../utils/clipboard";
import { usePetTransition } from "../utils/usePetTransition";
import { useRovingTabindex } from "../utils/useRovingTabindex";
import { toggleButtonAriaProps } from "./AriaWidgets";
import { PetMediaCrossfade, type MediaDebugOptions } from "./PetMediaCrossfade";

interface MotionDebugPanelProps {
  activeTheme: ThemeManifest;
  themeVersion: number;
  onToast?: (text: string, isError?: boolean) => void;
}

type ControlMode = "state" | "clip";
type StageBg = "checker" | "white";
type ClipKind = "loop" | "enter" | "exit";

interface ClipItem {
  id: string;
  state: PetVisualState;
  kind: ClipKind;
  file: string;
  url: string;
  isVideo: boolean;
  durationMs?: number;
}

const ALL_STATES: Array<{ id: PetVisualState; labelKey: keyof Messages }> = [
  { id: "idle", labelKey: "motion.state.idle" },
  { id: "focus", labelKey: "motion.state.focus" },
  { id: "focus-end", labelKey: "motion.state.focus-end" },
  { id: "break", labelKey: "motion.state.break" },
  { id: "long-break", labelKey: "motion.state.long-break" },
  { id: "paused", labelKey: "motion.state.paused" },
  { id: "celebrate", labelKey: "motion.state.celebrate" },
  { id: "drag", labelKey: "motion.state.drag" },
  { id: "poke", labelKey: "motion.state.poke" },
  { id: "mini", labelKey: "motion.state.mini" },
];

const SCENARIO_LABEL_KEYS: Record<MotionScenarioId, keyof Messages> = {
  "full-cycle": "motion.scenario.full-cycle",
  rapid: "motion.scenario.rapid",
  "pause-resume": "motion.scenario.pause-resume",
  "poke-mid": "motion.scenario.poke-mid",
};

const SCENARIO_ORDER: MotionScenarioId[] = [
  "full-cycle",
  "rapid",
  "pause-resume",
  "poke-mid",
];

const CLIP_FPS = 24;
const FRAME_STEP_SEC = 1 / CLIP_FPS;
const SPEED_OPTIONS = [0.25, 0.5, 1] as const;
const PROBE_SAMPLE_SIZE = 160;

function extractFileName(url: string, inlineLabel: string): string {
  if (!url) return "—";
  if (url.startsWith("data:")) return inlineLabel;
  const clean = url.split(/[?#]/)[0];
  const parts = clean.split("/");
  return decodeURIComponent(parts[parts.length - 1] || clean);
}

function parseAnchorPercent(anchorOrigin: string): { x: number; y: number } {
  const parts = anchorOrigin.trim().split(/\s+/);
  const parsePart = (raw: string | undefined, fallback: number) => {
    if (!raw) return fallback;
    if (raw.endsWith("%")) {
      const n = Number.parseFloat(raw.slice(0, -1));
      return Number.isFinite(n) ? n : fallback;
    }
    return fallback;
  };
  return {
    x: parsePart(parts[0], 50),
    y: parsePart(parts[1], 92),
  };
}

function formatSecondsCompact(sec: number): string {
  if (!Number.isFinite(sec) || sec < 0) return "0.00s";
  return `${sec.toFixed(2)}s`;
}

function normalizeStateToken(raw: string): string {
  return raw.toLowerCase().replace(/[^a-z0-9]/g, "");
}

function computeScenarioTotalMs(scenarioId: MotionScenarioId): number {
  const def = MOTION_SCENARIOS[scenarioId];
  return def.steps.reduce((sum, step) => sum + step.delayMs, 0);
}

function collectThemeClips(theme: ThemeManifest, version: number, inlineLabel: string): ClipItem[] {
  const items: ClipItem[] = [];
  for (const { id: state } of ALL_STATES) {
    const media = resolveStateMedia(theme, state, version);
    if (media.url) {
      items.push({
        id: `${state}:loop`,
        state,
        kind: "loop",
        file: extractFileName(media.url, inlineLabel),
        url: media.url,
        isVideo: media.isVideo,
      });
    }
    const tr = resolveStateTransitions(theme, state, version);
    if (tr.enter) {
      items.push({
        id: `${state}:enter`,
        state,
        kind: "enter",
        file: extractFileName(tr.enter.url, inlineLabel),
        url: tr.enter.url,
        isVideo: tr.enter.isVideo,
        durationMs: tr.enter.durationMs,
      });
    }
    if (tr.exit) {
      items.push({
        id: `${state}:exit`,
        state,
        kind: "exit",
        file: extractFileName(tr.exit.url, inlineLabel),
        url: tr.exit.url,
        isVideo: tr.exit.isVideo,
        durationMs: tr.exit.durationMs,
      });
    }
  }
  return items;
}

export const MotionDebugPanel: React.FC<MotionDebugPanelProps> = ({
  activeTheme,
  themeVersion,
  onToast,
}) => {
  const { locale, t } = useI18n();
  const inlinePreviewLabel = t("motion.inlinePreview");
  const formatGradeLabel = useCallback(
    (grade: AuditGrade): string => {
      if (grade === "ok") return t("motion.grade.ok");
      if (grade === "warn") return t("motion.grade.warn");
      return t("motion.grade.fail");
    },
    [t],
  );
  const scenarioLabel = useCallback(
    (id: MotionScenarioId): string => t(SCENARIO_LABEL_KEYS[id]),
    [t],
  );
  // Stage presentation
  const [stageBg, setStageBg] = useState<StageBg>("checker");
  const [showCrosshair, setShowCrosshair] = useState(true);
  const [showBbox, setShowBbox] = useState(false);
  const [showOnionSkin, setShowOnionSkin] = useState(false);

  // Dual control mode
  const [controlMode, setControlMode] = useState<ControlMode>("state");
  const [targetState, setTargetState] = useState<PetVisualState>("idle");
  const [selectedScenario, setSelectedScenario] = useState<MotionScenarioId>("full-cycle");
  const [runningScenarioLabel, setRunningScenarioLabel] = useState<string | null>(null);
  const [isPreviewRunning, setIsPreviewRunning] = useState(false);

  // Preview-only tuning bar (never persisted to settings.json)
  const [blendMs, setBlendMs] = useState<number>(75);
  const [dissolve, setDissolve] = useState<"staggered" | "linear">("staggered");

  // Single-clip inspector state
  const clips = useMemo(
    () => collectThemeClips(activeTheme, themeVersion, inlinePreviewLabel),
    [activeTheme, themeVersion, inlinePreviewLabel],
  );
  const [selectedClipId, setSelectedClipId] = useState<string>("");
  const [clipPlaying, setClipPlaying] = useState(true);
  const [clipSpeed, setClipSpeed] = useState<(typeof SPEED_OPTIONS)[number]>(1);
  const [clipTime, setClipTime] = useState(0);
  const [clipDuration, setClipDuration] = useState(0);
  const clipVideoRef = useRef<HTMLVideoElement | null>(null);

  // Preview stage transition machine (exact same hook + component as real pet)
  const stackRef = useRef<HTMLDivElement | null>(null);
  const transition = usePetTransition(targetState, activeTheme, themeVersion);

  // Diagnostics state
  const [scanningAlign, setScanningAlign] = useState(false);
  const [alignProgress, setAlignProgress] = useState<{ done: number; total: number; label: string } | null>(null);
  const [alignResults, setAlignResults] = useState<AlignmentBoundaryResult[] | null>(null);
  const [alignError, setAlignError] = useState<string | null>(null);

  const [previewProbeReport, setPreviewProbeReport] = useState<RuntimeProbeSummary | null>(null);
  const [latestBbox, setLatestBbox] = useState<AlphaBBox | null>(null);

  const [petRehearsalBusy, setPetRehearsalBusy] = useState(false);
  const [petRehearsalBanner, setPetRehearsalBanner] = useState<{
    kind: "info" | "ok" | "warn" | "error";
    text: string;
  } | null>(null);
  const [petProbeReport, setPetProbeReport] = useState<RuntimeProbeSummary | null>(null);

  const [copyFeedback, setCopyFeedback] = useState<string | null>(null);

  const scenarioTimersRef = useRef<number[]>([]);
  const activeProbeRef = useRef<RuntimeProbeHandle | null>(null);
  const bboxPollRef = useRef<number | null>(null);
  const petRunIdRef = useRef<string | null>(null);
  const petTimeoutRef = useRef<number | null>(null);
  const copyTimerRef = useRef<number | null>(null);

  const notify = useCallback(
    (text: string, isError = false) => {
      if (onToast) {
        onToast(text, isError);
      } else {
        setCopyFeedback(text);
        if (copyTimerRef.current !== null) window.clearTimeout(copyTimerRef.current);
        copyTimerRef.current = window.setTimeout(() => setCopyFeedback(null), 2600);
      }
    },
    [onToast],
  );

  // Anchor & idle onion-skin URL
  const anchorOrigin = useMemo(() => resolveAnchorOrigin(activeTheme), [activeTheme]);
  const anchorPct = useMemo(() => parseAnchorPercent(anchorOrigin), [anchorOrigin]);
  const idleOnionUrl = useMemo(() => {
    const idleCfg = activeTheme.states?.idle;
    if (!idleCfg) return "";
    if (idleCfg.static && idleCfg.static.trim() !== "") {
      return buildAssetUrl(activeTheme.id, idleCfg.static.trim(), themeVersion);
    }
    const media = resolveStateMedia(activeTheme, "idle", themeVersion);
    if (media.fallbackStaticUrl) return media.fallbackStaticUrl;
    return media.isVideo ? "" : media.url;
  }, [activeTheme, themeVersion]);
  const idleOnionIsVideo = useMemo(() => isVideoMedia(idleOnionUrl), [idleOnionUrl]);

  const activeClip = useMemo(() => {
    if (clips.length === 0) return null;
    return clips.find((c) => c.id === selectedClipId) ?? clips[0];
  }, [clips, selectedClipId]);

  const clearPreviewRun = useCallback((stopProbe = true) => {
    for (const tid of scenarioTimersRef.current) {
      window.clearTimeout(tid);
    }
    scenarioTimersRef.current = [];
    if (bboxPollRef.current !== null) {
      window.clearInterval(bboxPollRef.current);
      bboxPollRef.current = null;
    }
    if (stopProbe && activeProbeRef.current) {
      activeProbeRef.current.stop({ aborted: true, reason: "cancelled" });
      activeProbeRef.current = null;
    }
    setIsPreviewRunning(false);
    setRunningScenarioLabel(null);
  }, []);

  // Reset theme-scoped inspection results when activeTheme or themeVersion changes
  const themeKey = `${activeTheme.id}::${themeVersion}`;
  const lastThemeKeyRef = useRef(themeKey);
  useEffect(() => {
    if (lastThemeKeyRef.current === themeKey) return;
    lastThemeKeyRef.current = themeKey;
    clearPreviewRun(true);
    setAlignResults(null);
    setAlignError(null);
    setAlignProgress(null);
    setPreviewProbeReport(null);
    setLatestBbox(null);
    setSelectedClipId("");
    setClipTime(0);
    setClipDuration(0);
  }, [themeKey, clearPreviewRun]);

  // Ensure selectedClipId stays valid
  useEffect(() => {
    if (clips.length > 0 && !clips.some((c) => c.id === selectedClipId)) {
      setSelectedClipId(clips[0].id);
    }
  }, [clips, selectedClipId]);

  // Cleanup all timers / listeners on unmount
  useEffect(() => {
    return () => {
      clearPreviewRun(true);
      if (petTimeoutRef.current !== null) window.clearTimeout(petTimeoutRef.current);
      if (copyTimerRef.current !== null) window.clearTimeout(copyTimerRef.current);
    };
  }, [clearPreviewRun]);

  // Sync single-clip video playback rate and reset time on clip change
  useEffect(() => {
    setClipTime(0);
    setClipDuration(0);
    setClipPlaying(true);
    const v = clipVideoRef.current;
    if (v && controlMode === "clip") {
      v.playbackRate = clipSpeed;
      v.currentTime = 0;
      void v.play().catch(() => {});
    }
  }, [activeClip?.id, controlMode]);

  useEffect(() => {
    const v = clipVideoRef.current;
    if (v) {
      v.playbackRate = clipSpeed;
    }
  }, [clipSpeed]);

  // Listen for live pet rehearsal reports
  useEffect(() => {
    const unsub = onMotionReport((report: MotionDebugReportPayload) => {
      if (!report || !petRunIdRef.current || report.runId !== petRunIdRef.current) {
        return;
      }
      if (petTimeoutRef.current !== null) {
        window.clearTimeout(petTimeoutRef.current);
        petTimeoutRef.current = null;
      }
      petRunIdRef.current = null;
      setPetRehearsalBusy(false);

      if (!report.ok) {
        setPetRehearsalBanner({
          kind: "error",
          text: t("motion.rehearsalFailed", {
            reason: report.reason || t("motion.rehearsalUnavailable"),
          }),
        });
        return;
      }
      if (report.aborted) {
        if (report.summary) setPetProbeReport(report.summary);
        setPetRehearsalBanner({
          kind: "warn",
          text: t("motion.rehearsalAborted", {
            reason:
              report.reason === "user-interaction"
                ? t("motion.rehearsalAbortedInteraction")
                : report.reason || t("motion.rehearsalAbortedManual"),
          }),
        });
        return;
      }
      if (report.summary) {
        setPetProbeReport(report.summary);
        setPetRehearsalBanner({
          kind: report.summary.grade === "fail" ? "error" : report.summary.grade === "warn" ? "warn" : "ok",
          text: t("motion.rehearsalDone", {
            grade: formatGradeLabel(report.summary.grade),
            minAlpha: report.summary.minCoreAlpha.toFixed(3),
            blanks: report.summary.blankFrames,
          }),
        });
      } else {
        setPetRehearsalBanner({
          kind: "ok",
          text: t("motion.rehearsalDoneSimple"),
        });
      }
    });
    return unsub;
  }, [formatGradeLabel, t]);

  const handleToggleClipPlay = useCallback(() => {
    const v = clipVideoRef.current;
    if (!v || !activeClip?.isVideo) return;
    if (v.paused) {
      v.playbackRate = clipSpeed;
      void v.play().catch(() => {});
      setClipPlaying(true);
    } else {
      v.pause();
      setClipPlaying(false);
    }
  }, [activeClip?.isVideo, clipSpeed]);

  const handleStepFrame = useCallback(
    (deltaFrames: number) => {
      const v = clipVideoRef.current;
      if (!v || !activeClip?.isVideo) return;
      v.pause();
      setClipPlaying(false);
      const maxDur = Number.isFinite(v.duration) && v.duration > 0 ? v.duration : clipDuration;
      const nextTime = Math.max(
        0,
        Math.min(maxDur > 0 ? maxDur : v.currentTime + FRAME_STEP_SEC, v.currentTime + deltaFrames * FRAME_STEP_SEC),
      );
      v.currentTime = nextTime;
      setClipTime(nextTime);
    },
    [activeClip?.isVideo, clipDuration],
  );

  const handleScrubClip = useCallback((nextSec: number) => {
    const v = clipVideoRef.current;
    if (!v) return;
    v.pause();
    setClipPlaying(false);
    v.currentTime = nextSec;
    setClipTime(nextSec);
  }, []);

  const handleSelectState = useCallback(
    (stateId: PetVisualState) => {
      clearPreviewRun(true);
      setTargetState(stateId);
    },
    [clearPreviewRun],
  );

  // Run scenario on preview stage (with optional runtime probe)
  const startPreviewScenario = useCallback(
    (scenarioId: MotionScenarioId, withProbe: boolean) => {
      clearPreviewRun(true);
      setControlMode("state");
      setSelectedScenario(scenarioId);

      const def = MOTION_SCENARIOS[scenarioId];
      setIsPreviewRunning(true);
      setRunningScenarioLabel(def.steps[0]?.label || def.label);

      // Start probe right away once stackEl is ready (delay 1 tick if switching back from clip mode)
      const begin = () => {
        if (withProbe && stackRef.current) {
          const probe = createRuntimeProbe(stackRef.current, {
            scenarioId,
            dissolve,
            blendMs,
            sampleSize: PROBE_SAMPLE_SIZE,
            keepSamples: false,
          });
          activeProbeRef.current = probe;
          bboxPollRef.current = window.setInterval(() => {
            const latest = activeProbeRef.current?.getLatestFrame();
            if (latest?.bbox) {
              setLatestBbox(latest.bbox);
            }
          }, 120);
        } else {
          activeProbeRef.current = null;
        }

        let elapsed = 0;
        const timers: number[] = [];

        def.steps.forEach((step, idx) => {
          elapsed += step.delayMs;
          const tid = window.setTimeout(() => {
            setTargetState(step.state);
            setRunningScenarioLabel(step.label || step.state);
            if (idx === def.steps.length - 1) {
              const finishTid = window.setTimeout(() => {
                if (bboxPollRef.current !== null) {
                  window.clearInterval(bboxPollRef.current);
                  bboxPollRef.current = null;
                }
                if (activeProbeRef.current) {
                  const summary = activeProbeRef.current.stop();
                  activeProbeRef.current = null;
                  setPreviewProbeReport(summary);
                }
                setIsPreviewRunning(false);
                setRunningScenarioLabel(null);
              }, 260);
              scenarioTimersRef.current.push(finishTid);
            }
          }, elapsed);
          timers.push(tid);
        });

        scenarioTimersRef.current = timers;
      };

      if (controlMode === "clip") {
        const deferId = window.setTimeout(begin, 60);
        scenarioTimersRef.current = [deferId];
      } else {
        begin();
      }
    },
    [blendMs, clearPreviewRun, controlMode, dissolve],
  );

  // Run scenario on live pet window via Go/BroadcastChannel bridge
  const handleRunPetRehearsal = useCallback(async () => {
    if (petRehearsalBusy) return;
    const runId = `motion-${Date.now()}-${Math.random().toString(36).slice(2, 7)}`;
    petRunIdRef.current = runId;
    setPetRehearsalBusy(true);
    setPetRehearsalBanner({
      kind: "info",
      text: t("motion.sendingCommand", {
        scenario: scenarioLabel(selectedScenario),
        dissolve,
        blendMs,
      }),
    });

    const timeoutMs = Math.max(18000, computeScenarioTotalMs(selectedScenario) + 10000);
    if (petTimeoutRef.current !== null) window.clearTimeout(petTimeoutRef.current);
    petTimeoutRef.current = window.setTimeout(() => {
      if (petRunIdRef.current !== runId) return;
      petRunIdRef.current = null;
      setPetRehearsalBusy(false);
      setPetRehearsalBanner({
        kind: "warn",
        text: t("motion.timeout"),
      });
    }, timeoutMs);

    try {
      await MotionDebugCommand({
        action: "run-scenario",
        runId,
        scenario: selectedScenario,
        dissolve,
        blendMs,
      });
    } catch (err) {
      if (petRunIdRef.current === runId) {
        if (petTimeoutRef.current !== null) {
          window.clearTimeout(petTimeoutRef.current);
          petTimeoutRef.current = null;
        }
        petRunIdRef.current = null;
        setPetRehearsalBusy(false);
        setPetRehearsalBanner({
          kind: "error",
          text: t("motion.sendFailed", {
            err: err instanceof Error ? err.message : String(err),
          }),
        });
      }
    }
  }, [blendMs, dissolve, petRehearsalBusy, scenarioLabel, selectedScenario, t]);

  const handleAbortPetRehearsal = useCallback(async () => {
    const runId = petRunIdRef.current;
    if (!runId) return;
    try {
      await MotionDebugCommand({ action: "abort", runId });
    } catch {
      // ignore abort error
    }
  }, []);

  // Browser-side approximate asset alignment scan
  const handleRunAlignmentScan = useCallback(async () => {
    if (scanningAlign) return;
    setScanningAlign(true);
    setAlignError(null);
    setAlignProgress({ done: 0, total: 1, label: t("motion.scanPreparing") });
    try {
      const results = await auditThemeTransitionsApprox(
        activeTheme,
        themeVersion,
        (done, total, label) => {
          setAlignProgress({ done, total, label });
        },
      );
      setAlignResults(results);
      if (results.length === 0) {
        notify(t("motion.noTransitionsToScan"));
      }
    } catch (err) {
      setAlignError(err instanceof Error ? err.message : String(err));
    } finally {
      setScanningAlign(false);
      setAlignProgress(null);
    }
  }, [activeTheme, notify, scanningAlign, t, themeVersion]);

  const handleInspectBoundaryRow = useCallback(
    (row: AlignmentBoundaryResult) => {
      const toName = extractFileName(row.toClip, inlinePreviewLabel);
      const fromName = extractFileName(row.fromClip, inlinePreviewLabel);
      const match =
        clips.find((c) => c.file === toName) ??
        clips.find((c) => c.file === fromName) ??
        clips.find((c) => c.state === row.toState);
      if (match) {
        clearPreviewRun(true);
        setControlMode("clip");
        setSelectedClipId(match.id);
        setShowOnionSkin(true);
        notify(t("motion.switchedToClip", { file: match.file }));
      } else {
        setControlMode("state");
        setTargetState(row.toState);
        setShowOnionSkin(true);
      }
    },
    [clearPreviewRun, clips, inlinePreviewLabel, notify, t],
  );

  const handleCopyReportJson = useCallback(async () => {
    const payload = {
      themeId: activeTheme.id,
      themeVersion,
      generatedAt: new Date().toISOString(),
      tuningPreviewOnly: { dissolve, blendMs },
      alignmentNote: "Browser sampling is approximate; run CLI: node scripts/audit-transitions.mjs",
      alignment: alignResults,
      previewProbe: previewProbeReport,
      petProbe: petProbeReport,
    };
    const ok = await copyTextToClipboard(JSON.stringify(payload, null, 2));
    notify(ok ? t("motion.jsonCopied") : t("toast.copyFailed"), !ok);
  }, [
    activeTheme.id,
    alignResults,
    blendMs,
    dissolve,
    notify,
    petProbeReport,
    previewProbeReport,
    t,
    themeVersion,
  ]);

  // Debug options passed into PetMediaCrossfade (only wired to active probe when running)
  const mediaDebugOptions: MediaDebugOptions = useMemo(
    () => ({
      blendMs,
      dissolve,
      onSwap: (e) => {
        activeProbeRef.current?.recordSwap(e);
      },
    }),
    [blendMs, dissolve],
  );

  const stateMedia = transition.displayMedia;
  const activeClipName = extractFileName(stateMedia.url, inlinePreviewLabel);
  const currentFrameIdx = Math.round(clipTime * CLIP_FPS);
  const totalFrameCount = clipDuration > 0 ? Math.max(1, Math.round(clipDuration * CLIP_FPS)) : 0;

  // Live probe bbox overlay rectangle (in percentage of stage)
  const bboxStyle = useMemo<React.CSSProperties | null>(() => {
    if (!showBbox || !latestBbox) return null;
    const toPct = (v: number) => `${(v / PROBE_SAMPLE_SIZE) * 100}%`;
    return {
      left: toPct(latestBbox.x0),
      top: toPct(latestBbox.y0),
      width: toPct(latestBbox.width),
      height: toPct(latestBbox.height),
    };
  }, [latestBbox, showBbox]);

  const renderProbeCard = (title: string, report: RuntimeProbeSummary | null) => (
    <div className="motion-probe-card">
      <div className="motion-probe-head">
        <span className="motion-probe-title">{title}</span>
        {report ? (
          <span className={`motion-grade-badge is-${report.grade}`}>
            {formatGradeLabel(report.grade)} · {report.source}
          </span>
        ) : (
          <span className="motion-tag-pill">{t("motion.unsampled")}</span>
        )}
      </div>
      {report ? (
        <div className="motion-probe-metrics tabular-nums">
          <div className="motion-metric-cell">
            <span className="motion-metric-label">source</span>
            <span className="motion-metric-val">"{report.source}"</span>
          </div>
          <div className="motion-metric-cell">
            <span className="motion-metric-label">minCoreAlpha</span>
            <span className="motion-metric-val">{report.minCoreAlpha.toFixed(4)}</span>
          </div>
          <div className="motion-metric-cell">
            <span className="motion-metric-label">blankFrames</span>
            <span className="motion-metric-val">{report.blankFrames} / {report.totalFrames}</span>
          </div>
          <div className="motion-metric-cell">
            <span className="motion-metric-label">maxFootJumpPx</span>
            <span className="motion-metric-val">{report.maxFootJumpPx.toFixed(1)} px</span>
          </div>
          <div className="motion-metric-cell">
            <span className="motion-metric-label">maxSpliceLagMs</span>
            <span className="motion-metric-val">{Math.round(report.maxSpliceLagMs)} ms</span>
          </div>
          <div className="motion-metric-cell">
            <span className="motion-metric-label">{t("motion.paramsLabel")}</span>
            <span className="motion-metric-val">
              {report.dissolve === "staggered"
                ? t("motion.dissolveStaggeredShort")
                : t("motion.dissolveLinearShort")}{" "}
              · {report.blendMs}ms
            </span>
          </div>
        </div>
      ) : (
        <span className="card-hint">{t("motion.probeEmptyHint")}</span>
      )}
    </div>
  );

  const activeClipIndex = useMemo(() => {
    if (!activeClip) return 0;
    const idx = clips.findIndex((c) => c.id === activeClip.id);
    return idx >= 0 ? idx : 0;
  }, [clips, activeClip]);

  const clipListboxRoving = useRovingTabindex<HTMLButtonElement>({
    count: clips.length,
    activeIndex: activeClipIndex,
    orientation: "vertical",
    onNavigate: (nextIdx) => {
      const target = clips[nextIdx];
      if (target) setSelectedClipId(target.id);
    },
  });

  return (
    <div className="motion-panel">
      {/* 1. Interactive Preview Stage & Dual Control Modes */}
      <section className="settings-card">
        <div className="card-header">
          <h2 className="card-title">
            <span className="card-dot is-cyan" />
            {t("motion.stageTitle")}
          </h2>
          <div className="motion-card-meta">
            <span className="motion-tag-pill">{activeTheme.name}</span>
            <span className="motion-tag-pill is-accent tabular-nums">v{themeVersion}</span>
          </div>
        </div>

        <div className="motion-stage-toolbar">
          <div className="mode-segment" role="group" aria-label={t("motion.controlModeAria")}>
            <button
              type="button"
              className={`mode-seg-btn${controlMode === "state" ? " is-active" : ""}`}
              {...toggleButtonAriaProps(controlMode === "state")}
              onClick={() => setControlMode("state")}
            >
              {t("motion.modeState")}
            </button>
            <button
              type="button"
              className={`mode-seg-btn${controlMode === "clip" ? " is-active" : ""}`}
              {...toggleButtonAriaProps(controlMode === "clip")}
              onClick={() => {
                clearPreviewRun(true);
                setControlMode("clip");
              }}
            >
              {t("motion.modeClip")}
            </button>
          </div>

          <div className="mode-segment" role="group" aria-label={t("motion.stageBgAria")}>
            <button
              type="button"
              className={`mode-seg-btn${stageBg === "checker" ? " is-active" : ""}`}
              {...toggleButtonAriaProps(stageBg === "checker")}
              onClick={() => setStageBg("checker")}
            >
              {t("motion.bgChecker")}
            </button>
            <button
              type="button"
              className={`mode-seg-btn${stageBg === "white" ? " is-active" : ""}`}
              {...toggleButtonAriaProps(stageBg === "white")}
              onClick={() => setStageBg("white")}
            >
              {t("motion.bgWhite")}
            </button>
          </div>
        </div>

        <div className="motion-stage-toolbar">
          <div className="motion-overlay-toggles" role="group" aria-label={t("motion.overlaysAria")}>
            <button
              type="button"
              className={`motion-chip-toggle${showCrosshair ? " is-active" : ""}`}
              aria-pressed={showCrosshair}
              onClick={() => setShowCrosshair((v) => !v)}
            >
              {t("motion.crosshairToggle", { x: anchorPct.x, y: anchorPct.y })}
            </button>
            <button
              type="button"
              className={`motion-chip-toggle${showBbox ? " is-active" : ""}`}
              aria-pressed={showBbox}
              onClick={() => setShowBbox((v) => !v)}
            >
              {t("motion.bboxToggle")}
            </button>
            <button
              type="button"
              className={`motion-chip-toggle${showOnionSkin ? " is-active" : ""}`}
              aria-pressed={showOnionSkin}
              onClick={() => setShowOnionSkin((v) => !v)}
            >
              {t("motion.onionToggle")}
            </button>
          </div>
        </div>

        <div className="motion-stage-layout">
          {/* Left: Preview Stage */}
          <div className="motion-stage-col">
            <div
              className={`motion-stage-frame is-${stageBg}`}
              style={{ "--pet-anchor": anchorOrigin } as React.CSSProperties}
            >
              {showOnionSkin && idleOnionUrl && !idleOnionIsVideo && (
                <img
                  className="motion-onion-layer"
                  src={idleOnionUrl}
                  alt={t("motion.onionToggle")}
                  draggable={false}
                />
              )}

              <div className="motion-stage-media">
                {controlMode === "state" ? (
                  <PetMediaCrossfade
                    ref={stackRef}
                    src={stateMedia.url}
                    fallbackSrc={stateMedia.fallbackStaticUrl}
                    isVideo={stateMedia.isVideo}
                    loop={stateMedia.loop}
                    playbackKey={transition.clipSeq}
                    clipSeq={transition.clipSeq}
                    transitionMode={transition.transitionMode}
                    preloadUrls={transition.preloadUrls}
                    nextSrc={transition.nextClipUrl}
                    alt={`${activeTheme.name} - ${transition.displayState}`}
                    onMediaEnded={transition.handleClipEnded}
                    onMediaError={transition.handleClipError}
                    debug={mediaDebugOptions}
                  />
                ) : activeClip ? (
                  activeClip.isVideo ? (
                    <video
                      key={activeClip.url}
                      ref={clipVideoRef}
                      className="motion-stage-single-media"
                      src={activeClip.url}
                      autoPlay
                      loop
                      muted
                      playsInline
                      onLoadedMetadata={(e) => {
                        const v = e.currentTarget;
                        v.playbackRate = clipSpeed;
                        setClipDuration(Number.isFinite(v.duration) ? v.duration : 0);
                      }}
                      onTimeUpdate={(e) => {
                        setClipTime(e.currentTarget.currentTime);
                      }}
                      onPlay={() => setClipPlaying(true)}
                      onPause={() => setClipPlaying(false)}
                    />
                  ) : (
                    <img
                      className="motion-stage-single-media"
                      src={activeClip.url}
                      alt={activeClip.file}
                      draggable={false}
                    />
                  )
                ) : null}
              </div>

              {showBbox && (
                <>
                  <div className="motion-overlay-canvas-guide" aria-hidden="true" />
                  {bboxStyle && (
                    <div className="motion-overlay-bbox" style={bboxStyle} aria-hidden="true" />
                  )}
                </>
              )}

              {showCrosshair && (
                <div className="motion-overlay-crosshair" aria-hidden="true">
                  <div className="motion-crosshair-h" style={{ top: `${anchorPct.y}%` }} />
                  <div className="motion-crosshair-v" style={{ left: `${anchorPct.x}%` }} />
                  <div
                    className="motion-crosshair-dot"
                    style={{ left: `${anchorPct.x}%`, top: `${anchorPct.y}%` }}
                  />
                  <span
                    className="motion-crosshair-label tabular-nums"
                    style={{ left: `${anchorPct.x}%`, top: `${anchorPct.y}%` }}
                  >
                    {anchorPct.x}%, {anchorPct.y}%
                  </span>
                </div>
              )}
            </div>

            {controlMode === "state" ? (
              <div className="motion-status-bar tabular-nums">
                <div className="motion-status-item">
                  <span className="motion-status-label">phase</span>
                  <span className="motion-status-value">{transition.phase}</span>
                </div>
                <div className="motion-status-item">
                  <span className="motion-status-label">transitionMode</span>
                  <span className="motion-status-value">{transition.transitionMode}</span>
                </div>
                <div className="motion-status-item">
                  <span className="motion-status-label">{t("motion.currentClip")}</span>
                  <span className="motion-status-value" title={activeClipName}>
                    {activeClipName}
                  </span>
                </div>
                <div className="motion-status-item">
                  <span className="motion-status-label">clipSeq</span>
                  <span className="motion-status-value">#{transition.clipSeq}</span>
                </div>
              </div>
            ) : (
              <div className="motion-status-bar tabular-nums">
                <div className="motion-status-item">
                  <span className="motion-status-label">{t("motion.clipKind")}</span>
                  <span className="motion-status-value">{activeClip?.kind || "—"}</span>
                </div>
                <div className="motion-status-item">
                  <span className="motion-status-label">{t("motion.clipState")}</span>
                  <span className="motion-status-value">{activeClip?.state || "—"}</span>
                </div>
                <div className="motion-status-item">
                  <span className="motion-status-label">{t("motion.fileName")}</span>
                  <span className="motion-status-value" title={activeClip?.file}>
                    {activeClip?.file || "—"}
                  </span>
                </div>
                <div className="motion-status-item">
                  <span className="motion-status-label">{t("motion.fpsBase")}</span>
                  <span className="motion-status-value">{CLIP_FPS} fps</span>
                </div>
              </div>
            )}
          </div>

          {/* Right: Dual Mode Controls */}
          <div className="motion-controls-col">
            {controlMode === "state" ? (
              <>
                <div>
                  <div className="motion-subhead">
                    <span>{t("motion.statesSubhead")}</span>
                    <span className="card-hint">{t("motion.currentState", { state: transition.displayState })}</span>
                  </div>
                  <div className="motion-state-grid">
                    {ALL_STATES.map((st) => {
                      const tr = resolveStateTransitions(activeTheme, st.id, themeVersion);
                      const hasEnter = Boolean(tr.enter);
                      const hasExit = Boolean(tr.exit);
                      const isActive = targetState === st.id;
                      const label = t(st.labelKey);
                      const hideCode =
                        locale === "en" &&
                        normalizeStateToken(label) === normalizeStateToken(st.id);
                      return (
                        <button
                          key={st.id}
                          type="button"
                          title={hideCode ? `${label} (${st.id})` : undefined}
                          className={`motion-state-btn${isActive ? " is-active" : ""}`}
                          {...toggleButtonAriaProps(isActive)}
                          onClick={() => handleSelectState(st.id)}
                        >
                          <span className="motion-state-btn-text">
                            <span>{label}</span>
                            {!hideCode && <span className="motion-state-code">{st.id}</span>}
                          </span>
                          {(hasEnter || hasExit) && (
                            <span className="motion-tr-badges" role="group" aria-label={t("motion.hasTransitionsAria")}>
                              {hasEnter && <span className="motion-tr-badge" title={t("motion.enterTitle")}>E</span>}
                              {hasExit && (
                                <span className="motion-tr-badge is-exit" title={t("motion.exitTitle")}>
                                  X
                                </span>
                              )}
                            </span>
                          )}
                        </button>
                      );
                    })}
                  </div>
                </div>

                <div>
                  <div className="motion-subhead">
                    <span>{t("motion.scenariosSubhead")}</span>
                    {isPreviewRunning ? (
                      <button
                        type="button"
                        className="btn btn-ghost"
                        onClick={() => clearPreviewRun(true)}
                      >
                        {t("common.stop")}
                      </button>
                    ) : (
                      <span className="card-hint">{t("motion.scenariosHint")}</span>
                    )}
                  </div>
                  <div className="motion-scenario-grid">
                    {SCENARIO_ORDER.map((id) => {
                      const isSelected = selectedScenario === id;
                      return (
                        <button
                          key={id}
                          type="button"
                          className={`motion-scenario-btn${isSelected ? " is-active" : ""}`}
                          {...toggleButtonAriaProps(isSelected)}
                          onClick={() => startPreviewScenario(id, false)}
                        >
                          <span>{scenarioLabel(id)}</span>
                          <span className="motion-state-code tabular-nums">
                            {Math.round(computeScenarioTotalMs(id) / 100) / 10}s
                          </span>
                        </button>
                      );
                    })}
                  </div>
                  {isPreviewRunning && runningScenarioLabel && (
                    <div className="motion-scenario-running-note" style={{ marginTop: 6 }}>
                      {t("motion.replaying", { label: runningScenarioLabel })}
                    </div>
                  )}
                </div>
              </>
            ) : (
              <>
                <div>
                  <div className="motion-subhead">
                    <span>{t("motion.allClipsSubhead", { count: clips.length })}</span>
                    <span className="card-hint">loop / enter / exit</span>
                  </div>
                  <div className="motion-clip-list" role="listbox" aria-label={t("motion.selectClipAria")}>
                    {clips.map((clip, idx) => (
                      <button
                        key={clip.id}
                        type="button"
                        role="option"
                        aria-selected={activeClip?.id === clip.id}
                        className={`motion-clip-item${activeClip?.id === clip.id ? " is-active" : ""}`}
                        {...clipListboxRoving.getItemProps(idx)}
                        onClick={() => setSelectedClipId(clip.id)}
                      >
                        <span className={`motion-clip-kind is-${clip.kind}`}>{clip.kind}</span>
                        <span className="motion-clip-name" title={clip.file}>
                          {clip.file}
                        </span>
                        <span className="motion-clip-state">{clip.state}</span>
                      </button>
                    ))}
                  </div>
                </div>

                <div className="motion-transport">
                  <div className="motion-transport-row">
                    <div className="motion-transport-btns">
                      <button
                        type="button"
                        className="btn"
                        disabled={!activeClip?.isVideo}
                        onClick={() => handleStepFrame(-1)}
                        title={t("motion.prevFrameTitle")}
                      >
                        {t("motion.prevFrameBtn")}
                      </button>
                      <button
                        type="button"
                        className="btn btn-primary"
                        disabled={!activeClip?.isVideo}
                        onClick={handleToggleClipPlay}
                      >
                        {clipPlaying ? t("common.pause") : t("common.play")}
                      </button>
                      <button
                        type="button"
                        className="btn"
                        disabled={!activeClip?.isVideo}
                        onClick={() => handleStepFrame(1)}
                        title={t("motion.nextFrameTitle")}
                      >
                        {t("motion.nextFrameBtn")}
                      </button>
                    </div>

                    <div className="mode-segment" role="group" aria-label={t("motion.speedAria")}>
                      {SPEED_OPTIONS.map((spd) => (
                        <button
                          key={spd}
                          type="button"
                          className={`mode-seg-btn${clipSpeed === spd ? " is-active" : ""}`}
                          {...toggleButtonAriaProps(clipSpeed === spd)}
                          onClick={() => setClipSpeed(spd)}
                        >
                          {spd}x
                        </button>
                      ))}
                    </div>
                  </div>

                  <input
                    type="range"
                    className="motion-scrubber"
                    aria-label={t("motion.scrubberAria")}
                    disabled={!activeClip?.isVideo || clipDuration <= 0}
                    min={0}
                    max={clipDuration > 0 ? clipDuration : 1}
                    step={FRAME_STEP_SEC}
                    value={Math.min(clipTime, clipDuration > 0 ? clipDuration : 1)}
                    style={{
                      "--slider-pct": `${
                        clipDuration > 0
                          ? Math.round((Math.min(clipTime, clipDuration) / clipDuration) * 100)
                          : 0
                      }%`,
                    } as React.CSSProperties}
                    onChange={(e) => handleScrubClip(Number(e.target.value))}
                  />

                  <div className="motion-time-row tabular-nums">
                    <span>
                      {t("motion.frameCounter", {
                        cur: currentFrameIdx,
                        total: totalFrameCount > 0 ? ` / ${totalFrameCount}` : "",
                      })}
                    </span>
                    <span>
                      {formatSecondsCompact(clipTime)} / {formatSecondsCompact(clipDuration)}
                    </span>
                  </div>
                </div>
              </>
            )}
          </div>
        </div>
      </section>

      {/* 2. Preview-only Tuning Bar */}
      <section className="settings-card">
        <div className="card-header">
          <h2 className="card-title">
            <span className="card-dot" />
            {t("motion.tuningTitle")}
          </h2>
          <span className="card-hint">{t("motion.tuningHint")}</span>
        </div>

        <div className="motion-tuning-grid">
          <div className="motion-tuning-row">
            <div className="setting-info">
              <span className="setting-name">{t("motion.blendMsName")}</span>
              <span className="setting-desc">{t("motion.blendMsDesc")}</span>
            </div>
            <div className="motion-tuning-slider-wrap">
              <input
                type="range"
                className="motion-tuning-slider"
                aria-label={t("motion.blendMsAria")}
                min={0}
                max={200}
                step={5}
                value={blendMs}
                style={{
                  "--slider-pct": `${Math.round((blendMs / 200) * 100)}%`,
                } as React.CSSProperties}
                onChange={(e) => setBlendMs(Number(e.target.value))}
              />
              <span className="motion-tuning-val tabular-nums">{blendMs} ms</span>
            </div>
          </div>

          <div className="motion-tuning-row">
            <div className="setting-info">
              <span className="setting-name">{t("motion.dissolveName")}</span>
              <span className="setting-desc">{t("motion.dissolveDesc")}</span>
            </div>
            <div className="mode-segment" role="group" aria-label={t("motion.dissolveAria")}>
              <button
                type="button"
                className={`mode-seg-btn${dissolve === "staggered" ? " is-active" : ""}`}
                {...toggleButtonAriaProps(dissolve === "staggered")}
                onClick={() => setDissolve("staggered")}
              >
                {t("motion.dissolveStaggered")}
              </button>
              <button
                type="button"
                className={`mode-seg-btn${dissolve === "linear" ? " is-active" : ""}`}
                {...toggleButtonAriaProps(dissolve === "linear")}
                onClick={() => setDissolve("linear")}
              >
                {t("motion.dissolveLinear")}
              </button>
            </div>
          </div>

          <div className="motion-tuning-note">{t("motion.tuningNote")}</div>
        </div>
      </section>

      {/* 3. Automated Diagnostics */}
      <section className="settings-card">
        <div className="card-header">
          <h2 className="card-title">
            <span className="card-dot is-amber" />
            {t("motion.diagTitle")}
          </h2>
          <span className="card-hint">
            {t("motion.currentScenario", { label: scenarioLabel(selectedScenario) })}
          </span>
        </div>

        <div className="motion-diag-actions">
          <button
            type="button"
            className="btn"
            disabled={scanningAlign}
            onClick={() => void handleRunAlignmentScan()}
          >
            {scanningAlign
              ? t("motion.scanning", {
                  progress: alignProgress ? `${alignProgress.done}/${alignProgress.total}` : "…",
                })
              : t("motion.scanBtn")}
          </button>
          <button
            type="button"
            className="btn btn-primary"
            disabled={isPreviewRunning}
            onClick={() => startPreviewScenario(selectedScenario, true)}
          >
            {isPreviewRunning ? t("motion.previewRunning") : t("motion.previewRunBtn")}
          </button>
          {!petRehearsalBusy ? (
            <button
              type="button"
              className="btn"
              onClick={() => void handleRunPetRehearsal()}
            >
              {t("motion.petRunBtn")}
            </button>
          ) : (
            <button
              type="button"
              className="btn btn-danger-ghost"
              onClick={() => void handleAbortPetRehearsal()}
            >
              {t("motion.petAbortBtn")}
            </button>
          )}
          <button type="button" className="btn" onClick={() => void handleCopyReportJson()}>
            {t("motion.copyJsonBtn")}
          </button>
        </div>

        {copyFeedback && !onToast && (
          <div className="motion-banner">{copyFeedback}</div>
        )}

        {petRehearsalBanner && (
          <div
            className={`motion-banner${
              petRehearsalBanner.kind === "error"
                ? " is-error"
                : petRehearsalBanner.kind === "warn"
                  ? " is-warn"
                  : petRehearsalBanner.kind === "ok"
                    ? " is-ok"
                    : ""
            }`}
          >
            <span>{petRehearsalBanner.text}</span>
            <button
              type="button"
              className="btn btn-ghost"
              onClick={() => setPetRehearsalBanner(null)}
            >
              {t("common.close")}
            </button>
          </div>
        )}

        {alignError && (
          <div className="motion-banner is-error">
            <span>{t("motion.scanError", { err: alignError })}</span>
          </div>
        )}

        <div className="motion-probe-grid">
          {renderProbeCard(t("motion.previewReportTitle"), previewProbeReport)}
          {renderProbeCard(t("motion.petReportTitle"), petProbeReport)}
        </div>

        {alignResults && (
          <>
            <div className="motion-subhead">
              <span>{t("motion.alignResultsHead", { count: alignResults.length })}</span>
              <span className="motion-grade-badge is-warn">{t("motion.alignApproxBadge")}</span>
            </div>
            {alignResults.length === 0 ? (
              <div className="motion-banner">{t("motion.alignNoTransitions")}</div>
            ) : (
              <div className="motion-table-wrap">
                <table className="motion-align-table">
                  <thead>
                    <tr>
                      <th>{t("motion.colBoundary")}</th>
                      <th>dx</th>
                      <th>dy</th>
                      <th>IoU</th>
                      <th>{t("motion.colGrade")}</th>
                    </tr>
                  </thead>
                  <tbody>
                    {alignResults.map((row) => (
                      <tr
                        key={row.id}
                        className="motion-align-row"
                        title={t("motion.alignRowTitle")}
                        onClick={() => handleInspectBoundaryRow(row)}
                      >
                        <td>
                          <span className="motion-align-boundary">{row.label}</span>
                          <span className="motion-align-sub">
                            {extractFileName(row.fromClip, inlinePreviewLabel)} →{" "}
                            {extractFileName(row.toClip, inlinePreviewLabel)}
                          </span>
                        </td>
                        <td className="tabular-nums">
                          {row.comparison ? `${row.comparison.dx.toFixed(1)} px` : "—"}
                        </td>
                        <td className="tabular-nums">
                          {row.comparison ? `${row.comparison.dy.toFixed(1)} px` : "—"}
                        </td>
                        <td className="tabular-nums">
                          {row.comparison ? row.comparison.iou.toFixed(3) : row.error || "—"}
                        </td>
                        <td>
                          {row.comparison ? (
                            <span className={`motion-grade-badge is-${row.comparison.grade}`}>
                              {formatGradeLabel(row.comparison.grade)}
                            </span>
                          ) : (
                            <span className="motion-grade-badge is-fail">{t("motion.alignFailed")}</span>
                          )}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
            <div className="motion-diag-footnote">{t("motion.alignFootnote")}</div>
          </>
        )}
      </section>
    </div>
  );
};

import type { PetVisualState, ThemeManifest } from "../types";
import { resolveStateMedia, resolveStateTransitions } from "./theme";

/* -------------------------------------------------------------------------- */
/*  Shared Types                                                              */
/* -------------------------------------------------------------------------- */

export interface AlphaBBox {
  x0: number;
  y0: number;
  x1: number;
  y1: number;
  width: number;
  height: number;
}

export interface AlphaFrameAnalysis {
  width: number;
  height: number;
  bbox: AlphaBBox | null;
  footX: number;
  footY: number;
  centroidX: number;
  centroidY: number;
  fgPixels: number;
  coreAlpha: number;
}

export type AuditGrade = "ok" | "warn" | "fail";

export interface FrameComparison {
  /** Foot-anchor X delta (b - a), scaled to canvasSize. */
  dx: number;
  /** Foot-anchor Y delta (b - a), scaled to canvasSize. */
  dy: number;
  /** BBox width delta (b - a), scaled to canvasSize. */
  dw: number;
  /** BBox height delta (b - a), scaled to canvasSize. */
  dh: number;
  /** Foreground alpha>10 IoU in [0, 1]. */
  iou: number;
  /** Combined shift magnitude in canvasSize pixels. */
  shiftPx: number;
  grade: AuditGrade;
}

export interface AlignmentBoundaryResult {
  id: string;
  label: string;
  category: "loop-exit" | "exit-idle" | "idle-enter" | "enter-loop" | "cross-hub";
  fromState: PetVisualState;
  toState: PetVisualState;
  fromClip: string;
  toClip: string;
  approximate: boolean;
  comparison: FrameComparison | null;
  error?: string;
}

export interface RuntimeSwapRecord {
  fromSrc: string;
  toSrc: string;
  mode: string;
  at: number;
  firstVisibleAt?: number;
  spliceLagMs?: number;
}

export interface RuntimeFrameSample {
  t: number;
  coreAlpha: number;
  blank: boolean;
  footX: number;
  footY: number;
  footJumpPx: number;
  bbox: AlphaBBox | null;
  activeSrcs: string[];
  activeOpacities: number[];
}

export interface RuntimeProbeSummary {
  source: "model" | "composited";
  scenarioId: string;
  dissolve: "staggered" | "linear";
  blendMs: number;
  totalFrames: number;
  blankFrames: number;
  minCoreAlpha: number;
  minCoreAlphaAt: number | null;
  maxFootJumpPx: number;
  maxFootJumpAt: number | null;
  maxSpliceLagMs: number;
  rewindCount?: number;
  swaps: RuntimeSwapRecord[];
  samples: RuntimeFrameSample[];
  grade: AuditGrade;
  aborted?: boolean;
  abortReason?: string;
}

export type MotionScenarioId = "full-cycle" | "rapid" | "pause-resume" | "poke-mid";

export interface MotionScenarioStep {
  state: PetVisualState;
  /** Wait duration (ms) BEFORE applying `state`. */
  delayMs: number;
  label?: string;
}

export interface MotionDebugCommandPayload {
  action: "run-scenario" | "abort";
  runId: string;
  scenario?: MotionScenarioId;
  dissolve?: "staggered" | "linear";
  blendMs?: number;
}

export interface MotionDebugReportPayload {
  ok: boolean;
  runId: string;
  scenario?: MotionScenarioId;
  aborted?: boolean;
  reason?: string;
  summary?: RuntimeProbeSummary;
}

/* -------------------------------------------------------------------------- */
/*  Predefined Verification Scenarios                                         */
/* -------------------------------------------------------------------------- */

export const MOTION_SCENARIOS: Record<
  MotionScenarioId,
  { label: string; steps: MotionScenarioStep[] }
> = {
  "full-cycle": {
    label: "完整番茄链",
    steps: [
      { state: "idle", delayMs: 0, label: "idle" },
      { state: "focus", delayMs: 500, label: "idle → focus" },
      { state: "celebrate", delayMs: 2200, label: "focus → celebrate" },
      { state: "break", delayMs: 5200, label: "celebrate → break" },
      { state: "idle", delayMs: 2600, label: "break → idle" },
      { state: "idle", delayMs: 2200, label: "settle" },
    ],
  },
  rapid: {
    label: "快速连点",
    steps: [
      { state: "focus", delayMs: 0, label: "focus" },
      { state: "break", delayMs: 2200, label: "focus → break (exit)" },
      { state: "focus", delayMs: 300, label: "retarget → focus" },
      { state: "idle", delayMs: 2500, label: "settle → idle" },
      { state: "focus", delayMs: 2200, label: "idle → focus (enter)" },
      { state: "break", delayMs: 200, label: "cancel enter → break" },
      { state: "break", delayMs: 2500, label: "settle" },
    ],
  },
  "pause-resume": {
    label: "暂停/恢复",
    steps: [
      { state: "focus", delayMs: 0, label: "focus" },
      { state: "paused", delayMs: 1500, label: "focus → paused (instant)" },
      { state: "focus", delayMs: 600, label: "paused → focus (instant)" },
      { state: "idle", delayMs: 800, label: "focus → idle" },
      { state: "idle", delayMs: 1800, label: "settle" },
    ],
  },
  "poke-mid": {
    label: "过渡中途戳一戳",
    steps: [
      { state: "idle", delayMs: 0, label: "idle" },
      { state: "focus", delayMs: 500, label: "idle → focus (enter)" },
      { state: "poke", delayMs: 300, label: "poke mid-enter" },
      { state: "focus", delayMs: 600, label: "return focus loop" },
      { state: "idle", delayMs: 1200, label: "focus → idle" },
      { state: "idle", delayMs: 1800, label: "settle" },
    ],
  },
};

/* -------------------------------------------------------------------------- */
/*  Alpha Mask & Frame Analysis Helpers                                       */
/* -------------------------------------------------------------------------- */

/**
 * Erodes the alpha > 200 foreground mask by `erodePx` pixels (square kernel via
 * separable prefix sums in O(W*H)) so coreAlpha reflects interior opaque pixels
 * unaffected by anti-aliased sprite edges.
 */
export function buildCoreMask(imageData: ImageData, erodePx = 4): Uint8Array {
  const { width, height, data } = imageData;
  const total = width * height;
  const r = Math.max(0, Math.floor(erodePx));
  const out = new Uint8Array(total);
  if (total === 0) return out;

  if (r === 0) {
    for (let i = 0; i < total; i++) {
      out[i] = data[i * 4 + 3] > 200 ? 1 : 0;
    }
    return out;
  }

  // Horizontal pass: tmp[y*w + x] = 1 iff all pixels in [x-r, x+r] have alpha > 200
  const tmp = new Uint8Array(total);
  for (let y = 0; y < height; y++) {
    const rowOff = y * width;
    let run = 0;
    const win = r * 2 + 1;
    // Out-of-bounds pixels count as non-opaque (0) so edges erode inward safely
    for (let x = -r; x < width + r; x++) {
      if (x + r < width) {
        if (data[(rowOff + x + r) * 4 + 3] > 200) run++;
      }
      if (x - r - 1 >= 0) {
        if (data[(rowOff + x - r - 1) * 4 + 3] > 200) run--;
      }
      if (x >= 0 && x < width && x >= r && x < width - r && run === win) {
        tmp[rowOff + x] = 1;
      }
    }
  }

  // Vertical pass on tmp
  const win = r * 2 + 1;
  for (let x = 0; x < width; x++) {
    let run = 0;
    for (let y = -r; y < height + r; y++) {
      if (y + r < height) {
        run += tmp[(y + r) * width + x];
      }
      if (y - r - 1 >= 0) {
        run -= tmp[(y - r - 1) * width + x];
      }
      if (y >= 0 && y < height && y >= r && y < height - r && run === win) {
        out[y * width + x] = 1;
      }
    }
  }

  return out;
}

/**
 * Analyzes an RGBA ImageData frame for foreground bounding box (alpha > 10),
 * foot anchor (midpoint of lowest row with alpha > 128), centroid, and interior
 * coreAlpha (0..1) evaluated over `coreMask` (or an auto-eroded mask if omitted).
 */
export function analyzeAlphaFrame(
  imageData: ImageData,
  coreMask?: Uint8Array,
): AlphaFrameAnalysis {
  const { width, height, data } = imageData;
  let x0 = width;
  let y0 = height;
  let x1 = -1;
  let y1 = -1;
  let fgPixels = 0;
  let sumX = 0;
  let sumY = 0;

  let footY = -1;
  let footMinX = width;
  let footMaxX = -1;

  for (let y = 0; y < height; y++) {
    const rowOff = y * width;
    for (let x = 0; x < width; x++) {
      const a = data[(rowOff + x) * 4 + 3];
      if (a > 10) {
        fgPixels++;
        sumX += x;
        sumY += y;
        if (x < x0) x0 = x;
        if (x > x1) x1 = x;
        if (y < y0) y0 = y;
        if (y > y1) y1 = y;

        if (a > 128) {
          if (y > footY) {
            footY = y;
            footMinX = x;
            footMaxX = x;
          } else if (y === footY) {
            if (x < footMinX) footMinX = x;
            if (x > footMaxX) footMaxX = x;
          }
        }
      }
    }
  }

  const bbox: AlphaBBox | null =
    fgPixels > 0
      ? { x0, y0, x1, y1, width: x1 - x0 + 1, height: y1 - y0 + 1 }
      : null;

  let coreAlpha = 0;
  if (fgPixels > 0) {
    const mask = coreMask && coreMask.length === width * height ? coreMask : buildCoreMask(imageData, 4);
    let maskSum = 0;
    let maskCount = 0;
    for (let i = 0; i < mask.length; i++) {
      if (mask[i]) {
        maskSum += data[i * 4 + 3] / 255;
        maskCount++;
      }
    }
    if (maskCount > 0) {
      coreAlpha = maskSum / maskCount;
    } else {
      // Tiny sprites with no eroded core fall back to max alpha normalized
      let maxA = 0;
      for (let i = 3; i < data.length; i += 4) {
        if (data[i] > maxA) maxA = data[i];
      }
      coreAlpha = maxA / 255;
    }
  }

  return {
    width,
    height,
    bbox,
    footX: footY >= 0 ? (footMinX + footMaxX) / 2 : Number.NaN,
    footY: footY >= 0 ? footY : Number.NaN,
    centroidX: fgPixels > 0 ? sumX / fgPixels : Number.NaN,
    centroidY: fgPixels > 0 ? sumY / fgPixels : Number.NaN,
    fgPixels,
    coreAlpha,
  };
}

/**
 * Compares two RGBA frames scaled to `canvasSize` (default 640px).
 * - `dx`, `dy`: foot-anchor delta `(b.foot - a.foot) * scale`.
 * - `dw`, `dh`: bounding-box size delta `(b.bbox - a.bbox) * scale`.
 * - `iou`: alpha > 10 mask intersection-over-union.
 * - `shiftPx`: `max(hypot(dx, dy), hypot(dw, dh) * 0.5)`.
 * - Grading: `ok` (iou >= 0.97 && shiftPx <= 4), `fail` (iou < 0.85 || shiftPx > 16), else `warn`.
 */
export function compareFrames(
  a: ImageData,
  b: ImageData,
  canvasSize = 640,
): FrameComparison {
  const infoA = analyzeAlphaFrame(a);
  const infoB = analyzeAlphaFrame(b);

  const w = Math.min(a.width, b.width);
  const h = Math.min(a.height, b.height);
  let inter = 0;
  let union = 0;

  for (let y = 0; y < h; y++) {
    const offA = y * a.width * 4;
    const offB = y * b.width * 4;
    for (let x = 0; x < w; x++) {
      const fgA = a.data[offA + x * 4 + 3] > 10;
      const fgB = b.data[offB + x * 4 + 3] > 10;
      if (fgA || fgB) {
        union++;
        if (fgA && fgB) inter++;
      }
    }
  }

  const iou = union === 0 ? 1 : inter / union;
  const scaleX = a.width > 0 ? canvasSize / a.width : 1;
  const scaleY = a.height > 0 ? canvasSize / a.height : 1;

  const dx =
    Number.isFinite(infoA.footX) && Number.isFinite(infoB.footX)
      ? (infoB.footX - infoA.footX) * scaleX
      : 0;
  const dy =
    Number.isFinite(infoA.footY) && Number.isFinite(infoB.footY)
      ? (infoB.footY - infoA.footY) * scaleY
      : 0;
  const dw =
    infoA.bbox && infoB.bbox ? (infoB.bbox.width - infoA.bbox.width) * scaleX : 0;
  const dh =
    infoA.bbox && infoB.bbox ? (infoB.bbox.height - infoA.bbox.height) * scaleY : 0;

  const shiftPx = Math.max(Math.hypot(dx, dy), Math.hypot(dw, dh) * 0.5);

  let grade: AuditGrade = "warn";
  if (iou >= 0.97 && shiftPx <= 4) {
    grade = "ok";
  } else if (iou < 0.85 || shiftPx > 16) {
    grade = "fail";
  }

  return {
    dx: Math.round(dx * 100) / 100,
    dy: Math.round(dy * 100) / 100,
    dw: Math.round(dw * 100) / 100,
    dh: Math.round(dh * 100) / 100,
    iou: Math.round(iou * 10000) / 10000,
    shiftPx: Math.round(shiftPx * 100) / 100,
    grade,
  };
}

/* -------------------------------------------------------------------------- */
/*  Runtime Probe (Model Compositor over `.pet-media-stack`)                  */
/* -------------------------------------------------------------------------- */

function drawMediaContainBottom(
  ctx: CanvasRenderingContext2D,
  media: HTMLVideoElement | HTMLImageElement,
  targetW: number,
  targetH: number,
): boolean {
  const natW =
    media instanceof HTMLVideoElement ? media.videoWidth : media.naturalWidth;
  const natH =
    media instanceof HTMLVideoElement ? media.videoHeight : media.naturalHeight;
  if (!natW || !natH) return false;
  if (media instanceof HTMLVideoElement && media.readyState < 2) return false;
  if (media instanceof HTMLImageElement && !media.complete) return false;

  const scale = Math.min(targetW / natW, targetH / natH);
  const drawW = natW * scale;
  const drawH = natH * scale;
  const drawX = (targetW - drawW) / 2;
  const drawY = targetH - drawH; // object-position: center bottom

  try {
    ctx.drawImage(media, drawX, drawY, drawW, drawH);
    return true;
  } catch {
    return false;
  }
}

export interface RuntimeProbeOptions {
  scenarioId: string;
  dissolve: "staggered" | "linear";
  blendMs: number;
  sampleSize?: number;
  canvasSize?: number;
  keepSamples?: boolean;
}

export interface RuntimeProbeHandle {
  recordSwap: (e: {
    fromSrc: string;
    toSrc: string;
    mode: string;
    at: number;
  }) => void;
  getLatestFrame: () => RuntimeFrameSample | null;
  stop: (meta?: { aborted?: boolean; reason?: string }) => RuntimeProbeSummary;
}

/**
 * Samples `.pet-media-slot` children of `stackEl` in rAF, composites them on an
 * offscreen canvas (default 160x160) using `source-over` with computed CSS opacity
 * and z-index stacking order, and tracks `coreAlpha`, `blank`, `footJumpPx`, and
 * `spliceLagMs`. Returns `source: "model"` summaries.
 */
export function createRuntimeProbe(
  stackEl: HTMLElement,
  opts: RuntimeProbeOptions,
): RuntimeProbeHandle {
  const size = opts.sampleSize ?? 160;
  const canvasSize = opts.canvasSize ?? 640;
  const keepSamples = opts.keepSamples !== false;
  const erodePx = Math.max(2, Math.round((size / canvasSize) * 12));

  const compCanvas = document.createElement("canvas");
  compCanvas.width = size;
  compCanvas.height = size;
  const compCtx = compCanvas.getContext("2d", { willReadFrequently: true });

  const layerCanvas = document.createElement("canvas");
  layerCanvas.width = size;
  layerCanvas.height = size;
  const layerCtx = layerCanvas.getContext("2d", { willReadFrequently: true });

  const swaps: RuntimeSwapRecord[] = [];
  const samples: RuntimeFrameSample[] = [];
  let latestFrame: RuntimeFrameSample | null = null;

  let settledCoreMask: Uint8Array | null = null;
  let prevFootX = Number.NaN;
  let prevFootY = Number.NaN;
  let totalFrames = 0;
  let blankFrames = 0;
  let minCoreAlpha = 1;
  let minCoreAlphaAt: number | null = null;
  let maxFootJumpPx = 0;
  let maxFootJumpAt: number | null = null;
  let maxSpliceLagMs = 0;
  let rewindCount = 0;
  const maxVideoTimeByEl = new WeakMap<HTMLVideoElement, number>();

  let stopped = false;
  let rafId: number | null = null;
  const startAt = performance.now();

  const sampleOnce = () => {
    if (stopped || !compCtx || !layerCtx) return;

    const now = performance.now();
    const relT = Math.round(now - startAt);
    const slotEls = Array.from(
      stackEl.querySelectorAll<HTMLElement>(".pet-media-slot"),
    );

    const layers: Array<{
      media: HTMLVideoElement | HTMLImageElement;
      src: string;
      opacity: number;
      zIndex: number;
      domOrder: number;
    }> = [];

    slotEls.forEach((slotEl, domOrder) => {
      const media = slotEl.querySelector<HTMLVideoElement | HTMLImageElement>(
        "video, img",
      );
      if (!media) return;
      const slotStyle = window.getComputedStyle(slotEl);
      const mediaStyle = window.getComputedStyle(media);
      const slotOp = Number.parseFloat(slotStyle.opacity);
      const mediaOp = Number.parseFloat(mediaStyle.opacity);
      const opacity =
        (Number.isFinite(slotOp) ? slotOp : 1) *
        (Number.isFinite(mediaOp) ? mediaOp : 1);
      if (opacity <= 0.002) return;

      const zRaw = Number.parseInt(slotStyle.zIndex, 10);
      const zIndex = Number.isFinite(zRaw) ? zRaw : 0;
      const src = media.currentSrc || media.getAttribute("src") || "";

      // Regression guard: non-looping videos (enter/exit/one-shot clips) must never rewind
      // back to frame 0 while still visible (e.g. calling play() on an ended video).
      if (media instanceof HTMLVideoElement && !media.loop && opacity > 0.05) {
        const ct = media.currentTime;
        const prevMax = maxVideoTimeByEl.get(media) ?? -1;
        if (prevMax > 0.25 && ct < prevMax - 0.15) {
          rewindCount++;
        }
        if (ct > prevMax) {
          maxVideoTimeByEl.set(media, ct);
        }
      }

      layers.push({ media, src, opacity, zIndex, domOrder });
    });

    layers.sort((a, b) => a.zIndex - b.zIndex || a.domOrder - b.domOrder);

    compCtx.clearRect(0, 0, size, size);
    compCtx.globalCompositeOperation = "source-over";

    const activeSrcs: string[] = [];
    const activeOpacities: number[] = [];
    const drawnMasks: Uint8Array[] = [];
    let drawnCount = 0;

    for (const layer of layers) {
      layerCtx.clearRect(0, 0, size, size);
      layerCtx.globalAlpha = 1;
      const ok = drawMediaContainBottom(layerCtx, layer.media, size, size);
      if (!ok) continue;

      if (layers.length >= 2) {
        const layerImg = layerCtx.getImageData(0, 0, size, size);
        drawnMasks.push(buildCoreMask(layerImg, erodePx));
      }

      compCtx.globalAlpha = Math.max(0, Math.min(1, layer.opacity));
      compCtx.drawImage(layerCanvas, 0, 0);
      activeSrcs.push(layer.src);
      activeOpacities.push(Math.round(layer.opacity * 1000) / 1000);
      drawnCount++;
    }
    compCtx.globalAlpha = 1;

    // Resolve pending spliceLagMs once the incoming src is actually drawn & visible
    for (let i = swaps.length - 1; i >= 0; i--) {
      const sw = swaps[i];
      if (sw.firstVisibleAt !== undefined) continue;
      if (sw.toSrc && activeSrcs.some((s) => s === sw.toSrc || s.endsWith(sw.toSrc))) {
        const idx = activeSrcs.findIndex((s) => s === sw.toSrc || s.endsWith(sw.toSrc));
        if (idx >= 0 && activeOpacities[idx] > 0.05) {
          sw.firstVisibleAt = now;
          sw.spliceLagMs = Math.max(0, Math.round(now - sw.at));
          if (sw.spliceLagMs > maxSpliceLagMs) {
            maxSpliceLagMs = sw.spliceLagMs;
          }
        }
      }
    }

    const img = compCtx.getImageData(0, 0, size, size);
    // Pick core mask: during 2-layer overlap, measure over the intersection of both
    // layers' interior opaque masks so staggered (1.0) vs linear (~0.75) separates cleanly.
    let evalMask: Uint8Array | undefined;
    if (drawnMasks.length >= 2) {
      const m0 = drawnMasks[0];
      const m1 = drawnMasks[1];
      const inter = new Uint8Array(m0.length);
      let interCount = 0;
      for (let i = 0; i < inter.length; i++) {
        if (m0[i] && m1[i]) {
          inter[i] = 1;
          interCount++;
        }
      }
      if (interCount > 20) {
        evalMask = inter;
      } else if (settledCoreMask) {
        evalMask = settledCoreMask;
      }
    } else if (settledCoreMask) {
      evalMask = settledCoreMask;
    }

    const analysis = analyzeAlphaFrame(img, evalMask);
    const blank = drawnCount === 0 || analysis.fgPixels === 0;

    if (!blank && drawnCount === 1 && activeOpacities[0] >= 0.98) {
      settledCoreMask = buildCoreMask(img, erodePx);
    }

    const scale = canvasSize / size;
    const footX = Number.isFinite(analysis.footX) ? analysis.footX * scale : Number.NaN;
    const footY = Number.isFinite(analysis.footY) ? analysis.footY * scale : Number.NaN;
    const footJumpPx =
      Number.isFinite(prevFootX) &&
      Number.isFinite(prevFootY) &&
      Number.isFinite(footX) &&
      Number.isFinite(footY)
        ? Math.hypot(footX - prevFootX, footY - prevFootY)
        : 0;

    if (Number.isFinite(footX) && Number.isFinite(footY)) {
      prevFootX = footX;
      prevFootY = footY;
    }

    totalFrames++;
    if (blank) {
      blankFrames++;
    }
    const coreAlpha = blank ? 0 : Math.round(analysis.coreAlpha * 10000) / 10000;
    if (coreAlpha < minCoreAlpha) {
      minCoreAlpha = coreAlpha;
      minCoreAlphaAt = relT;
    }
    if (footJumpPx > maxFootJumpPx) {
      maxFootJumpPx = footJumpPx;
      maxFootJumpAt = relT;
    }

    const bboxScaled: AlphaBBox | null = analysis.bbox
      ? {
          x0: Math.round(analysis.bbox.x0 * scale),
          y0: Math.round(analysis.bbox.y0 * scale),
          x1: Math.round(analysis.bbox.x1 * scale),
          y1: Math.round(analysis.bbox.y1 * scale),
          width: Math.round(analysis.bbox.width * scale),
          height: Math.round(analysis.bbox.height * scale),
        }
      : null;

    const sample: RuntimeFrameSample = {
      t: relT,
      coreAlpha,
      blank,
      footX: Number.isFinite(footX) ? Math.round(footX * 10) / 10 : Number.NaN,
      footY: Number.isFinite(footY) ? Math.round(footY * 10) / 10 : Number.NaN,
      footJumpPx: Math.round(footJumpPx * 10) / 10,
      bbox: bboxScaled,
      activeSrcs,
      activeOpacities,
    };

    latestFrame = sample;
    if (keepSamples) {
      samples.push(sample);
    }

    rafId = window.requestAnimationFrame(sampleOnce);
  };

  rafId = window.requestAnimationFrame(sampleOnce);

  return {
    recordSwap: (e) => {
      swaps.push({
        fromSrc: e.fromSrc,
        toSrc: e.toSrc,
        mode: e.mode,
        at: e.at,
      });
    },
    getLatestFrame: () => latestFrame,
    stop: (meta) => {
      stopped = true;
      if (rafId !== null) {
        window.cancelAnimationFrame(rafId);
        rafId = null;
      }

      const finalMinAlpha = totalFrames === 0 ? 1 : Math.round(minCoreAlpha * 10000) / 10000;
      const finalMaxJump = Math.round(maxFootJumpPx * 10) / 10;

      let grade: AuditGrade = "ok";
      if (blankFrames > 0 || rewindCount > 0 || finalMinAlpha < 0.9) {
        grade = "fail";
      } else if (finalMinAlpha < 0.95 || finalMaxJump > 16) {
        grade = "warn";
      }

      return {
        source: "model",
        scenarioId: opts.scenarioId,
        dissolve: opts.dissolve,
        blendMs: opts.blendMs,
        totalFrames,
        blankFrames,
        minCoreAlpha: finalMinAlpha,
        minCoreAlphaAt,
        maxFootJumpPx: finalMaxJump,
        maxFootJumpAt,
        maxSpliceLagMs,
        rewindCount,
        swaps,
        samples: keepSamples ? samples : [],
        grade,
        aborted: meta?.aborted,
        abortReason: meta?.reason,
      };
    },
  };
}

/* -------------------------------------------------------------------------- */
/*  Browser-side Approximate Theme Transition Alignment Scanner               */
/* -------------------------------------------------------------------------- */

const TRANSITION_STATES_ORDER: PetVisualState[] = [
  "focus",
  "focus-end",
  "break",
  "long-break",
  "celebrate",
];

const CROSS_HUB_PAIRS: Array<[PetVisualState, PetVisualState]> = [
  ["focus", "celebrate"],
  ["celebrate", "break"],
  ["focus", "break"],
  ["break", "focus"],
  ["focus", "focus-end"],
  ["focus-end", "celebrate"],
  ["celebrate", "long-break"],
  ["long-break", "focus"],
];

interface ExtractedClipFrames {
  first: ImageData;
  last: ImageData;
}

function captureVideoAt(
  video: HTMLVideoElement,
  timeSec: number,
  canvas: HTMLCanvasElement,
  ctx: CanvasRenderingContext2D,
): Promise<ImageData> {
  return new Promise((resolve, reject) => {
    const cleanup = () => {
      video.removeEventListener("seeked", onSeeked);
      video.removeEventListener("error", onError);
      window.clearTimeout(timer);
    };
    const onSeeked = () => {
      cleanup();
      ctx.clearRect(0, 0, canvas.width, canvas.height);
      const ok = drawMediaContainBottom(ctx, video, canvas.width, canvas.height);
      if (!ok) {
        reject(new Error("video frame draw failed"));
        return;
      }
      resolve(ctx.getImageData(0, 0, canvas.width, canvas.height));
    };
    const onError = () => {
      cleanup();
      reject(new Error("video seek error"));
    };
    const timer = window.setTimeout(() => {
      cleanup();
      reject(new Error("video seek timeout"));
    }, 5000);

    video.addEventListener("seeked", onSeeked, { once: true });
    video.addEventListener("error", onError, { once: true });
    try {
      video.currentTime = Math.max(0, timeSec);
    } catch (err) {
      cleanup();
      reject(err instanceof Error ? err : new Error(String(err)));
    }
  });
}

async function extractClipFirstLast(
  url: string,
  size: number,
  cache: Map<string, Promise<ExtractedClipFrames>>,
): Promise<ExtractedClipFrames> {
  const existing = cache.get(url);
  if (existing) return existing;

  const task = (async () => {
    const canvas = document.createElement("canvas");
    canvas.width = size;
    canvas.height = size;
    const ctx = canvas.getContext("2d", { willReadFrequently: true });
    if (!ctx) throw new Error("2d context unavailable");

    if (!url.split(/[?#]/)[0].toLowerCase().endsWith(".webm")) {
      const img = new Image();
      img.crossOrigin = "anonymous";
      await new Promise<void>((resolve, reject) => {
        img.onload = () => resolve();
        img.onerror = () => reject(new Error(`failed to load ${url}`));
        img.src = url;
      });
      ctx.clearRect(0, 0, size, size);
      drawMediaContainBottom(ctx, img, size, size);
      const frame = ctx.getImageData(0, 0, size, size);
      return { first: frame, last: frame };
    }

    const video = document.createElement("video");
    video.crossOrigin = "anonymous";
    video.muted = true;
    video.playsInline = true;
    video.preload = "auto";

    try {
      await new Promise<void>((resolve, reject) => {
        const timer = window.setTimeout(() => reject(new Error("metadata timeout")), 6000);
        video.onloadeddata = () => {
          window.clearTimeout(timer);
          resolve();
        };
        video.onerror = () => {
          window.clearTimeout(timer);
          reject(new Error(`failed to load ${url}`));
        };
        video.src = url;
      });

      const first = await captureVideoAt(video, 0, canvas, ctx);
      const dur = Number.isFinite(video.duration) && video.duration > 0 ? video.duration : 0;
      const last =
        dur > 0.05 ? await captureVideoAt(video, Math.max(0, dur - 0.06), canvas, ctx) : first;
      return { first, last };
    } finally {
      video.removeAttribute("src");
      video.load();
    }
  })();

  cache.set(url, task);
  return task;
}

/**
 * Browser-side approximate alignment scan across a theme's transition clips using
 * `<video>` seek extraction (note: Chromium seek may land on a nearby keyframe;
 * for pixel-exact first/last frame numbers run `node scripts/audit-transitions.mjs`).
 */
export async function auditThemeTransitionsApprox(
  theme: ThemeManifest,
  version: number,
  onProgress?: (done: number, total: number, label: string) => void,
): Promise<AlignmentBoundaryResult[]> {
  const sampleSize = 320;
  const canvasSize = theme.canvas?.width || 640;
  const cache = new Map<string, Promise<ExtractedClipFrames>>();

  const idleMedia = resolveStateMedia(theme, "idle", version);

  interface Job {
    id: string;
    label: string;
    category: AlignmentBoundaryResult["category"];
    fromState: PetVisualState;
    toState: PetVisualState;
    fromClip: string;
    toClip: string;
    fromEnd: "first" | "last";
    toEnd: "first" | "last";
  }

  const jobs: Job[] = [];

  for (const state of TRANSITION_STATES_ORDER) {
    const loopMedia = resolveStateMedia(theme, state, version);
    const tr = resolveStateTransitions(theme, state, version);
    if (!tr.enter && !tr.exit) continue;

    if (tr.exit) {
      jobs.push({
        id: `${state}:loop->exit`,
        label: `${state} loop f0 ↔ exit f0`,
        category: "loop-exit",
        fromState: state,
        toState: state,
        fromClip: loopMedia.url,
        toClip: tr.exit.url,
        fromEnd: "first",
        toEnd: "first",
      });
      if (idleMedia.url) {
        jobs.push({
          id: `${state}:exit->idle`,
          label: `${state} exit last ↔ idle f0`,
          category: "exit-idle",
          fromState: state,
          toState: "idle",
          fromClip: tr.exit.url,
          toClip: idleMedia.url,
          fromEnd: "last",
          toEnd: "first",
        });
      }
    }

    if (tr.enter) {
      if (idleMedia.url) {
        jobs.push({
          id: `${state}:idle->enter`,
          label: `idle f0 ↔ ${state} enter f0`,
          category: "idle-enter",
          fromState: "idle",
          toState: state,
          fromClip: idleMedia.url,
          toClip: tr.enter.url,
          fromEnd: "first",
          toEnd: "first",
        });
      }
      jobs.push({
        id: `${state}:enter->loop`,
        label: `${state} enter last ↔ loop f0`,
        category: "enter-loop",
        fromState: state,
        toState: state,
        fromClip: tr.enter.url,
        toClip: loopMedia.url,
        fromEnd: "last",
        toEnd: "first",
      });
    }
  }

  for (const [fromState, toState] of CROSS_HUB_PAIRS) {
    const fromTr = resolveStateTransitions(theme, fromState, version);
    const toTr = resolveStateTransitions(theme, toState, version);
    if (fromTr.exit && toTr.enter) {
      jobs.push({
        id: `cross:${fromState}->${toState}`,
        label: `${fromState} exit last ↔ ${toState} enter f0`,
        category: "cross-hub",
        fromState,
        toState,
        fromClip: fromTr.exit.url,
        toClip: toTr.enter.url,
        fromEnd: "last",
        toEnd: "first",
      });
    }
  }

  const results: AlignmentBoundaryResult[] = [];
  for (let i = 0; i < jobs.length; i++) {
    const job = jobs[i];
    onProgress?.(i, jobs.length, job.label);
    try {
      const [fromFrames, toFrames] = await Promise.all([
        extractClipFirstLast(job.fromClip, sampleSize, cache),
        extractClipFirstLast(job.toClip, sampleSize, cache),
      ]);
      const a = job.fromEnd === "first" ? fromFrames.first : fromFrames.last;
      const b = job.toEnd === "first" ? toFrames.first : toFrames.last;
      results.push({
        id: job.id,
        label: job.label,
        category: job.category,
        fromState: job.fromState,
        toState: job.toState,
        fromClip: job.fromClip,
        toClip: job.toClip,
        approximate: true,
        comparison: compareFrames(a, b, canvasSize),
      });
    } catch (err) {
      results.push({
        id: job.id,
        label: job.label,
        category: job.category,
        fromState: job.fromState,
        toState: job.toState,
        fromClip: job.fromClip,
        toClip: job.toClip,
        approximate: true,
        comparison: null,
        error: err instanceof Error ? err.message : String(err),
      });
    }
  }
  onProgress?.(jobs.length, jobs.length, "done");
  return results;
}

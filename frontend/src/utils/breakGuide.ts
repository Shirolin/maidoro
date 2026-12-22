import type { BreakGuideKind } from "../types";

export const BREATHING_INHALE_MS = 4_000;
export const BREATHING_HOLD_MS = 7_000;
export const BREATHING_EXHALE_MS = 8_000;
export const BREATHING_CYCLE_MS = BREATHING_INHALE_MS + BREATHING_HOLD_MS + BREATHING_EXHALE_MS;
export const BREATHING_CYCLES = 2;
export const BREATHING_TOTAL_MS = BREATHING_CYCLE_MS * BREATHING_CYCLES;
export const EYE_REST_TOTAL_MS = 20_000;

export const ORB_SCALE_MIN = 0.78;
export const ORB_SCALE_MAX = 1.18;

export type BreakGuidePhase = "inhale" | "hold" | "exhale" | "lookAway" | "done";

export interface BreakGuideFrame {
  phase: BreakGuidePhase;
  phaseRemainingSeconds: number;
  cycleIndex: number;
  totalCycles: number;
  remainingSeconds: number;
  progress: number;
  completed: boolean;
  orbScale: number;
}

function clamp01(n: number): number {
  if (n <= 0) return 0;
  if (n >= 1) return 1;
  return n;
}

function easeInOutCubic(t: number): number {
  const x = clamp01(t);
  return x < 0.5 ? 4 * x * x * x : 1 - (-2 * x + 2) ** 3 / 2;
}

function lerp(a: number, b: number, t: number): number {
  return a + (b - a) * t;
}

function secondsCeil(ms: number): number {
  if (ms <= 0) return 0;
  return Math.ceil(ms / 1000);
}

export function computeBreakGuideFrame(kind: BreakGuideKind, elapsedMs: number): BreakGuideFrame {
  const elapsed = Math.max(0, elapsedMs);

  if (kind === "eyeRest") {
    const remainingMs = Math.max(0, EYE_REST_TOTAL_MS - elapsed);
    const completed = elapsed >= EYE_REST_TOTAL_MS;
    const pulse = 0.96 + 0.04 * Math.sin((elapsed / 1800) * Math.PI * 2);
    return {
      phase: completed ? "done" : "lookAway",
      phaseRemainingSeconds: secondsCeil(remainingMs),
      cycleIndex: 1,
      totalCycles: 1,
      remainingSeconds: secondsCeil(remainingMs),
      progress: clamp01(elapsed / EYE_REST_TOTAL_MS),
      completed,
      orbScale: completed ? 1 : pulse,
    };
  }

  if (elapsed >= BREATHING_TOTAL_MS) {
    return {
      phase: "done",
      phaseRemainingSeconds: 0,
      cycleIndex: BREATHING_CYCLES,
      totalCycles: BREATHING_CYCLES,
      remainingSeconds: 0,
      progress: 1,
      completed: true,
      orbScale: ORB_SCALE_MIN,
    };
  }

  const cycleIndex = Math.min(BREATHING_CYCLES, Math.floor(elapsed / BREATHING_CYCLE_MS) + 1);
  const inCycle = elapsed % BREATHING_CYCLE_MS;
  let phase: BreakGuidePhase;
  let phaseRemainingMs: number;
  let orbScale: number;

  if (inCycle < BREATHING_INHALE_MS) {
    phase = "inhale";
    phaseRemainingMs = BREATHING_INHALE_MS - inCycle;
    orbScale = lerp(ORB_SCALE_MIN, ORB_SCALE_MAX, easeInOutCubic(inCycle / BREATHING_INHALE_MS));
  } else if (inCycle < BREATHING_INHALE_MS + BREATHING_HOLD_MS) {
    phase = "hold";
    const holdElapsed = inCycle - BREATHING_INHALE_MS;
    phaseRemainingMs = BREATHING_HOLD_MS - holdElapsed;
    orbScale = ORB_SCALE_MAX;
  } else {
    phase = "exhale";
    const exhaleElapsed = inCycle - BREATHING_INHALE_MS - BREATHING_HOLD_MS;
    phaseRemainingMs = BREATHING_EXHALE_MS - exhaleElapsed;
    orbScale = lerp(ORB_SCALE_MAX, ORB_SCALE_MIN, easeInOutCubic(exhaleElapsed / BREATHING_EXHALE_MS));
  }

  return {
    phase,
    phaseRemainingSeconds: secondsCeil(phaseRemainingMs),
    cycleIndex,
    totalCycles: BREATHING_CYCLES,
    remainingSeconds: secondsCeil(BREATHING_TOTAL_MS - elapsed),
    progress: clamp01(elapsed / BREATHING_TOTAL_MS),
    completed: false,
    orbScale,
  };
}

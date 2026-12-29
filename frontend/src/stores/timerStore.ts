import { useCallback, useRef, useSyncExternalStore } from "react";
import type { TimerState } from "../types";
import { clamp, formatMMSS } from "../utils/format";

const INITIAL_TIMER_SNAPSHOT: TimerState = {
  state: "idle",
  phase: "focus",
  nextPhase: "focus",
  mode: "countdown",
  remainingSeconds: 0,
  totalSeconds: 0,
  elapsedSeconds: 0,
  completedFocusRounds: 0,
  roundsBeforeLongBreak: 4,
  progress: 0,
  nearEnd: false,
  overtime: false,
  overtimeSeconds: 0,
};

let currentSnapshot: TimerState = INITIAL_TIMER_SNAPSHOT;
const listeners = new Set<() => void>();

export function getTimerSnapshot(): TimerState {
  return currentSnapshot;
}

export function setTimerSnapshot(next: TimerState): void {
  if (!next || Object.is(currentSnapshot, next)) {
    return;
  }
  currentSnapshot = next;
  listeners.forEach((listener) => listener());
}

export function subscribeTimerStore(listener: () => void): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

export function useTimerSelector<T>(
  selector: (timer: TimerState) => T,
  isEqual: (a: T, b: T) => boolean = Object.is,
): T {
  const selectorRef = useRef(selector);
  const isEqualRef = useRef(isEqual);
  selectorRef.current = selector;
  isEqualRef.current = isEqual;

  const cacheRef = useRef<{ hasValue: boolean; snapshot: TimerState; value: T } | null>(null);

  const getSelectedSnapshot = useCallback((): T => {
    const snap = getTimerSnapshot();
    const cached = cacheRef.current;
    if (cached && cached.hasValue && cached.snapshot === snap) {
      return cached.value;
    }
    const nextValue = selectorRef.current(snap);
    if (cached && cached.hasValue && isEqualRef.current(cached.value, nextValue)) {
      cached.snapshot = snap;
      return cached.value;
    }
    cacheRef.current = { hasValue: true, snapshot: snap, value: nextValue };
    return nextValue;
  }, []);

  return useSyncExternalStore(subscribeTimerStore, getSelectedSnapshot, getSelectedSnapshot);
}

export function selectPetDisplayTimeText(timer: TimerState): string {
  if (timer.overtime) {
    return `+${formatMMSS(timer.overtimeSeconds ?? 0)}`;
  }
  const displaySeconds = timer.mode === "stopwatch" ? timer.elapsedSeconds : timer.remainingSeconds;
  return formatMMSS(displaySeconds);
}

export function selectTimerProgress(timer: TimerState): number {
  if (typeof timer.progress === "number") {
    return clamp(timer.progress, 0, 1);
  }
  if (timer.totalSeconds > 0) {
    return clamp(1 - timer.remainingSeconds / timer.totalSeconds, 0, 1);
  }
  return 0;
}

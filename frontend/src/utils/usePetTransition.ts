import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import type { PetVisualState, ThemeManifest } from "../types";
import {
  isVideoMedia,
  resolveStateMedia,
  resolveStateTransitions,
  type ResolvedStateMedia,
  type ResolvedTransitionClip,
} from "./theme";

export type TransitionPhase = "settled" | "exiting" | "entering";
export type MediaTransitionMode = "cut" | "blend" | "crossfade";

interface TransitionMachine {
  phase: TransitionPhase;
  activeState: PetVisualState;
  targetState: PetVisualState;
  clip: ResolvedTransitionClip | null;
  clipSeq: number;
  transitionMode: MediaTransitionMode;
  fallbackSquashSeq: number;
}

export interface UsePetTransitionResult {
  phase: TransitionPhase;
  isTransitioning: boolean;
  displayState: PetVisualState;
  displayMedia: ResolvedStateMedia;
  transitionMode: MediaTransitionMode;
  clipSeq: number;
  fallbackSquashSeq: number;
  preloadUrls: string[];
  nextClipUrl: string | null;
  handleClipEnded: (seq?: number) => void;
  handleClipError: (seq?: number) => void;
}

const SAFETY_TIMEOUT_MARGIN_MS = 600;

function isHardInterrupt(state: PetVisualState): boolean {
  return state === "drag" || state === "poke";
}

function collectPreloadUrls(
  theme: ThemeManifest,
  version: number,
  phase: TransitionPhase,
  activeState: PetVisualState,
  targetState: PetVisualState,
): string[] {
  const urls: string[] = [];
  const seen = new Set<string>();

  const pushVideo = (url?: string | null) => {
    if (!url || !isVideoMedia(url) || seen.has(url)) return;
    seen.add(url);
    urls.push(url);
  };

  const pushEnter = (state: PetVisualState) => {
    if (state === "idle") return;
    pushVideo(resolveStateTransitions(theme, state, version).enter?.url);
  };

  const pushExit = (state: PetVisualState) => {
    if (state === "idle") return;
    pushVideo(resolveStateTransitions(theme, state, version).exit?.url);
  };

  const pushLoop = (state: PetVisualState) => {
    const media = resolveStateMedia(theme, state, version);
    if (media.isVideo) {
      pushVideo(media.url);
    }
  };

  if (phase === "exiting") {
    // Immediately preload B.enter and B.loop while A.exit is playing
    pushEnter(targetState);
    pushLoop(targetState);
  } else if (phase === "entering") {
    // Immediately preload B.loop and B.exit while B.enter is playing
    pushLoop(targetState);
    pushExit(targetState);
  } else {
    // Settled: preload current state's exit + likely next states' enter clips
    pushExit(activeState);
    pushEnter("paused");
    pushEnter("poke");
    switch (activeState) {
      case "idle":
        pushEnter("focus");
        pushEnter("break");
        pushEnter("long-break");
        break;
      case "focus":
        pushEnter("focus-end");
        pushEnter("celebrate");
        pushEnter("break");
        break;
      case "focus-end":
        pushEnter("celebrate");
        pushEnter("break");
        pushEnter("long-break");
        break;
      case "celebrate":
        pushEnter("break");
        pushEnter("long-break");
        break;
      case "break":
        pushEnter("focus");
        pushEnter("celebrate");
        break;
      case "long-break":
        pushEnter("focus");
        break;
      case "paused":
        pushEnter("focus");
        pushEnter("break");
        break;
      default:
        break;
    }
  }

  return urls;
}

export function usePetTransition(
  visualState: PetVisualState,
  activeTheme: ThemeManifest,
  themeVersion: number,
): UsePetTransitionResult {
  const clipSeqRef = useRef(1);
  const nextSeq = () => {
    clipSeqRef.current += 1;
    return clipSeqRef.current;
  };

  const themeKey = `${activeTheme.id}::${themeVersion}`;
  const lastThemeKeyRef = useRef(themeKey);
  const interruptedTargetRef = useRef<PetVisualState | null>(null);

  const [machine, setMachine] = useState<TransitionMachine>(() => ({
    phase: "settled",
    activeState: visualState,
    targetState: visualState,
    clip: null,
    clipSeq: 1,
    transitionMode: "crossfade",
    fallbackSquashSeq: 0,
  }));

  const machineRef = useRef(machine);
  machineRef.current = machine;

  const themeRef = useRef(activeTheme);
  themeRef.current = activeTheme;
  const versionRef = useRef(themeVersion);
  versionRef.current = themeVersion;

  const commitMachine = useCallback((next: TransitionMachine) => {
    machineRef.current = next;
    setMachine(next);
  }, []);

  // Reset cleanly on theme switch or hot reload (§6.6), and route visualState changes (§2 & §4)
  useLayoutEffect(() => {
    const cur = machineRef.current;

    if (lastThemeKeyRef.current !== themeKey) {
      lastThemeKeyRef.current = themeKey;
      interruptedTargetRef.current = null;
      commitMachine({
        phase: "settled",
        activeState: visualState,
        targetState: visualState,
        clip: null,
        clipSeq: nextSeq(),
        transitionMode: "crossfade",
        fallbackSquashSeq: cur.fallbackSquashSeq,
      });
      return;
    }

    if (visualState === cur.targetState) {
      return;
    }

    const theme = themeRef.current;
    const version = versionRef.current;

    // 1. Hard interrupts: drag / poke -> zero-delay instant switch (§4)
    //    If poke defines an enter transition (e.g. pink-casual puts the poke reaction in poke-enter.webm),
    //    play poke.enter immediately without waiting for the previous state's exit.
    if (isHardInterrupt(visualState)) {
      if (!isHardInterrupt(cur.targetState) && cur.targetState !== "mini") {
        interruptedTargetRef.current = cur.targetState;
      }
      if (visualState === "poke") {
        const pokeEnter = resolveStateTransitions(theme, "poke", version).enter;
        if (pokeEnter) {
          commitMachine({
            phase: "entering",
            activeState: "poke",
            targetState: "poke",
            clip: pokeEnter,
            clipSeq: nextSeq(),
            transitionMode: "blend",
            fallbackSquashSeq: cur.fallbackSquashSeq,
          });
          return;
        }
      }
      commitMachine({
        phase: "settled",
        activeState: visualState,
        targetState: visualState,
        clip: null,
        clipSeq: nextSeq(),
        transitionMode: "cut",
        fallbackSquashSeq: cur.fallbackSquashSeq,
      });
      return;
    }

    // 2. Paused -> use transition clips when theme provides them (e.g. pink-casual),
    //    otherwise instant switch in with no exit clip (§4 & §6.3)
    if (visualState === "paused") {
      const pausedEnter = resolveStateTransitions(theme, "paused", version).enter;
      if (!pausedEnter) {
        interruptedTargetRef.current = null;
        commitMachine({
          phase: "settled",
          activeState: "paused",
          targetState: "paused",
          clip: null,
          clipSeq: nextSeq(),
          transitionMode: "cut",
          fallbackSquashSeq: cur.fallbackSquashSeq,
        });
        return;
      }
    }

    // 3. Mini mode -> crossfade/scale, no transition clip (§4)
    if (visualState === "mini") {
      interruptedTargetRef.current = null;
      commitMachine({
        phase: "settled",
        activeState: "mini",
        targetState: "mini",
        clip: null,
        clipSeq: nextSeq(),
        transitionMode: "crossfade",
        fallbackSquashSeq: cur.fallbackSquashSeq,
      });
      return;
    }

    // 4. Mid-transition re-target while playing A.exit (§2.4):
    //    Keep playing A.exit, update targetState to latest C (never queue old target).
    if (cur.phase === "exiting") {
      commitMachine({
        ...cur,
        targetState: visualState,
      });
      return;
    }

    // 5. Mid-transition re-target while playing B.enter (§2.4):
    //    Immediately cancel B.enter and route to C (never flash B loop).
    if (cur.phase === "entering") {
      if (cur.activeState === "poke") {
        const savedTarget = interruptedTargetRef.current;
        interruptedTargetRef.current = null;
        if (savedTarget === visualState) {
          commitMachine({
            phase: "settled",
            activeState: visualState,
            targetState: visualState,
            clip: null,
            clipSeq: nextSeq(),
            transitionMode: "blend",
            fallbackSquashSeq: cur.fallbackSquashSeq,
          });
          return;
        }
      }
      if (visualState === "idle") {
        commitMachine({
          phase: "settled",
          activeState: "idle",
          targetState: "idle",
          clip: null,
          clipSeq: nextSeq(),
          transitionMode: "crossfade",
          fallbackSquashSeq: cur.fallbackSquashSeq,
        });
        return;
      }
      const nextEnter = resolveStateTransitions(theme, visualState, version).enter;
      if (nextEnter) {
        commitMachine({
          phase: "entering",
          activeState: visualState,
          targetState: visualState,
          clip: nextEnter,
          clipSeq: nextSeq(),
          transitionMode: "crossfade",
          fallbackSquashSeq: cur.fallbackSquashSeq,
        });
      } else {
        commitMachine({
          phase: "settled",
          activeState: visualState,
          targetState: visualState,
          clip: null,
          clipSeq: nextSeq(),
          transitionMode: "crossfade",
          fallbackSquashSeq: cur.fallbackSquashSeq + 1,
        });
      }
      return;
    }

    // 6. Settled state A -> target state B
    const prev = cur.activeState;

    // 6a. Returning from drag / poke (§4)
    if (isHardInterrupt(prev)) {
      const savedTarget = interruptedTargetRef.current;
      interruptedTargetRef.current = null;
      if (savedTarget === visualState) {
        // Straight to B loop WITHOUT replaying B.enter
        commitMachine({
          phase: "settled",
          activeState: visualState,
          targetState: visualState,
          clip: null,
          clipSeq: nextSeq(),
          transitionMode: "cut",
          fallbackSquashSeq: cur.fallbackSquashSeq,
        });
        return;
      }
      if (visualState === "idle") {
        commitMachine({
          phase: "settled",
          activeState: "idle",
          targetState: "idle",
          clip: null,
          clipSeq: nextSeq(),
          transitionMode: "crossfade",
          fallbackSquashSeq: cur.fallbackSquashSeq,
        });
        return;
      }
      const nextEnter = resolveStateTransitions(theme, visualState, version).enter;
      if (nextEnter) {
        commitMachine({
          phase: "entering",
          activeState: visualState,
          targetState: visualState,
          clip: nextEnter,
          clipSeq: nextSeq(),
          transitionMode: "crossfade",
          fallbackSquashSeq: cur.fallbackSquashSeq,
        });
      } else {
        commitMachine({
          phase: "settled",
          activeState: visualState,
          targetState: visualState,
          clip: null,
          clipSeq: nextSeq(),
          transitionMode: "crossfade",
          fallbackSquashSeq: cur.fallbackSquashSeq + 1,
        });
      }
      return;
    }

    // 6b. Resuming from paused -> play paused.exit transition if available, otherwise instant switch out
    if (prev === "paused") {
      const pausedExit = resolveStateTransitions(theme, "paused", version).exit;
      if (!pausedExit) {
        commitMachine({
          phase: "settled",
          activeState: visualState,
          targetState: visualState,
          clip: null,
          clipSeq: nextSeq(),
          transitionMode: "cut",
          fallbackSquashSeq: cur.fallbackSquashSeq,
        });
        return;
      }
    }

    // 6c. Returning from mini mode -> crossfade, NO enter clip (§4)
    if (prev === "mini") {
      commitMachine({
        phase: "settled",
        activeState: visualState,
        targetState: visualState,
        clip: null,
        clipSeq: nextSeq(),
        transitionMode: "crossfade",
        fallbackSquashSeq: cur.fallbackSquashSeq,
      });
      return;
    }

    // 6d. Standard state-to-state transition routing (§2.1, §2.2, §2.3)
    const prevExit = prev === "idle" ? null : resolveStateTransitions(theme, prev, version).exit;
    const nextEnter =
      visualState === "idle" ? null : resolveStateTransitions(theme, visualState, version).enter;

    if (prevExit) {
      // Play A.exit -> (onEnded: B.enter or settle) with 75ms blend to smooth mid-loop/anchor cut
      commitMachine({
        phase: "exiting",
        activeState: prev,
        targetState: visualState,
        clip: prevExit,
        clipSeq: nextSeq(),
        transitionMode: "blend",
        fallbackSquashSeq: cur.fallbackSquashSeq,
      });
      return;
    }

    if (nextEnter) {
      // A is idle (75ms blend into B.enter) or A is missing exit (fallback crossfade+squash into B.enter)
      const isMissingExitFallback = prev !== "idle";
      commitMachine({
        phase: "entering",
        activeState: visualState,
        targetState: visualState,
        clip: nextEnter,
        clipSeq: nextSeq(),
        transitionMode: isMissingExitFallback ? "crossfade" : "blend",
        fallbackSquashSeq: isMissingExitFallback
          ? cur.fallbackSquashSeq + 1
          : cur.fallbackSquashSeq,
      });
      return;
    }

    // Both sides missing transition clips (e.g. pink-casual) -> fallback chain (§3)
    commitMachine({
      phase: "settled",
      activeState: visualState,
      targetState: visualState,
      clip: null,
      clipSeq: nextSeq(),
      transitionMode: "crossfade",
      fallbackSquashSeq: cur.fallbackSquashSeq + 1,
    });
  }, [visualState, themeKey, commitMachine]);

  const advanceTransition = useCallback(
    (seq: number | undefined, isError: boolean) => {
      const cur = machineRef.current;
      if (cur.phase === "settled") return;
      if (typeof seq === "number" && seq !== cur.clipSeq) return;

      const theme = themeRef.current;
      const version = versionRef.current;

      if (cur.phase === "exiting") {
        const target = cur.targetState;
        if (target === "idle") {
          commitMachine({
            phase: "settled",
            activeState: "idle",
            targetState: "idle",
            clip: null,
            clipSeq: nextSeq(),
            transitionMode: isError ? "crossfade" : "blend",
            fallbackSquashSeq: isError ? cur.fallbackSquashSeq + 1 : cur.fallbackSquashSeq,
          });
          return;
        }

        const targetEnter = resolveStateTransitions(theme, target, version).enter;
        if (targetEnter) {
          commitMachine({
            phase: "entering",
            activeState: target,
            targetState: target,
            clip: targetEnter,
            clipSeq: nextSeq(),
            transitionMode: isError ? "crossfade" : "blend",
            fallbackSquashSeq: cur.fallbackSquashSeq,
          });
        } else {
          // Target has no enter clip -> fallback crossfade + squash (§2.3 & §3)
          commitMachine({
            phase: "settled",
            activeState: target,
            targetState: target,
            clip: null,
            clipSeq: nextSeq(),
            transitionMode: "crossfade",
            fallbackSquashSeq: cur.fallbackSquashSeq + 1,
          });
        }
        return;
      }

      if (cur.phase === "entering") {
        const target = cur.targetState;
        commitMachine({
          phase: "settled",
          activeState: target,
          targetState: target,
          clip: null,
          clipSeq: nextSeq(),
          transitionMode: isError ? "crossfade" : "blend",
          fallbackSquashSeq: isError ? cur.fallbackSquashSeq + 1 : cur.fallbackSquashSeq,
        });
      }
    },
    [commitMachine],
  );

  const handleClipEnded = useCallback(
    (seq?: number) => {
      advanceTransition(seq, false);
    },
    [advanceTransition],
  );

  const handleClipError = useCallback(
    (seq?: number) => {
      advanceTransition(seq, true);
    },
    [advanceTransition],
  );

  // Safety timeout: enterMs/exitMs + 600ms so a stalled decoder can never lock the transition
  useEffect(() => {
    if (machine.phase === "settled" || !machine.clip) return;

    const seq = machine.clipSeq;
    const timeoutMs = machine.clip.isVideo
      ? machine.clip.durationMs + SAFETY_TIMEOUT_MARGIN_MS
      : machine.clip.durationMs;

    const timerId = window.setTimeout(() => {
      advanceTransition(seq, false);
    }, timeoutMs);

    return () => {
      window.clearTimeout(timerId);
    };
  }, [machine.phase, machine.clip, machine.clipSeq, advanceTransition]);

  const isTransitioning = machine.phase !== "settled" && machine.clip !== null;

  const displayMedia: ResolvedStateMedia = useMemo(() => {
    if (isTransitioning && machine.clip) {
      return {
        url: machine.clip.url,
        fallbackStaticUrl: "",
        isVideo: machine.clip.isVideo,
        motionMode: "native",
        loop: false,
      };
    }
    return resolveStateMedia(activeTheme, machine.activeState, themeVersion);
  }, [isTransitioning, machine.clip, activeTheme, machine.activeState, themeVersion]);

  const preloadUrls = useMemo(
    () =>
      collectPreloadUrls(
        activeTheme,
        themeVersion,
        machine.phase,
        machine.activeState,
        machine.targetState,
      ),
    [activeTheme, themeVersion, machine.phase, machine.activeState, machine.targetState],
  );

  const nextClipUrl: string | null = useMemo(() => {
    if (machine.phase === "exiting") {
      const candidate =
        machine.targetState === "idle"
          ? resolveStateMedia(activeTheme, "idle", themeVersion).url
          : resolveStateTransitions(activeTheme, machine.targetState, themeVersion).enter?.url ??
            resolveStateMedia(activeTheme, machine.targetState, themeVersion).url;
      return candidate && isVideoMedia(candidate) ? candidate : null;
    }
    if (machine.phase === "entering") {
      const candidate = resolveStateMedia(activeTheme, machine.targetState, themeVersion).url;
      return candidate && isVideoMedia(candidate) ? candidate : null;
    }
    return null;
  }, [machine.phase, machine.targetState, activeTheme, themeVersion]);

  return {
    phase: machine.phase,
    isTransitioning,
    displayState: machine.activeState,
    displayMedia,
    transitionMode: machine.transitionMode,
    clipSeq: machine.clipSeq,
    fallbackSquashSeq: machine.fallbackSquashSeq,
    preloadUrls,
    nextClipUrl,
    handleClipEnded,
    handleClipError,
  };
}

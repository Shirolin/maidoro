import React, { forwardRef, useCallback, useEffect, useRef, useState } from "react";
import type { MediaTransitionMode } from "../utils/usePetTransition";

export interface MediaDebugOptions {
  blendMs?: number;
  dissolve?: "staggered" | "linear";
  onSwap?: (e: {
    fromSrc: string;
    toSrc: string;
    mode: MediaTransitionMode;
    at: number;
  }) => void;
}

interface MediaSlot {
  key: number;
  src: string;
  fallbackSrc: string;
  isVideo: boolean;
  loop: boolean;
  playbackKey: number;
  clipSeq?: number;
  transitionMode: MediaTransitionMode;
  ready: boolean;
  prewarm?: boolean;
}

interface PetMediaCrossfadeProps {
  src: string;
  fallbackSrc: string;
  isVideo: boolean;
  loop: boolean;
  playbackKey?: number;
  clipSeq?: number;
  transitionMode?: MediaTransitionMode;
  preloadUrls?: string[];
  nextSrc?: string | null;
  alt: string;
  filterStyle?: string;
  paused?: boolean;
  debug?: MediaDebugOptions;
  onMediaEnded?: (clipSeq?: number) => void;
  onMediaError?: (clipSeq?: number) => void;
  onSwapped?: () => void;
}

type VideoWithRVFC = HTMLVideoElement & {
  requestVideoFrameCallback?: (cb: () => void) => number;
  cancelVideoFrameCallback?: (handle: number) => void;
};

type DissolveStage = "none" | "in" | "out" | "linear";

interface DissolveTiming {
  stage: DissolveStage;
  totalMs: number;
  halfMs: number;
  isBlend: boolean;
}

const BLEND_MS = 75;
const CROSSFADE_MS = 180;
const RVFC_FALLBACK_MS = 120;

export const PetMediaCrossfade = forwardRef<HTMLDivElement, PetMediaCrossfadeProps>(
  function PetMediaCrossfade(
    {
      src,
      fallbackSrc,
      isVideo,
      loop,
      playbackKey = 0,
      clipSeq,
      transitionMode = "crossfade",
      preloadUrls,
      nextSrc,
      alt,
      filterStyle,
      paused = false,
      debug,
      onMediaEnded,
      onMediaError,
      onSwapped,
    },
    ref,
  ) {
    const slotSeqRef = useRef(1);
    const latestSlotKeyRef = useRef(1);
    const committedSlotKeyRef = useRef(0);
    const armedSlotKeyRef = useRef(0);
    const videoElsRef = useRef<[HTMLVideoElement | null, HTMLVideoElement | null]>([null, null]);

    const debugRef = useRef(debug);
    debugRef.current = debug;
    const pausedRef = useRef(paused);
    pausedRef.current = paused;
    const wasPausedRef = useRef(paused);

    const phase1TimerRef = useRef<number | null>(null);
    const commitTimerRef = useRef<number | null>(null);
    const cutRaf1Ref = useRef<number | null>(null);
    const cutRaf2Ref = useRef<number | null>(null);
    const rvfcFallbackTimerRef = useRef<number | null>(null);
    const rvfcCleanupRef = useRef<(() => void) | null>(null);

    // Two fixed buffer positions [0, 1] so a playing <video> DOM node is never reordered in the tree
    const [slots, setSlots] = useState<[MediaSlot | null, MediaSlot | null]>(() => [
      {
        key: 1,
        src,
        fallbackSrc,
        isVideo,
        loop,
        playbackKey,
        clipSeq,
        transitionMode,
        ready: true,
      },
      null,
    ]);
    const [activeIdx, setActiveIdx] = useState<0 | 1>(0);
    const [dissolve, setDissolve] = useState<DissolveTiming>({
      stage: "none",
      totalMs: CROSSFADE_MS,
      halfMs: Math.round(CROSSFADE_MS / 2),
      isBlend: false,
    });

    const slotsRef = useRef(slots);
    slotsRef.current = slots;
    const activeIdxRef = useRef<0 | 1>(activeIdx);
    activeIdxRef.current = activeIdx;
    const dissolveStageRef = useRef<DissolveStage>(dissolve.stage);
    dissolveStageRef.current = dissolve.stage;

    const updateDissolve = useCallback((next: DissolveTiming) => {
      dissolveStageRef.current = next.stage;
      setDissolve(next);
    }, []);

    const clearPendingFrames = useCallback(() => {
      if (phase1TimerRef.current !== null) {
        window.clearTimeout(phase1TimerRef.current);
        phase1TimerRef.current = null;
      }
      if (commitTimerRef.current !== null) {
        window.clearTimeout(commitTimerRef.current);
        commitTimerRef.current = null;
      }
      if (cutRaf1Ref.current !== null) {
        window.cancelAnimationFrame(cutRaf1Ref.current);
        cutRaf1Ref.current = null;
      }
      if (cutRaf2Ref.current !== null) {
        window.cancelAnimationFrame(cutRaf2Ref.current);
        cutRaf2Ref.current = null;
      }
      if (rvfcFallbackTimerRef.current !== null) {
        window.clearTimeout(rvfcFallbackTimerRef.current);
        rvfcFallbackTimerRef.current = null;
      }
      if (rvfcCleanupRef.current !== null) {
        rvfcCleanupRef.current();
        rvfcCleanupRef.current = null;
      }
    }, []);

    useEffect(() => {
      return () => clearPendingFrames();
    }, [clearPendingFrames]);

    const markIncomingReady = useCallback(
      (slotIdx: 0 | 1, slotKey: number) => {
        if (slotIdx === activeIdxRef.current) return;
        const cur = slotsRef.current[slotIdx];
        if (
          !cur ||
          cur.prewarm ||
          cur.key !== slotKey ||
          cur.ready ||
          committedSlotKeyRef.current === slotKey
        ) {
          return;
        }
        committedSlotKeyRef.current = slotKey;
        const readySlot: MediaSlot = { ...cur, ready: true };
        clearPendingFrames();

        const curActive = slotsRef.current[activeIdxRef.current];
        const fromSrc = curActive?.src ?? "";
        const toSrc = readySlot.src;
        debugRef.current?.onSwap?.({
          fromSrc,
          toSrc,
          mode: cur.transitionMode,
          at: performance.now(),
        });

        const promote = () => {
          const latest = slotsRef.current[slotIdx];
          if (!latest || latest.key !== slotKey) return;
          const promotedSlots: [MediaSlot | null, MediaSlot | null] =
            slotIdx === 0 ? [readySlot, null] : [null, readySlot];
          slotsRef.current = promotedSlots;
          activeIdxRef.current = slotIdx;
          setActiveIdx(slotIdx);
          setSlots(promotedSlots);
          if (dissolveStageRef.current !== "none") {
            dissolveStageRef.current = "none";
            setDissolve((prev) => (prev.stage === "none" ? prev : { ...prev, stage: "none" }));
          }
          onSwapped?.();
        };

        const revealingSlots: [MediaSlot | null, MediaSlot | null] =
          slotIdx === 0 ? [readySlot, curActive] : [curActive, readySlot];
        slotsRef.current = revealingSlots;
        setSlots(revealingSlots);

        const isBlend = cur.transitionMode === "blend";
        const debugBlendMs = debugRef.current?.blendMs;
        const effectiveTotalMs =
          cur.transitionMode === "cut"
            ? 0
            : isBlend
              ? typeof debugBlendMs === "number" &&
                Number.isFinite(debugBlendMs) &&
                debugBlendMs >= 0
                ? Math.round(debugBlendMs)
                : BLEND_MS
              : CROSSFADE_MS;

        if (cur.transitionMode === "cut" || effectiveTotalMs <= 0) {
          // Keep outgoing layer mounted underneath for 2 rAFs after incoming becomes visible on top
          // so the compositor paints incoming before outgoing is removed (zero 1-frame blank flash).
          updateDissolve({ stage: "none", totalMs: 0, halfMs: 0, isBlend: false });
          cutRaf1Ref.current = window.requestAnimationFrame(() => {
            cutRaf1Ref.current = null;
            cutRaf2Ref.current = window.requestAnimationFrame(() => {
              cutRaf2Ref.current = null;
              promote();
            });
          });
          return;
        }

        const dissolveMode = debugRef.current?.dissolve ?? "staggered";
        if (dissolveMode === "linear") {
          updateDissolve({
            stage: "linear",
            totalMs: effectiveTotalMs,
            halfMs: Math.max(1, Math.round(effectiveTotalMs / 2)),
            isBlend,
          });
          commitTimerRef.current = window.setTimeout(() => {
            commitTimerRef.current = null;
            promote();
          }, effectiveTotalMs + 16);
          return;
        }

        // Staggered dissolve (default):
        // Phase 1 ("in"): incoming 0.001 -> 1 over halfMs while outgoing stays at 1 (no alpha dip)
        // Phase 2 ("out"): incoming stays at 1 while outgoing fades 1 -> 0 over halfMs (no edge pop)
        const halfMs = Math.max(1, Math.round(effectiveTotalMs / 2));
        updateDissolve({
          stage: "in",
          totalMs: effectiveTotalMs,
          halfMs,
          isBlend,
        });

        phase1TimerRef.current = window.setTimeout(() => {
          phase1TimerRef.current = null;
          const latest = slotsRef.current[slotIdx];
          if (!latest || latest.key !== slotKey) return;
          updateDissolve({
            stage: "out",
            totalMs: effectiveTotalMs,
            halfMs,
            isBlend,
          });
          commitTimerRef.current = window.setTimeout(() => {
            commitTimerRef.current = null;
            promote();
          }, halfMs + 16);
        }, halfMs);
      },
      [clearPendingFrames, onSwapped, updateDissolve],
    );

    // Wait until Chromium has actually composited/presented the first video frame before revealing
    const armIncomingVideoFrame = useCallback(
      (video: HTMLVideoElement, slotIdx: 0 | 1, slotKey: number) => {
        if (slotIdx === activeIdxRef.current) return;
        const cur = slotsRef.current[slotIdx];
        if (
          !cur ||
          cur.prewarm ||
          cur.key !== slotKey ||
          cur.ready ||
          committedSlotKeyRef.current === slotKey ||
          armedSlotKeyRef.current === slotKey
        ) {
          return;
        }
        armedSlotKeyRef.current = slotKey;

        const finish = () => {
          if (rvfcFallbackTimerRef.current !== null) {
            window.clearTimeout(rvfcFallbackTimerRef.current);
            rvfcFallbackTimerRef.current = null;
          }
          if (rvfcCleanupRef.current !== null) {
            rvfcCleanupRef.current();
            rvfcCleanupRef.current = null;
          }
          markIncomingReady(slotIdx, slotKey);
        };

        const rvfcVideo = video as VideoWithRVFC;
        let onLoadedData: (() => void) | null = null;
        const cleanupListeners = () => {
          if (onLoadedData) {
            video.removeEventListener("loadeddata", onLoadedData);
            onLoadedData = null;
          }
        };

        const scheduleFallback = () => {
          rvfcFallbackTimerRef.current = window.setTimeout(() => {
            rvfcFallbackTimerRef.current = null;
            if (video.readyState >= 2) {
              finish();
              return;
            }
            // Do not drop the outgoing layer while incoming has not decoded frame 0 yet;
            // wait for loadeddata with a hard upper bound so a broken clip can never stall.
            onLoadedData = () => {
              cleanupListeners();
              finish();
            };
            video.addEventListener("loadeddata", onLoadedData, { once: true });
            rvfcFallbackTimerRef.current = window.setTimeout(() => {
              rvfcFallbackTimerRef.current = null;
              cleanupListeners();
              finish();
            }, 400);
          }, RVFC_FALLBACK_MS);
        };

        if (typeof rvfcVideo.requestVideoFrameCallback === "function") {
          const handle = rvfcVideo.requestVideoFrameCallback(() => {
            cleanupListeners();
            finish();
          });
          rvfcCleanupRef.current = () => {
            cleanupListeners();
            if (typeof rvfcVideo.cancelVideoFrameCallback === "function") {
              try {
                rvfcVideo.cancelVideoFrameCallback(handle);
              } catch {
                // ignore if video already detached
              }
            }
          };
          scheduleFallback();
        } else {
          const rafId = window.requestAnimationFrame(() => {
            if (video.readyState >= 2) {
              finish();
            } else {
              scheduleFallback();
            }
          });
          rvfcCleanupRef.current = () => {
            cleanupListeners();
            window.cancelAnimationFrame(rafId);
          };
        }
      },
      [markIncomingReady],
    );

    // Queue incoming layer whenever target media or playbackKey changes
    useEffect(() => {
      if (!src) return;
      const curActiveIdx = activeIdxRef.current;
      const curIncomingIdx: 0 | 1 = curActiveIdx === 0 ? 1 : 0;
      const curActive = slotsRef.current[curActiveIdx];
      const curIncoming = slotsRef.current[curIncomingIdx];

      if (
        curIncoming &&
        !curIncoming.prewarm &&
        curIncoming.src === src &&
        curIncoming.isVideo === isVideo &&
        curIncoming.loop === loop &&
        curIncoming.playbackKey === playbackKey
      ) {
        return;
      }

      if (
        curActive &&
        curActive.src === src &&
        curActive.isVideo === isVideo &&
        curActive.loop === loop &&
        curActive.playbackKey === playbackKey
      ) {
        if (curIncoming && !curIncoming.prewarm) {
          clearPendingFrames();
          latestSlotKeyRef.current = curActive.key;
          const nextSlots: [MediaSlot | null, MediaSlot | null] =
            curActiveIdx === 0 ? [curActive, null] : [null, curActive];
          slotsRef.current = nextSlots;
          setSlots(nextSlots);
          if (dissolveStageRef.current !== "none") {
            dissolveStageRef.current = "none";
            setDissolve((prev) => (prev.stage === "none" ? prev : { ...prev, stage: "none" }));
          }
        }
        return;
      }

      // Standby pre-warm hit: reuse the already-mounted & pre-decoded <video> DOM node
      if (curIncoming && curIncoming.prewarm && curIncoming.src === src && isVideo) {
        clearPendingFrames();
        latestSlotKeyRef.current = curIncoming.key;
        const activatedSlot: MediaSlot = {
          ...curIncoming,
          prewarm: false,
          fallbackSrc,
          loop,
          playbackKey,
          clipSeq,
          transitionMode,
          ready: false,
        };
        const nextSlots: [MediaSlot | null, MediaSlot | null] =
          curIncomingIdx === 0 ? [activatedSlot, curActive] : [curActive, activatedSlot];
        slotsRef.current = nextSlots;
        setSlots(nextSlots);
        if (dissolveStageRef.current !== "none") {
          dissolveStageRef.current = "none";
          setDissolve((prev) => (prev.stage === "none" ? prev : { ...prev, stage: "none" }));
        }

        const video = videoElsRef.current[curIncomingIdx];
        if (video) {
          video.loop = loop;
          if (video.currentTime > 0.04) {
            try {
              video.currentTime = 0;
            } catch {
              // ignore seek before metadata
            }
          }
          if (!pausedRef.current) {
            const playPromise = video.play();
            if (playPromise && typeof playPromise.then === "function") {
              playPromise
                .then(() => {
                  armIncomingVideoFrame(video, curIncomingIdx, activatedSlot.key);
                })
                .catch(() => {
                  markIncomingReady(curIncomingIdx, activatedSlot.key);
                });
            } else if (video.readyState >= 2) {
              armIncomingVideoFrame(video, curIncomingIdx, activatedSlot.key);
            }
          }
        }
        return;
      }

      const stageBeforeCancel = dissolveStageRef.current;
      clearPendingFrames();
      slotSeqRef.current += 1;
      const nextKey = slotSeqRef.current;
      latestSlotKeyRef.current = nextKey;

      const nextSlot: MediaSlot = {
        key: nextKey,
        src,
        fallbackSrc,
        isVideo,
        loop,
        playbackKey,
        clipSeq,
        transitionMode,
        ready: false,
      };

      // If curIncoming is already fully visible (opacity: 1) on top during Phase 2 ("out")
      // or during a cut's 2-rAF hold, promote curIncoming to active so it stays opaque
      // and mount nextSlot into the outgoing slot — avoids a 1-frame blank flash.
      if (
        curIncoming &&
        !curIncoming.prewarm &&
        curIncoming.ready &&
        (stageBeforeCancel === "out" ||
          (stageBeforeCancel === "none" && curIncoming.transitionMode === "cut"))
      ) {
        activeIdxRef.current = curIncomingIdx;
        setActiveIdx(curIncomingIdx);
        const nextSlots: [MediaSlot | null, MediaSlot | null] =
          curActiveIdx === 0 ? [nextSlot, curIncoming] : [curIncoming, nextSlot];
        slotsRef.current = nextSlots;
        setSlots(nextSlots);
      } else {
        const nextSlots: [MediaSlot | null, MediaSlot | null] =
          curIncomingIdx === 0 ? [nextSlot, curActive] : [curActive, nextSlot];
        slotsRef.current = nextSlots;
        setSlots(nextSlots);
      }

      if (dissolveStageRef.current !== "none") {
        dissolveStageRef.current = "none";
        setDissolve((prev) => (prev.stage === "none" ? prev : { ...prev, stage: "none" }));
      }
    }, [
      src,
      fallbackSrc,
      isVideo,
      loop,
      playbackKey,
      clipSeq,
      transitionMode,
      clearPendingFrames,
      armIncomingVideoFrame,
      markIncomingReady,
    ]);

    // Pre-warm the known next transition clip in the idle standby slot so VP9-Alpha decoding
    // completes before onEnded fires (eliminates ~95–135ms end-of-clip decode freeze).
    useEffect(() => {
      const curActiveIdx = activeIdxRef.current;
      const standbyIdx: 0 | 1 = curActiveIdx === 0 ? 1 : 0;
      const curActive = slotsRef.current[curActiveIdx];
      const curStandby = slotsRef.current[standbyIdx];

      // Never disturb an active incoming or dissolving slot
      if (curStandby && !curStandby.prewarm) {
        return;
      }

      const wanted = nextSrc && curActive && nextSrc !== curActive.src ? nextSrc : null;
      if (!wanted) {
        if (curStandby && curStandby.prewarm) {
          const cleared: [MediaSlot | null, MediaSlot | null] =
            curActiveIdx === 0 ? [curActive, null] : [null, curActive];
          slotsRef.current = cleared;
          setSlots(cleared);
        }
        return;
      }

      if (curStandby && curStandby.prewarm && curStandby.src === wanted) {
        return;
      }

      slotSeqRef.current += 1;
      const prewarmSlot: MediaSlot = {
        key: slotSeqRef.current,
        src: wanted,
        fallbackSrc: "",
        isVideo: true,
        loop: false,
        playbackKey: -1,
        transitionMode: "blend",
        ready: false,
        prewarm: true,
      };
      const nextSlots: [MediaSlot | null, MediaSlot | null] =
        standbyIdx === 0 ? [prewarmSlot, curActive] : [curActive, prewarmSlot];
      slotsRef.current = nextSlots;
      setSlots(nextSlots);
    }, [nextSrc, activeIdx, dissolve.stage]);

    // Pause mounted slot <video> decoding when host window is hidden, and resume non-ended
    // videos only when returning from hidden -> visible (never call play() on ended one-shot
    // transition clips, which would rewind them to frame 0 per HTMLMediaElement spec).
    useEffect(() => {
      const wasPaused = wasPausedRef.current;
      wasPausedRef.current = paused;
      if (!paused && !wasPaused) return;

      ([0, 1] as const).forEach((idx) => {
        const video = videoElsRef.current[idx];
        const slot = slots[idx];
        if (!video || !slot || !slot.isVideo) return;
        if (paused) {
          if (!video.paused) {
            video.pause();
          }
        } else if (!slot.prewarm && video.paused && !video.ended) {
          void video.play().catch(() => {});
        }
      });
    }, [paused, activeIdx, slots]);

    const fallbackSlotToStatic = useCallback(
      (slotIdx: 0 | 1, slotKey: number) => {
        const targetSlot = slotsRef.current[slotIdx];
        if (!targetSlot || targetSlot.prewarm || targetSlot.key !== slotKey) return;

        // Transition clips intentionally have empty fallbackSrc: notify error handler immediately
        if (
          !targetSlot.isVideo ||
          !targetSlot.fallbackSrc ||
          targetSlot.fallbackSrc === targetSlot.src
        ) {
          if (slotKey === latestSlotKeyRef.current) {
            onMediaError?.(targetSlot.clipSeq);
          }
          return;
        }

        const isIncomingLayer = slotIdx !== activeIdxRef.current;
        const nextSlot: MediaSlot = {
          ...targetSlot,
          src: targetSlot.fallbackSrc,
          isVideo: false,
          loop: true,
          ready: !isIncomingLayer,
        };

        const nextSlots: [MediaSlot | null, MediaSlot | null] =
          slotIdx === 0 ? [nextSlot, slotsRef.current[1]] : [slotsRef.current[0], nextSlot];
        slotsRef.current = nextSlots;
        setSlots(nextSlots);
      },
      [onMediaError],
    );

    const renderSlot = (slot: MediaSlot, slotIdx: 0 | 1, isIncomingLayer: boolean) => {
      let layerClass: string;
      if (isIncomingLayer) {
        if (slot.prewarm || !slot.ready || dissolve.stage === "none") {
          layerClass = `pet-media-layer is-incoming is-cut${!slot.prewarm && slot.ready ? " is-ready" : ""}`;
        } else if (dissolve.stage === "in" || dissolve.stage === "out") {
          layerClass = "pet-media-layer is-incoming is-staggered is-ready";
        } else {
          // dissolve.stage === "linear"
          layerClass = `pet-media-layer is-incoming${dissolve.isBlend ? " is-blend" : ""} is-ready`;
        }
      } else if (dissolve.stage === "out") {
        layerClass = "pet-media-layer is-active is-staggered is-fading-out";
      } else if (dissolve.stage === "linear") {
        layerClass = `pet-media-layer is-active${dissolve.isBlend ? " is-blend" : ""} is-fading-out`;
      } else {
        layerClass = "pet-media-layer is-active is-cut";
      }

      if (slot.isVideo) {
        return (
          <video
            key={slot.key}
            ref={(el) => {
              videoElsRef.current[slotIdx] = el;
            }}
            className={`pet-sprite ${layerClass}`}
            src={slot.src}
            autoPlay={!paused && !slot.prewarm}
            muted
            playsInline
            loop={slot.loop}
            preload="auto"
            style={{ background: "transparent" }}
            onLoadedData={(e) => {
              if (slot.prewarm) return;
              if (pausedRef.current) {
                if (isIncomingLayer) markIncomingReady(slotIdx, slot.key);
                return;
              }
              const video = e.currentTarget;
              const playPromise = video.play();
              if (playPromise && typeof playPromise.then === "function") {
                playPromise
                  .then(() => {
                    if (isIncomingLayer) armIncomingVideoFrame(video, slotIdx, slot.key);
                  })
                  .catch(() => {
                    if (isIncomingLayer) markIncomingReady(slotIdx, slot.key);
                  });
              } else if (isIncomingLayer) {
                armIncomingVideoFrame(video, slotIdx, slot.key);
              }
            }}
            onCanPlay={(e) => {
              if (slot.prewarm || pausedRef.current) return;
              const video = e.currentTarget;
              if (video.paused && !video.ended) {
                void video.play().catch(() => {});
              }
              if (isIncomingLayer && video.readyState >= 2 && !video.paused) {
                armIncomingVideoFrame(video, slotIdx, slot.key);
              }
            }}
            onPlaying={(e) => {
              if (slot.prewarm || pausedRef.current) return;
              if (isIncomingLayer) armIncomingVideoFrame(e.currentTarget, slotIdx, slot.key);
            }}
            onError={() => {
              if (slot.prewarm) return;
              fallbackSlotToStatic(slotIdx, slot.key);
            }}
            onEnded={() => {
              if (slot.prewarm) return;
              if (!slot.loop && slot.key === latestSlotKeyRef.current) {
                onMediaEnded?.(slot.clipSeq);
              }
            }}
          />
        );
      }

      return (
        <img
          key={slot.key}
          className={`pet-sprite ${layerClass}`}
          src={slot.src}
          alt={alt}
          draggable={false}
          onLoad={() => {
            if (isIncomingLayer) markIncomingReady(slotIdx, slot.key);
          }}
          onError={() => {
            if (isIncomingLayer) markIncomingReady(slotIdx, slot.key);
          }}
        />
      );
    };

    const stackStyle = {
      ...(filterStyle ? { filter: filterStyle } : {}),
      "--pet-dissolve-ms": `${dissolve.totalMs}ms`,
      "--pet-dissolve-half-ms": `${dissolve.halfMs}ms`,
    } as React.CSSProperties;

    const slot0Class =
      activeIdx === 0
        ? "pet-media-slot is-active"
        : `pet-media-slot is-incoming${slots[0] && !slots[0].prewarm && slots[0].ready ? " is-ready" : ""}`;
    const slot1Class =
      activeIdx === 1
        ? "pet-media-slot is-active"
        : `pet-media-slot is-incoming${slots[1] && !slots[1].prewarm && slots[1].ready ? " is-ready" : ""}`;

    return (
      <div ref={ref} className="pet-media-stack" style={stackStyle}>
        <div className={slot0Class}>
          {slots[0] && renderSlot(slots[0], 0, activeIdx !== 0)}
        </div>
        <div className={slot1Class}>
          {slots[1] && renderSlot(slots[1], 1, activeIdx !== 1)}
        </div>
        {preloadUrls && preloadUrls.length > 0 && (
          <div className="pet-preload-pool" aria-hidden="true">
            {preloadUrls.map((url) => (
              <video
                key={url}
                src={url}
                preload="auto"
                muted
                playsInline
                onError={() => {}}
              />
            ))}
          </div>
        )}
      </div>
    );
  },
);

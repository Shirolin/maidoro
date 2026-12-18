import React, { useCallback, useEffect, useRef, useState } from "react";

interface MediaSlot {
  key: number;
  src: string;
  fallbackSrc: string;
  isVideo: boolean;
  loop: boolean;
  playbackKey: number;
  ready: boolean;
}

interface PetMediaCrossfadeProps {
  src: string;
  fallbackSrc: string;
  isVideo: boolean;
  loop: boolean;
  playbackKey?: number;
  alt: string;
  filterStyle?: string;
  onMediaEnded?: () => void;
  onSwapped?: () => void;
}

const CROSSFADE_MS = 180;

export const PetMediaCrossfade: React.FC<PetMediaCrossfadeProps> = ({
  src,
  fallbackSrc,
  isVideo,
  loop,
  playbackKey = 0,
  alt,
  filterStyle,
  onMediaEnded,
  onSwapped,
}) => {
  const slotSeqRef = useRef(1);
  const commitTimerRef = useRef<number | null>(null);

  const [active, setActive] = useState<MediaSlot>(() => ({
    key: 1,
    src,
    fallbackSrc,
    isVideo,
    loop,
    playbackKey,
    ready: true,
  }));
  const [incoming, setIncoming] = useState<MediaSlot | null>(null);

  const activeRef = useRef(active);
  activeRef.current = active;
  const incomingRef = useRef(incoming);
  incomingRef.current = incoming;

  const clearCommitTimer = useCallback(() => {
    if (commitTimerRef.current !== null) {
      window.clearTimeout(commitTimerRef.current);
      commitTimerRef.current = null;
    }
  }, []);

  useEffect(() => {
    return () => clearCommitTimer();
  }, [clearCommitTimer]);

  // Queue incoming layer whenever target media or playbackKey changes
  useEffect(() => {
    if (!src) return;
    const curActive = activeRef.current;
    const curIncoming = incomingRef.current;

    if (
      curIncoming &&
      curIncoming.src === src &&
      curIncoming.isVideo === isVideo &&
      curIncoming.loop === loop &&
      curIncoming.playbackKey === playbackKey
    ) {
      return;
    }

    if (
      !curIncoming &&
      curActive.src === src &&
      curActive.isVideo === isVideo &&
      curActive.loop === loop &&
      curActive.playbackKey === playbackKey
    ) {
      return;
    }

    clearCommitTimer();
    slotSeqRef.current += 1;
    setIncoming({
      key: slotSeqRef.current,
      src,
      fallbackSrc,
      isVideo,
      loop,
      playbackKey,
      ready: false,
    });
  }, [src, fallbackSrc, isVideo, loop, playbackKey, clearCommitTimer]);

  const markIncomingReady = useCallback(
    (slotKey: number) => {
      setIncoming((prev) => {
        if (!prev || prev.key !== slotKey || prev.ready) return prev;
        const readySlot = { ...prev, ready: true };
        clearCommitTimer();
        commitTimerRef.current = window.setTimeout(() => {
          commitTimerRef.current = null;
          setActive(readySlot);
          setIncoming((cur) => (cur && cur.key === slotKey ? null : cur));
          onSwapped?.();
        }, CROSSFADE_MS + 16);
        return readySlot;
      });
    },
    [clearCommitTimer, onSwapped],
  );

  const fallbackSlotToStatic = useCallback((isIncomingLayer: boolean, slotKey: number) => {
    const applyFallback = (prev: MediaSlot | null): MediaSlot | null => {
      if (!prev || prev.key !== slotKey) return prev;
      if (!prev.isVideo || !prev.fallbackSrc || prev.fallbackSrc === prev.src) {
        return prev;
      }
      return {
        ...prev,
        src: prev.fallbackSrc,
        isVideo: false,
        loop: true,
        ready: !isIncomingLayer,
      };
    };

    if (isIncomingLayer) {
      setIncoming((prev) => applyFallback(prev));
    } else {
      setActive((prev) => applyFallback(prev) ?? prev);
    }
  }, []);

  const renderSlot = (slot: MediaSlot, isIncomingLayer: boolean) => {
    const layerClass = isIncomingLayer
      ? `pet-media-layer is-incoming${slot.ready ? " is-ready" : ""}`
      : "pet-media-layer is-active";

    const style: React.CSSProperties | undefined = filterStyle ? { filter: filterStyle } : undefined;

    if (slot.isVideo) {
      const videoStyle: React.CSSProperties = filterStyle
        ? { background: "transparent", filter: filterStyle }
        : { background: "transparent" };
      return (
        <video
          key={slot.key}
          className={`pet-sprite ${layerClass}`}
          src={slot.src}
          autoPlay
          muted
          playsInline
          loop={slot.loop}
          preload="auto"
          style={videoStyle}
          onLoadedData={(e) => {
            void e.currentTarget.play().catch(() => {});
            if (isIncomingLayer) markIncomingReady(slot.key);
          }}
          onCanPlay={(e) => {
            void e.currentTarget.play().catch(() => {});
            if (isIncomingLayer) markIncomingReady(slot.key);
          }}
          onError={() => fallbackSlotToStatic(isIncomingLayer, slot.key)}
          onEnded={() => {
            if (!slot.loop) {
              onMediaEnded?.();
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
        style={style}
        onLoad={() => {
          if (isIncomingLayer) markIncomingReady(slot.key);
        }}
        onError={() => {
          if (isIncomingLayer) markIncomingReady(slot.key);
        }}
      />
    );
  };

  return (
    <div className="pet-media-stack">
      {renderSlot(active, false)}
      {incoming && renderSlot(incoming, true)}
    </div>
  );
};

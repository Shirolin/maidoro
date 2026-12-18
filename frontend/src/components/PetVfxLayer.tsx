import React from "react";
import type { PetVisualState, VfxBadge } from "../types";
import "../styles/pet-vfx.css";

export type VfxBurstKind =
  | "focus-start"
  | "break-start"
  | "long-break-start"
  | "celebrate"
  | "drag-start"
  | "poke"
  | "mini-celebrate";

export interface VfxBurstEvent {
  id: number;
  kind: VfxBurstKind;
  /** Optional relative position (0-100%) inside stage for poke ripple/hearts. */
  originX?: number;
  originY?: number;
  /** True when user rapidly pokes >= 3 times within 3 seconds. */
  rapidPoke?: boolean;
}

interface PetVfxLayerProps {
  visualState: PetVisualState;
  badge: VfxBadge;
  vfxEnabled: boolean;
  clickThrough: boolean;
  burst: VfxBurstEvent | null;
  miniMode?: boolean;
}

const CELEBRATE_WAVE_1 = [
  { kind: "star", tx: "-66px", ty: "-66px", rot: "-35deg", color: "#F27B9B", delay: "0ms" },
  { kind: "heart", tx: "64px", ty: "-62px", rot: "30deg", color: "#F27B9B", delay: "40ms" },
  { kind: "confetti", tx: "-82px", ty: "-20px", rot: "-65deg", color: "#49C6C6", delay: "70ms" },
  { kind: "star", tx: "80px", ty: "-24px", rot: "48deg", color: "#FFD166", delay: "55ms" },
  { kind: "heart", tx: "-44px", ty: "-92px", rot: "-20deg", color: "#F6A6BC", delay: "90ms" },
  { kind: "confetti", tx: "42px", ty: "-94px", rot: "38deg", color: "#49C6C6", delay: "100ms" },
  { kind: "star", tx: "0px", ty: "-100px", rot: "12deg", color: "#FFD166", delay: "25ms" },
  { kind: "confetti", tx: "-60px", ty: "16px", rot: "-48deg", color: "#FFD166", delay: "120ms" },
  { kind: "heart", tx: "58px", ty: "14px", rot: "34deg", color: "#F6A6BC", delay: "130ms" },
  { kind: "confetti", tx: "-26px", ty: "-72px", rot: "-72deg", color: "#F27B9B", delay: "80ms" },
  { kind: "confetti", tx: "26px", ty: "-74px", rot: "64deg", color: "#FFD166", delay: "110ms" },
  { kind: "star", tx: "-74px", ty: "-44px", rot: "-24deg", color: "#49C6C6", delay: "140ms" },
];

const CELEBRATE_WAVE_2 = [
  { kind: "heart", tx: "-56px", ty: "-80px", rot: "-28deg", color: "#F27B9B", delay: "620ms" },
  { kind: "star", tx: "54px", ty: "-82px", rot: "36deg", color: "#FFD166", delay: "650ms" },
  { kind: "confetti", tx: "-78px", ty: "-34px", rot: "-52deg", color: "#F6A6BC", delay: "680ms" },
  { kind: "confetti", tx: "76px", ty: "-36px", rot: "58deg", color: "#49C6C6", delay: "700ms" },
  { kind: "star", tx: "-18px", ty: "-98px", rot: "-18deg", color: "#49C6C6", delay: "660ms" },
  { kind: "heart", tx: "20px", ty: "-96px", rot: "22deg", color: "#F27B9B", delay: "690ms" },
  { kind: "confetti", tx: "-48px", ty: "8px", rot: "-40deg", color: "#FFD166", delay: "720ms" },
  { kind: "star", tx: "48px", ty: "10px", rot: "44deg", color: "#F6A6BC", delay: "740ms" },
];

const BREAK_BUBBLES = [
  { bx0: "-28px", bx1: "-46px", by1: "-54px", delay: "0ms" },
  { bx0: "24px", bx1: "44px", by1: "-62px", delay: "110ms" },
  { bx0: "-10px", bx1: "-22px", by1: "-76px", delay: "220ms" },
  { bx0: "12px", bx1: "30px", by1: "-44px", delay: "300ms" },
];

const STARDUST_DROPS = [
  { sx0: "-56px", sx1: "-48px", color: "#49C6C6", delay: "0ms" },
  { sx0: "-24px", sx1: "-30px", color: "#F6A6BC", delay: "140ms" },
  { sx0: "8px", sx1: "14px", color: "#FFD166", delay: "80ms" },
  { sx0: "38px", sx1: "46px", color: "#49C6C6", delay: "210ms" },
  { sx0: "58px", sx1: "50px", color: "#F6A6BC", delay: "280ms" },
];

const POKE_HEARTS = [
  { hx: "-26px", hy: "-38px", hrot: "-20deg", delay: "0ms" },
  { hx: "28px", hy: "-34px", hrot: "22deg", delay: "70ms" },
  { hx: "2px", hy: "-48px", hrot: "6deg", delay: "130ms" },
];

const POKE_RAPID_EXTRA_HEARTS = [
  { hx: "-42px", hy: "-18px", hrot: "-34deg", delay: "90ms" },
  { hx: "42px", hy: "-20px", hrot: "32deg", delay: "150ms" },
];

const MINI_STARS = [
  { mx: "-58px", my: "-24px", mrot: "-28deg", color: "#F27B9B", delay: "0ms" },
  { mx: "58px", my: "-22px", mrot: "28deg", color: "#FFD166", delay: "40ms" },
  { mx: "-42px", my: "22px", mrot: "-40deg", color: "#49C6C6", delay: "90ms" },
  { mx: "42px", my: "24px", mrot: "42deg", color: "#F6A6BC", delay: "70ms" },
  { mx: "0px", my: "-32px", mrot: "14deg", color: "#FFD166", delay: "50ms" },
  { mx: "0px", my: "30px", mrot: "-16deg", color: "#F27B9B", delay: "110ms" },
];

function StarPath() {
  return (
    <path
      fill="currentColor"
      d="M10 1.4l2.4 5.4 5.9.6-4.4 3.9 1.3 5.8L10 14.1l-5.2 3 1.3-5.8-4.4-3.9 5.9-.6L10 1.4z"
    />
  );
}

function HeartPath() {
  return (
    <path
      fill="currentColor"
      d="M10 17.2l-1.2-1.1C4.4 12.1 1.6 9.5 1.6 6.3 1.6 3.8 3.6 2 6.1 2c1.4 0 2.8.7 3.9 1.8C11.1 2.7 12.5 2 13.9 2c2.5 0 4.5 1.8 4.5 4.3 0 3.2-2.8 5.8-7.2 9.8L10 17.2z"
    />
  );
}

export const PetVfxLayer: React.FC<PetVfxLayerProps> = ({
  visualState,
  badge,
  vfxEnabled,
  clickThrough,
  burst,
  miniMode = false,
}) => {
  if (!vfxEnabled) return null;

  if (miniMode) {
    if (clickThrough || !burst || burst.kind !== "mini-celebrate") {
      return null;
    }
    return (
      <div className="pet-vfx-mini-layer" key={burst.id} aria-hidden="true">
        {MINI_STARS.map((s, idx) => (
          <svg
            key={idx}
            className="vfx-mini-star"
            viewBox="0 0 20 20"
            style={
              {
                "--mx": s.mx,
                "--my": s.my,
                "--mrot": s.mrot,
                color: s.color,
                animationDelay: s.delay,
              } as React.CSSProperties
            }
          >
            <StarPath />
          </svg>
        ))}
      </div>
    );
  }

  const pokeX = `${burst?.originX ?? 50}%`;
  const pokeY = `${burst?.originY ?? 45}%`;

  return (
    <div className="pet-vfx-layer" aria-hidden="true">
      {/* ---------------- Layer 3: Persistent State Badges ---------------- */}
      {badge === "sparkle" && (
        <svg className="vfx-sparkle" viewBox="0 0 24 24">
          <path
            d="M12 2.5C12.7 7.8 16.2 11.3 21.5 12C16.2 12.7 12.7 16.2 12 21.5C11.3 16.2 7.8 12.7 2.5 12C7.8 11.3 11.3 7.8 12 2.5Z"
            fill="var(--pet-primary, #F27B9B)"
          />
          <circle cx="18.8" cy="5.2" r="1.6" fill="var(--pet-accent, #49C6C6)" />
        </svg>
      )}

      {badge === "sweat" && (
        <svg className="vfx-sweat" viewBox="0 0 18 24">
          <path
            d="M9 2.2C9 2.2 15.5 10.6 15.5 15.2C15.5 18.9 12.6 21.8 9 21.8C5.4 21.8 2.5 18.9 2.5 15.2C2.5 10.6 9 2.2 9 2.2Z"
            fill="#8ED8F8"
            stroke="#263056"
            strokeWidth="1.5"
          />
          <ellipse cx="7" cy="14.5" rx="1.6" ry="2.6" fill="#FFFFFF" opacity="0.85" />
        </svg>
      )}

      {badge === "tea" && (
        <svg className="vfx-tea" viewBox="0 0 36 46">
          <path
            className="vfx-tea-steam-1"
            d="M12 21 C10 16, 15 13, 12 8"
            fill="none"
            stroke="#FFFFFF"
            strokeWidth="2.2"
            strokeLinecap="round"
          />
          <path
            className="vfx-tea-steam-2"
            d="M20 20 C22 15, 17 12, 20 6"
            fill="none"
            stroke="#D9F6F6"
            strokeWidth="2"
            strokeLinecap="round"
          />
          <path
            d="M7 24 H25 V33 C25 37.5 21.4 41 16.5 41 H15.5 C10.6 41 7 37.5 7 33 Z"
            fill="#FFFFFF"
            stroke="#263056"
            strokeWidth="1.8"
          />
          <path
            d="M25 27 H28 C30 27 31.2 28.4 31.2 30.2 C31.2 32 30 33.4 28 33.4 H25"
            fill="none"
            stroke="#263056"
            strokeWidth="1.8"
          />
          <rect x="9.5" y="29" width="13" height="3.2" rx="1.6" fill="var(--pet-accent, #49C6C6)" />
        </svg>
      )}

      {badge === "zzz" && (
        <div className="vfx-zzz">
          <span className="vfx-zzz-char vfx-zzz-1">Z</span>
          <span className="vfx-zzz-char vfx-zzz-2">z</span>
          <span className="vfx-zzz-char vfx-zzz-3">z</span>
        </div>
      )}

      {badge === "music" && (
        <div className="vfx-music">
          <span className="vfx-note vfx-note-1">♪</span>
          <span className="vfx-note vfx-note-2">♫</span>
        </div>
      )}

      {badge === "pause" && (
        <div className="vfx-pause">
          <svg width="12" height="12" viewBox="0 0 14 14" fill="var(--pet-secondary, #263056)">
            <rect x="2.5" y="2" width="3.2" height="10" rx="1.2" />
            <rect x="8.3" y="2" width="3.2" height="10" rx="1.2" />
          </svg>
        </div>
      )}

      {badge === "exclaim" && !clickThrough && (
        <div className="vfx-exclaim-wrap" key={`exclaim-${burst?.id ?? 0}`}>
          <svg className="vfx-exclaim" viewBox="0 0 46 32">
            <text
              x="23"
              y="24"
              textAnchor="middle"
              fontSize="22"
              fontWeight="900"
              fill="var(--pet-primary, #F27B9B)"
              stroke="var(--pet-secondary, #263056)"
              strokeWidth="2.6"
              paintOrder="stroke"
            >
              ?!
            </text>
          </svg>
          <span className="vfx-blush vfx-blush-left" />
          <span className="vfx-blush vfx-blush-right" />
        </div>
      )}

      {visualState === "celebrate" && !clickThrough && (
        <svg className="vfx-celebrate-halo" viewBox="0 0 60 28">
          <path
            d="M14 16 L16.2 10 L18.4 16 L24 18 L18.4 20 L16.2 26 L14 20 L8.4 18 Z"
            fill="#FFD166"
          />
          <path
            d="M30 4 L31.6 8.5 L36 10 L31.6 11.5 L30 16 L28.4 11.5 L24 10 L28.4 8.5 Z"
            fill="var(--pet-primary, #F27B9B)"
          />
          <path
            d="M45 14 L46.8 18.5 L51 20 L46.8 21.5 L45 26 L43.2 21.5 L39 20 L43.2 18.5 Z"
            fill="#FFD166"
          />
        </svg>
      )}

      {/* ---------------- Layer 4: One-Shot Burst Effects ---------------- */}
      {!clickThrough && burst && (
        <React.Fragment key={burst.id}>
          {burst.kind === "focus-start" && <div className="vfx-foot-ripple" />}

          {burst.kind === "break-start" &&
            BREAK_BUBBLES.map((b, idx) => (
              <span
                key={idx}
                className="vfx-bubble-dot"
                style={
                  {
                    "--bx0": b.bx0,
                    "--bx1": b.bx1,
                    "--by1": b.by1,
                    animationDelay: b.delay,
                  } as React.CSSProperties
                }
              />
            ))}

          {burst.kind === "long-break-start" &&
            STARDUST_DROPS.map((d, idx) => (
              <svg
                key={idx}
                className="vfx-stardust"
                viewBox="0 0 20 20"
                style={
                  {
                    "--sx0": d.sx0,
                    "--sx1": d.sx1,
                    color: d.color,
                    animationDelay: d.delay,
                  } as React.CSSProperties
                }
              >
                <StarPath />
              </svg>
            ))}

          {burst.kind === "drag-start" && (
            <svg className="vfx-drag-lines" viewBox="0 0 74 28">
              <path
                d="M12 20 L4 8 M20 15 L15 4"
                stroke="var(--pet-secondary, #263056)"
                strokeWidth="2.4"
                strokeLinecap="round"
              />
              <path
                d="M62 20 L70 8 M54 15 L59 4"
                stroke="var(--pet-primary, #F27B9B)"
                strokeWidth="2.4"
                strokeLinecap="round"
              />
            </svg>
          )}

          {burst.kind === "poke" && (
            <>
              <span className="vfx-poke-ripple" style={{ left: pokeX, top: pokeY }} />
              {[...POKE_HEARTS, ...(burst.rapidPoke ? POKE_RAPID_EXTRA_HEARTS : [])].map((h, idx) => (
                <svg
                  key={idx}
                  className="vfx-poke-heart"
                  viewBox="0 0 20 20"
                  style={
                    {
                      left: pokeX,
                      top: pokeY,
                      "--hx": h.hx,
                      "--hy": h.hy,
                      "--hrot": h.hrot,
                      animationDelay: h.delay,
                    } as React.CSSProperties
                  }
                >
                  <HeartPath />
                </svg>
              ))}
            </>
          )}

          {burst.kind === "celebrate" &&
            [...CELEBRATE_WAVE_1, ...CELEBRATE_WAVE_2].map((p, idx) =>
              p.kind === "confetti" ? (
                <span
                  key={idx}
                  className="vfx-burst-piece is-confetti"
                  style={
                    {
                      "--tx": p.tx,
                      "--ty": p.ty,
                      "--rot": p.rot,
                      background: p.color,
                      borderRadius: "2px",
                      animationDelay: p.delay,
                    } as React.CSSProperties
                  }
                />
              ) : (
                <svg
                  key={idx}
                  className="vfx-burst-piece"
                  viewBox="0 0 20 20"
                  style={
                    {
                      "--tx": p.tx,
                      "--ty": p.ty,
                      "--rot": p.rot,
                      color: p.color,
                      animationDelay: p.delay,
                    } as React.CSSProperties
                  }
                >
                  {p.kind === "heart" ? <HeartPath /> : <StarPath />}
                </svg>
              ),
            )}
        </React.Fragment>
      )}
    </div>
  );
};

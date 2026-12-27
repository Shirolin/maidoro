import type {
  MotionMode,
  PetVisualState,
  ThemeColors,
  ThemeManifest,
  ThemeStateConfig,
  ThemeVariant,
  VfxBadge,
} from "../types";

export interface ResolvedThemeColors {
  primary: string;
  primaryLight: string;
  secondary: string;
  accent: string;
  bubbleBg: string;
  bubbleBorder: string;
  bubbleText: string;
}

export interface ResolvedStateMedia {
  url: string;
  fallbackStaticUrl: string;
  isVideo: boolean;
  motionMode: MotionMode;
  loop: boolean;
}

export interface ResolvedTransitionClip {
  url: string;
  durationMs: number;
  isVideo: boolean;
}

export interface ResolvedStateTransitions {
  enter: ResolvedTransitionClip | null;
  exit: ResolvedTransitionClip | null;
}

export const DEFAULT_THEME_COLORS: ResolvedThemeColors = {
  primary: "#F27B9B",
  primaryLight: "#F6A6BC",
  secondary: "#263056",
  accent: "#49C6C6",
  bubbleBg: "#FFFFFF",
  bubbleBorder: "#F6A6BC",
  bubbleText: "#263056",
};

export const DEFAULT_STATE_CONFIG: ThemeStateConfig = {
  image: "idle.webp",
  floatAmp: 4,
  floatSpeed: 3.2,
  tiltDeg: 1.5,
  breathe: 0.02,
};

const DEFAULT_BADGE_MAP: Record<PetVisualState, VfxBadge> = {
  idle: "none",
  focus: "sparkle",
  "focus-end": "sweat",
  break: "tea",
  "long-break": "zzz",
  paused: "pause",
  celebrate: "none",
  drag: "none",
  poke: "exclaim",
  mini: "none",
};

const VALID_BADGES = new Set<string>([
  "none",
  "sparkle",
  "sweat",
  "tea",
  "zzz",
  "music",
  "pause",
  "exclaim",
  "bell",
  "hourglass",
  "game",
  "book",
]);

export function resolveThemeColors(theme?: ThemeManifest | null): ResolvedThemeColors {
  const c: Partial<ThemeColors> = theme?.colors ?? {};
  return {
    primary: c.primary || DEFAULT_THEME_COLORS.primary,
    primaryLight: c.primaryLight || c.bubbleBorder || DEFAULT_THEME_COLORS.primaryLight,
    secondary: c.secondary || DEFAULT_THEME_COLORS.secondary,
    accent: c.accent || DEFAULT_THEME_COLORS.accent,
    bubbleBg: c.bubbleBg || c.bubble || DEFAULT_THEME_COLORS.bubbleBg,
    bubbleBorder: c.bubbleBorder || c.primaryLight || DEFAULT_THEME_COLORS.bubbleBorder,
    bubbleText: c.bubbleText || c.text || DEFAULT_THEME_COLORS.bubbleText,
  };
}

export function isVfxEnabled(theme?: ThemeManifest | null): boolean {
  return theme?.vfxEnabled !== false;
}

let runtimePlatform = "";
let runtimeMediaBaseUrl = "";

export function configureMediaRuntime(platform?: string, mediaBaseUrl?: string): void {
  runtimePlatform = (platform ?? "").trim().toLowerCase();
  runtimeMediaBaseUrl = (mediaBaseUrl ?? "").trim().replace(/\/+$/, "");
}

export function getRuntimePlatform(): string {
  return runtimePlatform;
}

export function getMediaBaseUrl(): string {
  return runtimeMediaBaseUrl;
}

export function isVideoMedia(fileOrUrl: string): boolean {
  if (!fileOrUrl) return false;
  const clean = fileOrUrl.split(/[?#]/)[0].toLowerCase();
  return clean.endsWith(".webm") || clean.endsWith(".mov");
}

function isUnsupportedAlphaVideoOnCurrentPlatform(fileOrUrl: string): boolean {
  if (runtimePlatform !== "darwin" || !fileOrUrl) return false;
  const clean = fileOrUrl.split(/[?#]/)[0].toLowerCase();
  return clean.endsWith(".webm");
}

/**
 * Resolves the character transform-origin from v0.2.0 `canvas.anchor` (e.g. "50% 92%")
 * or legacy `anchor` ({ x, y }), defaulting to "50% 92%".
 */
export function resolveAnchorOrigin(theme?: ThemeManifest | null): string {
  const raw = theme?.canvas?.anchor?.trim();
  if (raw) {
    return raw;
  }
  if (theme?.anchor && typeof theme.anchor.x === "number" && typeof theme.anchor.y === "number") {
    const xPct = Math.round(theme.anchor.x * 1000) / 10;
    const yPct = Math.round(theme.anchor.y * 1000) / 10;
    return `${xPct}% ${yPct}%`;
  }
  return "50% 92%";
}

export function resolveStateConfig(
  theme: ThemeManifest | null | undefined,
  state: PetVisualState,
): ThemeStateConfig {
  const fallback = theme?.states?.idle ?? DEFAULT_STATE_CONFIG;
  const found = theme?.states?.[state];
  if (!found) return fallback;
  return {
    image: found.image || fallback.image,
    static: found.static,
    floatAmp: typeof found.floatAmp === "number" ? found.floatAmp : fallback.floatAmp,
    floatSpeed: typeof found.floatSpeed === "number" ? found.floatSpeed : fallback.floatSpeed,
    tiltDeg: typeof found.tiltDeg === "number" ? found.tiltDeg : fallback.tiltDeg,
    breathe: typeof found.breathe === "number" ? found.breathe : fallback.breathe,
    badge: found.badge,
    filter: found.filter,
    motionMode: found.motionMode,
    loop: found.loop,
    variantIntervalSec: found.variantIntervalSec,
    variants: found.variants,
    transitions: found.transitions,
  };
}

const DEFAULT_TRANSITION_DURATION_MS = 1000;

export function resolveStateTransitions(
  theme: ThemeManifest | null | undefined,
  state: PetVisualState,
  version: number,
): ResolvedStateTransitions {
  const tr = theme?.states?.[state]?.transitions;
  if (!tr) {
    return { enter: null, exit: null };
  }
  const themeId = theme?.id || "pink-maid";

  const enterFile = typeof tr.enter === "string" ? tr.enter.trim() : "";
  const exitFile = typeof tr.exit === "string" ? tr.exit.trim() : "";

  const enter: ResolvedTransitionClip | null =
    enterFile && !isUnsupportedAlphaVideoOnCurrentPlatform(enterFile)
      ? {
          url: buildAssetUrl(themeId, enterFile, version),
          durationMs:
            typeof tr.enterMs === "number" && Number.isFinite(tr.enterMs) && tr.enterMs > 0
              ? tr.enterMs
              : DEFAULT_TRANSITION_DURATION_MS,
          isVideo: isVideoMedia(enterFile),
        }
      : null;

  const exit: ResolvedTransitionClip | null =
    exitFile && !isUnsupportedAlphaVideoOnCurrentPlatform(exitFile)
      ? {
          url: buildAssetUrl(themeId, exitFile, version),
          durationMs:
            typeof tr.exitMs === "number" && Number.isFinite(tr.exitMs) && tr.exitMs > 0
              ? tr.exitMs
              : DEFAULT_TRANSITION_DURATION_MS,
          isVideo: isVideoMedia(exitFile),
        }
      : null;

  return { enter, exit };
}

export function resolveMotionMode(cfg: ThemeStateConfig): MotionMode {
  if (cfg.motionMode === "native") return "native";
  if (cfg.motionMode === "procedural") return "procedural";
  return isVideoMedia(cfg.image) ? "native" : "procedural";
}

function deriveStaticFallbackFile(cfg: ThemeStateConfig): string {
  if (cfg.static && cfg.static.trim() !== "") {
    return cfg.static.trim();
  }
  if (isVideoMedia(cfg.image)) {
    return cfg.image.replace(/\.(webm|mov)$/i, ".png");
  }
  return cfg.image;
}

/**
 * Resolves the active media (video or image), fallback static PNG, motionMode, and loop flag
 * for a given visual state, supporting v0.3.0 native WebM/HEVC-Alpha/WebP animation and
 * v0.2.0 procedural PNGs. On macOS WKWebView, third-party .webm-only packs without .mov
 * siblings degrade gracefully to static artwork + procedural CSS motion instead of a black box.
 */
export function resolveStateMedia(
  theme: ThemeManifest | null | undefined,
  state: PetVisualState,
  version: number,
): ResolvedStateMedia {
  const themeId = theme?.id || "pink-maid";
  const cfg = resolveStateConfig(theme, state);
  const motionMode = resolveMotionMode(cfg);
  const fallbackFile = deriveStaticFallbackFile(cfg);
  const fallbackStaticUrl = buildAssetUrl(themeId, fallbackFile, version);

  if (isUnsupportedAlphaVideoOnCurrentPlatform(cfg.image)) {
    return {
      url: fallbackStaticUrl,
      fallbackStaticUrl,
      isVideo: false,
      motionMode: "procedural",
      loop: true,
    };
  }

  // Native frame-by-frame video/animated image mode: use cfg.image directly
  if (motionMode === "native") {
    const file = cfg.image;
    return {
      url: buildAssetUrl(themeId, file, version),
      fallbackStaticUrl,
      isVideo: isVideoMedia(file),
      motionMode: "native",
      loop: cfg.loop !== false,
    };
  }

  // Procedural mode (v0.2.0 anti-double-animation rule): prefer static PNG when vfxEnabled !== false
  const file =
    isVfxEnabled(theme) && cfg.static && cfg.static.trim() !== ""
      ? cfg.static.trim()
      : cfg.image;

  return {
    url: buildAssetUrl(themeId, file, version),
    fallbackStaticUrl,
    isVideo: isVideoMedia(file),
    motionMode: "procedural",
    loop: cfg.loop !== false,
  };
}

export function resolveStateImageFile(
  theme: ThemeManifest | null | undefined,
  state: PetVisualState,
): string {
  const cfg = resolveStateConfig(theme, state);
  if (cfg.motionMode === "native" || isVideoMedia(cfg.image)) {
    return cfg.image;
  }
  if (isVfxEnabled(theme) && cfg.static && cfg.static.trim() !== "") {
    return cfg.static.trim();
  }
  return cfg.image;
}

export function resolveStateBadge(
  theme: ThemeManifest | null | undefined,
  state: PetVisualState,
): VfxBadge {
  if (!isVfxEnabled(theme)) return "none";
  const cfg = theme?.states?.[state];
  if (cfg && typeof cfg.badge === "string" && cfg.badge.trim() !== "") {
    const normalized = cfg.badge.trim().toLowerCase();
    if (VALID_BADGES.has(normalized)) {
      return normalized as VfxBadge;
    }
  }
  return DEFAULT_BADGE_MAP[state] ?? "none";
}

export function resolveStateFilter(
  theme: ThemeManifest | null | undefined,
  state: PetVisualState,
): string {
  const cfg = theme?.states?.[state];
  if (cfg && typeof cfg.filter === "string") {
    return cfg.filter.trim();
  }
  return "";
}

const FESTIVAL_ALIASES: Record<string, string> = {
  "new-year": "01-01",
  valentine: "02-14",
  halloween: "10-31",
  christmas: "12-25",
};

export function localMMDD(now: Date = new Date()): string {
  const mm = String(now.getMonth() + 1).padStart(2, "0");
  const dd = String(now.getDate()).padStart(2, "0");
  return `${mm}-${dd}`;
}

export function normalizeFestivalKey(raw?: string): string {
  const s = (raw ?? "").trim().toLowerCase();
  if (!s) return "";
  return FESTIVAL_ALIASES[s] ?? s;
}

export function filterEligibleVariants(
  variants: ThemeVariant[] | undefined,
  bondLevel: number,
  now: Date = new Date(),
): ThemeVariant[] {
  if (!variants || variants.length === 0) return [];
  const today = localMMDD(now);
  return variants.filter((v) => {
    const min = typeof v.minBondLevel === "number" ? v.minBondLevel : 0;
    if (min > 0 && bondLevel < min) return false;
    const fest = normalizeFestivalKey(v.festival);
    if (fest && fest !== today) return false;
    return true;
  });
}

export function pickWeightedVariant(variants?: ThemeVariant[]): ThemeVariant | null {
  if (!variants || variants.length === 0) return null;
  const valid = variants.filter((v) => v && typeof v.image === "string" && v.image.trim() !== "");
  if (valid.length === 0) return null;
  const totalWeight = valid.reduce((sum, v) => sum + (v.weight && v.weight > 0 ? v.weight : 1), 0);
  let r = Math.random() * totalWeight;
  for (const item of valid) {
    const w = item.weight && item.weight > 0 ? item.weight : 1;
    r -= w;
    if (r <= 0) return item;
  }
  return valid[valid.length - 1];
}

export function resolveVariantIntervalMs(intervalSec?: number[]): number {
  let minSec = 25;
  let maxSec = 55;
  if (Array.isArray(intervalSec) && intervalSec.length >= 2) {
    const a = Number(intervalSec[0]);
    const b = Number(intervalSec[1]);
    if (Number.isFinite(a) && Number.isFinite(b) && a > 0 && b >= a) {
      minSec = a;
      maxSec = b;
    }
  } else if (Array.isArray(intervalSec) && intervalSec.length === 1) {
    const a = Number(intervalSec[0]);
    if (Number.isFinite(a) && a > 0) {
      minSec = a;
      maxSec = a;
    }
  }
  const sec = minSec + Math.random() * (maxSec - minSec);
  return Math.max(1000, Math.round(sec * 1000));
}

export function buildAssetUrl(themeId: string, file: string, version: number): string {
  if (!file) return "";
  if (
    file.startsWith("data:") ||
    file.startsWith("http://") ||
    file.startsWith("https://") ||
    file.startsWith("blob:")
  ) {
    return file;
  }
  if (file.startsWith("/theme/")) {
    return `${runtimeMediaBaseUrl}${file}`;
  }
  const cleanFile = file.replace(/^\/+/, "").replace(/^assets\//, "");
  return `${runtimeMediaBaseUrl}/theme/${encodeURIComponent(themeId)}/assets/${cleanFile}?v=${version}`;
}

export function buildSoundUrl(themeId: string, name: string, version: number): string {
  const clean = name.replace(/^\/+/, "").replace(/^sounds\//, "");
  return `${runtimeMediaBaseUrl}/theme/${encodeURIComponent(themeId)}/sounds/${encodeURIComponent(clean)}?v=${version}`;
}

export function buildBuiltinSoundUrl(name: string, version: number): string {
  const clean = name.replace(/^\/+/, "").replace(/^sounds\//, "").replace(/\.wav$/i, "");
  return `${runtimeMediaBaseUrl}/theme/_builtin/sounds/${encodeURIComponent(clean)}.wav?v=${version}`;
}

import { clamp } from "./format";
import { buildBuiltinSoundUrl, buildSoundUrl } from "./theme";

let audioCtx: AudioContext | null = null;

function getAudioContext(): AudioContext | null {
  if (typeof window === "undefined") return null;
  const Ctor = window.AudioContext || (window as unknown as { webkitAudioContext?: typeof AudioContext }).webkitAudioContext;
  if (!Ctor) return null;
  if (!audioCtx) {
    audioCtx = new Ctor();
  }
  if (audioCtx.state === "suspended") {
    void audioCtx.resume().catch(() => {});
  }
  return audioCtx;
}

/** Gentle chime fallback for browser preview when theme:// protocol is unavailable. */
function playSynthChime(name: string, volume: number): void {
  const ctx = getAudioContext();
  if (!ctx) return;

  const notesMap: Record<string, number[]> = {
    start: [523.25, 659.25],
    break: [659.25, 587.33, 493.88],
    complete: [523.25, 659.25, 783.99, 1046.5],
  };
  const notes = notesMap[name] ?? notesMap.complete;
  const now = ctx.currentTime;
  const gainPeak = clamp(volume, 0, 1) * 0.16;

  notes.forEach((freq, idx) => {
    const osc = ctx.createOscillator();
    const gain = ctx.createGain();
    osc.type = "sine";
    osc.frequency.setValueAtTime(freq, now + idx * 0.11);

    gain.gain.setValueAtTime(0.0001, now + idx * 0.11);
    gain.gain.exponentialRampToValueAtTime(Math.max(0.0002, gainPeak), now + idx * 0.11 + 0.025);
    gain.gain.exponentialRampToValueAtTime(0.0001, now + idx * 0.11 + 0.45);

    osc.connect(gain);
    gain.connect(ctx.destination);
    osc.start(now + idx * 0.11);
    osc.stop(now + idx * 0.11 + 0.48);
  });
}

function tryPlayAudioUrl(url: string, volume: number): Promise<boolean> {
  return new Promise((resolve) => {
    const audio = new Audio();
    audio.volume = clamp(volume, 0, 1);
    audio.preload = "auto";

    let settled = false;
    const finish = (ok: boolean) => {
      if (settled) return;
      settled = true;
      audio.oncanplaythrough = null;
      audio.onerror = null;
      resolve(ok);
    };

    audio.onerror = () => finish(false);
    audio.src = url;
    audio
      .play()
      .then(() => finish(true))
      .catch(() => finish(false));
  });
}

export async function playThemeSound(
  themeId: string,
  name: string,
  version: number,
  volume: number,
  isMockMode: boolean,
): Promise<void> {
  const vol = clamp(volume, 0, 1);
  if (vol <= 0.001) return;

  if (isMockMode) {
    playSynthChime(name, vol);
    return;
  }

  const primaryUrl = buildSoundUrl(themeId, name, version);
  const okPrimary = await tryPlayAudioUrl(primaryUrl, vol);
  if (okPrimary) return;

  const builtinUrl = buildBuiltinSoundUrl(name, version);
  const okBuiltin = await tryPlayAudioUrl(builtinUrl, vol);
  if (okBuiltin) return;

  playSynthChime(name, vol);
}

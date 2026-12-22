import { clamp } from "./format";
import { buildBuiltinSoundUrl, buildSoundUrl } from "./theme";

let audioCtx: AudioContext | null = null;
let currentHtmlAudio: HTMLAudioElement | null = null;
let currentWebStop: (() => void) | null = null;
let alertSeq = 0;

function getAudioContext(): AudioContext | null {
  if (typeof AudioContext === "undefined") return null;
  if (!audioCtx) {
    audioCtx = new AudioContext();
  }
  if (audioCtx.state === "suspended") {
    void audioCtx.resume().catch(() => {});
  }
  return audioCtx;
}

export interface SoundPlayOptions {
  fadeIn?: boolean;
  fadeInSec?: number;
}

function clampFadeInSec(sec: number | undefined): number {
  const v = Number.isFinite(sec) ? Number(sec) : 2.0;
  return Math.round(clamp(v, 1.0, 5.0) * 10) / 10;
}

function stopCurrentAlert(): number {
  alertSeq += 1;
  if (currentHtmlAudio) {
    currentHtmlAudio.pause();
    currentHtmlAudio.onerror = null;
    currentHtmlAudio.src = "";
    currentHtmlAudio = null;
  }
  if (currentWebStop) {
    currentWebStop();
    currentWebStop = null;
  }
  return alertSeq;
}

function playSynthChime(name: string, volume: number, options?: SoundPlayOptions): void {
  const ctx = getAudioContext();
  if (!ctx) return;

  const notesMap: Record<string, number[]> = {
    start: [523.25, 659.25],
    break: [659.25, 587.33, 493.88],
    complete: [523.25, 659.25, 783.99, 1046.5],
    overtime: [659.25, 783.99],
  };
  const notes = notesMap[name] ?? notesMap.complete;
  const now = ctx.currentTime;
  const gainPeak = clamp(volume, 0, 1) * 0.16;
  const fadeIn = Boolean(options?.fadeIn);
  const fadeInSec = fadeIn ? clampFadeInSec(options?.fadeInSec) : 0;
  const repeatOnce = fadeIn && fadeInSec > 1.2;
  const cycleSpan = notes.length * 0.11 + 0.48;
  const loops = repeatOnce ? 2 : 1;

  const master = ctx.createGain();
  master.connect(ctx.destination);
  if (fadeIn) {
    const startGain = Math.max(0.0005, gainPeak * 0.04) / Math.max(gainPeak, 0.0005);
    master.gain.setValueAtTime(startGain, now);
    master.gain.linearRampToValueAtTime(1, now + fadeInSec);
  } else {
    master.gain.setValueAtTime(1, now);
  }

  const nodes: Array<{ osc: OscillatorNode; gain: GainNode }> = [];
  for (let loop = 0; loop < loops; loop++) {
    const loopOffset = loop * Math.max(cycleSpan, fadeIn ? fadeInSec * 0.45 : cycleSpan);
    notes.forEach((freq, idx) => {
      const osc = ctx.createOscillator();
      const gain = ctx.createGain();
      osc.type = "sine";
      const t0 = now + loopOffset + idx * 0.11;
      osc.frequency.setValueAtTime(freq, t0);
      gain.gain.setValueAtTime(0.0001, t0);
      gain.gain.exponentialRampToValueAtTime(Math.max(0.0002, gainPeak), t0 + 0.025);
      gain.gain.exponentialRampToValueAtTime(0.0001, t0 + 0.45);
      osc.connect(gain);
      gain.connect(master);
      osc.start(t0);
      osc.stop(t0 + 0.48);
      nodes.push({ osc, gain });
    });
  }

  const lastStop = now + (repeatOnce ? Math.max(fadeInSec + 0.5, cycleSpan * 2) : cycleSpan);
  const stopThis = () => {
    const t = ctx.currentTime;
    master.gain.cancelScheduledValues(t);
    master.gain.setValueAtTime(0, t);
    for (const n of nodes) {
      try {
        n.osc.stop();
      } catch {
        // already stopped
      }
      n.osc.disconnect();
      n.gain.disconnect();
    }
    master.disconnect();
  };
  currentWebStop = stopThis;

  window.setTimeout(() => {
    if (currentWebStop === stopThis) {
      master.disconnect();
      currentWebStop = null;
    }
  }, Math.ceil((lastStop - now) * 1000) + 80);
}

function tryPlayAudioUrl(url: string, volume: number): Promise<boolean> {
  return new Promise((resolve) => {
    const audio = new Audio();
    audio.volume = clamp(volume, 0, 1);
    audio.preload = "auto";
    currentHtmlAudio = audio;

    let settled = false;
    const finish = (ok: boolean) => {
      if (settled) return;
      settled = true;
      audio.onerror = null;
      if (!ok && currentHtmlAudio === audio) {
        currentHtmlAudio = null;
      }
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

async function playDecodedUrl(
  url: string,
  vol: number,
  fadeInSec: number,
  seq: number,
): Promise<boolean> {
  const ctx = getAudioContext();
  if (!ctx) return false;
  try {
    const res = await fetch(url);
    if (!res.ok || seq !== alertSeq) return seq !== alertSeq;
    const raw = await res.arrayBuffer();
    if (seq !== alertSeq) return true;
    const buffer = await ctx.decodeAudioData(raw.slice(0));
    if (seq !== alertSeq) return true;
    const src = ctx.createBufferSource();
    const gain = ctx.createGain();
    src.buffer = buffer;
    src.connect(gain);
    gain.connect(ctx.destination);

    const now = ctx.currentTime;
    const startGain = Math.max(0.0005, vol * 0.04);
    gain.gain.setValueAtTime(startGain, now);
    gain.gain.linearRampToValueAtTime(vol, now + fadeInSec);

    let stopAt = now + Math.max(buffer.duration, fadeInSec);
    if (buffer.duration < fadeInSec) {
      src.loop = true;
      stopAt = now + fadeInSec + Math.min(buffer.duration, 1.0);
      const tail = 0.15;
      gain.gain.setValueAtTime(vol, stopAt - tail);
      gain.gain.linearRampToValueAtTime(0.0005, stopAt);
    }
    src.start(now);
    src.stop(stopAt);

    const cleanup = () => {
      src.onended = null;
      try {
        src.stop();
      } catch {
        // already stopped
      }
      src.disconnect();
      gain.disconnect();
      if (currentWebStop === cleanup) currentWebStop = null;
    };
    src.onended = cleanup;
    currentWebStop = cleanup;
    return true;
  } catch {
    return false;
  }
}

export async function playThemeSound(
  themeId: string,
  name: string,
  version: number,
  volume: number,
  isMockMode: boolean,
  options?: SoundPlayOptions,
): Promise<void> {
  const vol = clamp(volume, 0, 1);
  if (vol <= 0.001) return;

  const seq = stopCurrentAlert();

  const fadeIn = Boolean(options?.fadeIn);
  const fadeInSec = clampFadeInSec(options?.fadeInSec);

  if (isMockMode) {
    playSynthChime(name, vol, fadeIn ? { fadeIn: true, fadeInSec } : undefined);
    return;
  }

  if (fadeIn) {
    const primaryUrl = buildSoundUrl(themeId, name, version);
    if (await playDecodedUrl(primaryUrl, vol, fadeInSec, seq)) return;
    if (seq !== alertSeq) return;
    const builtinUrl = buildBuiltinSoundUrl(name, version);
    if (await playDecodedUrl(builtinUrl, vol, fadeInSec, seq)) return;
    if (seq !== alertSeq) return;
    playSynthChime(name, vol, { fadeIn: true, fadeInSec });
    return;
  }

  const primaryUrl = buildSoundUrl(themeId, name, version);
  const okPrimary = await tryPlayAudioUrl(primaryUrl, vol);
  if (okPrimary || seq !== alertSeq) return;

  const builtinUrl = buildBuiltinSoundUrl(name, version);
  const okBuiltin = await tryPlayAudioUrl(builtinUrl, vol);
  if (okBuiltin || seq !== alertSeq) return;

  playSynthChime(name, vol);
}

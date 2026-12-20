import type { AmbientSettings, AmbientTrackId } from "../types";
import { clamp } from "./format";

export interface AmbientTrackMeta {
  id: AmbientTrackId;
  label: string;
  desc: string;
}

export const AMBIENT_TRACK_META: AmbientTrackMeta[] = [
  { id: "rain", label: "细雨绵绵", desc: "柔和窗外雨声，轻柔抚平思绪" },
  { id: "fireplace", label: "壁炉柴火", desc: "温暖低频火焰与轻柔柴火噼啪声" },
  { id: "wind", label: "林间微风", desc: "缓慢起伏的自然风声，轻柔舒缓" },
  { id: "cafe", label: "咖啡馆氛围", desc: "远处温和的人声与空间环境底噪" },
  { id: "pink", label: "柔和粉红噪", desc: "柔和宽频底噪，轻柔隔绝环境杂音" },
];

export interface AmbientPreset {
  id: string;
  label: string;
  desc: string;
  tracks: Record<AmbientTrackId, number>;
}

export const AMBIENT_PRESETS: AmbientPreset[] = [
  {
    id: "rainy-study",
    label: "雨夜书房",
    desc: "细雨 + 微风",
    tracks: { rain: 0.7, fireplace: 0, wind: 0.25, cafe: 0, pink: 0 },
  },
  {
    id: "cozy-cabin",
    label: "暖炉木屋",
    desc: "壁炉 + 细雨",
    tracks: { rain: 0.4, fireplace: 0.72, wind: 0, cafe: 0, pink: 0 },
  },
  {
    id: "quiet-cafe",
    label: "静谧咖啡馆",
    desc: "咖啡馆 + 粉红噪",
    tracks: { rain: 0, fireplace: 0, wind: 0, cafe: 0.65, pink: 0.22 },
  },
];

export const DEFAULT_AMBIENT_SETTINGS: AmbientSettings = {
  enabled: false,
  followFocus: true,
  master: 0.55,
  tracks: {
    rain: 0.65,
    fireplace: 0,
    wind: 0,
    cafe: 0,
    pink: 0,
  },
};

function createSeamlessPinkBuffer(ctx: AudioContext, seconds = 6): AudioBuffer {
  const len = Math.floor(ctx.sampleRate * seconds);
  const buffer = ctx.createBuffer(2, len, ctx.sampleRate);
  const fadeSamples = Math.min(Math.floor(ctx.sampleRate * 0.08), Math.floor(len / 8));

  for (let ch = 0; ch < 2; ch++) {
    const out = buffer.getChannelData(ch);
    let b0 = 0, b1 = 0, b2 = 0, b3 = 0, b4 = 0, b5 = 0, b6 = 0;
    for (let i = 0; i < len; i++) {
      const white = Math.random() * 2 - 1;
      b0 = 0.99886 * b0 + white * 0.0555179;
      b1 = 0.99332 * b1 + white * 0.0750759;
      b2 = 0.96900 * b2 + white * 0.1538520;
      b3 = 0.86650 * b3 + white * 0.3104856;
      b4 = 0.55000 * b4 + white * 0.5329522;
      b5 = -0.7616 * b5 - white * 0.0168980;
      out[i] = (b0 + b1 + b2 + b3 + b4 + b5 + b6 + white * 0.5362) * 0.045;
      b6 = white * 0.115926;
    }
    // Seamless loop crossfade at boundaries
    for (let i = 0; i < fadeSamples; i++) {
      const t = i / fadeSamples;
      out[i] = out[i] * t + out[len - fadeSamples + i] * (1 - t);
    }
  }
  return buffer;
}

function createSeamlessBrownBuffer(ctx: AudioContext, seconds = 6): AudioBuffer {
  const len = Math.floor(ctx.sampleRate * seconds);
  const buffer = ctx.createBuffer(2, len, ctx.sampleRate);
  const fadeSamples = Math.min(Math.floor(ctx.sampleRate * 0.08), Math.floor(len / 8));

  for (let ch = 0; ch < 2; ch++) {
    const out = buffer.getChannelData(ch);
    let last = 0;
    for (let i = 0; i < len; i++) {
      const white = Math.random() * 2 - 1;
      last = (last + 0.02 * white) / 1.02;
      out[i] = last * 1.9;
    }
    for (let i = 0; i < fadeSamples; i++) {
      const t = i / fadeSamples;
      out[i] = out[i] * t + out[len - fadeSamples + i] * (1 - t);
    }
  }
  return buffer;
}

function createCrackleBuffer(ctx: AudioContext, seconds = 8): AudioBuffer {
  const len = Math.floor(ctx.sampleRate * seconds);
  const buffer = ctx.createBuffer(2, len, ctx.sampleRate);
  for (let ch = 0; ch < 2; ch++) {
    const out = buffer.getChannelData(ch);
    for (let i = 0; i < len; i++) {
      // Sparse organic wooden crackles
      const r = Math.random();
      if (r < 0.00045) {
        const burst = Math.min(28, len - i);
        const amp = 0.25 + Math.random() * 0.55;
        for (let j = 0; j < burst; j++) {
          const env = Math.exp(-j / 5.5);
          out[i + j] += (Math.random() * 2 - 1) * amp * env;
        }
      }
    }
  }
  return buffer;
}

interface TrackNode {
  gain: GainNode;
}

class AmbientMixerEngine {
  private ctx: AudioContext | null = null;
  private masterGain: GainNode | null = null;
  private tracks: Partial<Record<AmbientTrackId, TrackNode>> = {};
  private initialized = false;
  private suspendTimer: number | null = null;

  private ensureInitialized(): boolean {
    if (this.initialized && this.ctx && this.masterGain) return true;
    if (typeof window === "undefined") return false;
    const Ctor =
      window.AudioContext ||
      (window as unknown as { webkitAudioContext?: typeof AudioContext }).webkitAudioContext;
    if (!Ctor) return false;

    const ctx = new Ctor();
    const masterGain = ctx.createGain();
    masterGain.gain.value = 0;
    masterGain.connect(ctx.destination);

    const pinkBuf = createSeamlessPinkBuffer(ctx, 6);
    const brownBuf = createSeamlessBrownBuffer(ctx, 6);
    const crackleBuf = createCrackleBuffer(ctx, 8);

    const startLoop = (buf: AudioBuffer): AudioBufferSourceNode => {
      const src = ctx.createBufferSource();
      src.buffer = buf;
      src.loop = true;
      src.start();
      return src;
    };

    // 1. Rain: soft body (220Hz–1600Hz) + delicate patter (3200Hz)
    {
      const gain = ctx.createGain();
      gain.gain.value = 0;
      const hp = ctx.createBiquadFilter();
      hp.type = "highpass";
      hp.frequency.value = 220;
      const lp = ctx.createBiquadFilter();
      lp.type = "lowpass";
      lp.frequency.value = 1700;

      const bodySrc = startLoop(pinkBuf);
      bodySrc.connect(hp);
      hp.connect(lp);
      lp.connect(gain);

      const patterBp = ctx.createBiquadFilter();
      patterBp.type = "bandpass";
      patterBp.frequency.value = 3200;
      patterBp.Q.value = 1.6;
      const patterGain = ctx.createGain();
      patterGain.gain.value = 0.24;
      const patterSrc = startLoop(pinkBuf);
      patterSrc.connect(patterBp);
      patterBp.connect(patterGain);
      patterGain.connect(gain);

      gain.connect(masterGain);
      this.tracks.rain = { gain };
    }

    // 2. Fireplace: warm brown rumble + sparse wood crackles
    {
      const gain = ctx.createGain();
      gain.gain.value = 0;

      const lp = ctx.createBiquadFilter();
      lp.type = "lowpass";
      lp.frequency.value = 340;
      const rumbleGain = ctx.createGain();
      rumbleGain.gain.value = 0.72;
      const rumbleSrc = startLoop(brownBuf);
      rumbleSrc.connect(lp);
      lp.connect(rumbleGain);
      rumbleGain.connect(gain);

      const crackleHp = ctx.createBiquadFilter();
      crackleHp.type = "highpass";
      crackleHp.frequency.value = 1900;
      const crackleGain = ctx.createGain();
      crackleGain.gain.value = 0.52;
      const crackleSrc = startLoop(crackleBuf);
      crackleSrc.connect(crackleHp);
      crackleHp.connect(crackleGain);
      crackleGain.connect(gain);

      gain.connect(masterGain);
      this.tracks.fireplace = { gain };
    }

    // 3. Wind: slow LFO-modulated bandpass sweep
    {
      const gain = ctx.createGain();
      gain.gain.value = 0;

      const bp = ctx.createBiquadFilter();
      bp.type = "bandpass";
      bp.frequency.value = 440;
      bp.Q.value = 1.5;

      const lfo = ctx.createOscillator();
      lfo.type = "sine";
      lfo.frequency.value = 0.11;
      const lfoDepth = ctx.createGain();
      lfoDepth.gain.value = 165;
      lfo.connect(lfoDepth);
      lfoDepth.connect(bp.frequency);
      lfo.start();

      const src = startLoop(pinkBuf);
      src.connect(bp);
      bp.connect(gain);
      gain.connect(masterGain);
      this.tracks.wind = { gain };
    }

    // 4. Cafe: warm muffled room resonance with gentle swell
    {
      const gain = ctx.createGain();
      gain.gain.value = 0;

      const bpLow = ctx.createBiquadFilter();
      bpLow.type = "bandpass";
      bpLow.frequency.value = 420;
      bpLow.Q.value = 2.0;

      const bpMid = ctx.createBiquadFilter();
      bpMid.type = "bandpass";
      bpMid.frequency.value = 880;
      bpMid.Q.value = 2.4;

      const swellGain = ctx.createGain();
      swellGain.gain.value = 0.85;
      const lfo = ctx.createOscillator();
      lfo.type = "sine";
      lfo.frequency.value = 0.18;
      const lfoDepth = ctx.createGain();
      lfoDepth.gain.value = 0.14;
      lfo.connect(lfoDepth);
      lfoDepth.connect(swellGain.gain);
      lfo.start();

      const src1 = startLoop(pinkBuf);
      src1.connect(bpLow);
      bpLow.connect(swellGain);

      const src2 = startLoop(pinkBuf);
      src2.connect(bpMid);
      bpMid.connect(swellGain);

      swellGain.connect(gain);
      gain.connect(masterGain);
      this.tracks.cafe = { gain };
    }

    // 5. Pink noise: gentle softened broadband masking
    {
      const gain = ctx.createGain();
      gain.gain.value = 0;

      const lp = ctx.createBiquadFilter();
      lp.type = "lowpass";
      lp.frequency.value = 2400;
      const src = startLoop(pinkBuf);
      src.connect(lp);
      lp.connect(gain);
      gain.connect(masterGain);
      this.tracks.pink = { gain };
    }

    this.ctx = ctx;
    this.masterGain = masterGain;
    this.initialized = true;
    return true;
  }

  public sync(ambient: AmbientSettings | undefined, shouldPlay: boolean): void {
    const cfg = ambient ?? DEFAULT_AMBIENT_SETTINGS;
    const hasActiveTrack = AMBIENT_TRACK_META.some(
      (m) => clamp(cfg.tracks?.[m.id] ?? 0, 0, 1) > 0.005,
    );
    const active = shouldPlay && cfg.enabled && clamp(cfg.master ?? 0, 0, 1) > 0.005 && hasActiveTrack;

    if (!active) {
      if (!this.initialized || !this.ctx || !this.masterGain) return;
      const now = this.ctx.currentTime;
      this.masterGain.gain.cancelScheduledValues(now);
      this.masterGain.gain.setTargetAtTime(0, now, 0.14);

      if (this.suspendTimer !== null) {
        window.clearTimeout(this.suspendTimer);
      }
      this.suspendTimer = window.setTimeout(() => {
        this.suspendTimer = null;
        if (this.ctx && this.ctx.state === "running") {
          void this.ctx.suspend().catch(() => {});
        }
      }, 650);
      return;
    }

    if (this.suspendTimer !== null) {
      window.clearTimeout(this.suspendTimer);
      this.suspendTimer = null;
    }

    if (!this.ensureInitialized() || !this.ctx || !this.masterGain) return;
    if (this.ctx.state === "suspended") {
      void this.ctx.resume().catch(() => {});
    }

    const now = this.ctx.currentTime;
    // Perceptual quadratic curve so low slider positions feel smooth & subtle
    const masterTarget = Math.pow(clamp(cfg.master, 0, 1), 1.4) * 0.72;
    this.masterGain.gain.cancelScheduledValues(now);
    this.masterGain.gain.setTargetAtTime(masterTarget, now, 0.16);

    for (const meta of AMBIENT_TRACK_META) {
      const node = this.tracks[meta.id];
      if (!node) continue;
      const raw = clamp(cfg.tracks?.[meta.id] ?? 0, 0, 1);
      const target = Math.pow(raw, 1.35);
      node.gain.gain.cancelScheduledValues(now);
      node.gain.gain.setTargetAtTime(target, now, 0.12);
    }
  }

  public stop(): void {
    if (this.suspendTimer !== null) {
      window.clearTimeout(this.suspendTimer);
      this.suspendTimer = null;
    }
    if (this.ctx && this.masterGain) {
      const now = this.ctx.currentTime;
      this.masterGain.gain.cancelScheduledValues(now);
      this.masterGain.gain.setValueAtTime(0, now);
      if (this.ctx.state === "running") {
        void this.ctx.suspend().catch(() => {});
      }
    }
  }
}

export const ambientMixer = new AmbientMixerEngine();

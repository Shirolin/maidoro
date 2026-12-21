#!/usr/bin/env node
import { spawn } from "node:child_process";
import fs from "node:fs";
import net from "node:net";
import path from "node:path";
import { fileURLToPath } from "node:url";
import zlib from "node:zlib";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const REPO_ROOT = path.resolve(__dirname, "..");
const EDGE_PATH = "C:\\Program Files (x86)\\Microsoft\\Edge\\Application\\msedge.exe";
const OUT_DIR = path.join(REPO_ROOT, ".tmp", "transition-audit");
const FRAMES_DIR = path.join(OUT_DIR, "frames");
const PROFILE_DIR = path.join(OUT_DIR, "edge-profile");

const CANVAS_SIZE = 640;
const TRANSITION_STATES = ["focus", "focus-end", "break", "long-break", "celebrate"];
const CROSS_HUB_PAIRS = [
  ["focus", "celebrate"],
  ["celebrate", "break"],
  ["focus", "break"],
  ["break", "focus"],
  ["focus", "focus-end"],
  ["focus-end", "celebrate"],
  ["celebrate", "long-break"],
  ["long-break", "focus"],
];

const SCENARIOS = {
  "full-cycle": [
    { state: "idle", delayMs: 0 },
    { state: "focus", delayMs: 500 },
    { state: "celebrate", delayMs: 2200 },
    { state: "break", delayMs: 5200 },
    { state: "idle", delayMs: 2600 },
    { state: "idle", delayMs: 2200 },
  ],
  rapid: [
    { state: "focus", delayMs: 0 },
    { state: "break", delayMs: 2200 },
    { state: "focus", delayMs: 300 },
    { state: "idle", delayMs: 2500 },
    { state: "focus", delayMs: 2200 },
    { state: "break", delayMs: 200 },
    { state: "break", delayMs: 2500 },
  ],
  "pause-resume": [
    { state: "focus", delayMs: 0 },
    { state: "paused", delayMs: 1500 },
    { state: "focus", delayMs: 600 },
    { state: "idle", delayMs: 800 },
    { state: "idle", delayMs: 1800 },
  ],
  "poke-mid": [
    { state: "idle", delayMs: 0 },
    { state: "focus", delayMs: 500 },
    { state: "poke", delayMs: 300 },
    { state: "focus", delayMs: 600 },
    { state: "idle", delayMs: 1200 },
    { state: "idle", delayMs: 1800 },
  ],
};

function parseArgs(argv) {
  const opts = {
    alignmentOnly: false,
    skipAlignment: false,
    scenarios: ["full-cycle", "rapid", "pause-resume", "poke-mid"],
    blendMs: 75,
    linearBlendMs: 180,
    port: 0,
    cdpPort: 0,
  };
  for (let i = 2; i < argv.length; i++) {
    const a = argv[i];
    if (a === "--alignment-only") opts.alignmentOnly = true;
    else if (a === "--skip-alignment") opts.skipAlignment = true;
    else if (a === "--scenarios" && argv[i + 1]) opts.scenarios = argv[++i].split(",").filter(Boolean);
    else if (a === "--blend-ms" && argv[i + 1]) opts.blendMs = Number(argv[++i]) || 75;
    else if (a === "--linear-blend-ms" && argv[i + 1]) opts.linearBlendMs = Number(argv[++i]) || 180;
    else if (a === "--port" && argv[i + 1]) opts.port = Number(argv[++i]) || 0;
    else if (a === "--cdp-port" && argv[i + 1]) opts.cdpPort = Number(argv[++i]) || 0;
  }
  return opts;
}

function getFreePort() {
  return new Promise((resolve, reject) => {
    const srv = net.createServer();
    srv.listen(0, "127.0.0.1", () => {
      const addr = srv.address();
      srv.close(() => resolve(addr.port));
    });
    srv.on("error", reject);
  });
}

function sleep(ms) {
  return new Promise((r) => setTimeout(r, ms));
}

function killTree(proc) {
  if (!proc || proc.killed || proc.exitCode !== null) return;
  try {
    if (process.platform === "win32") {
      spawn("taskkill", ["/T", "/F", "/PID", String(proc.pid)], { stdio: "ignore" });
    } else {
      proc.kill("SIGTERM");
    }
  } catch {
    // ignore cleanup errors
  }
}

/* -------------------------------------------------------------------------- */
/*  Minimal Zero-Dep PNG Decoder & Encoder (8-bit RGB/RGBA, filters 0-4)      */
/* -------------------------------------------------------------------------- */

function paethPredictor(a, b, c) {
  const p = a + b - c;
  const pa = Math.abs(p - a);
  const pb = Math.abs(p - b);
  const pc = Math.abs(p - c);
  if (pa <= pb && pa <= pc) return a;
  if (pb <= pc) return b;
  return c;
}

function decodePng(buf) {
  if (buf.length < 33 || buf.readUInt32BE(0) !== 0x89504e47) {
    throw new Error("Invalid PNG signature");
  }
  let width = 0;
  let height = 0;
  let bitDepth = 0;
  let colorType = 0;
  const idats = [];
  let off = 8;
  while (off + 8 <= buf.length) {
    const len = buf.readUInt32BE(off);
    const type = buf.toString("ascii", off + 4, off + 8);
    const data = buf.subarray(off + 8, off + 8 + len);
    off += 12 + len;
    if (type === "IHDR") {
      width = data.readUInt32BE(0);
      height = data.readUInt32BE(4);
      bitDepth = data[8];
      colorType = data[9];
    } else if (type === "IDAT") {
      idats.push(data);
    } else if (type === "IEND") {
      break;
    }
  }
  if (bitDepth !== 8 || (colorType !== 6 && colorType !== 2)) {
    throw new Error(`Unsupported PNG format: bitDepth=${bitDepth}, colorType=${colorType}`);
  }
  const bpp = colorType === 6 ? 4 : 3;
  const stride = width * bpp;
  const raw = zlib.inflateSync(Buffer.concat(idats));
  const recon = new Uint8Array(height * stride);

  for (let y = 0; y < height; y++) {
    const filter = raw[y * (stride + 1)];
    const srcOff = y * (stride + 1) + 1;
    const dstOff = y * stride;
    const prevOff = (y - 1) * stride;
    for (let x = 0; x < stride; x++) {
      const val = raw[srcOff + x];
      const a = x >= bpp ? recon[dstOff + x - bpp] : 0;
      const b = y > 0 ? recon[prevOff + x] : 0;
      const c = y > 0 && x >= bpp ? recon[prevOff + x - bpp] : 0;
      let out = val;
      if (filter === 1) out = (val + a) & 0xff;
      else if (filter === 2) out = (val + b) & 0xff;
      else if (filter === 3) out = (val + ((a + b) >> 1)) & 0xff;
      else if (filter === 4) out = (val + paethPredictor(a, b, c)) & 0xff;
      recon[dstOff + x] = out;
    }
  }

  const rgba = new Uint8Array(width * height * 4);
  if (bpp === 4) {
    rgba.set(recon);
  } else {
    for (let i = 0, j = 0; i < recon.length; i += 3, j += 4) {
      rgba[j] = recon[i];
      rgba[j + 1] = recon[i + 1];
      rgba[j + 2] = recon[i + 2];
      rgba[j + 3] = 255;
    }
  }
  return { width, height, data: rgba };
}

const CRC_TABLE = (() => {
  const t = new Uint32Array(256);
  for (let n = 0; n < 256; n++) {
    let c = n;
    for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1;
    t[n] = c >>> 0;
  }
  return t;
})();

function crc32(buf) {
  let c = 0xffffffff;
  for (let i = 0; i < buf.length; i++) c = CRC_TABLE[(c ^ buf[i]) & 0xff] ^ (c >>> 8);
  return (c ^ 0xffffffff) >>> 0;
}

function pngChunk(type, data) {
  const typeBuf = Buffer.from(type, "ascii");
  const lenBuf = Buffer.alloc(4);
  lenBuf.writeUInt32BE(data.length, 0);
  const crcBuf = Buffer.alloc(4);
  crcBuf.writeUInt32BE(crc32(Buffer.concat([typeBuf, data])), 0);
  return Buffer.concat([lenBuf, typeBuf, data, crcBuf]);
}

function encodePng(width, height, rgba) {
  const sig = Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]);
  const ihdr = Buffer.alloc(13);
  ihdr.writeUInt32BE(width, 0);
  ihdr.writeUInt32BE(height, 4);
  ihdr[8] = 8; // bit depth
  ihdr[9] = 6; // RGBA
  const stride = width * 4;
  const raw = Buffer.alloc(height * (stride + 1));
  for (let y = 0; y < height; y++) {
    raw[y * (stride + 1)] = 0;
    raw.set(rgba.subarray(y * stride, (y + 1) * stride), y * (stride + 1) + 1);
  }
  const idat = zlib.deflateSync(raw, { level: 6 });
  return Buffer.concat([sig, pngChunk("IHDR", ihdr), pngChunk("IDAT", idat), pngChunk("IEND", Buffer.alloc(0))]);
}

function cropRgba(frame, rect) {
  const x0 = Math.max(0, Math.min(frame.width - 1, Math.floor(rect.x)));
  const y0 = Math.max(0, Math.min(frame.height - 1, Math.floor(rect.y)));
  const x1 = Math.max(x0 + 1, Math.min(frame.width, Math.ceil(rect.x + rect.width)));
  const y1 = Math.max(y0 + 1, Math.min(frame.height, Math.ceil(rect.y + rect.height)));
  const w = x1 - x0;
  const h = y1 - y0;
  const out = new Uint8Array(w * h * 4);
  for (let y = 0; y < h; y++) {
    const srcOff = ((y0 + y) * frame.width + x0) * 4;
    out.set(frame.data.subarray(srcOff, srcOff + w * 4), y * w * 4);
  }
  return { width: w, height: h, data: out };
}

function writeTriptychPng(outPath, panels) {
  if (!panels.length) return;
  const w = panels[0].width;
  const h = panels[0].height;
  const gap = 8;
  const outW = w * panels.length + gap * (panels.length - 1);
  const out = new Uint8Array(outW * h * 4);
  // Subtle checkerboard behind transparent sprites so alpha dips are immediately visible
  for (let y = 0; y < h; y++) {
    for (let x = 0; x < outW; x++) {
      const idx = (y * outW + x) * 4;
      const isGap = panels.some((_, i) => {
        const start = i * (w + gap) + w;
        return i < panels.length - 1 && x >= start && x < start + gap;
      });
      if (isGap) {
        out[idx] = 242;
        out[idx + 1] = 123;
        out[idx + 2] = 155;
        out[idx + 3] = 255;
      } else {
        const checker = ((x >> 4) + (y >> 4)) & 1;
        const c = checker ? 236 : 252;
        out[idx] = c;
        out[idx + 1] = c;
        out[idx + 2] = c;
        out[idx + 3] = 255;
      }
    }
  }
  panels.forEach((p, i) => {
    const ox = i * (w + gap);
    for (let y = 0; y < Math.min(h, p.height); y++) {
      for (let x = 0; x < Math.min(w, p.width); x++) {
        const s = (y * p.width + x) * 4;
        const d = (y * outW + ox + x) * 4;
        const a = p.data[s + 3] / 255;
        const inv = 1 - a;
        out[d] = Math.round(p.data[s] * a + out[d] * inv);
        out[d + 1] = Math.round(p.data[s + 1] * a + out[d + 1] * inv);
        out[d + 2] = Math.round(p.data[s + 2] * a + out[d + 2] * inv);
        out[d + 3] = 255;
      }
    }
  });
  fs.writeFileSync(outPath, encodePng(outW, h, out));
}

/* -------------------------------------------------------------------------- */
/*  Alpha Mask & Frame Comparison (matches transitionAudit.ts)                */
/* -------------------------------------------------------------------------- */

function buildCoreMask(imageData, erodePx = 4) {
  const { width, height, data } = imageData;
  const total = width * height;
  const r = Math.max(0, Math.floor(erodePx));
  const out = new Uint8Array(total);
  if (total === 0) return out;
  if (r === 0) {
    for (let i = 0; i < total; i++) out[i] = data[i * 4 + 3] > 200 ? 1 : 0;
    return out;
  }
  const win = r * 2 + 1;
  const tmp = new Uint8Array(total);
  for (let y = 0; y < height; y++) {
    const rowOff = y * width;
    let run = 0;
    for (let x = -r; x < width + r; x++) {
      if (x + r < width && data[(rowOff + x + r) * 4 + 3] > 200) run++;
      if (x - r - 1 >= 0 && data[(rowOff + x - r - 1) * 4 + 3] > 200) run--;
      if (x >= r && x < width - r && run === win) tmp[rowOff + x] = 1;
    }
  }
  for (let x = 0; x < width; x++) {
    let run = 0;
    for (let y = -r; y < height + r; y++) {
      if (y + r < height) run += tmp[(y + r) * width + x];
      if (y - r - 1 >= 0) run -= tmp[(y - r - 1) * width + x];
      if (y >= r && y < height - r && run === win) out[y * width + x] = 1;
    }
  }
  return out;
}

function analyzeAlphaFrame(imageData, coreMask) {
  const { width, height, data } = imageData;
  let x0 = width;
  let y0 = height;
  let x1 = -1;
  let y1 = -1;
  let fgPixels = 0;
  let sumX = 0;
  let sumY = 0;
  let footY = -1;
  let footMinX = width;
  let footMaxX = -1;

  for (let y = 0; y < height; y++) {
    const rowOff = y * width;
    for (let x = 0; x < width; x++) {
      const a = data[(rowOff + x) * 4 + 3];
      if (a > 10) {
        fgPixels++;
        sumX += x;
        sumY += y;
        if (x < x0) x0 = x;
        if (x > x1) x1 = x;
        if (y < y0) y0 = y;
        if (y > y1) y1 = y;
        if (a > 128) {
          if (y > footY) {
            footY = y;
            footMinX = x;
            footMaxX = x;
          } else if (y === footY) {
            if (x < footMinX) footMinX = x;
            if (x > footMaxX) footMaxX = x;
          }
        }
      }
    }
  }

  const bbox = fgPixels > 0 ? { x0, y0, x1, y1, width: x1 - x0 + 1, height: y1 - y0 + 1 } : null;
  let coreAlpha = 0;
  if (fgPixels > 0) {
    const mask = coreMask && coreMask.length === width * height ? coreMask : buildCoreMask(imageData, 4);
    let sum = 0;
    let count = 0;
    for (let i = 0; i < mask.length; i++) {
      if (mask[i]) {
        sum += data[i * 4 + 3] / 255;
        count++;
      }
    }
    coreAlpha = count > 0 ? sum / count : 1;
  }

  return {
    width,
    height,
    bbox,
    footX: footY >= 0 ? (footMinX + footMaxX) / 2 : Number.NaN,
    footY: footY >= 0 ? footY : Number.NaN,
    centroidX: fgPixels > 0 ? sumX / fgPixels : Number.NaN,
    centroidY: fgPixels > 0 ? sumY / fgPixels : Number.NaN,
    fgPixels,
    coreAlpha,
  };
}

function compareFrames(a, b, canvasSize = CANVAS_SIZE) {
  const infoA = analyzeAlphaFrame(a);
  const infoB = analyzeAlphaFrame(b);
  const w = Math.min(a.width, b.width);
  const h = Math.min(a.height, b.height);
  let inter = 0;
  let union = 0;
  for (let y = 0; y < h; y++) {
    const offA = y * a.width * 4;
    const offB = y * b.width * 4;
    for (let x = 0; x < w; x++) {
      const fgA = a.data[offA + x * 4 + 3] > 10;
      const fgB = b.data[offB + x * 4 + 3] > 10;
      if (fgA || fgB) {
        union++;
        if (fgA && fgB) inter++;
      }
    }
  }
  const iou = union === 0 ? 1 : inter / union;
  const sx = a.width > 0 ? canvasSize / a.width : 1;
  const sy = a.height > 0 ? canvasSize / a.height : 1;
  const dx = Number.isFinite(infoA.footX) && Number.isFinite(infoB.footX) ? (infoB.footX - infoA.footX) * sx : 0;
  const dy = Number.isFinite(infoA.footY) && Number.isFinite(infoB.footY) ? (infoB.footY - infoA.footY) * sy : 0;
  const dw = infoA.bbox && infoB.bbox ? (infoB.bbox.width - infoA.bbox.width) * sx : 0;
  const dh = infoA.bbox && infoB.bbox ? (infoB.bbox.height - infoA.bbox.height) * sy : 0;
  const shiftPx = Math.max(Math.hypot(dx, dy), Math.hypot(dw, dh) * 0.5);
  let grade = "warn";
  if (iou >= 0.97 && shiftPx <= 4) grade = "ok";
  else if (iou < 0.85 || shiftPx > 16) grade = "fail";
  return {
    dx: Math.round(dx * 100) / 100,
    dy: Math.round(dy * 100) / 100,
    dw: Math.round(dw * 100) / 100,
    dh: Math.round(dh * 100) / 100,
    iou: Math.round(iou * 10000) / 10000,
    shiftPx: Math.round(shiftPx * 100) / 100,
    grade,
  };
}

/* -------------------------------------------------------------------------- */
/*  Exact Asset Alignment via ffmpeg (libvpx-vp9 RGBA)                        */
/* -------------------------------------------------------------------------- */

function extractWebmFirstLast(filePath) {
  return new Promise((resolve, reject) => {
    const frameBytes = CANVAS_SIZE * CANVAS_SIZE * 4;
    const args = [
      "-v", "error",
      "-c:v", "libvpx-vp9",
      "-i", filePath,
      "-vf", `scale=${CANVAS_SIZE}:${CANVAS_SIZE}`,
      "-f", "rawvideo",
      "-pix_fmt", "rgba",
      "pipe:1",
    ];
    const proc = spawn("ffmpeg", args, { stdio: ["ignore", "pipe", "pipe"] });
    let firstFrame = null;
    let lastFrame = null;
    let frameCount = 0;
    let blankIndices = [];
    let pending = Buffer.alloc(0);
    let stderr = "";

    proc.stdout.on("data", (chunk) => {
      pending = pending.length === 0 ? chunk : Buffer.concat([pending, chunk]);
      while (pending.length >= frameBytes) {
        const raw = pending.subarray(0, frameBytes);
        pending = pending.subarray(frameBytes);
        let hasFg = false;
        for (let i = 3; i < raw.length; i += 64) {
          if (raw[i] > 10) {
            hasFg = true;
            break;
          }
        }
        if (!hasFg) blankIndices.push(frameCount);
        const copy = new Uint8Array(frameBytes);
        copy.set(raw);
        if (!firstFrame) firstFrame = { width: CANVAS_SIZE, height: CANVAS_SIZE, data: copy };
        lastFrame = { width: CANVAS_SIZE, height: CANVAS_SIZE, data: copy };
        frameCount++;
      }
    });
    proc.stderr.on("data", (d) => {
      stderr += d.toString();
    });
    proc.on("error", reject);
    proc.on("close", (code) => {
      if (code !== 0 || !firstFrame) {
        reject(new Error(`ffmpeg failed (${code}) for ${filePath}: ${stderr.trim()}`));
        return;
      }
      resolve({ first: firstFrame, last: lastFrame, frameCount, blankIndices });
    });
  });
}

async function runAssetAlignmentAudit(themesPayload) {
  fs.mkdirSync(FRAMES_DIR, { recursive: true });
  const results = [];
  const markdownLines = [
    "# Maidoro Transition Asset Alignment Fix List (Exact ffmpeg VP9-RGBA)",
    "",
    `Generated: ${new Date().toISOString()}`,
    `Canvas reference: ${CANVAS_SIZE}x${CANVAS_SIZE}`,
    "",
    "Thresholds: `ok` = IoU >= 0.97 && shiftPx <= 4 · `fail` = IoU < 0.85 || shiftPx > 16 · else `warn`.",
    "Deltas `dx, dy` are foot-anchor `(b - a)` in px; `dw, dh` are bbox size `(b - a)` in px.",
    "",
  ];

  const manifests = themesPayload.manifests || {};
  const casualLeakage = [];

  for (const [themeId, manifest] of Object.entries(manifests)) {
    const statesWithTr = Object.entries(manifest.states || {}).filter(([, sc]) => sc && sc.transitions && (sc.transitions.enter || sc.transitions.exit));
    if (themeId === "pink-casual" && statesWithTr.length > 0) {
      casualLeakage.push(...statesWithTr.map(([s]) => s));
    }
    if (statesWithTr.length === 0) continue;

    const themeDir = path.join(REPO_ROOT, "themes", themeId);
    if (!fs.existsSync(themeDir)) continue;

    console.log(`[align] Auditing theme "${themeId}" (${statesWithTr.length} states with transitions)...`);
    const clipCache = new Map();
    const loadClip = async (rel) => {
      if (!rel) return null;
      const abs = path.join(themeDir, rel);
      if (!clipCache.has(abs)) {
        if (!fs.existsSync(abs)) {
          throw new Error(`Missing file: ${abs}`);
        }
        clipCache.set(abs, await extractWebmFirstLast(abs));
      }
      return clipCache.get(abs);
    };

    const rows = [];
    const idleCfg = manifest.states.idle;
    const idleClip = idleCfg?.image?.endsWith(".webm") ? await loadClip(idleCfg.image) : null;

    for (const state of TRANSITION_STATES) {
      const sc = manifest.states[state];
      if (!sc?.transitions) continue;
      const loopClip = sc.image?.endsWith(".webm") ? await loadClip(sc.image) : null;
      const enterClip = sc.transitions.enter ? await loadClip(sc.transitions.enter) : null;
      const exitClip = sc.transitions.exit ? await loadClip(sc.transitions.exit) : null;

      if (loopClip && exitClip) {
        const cmp = compareFrames(loopClip.first, exitClip.first);
        rows.push({
          boundary: `${state} loop f0 ↔ exit f0`,
          category: "loop-exit",
          fromClip: sc.image,
          toClip: sc.transitions.exit,
          ...cmp,
        });
      }
      if (exitClip && idleClip) {
        const cmp = compareFrames(exitClip.last, idleClip.first);
        rows.push({
          boundary: `${state} exit last ↔ idle f0`,
          category: "exit-idle",
          fromClip: sc.transitions.exit,
          toClip: idleCfg.image,
          ...cmp,
        });
      }
      if (idleClip && enterClip) {
        const cmp = compareFrames(idleClip.first, enterClip.first);
        rows.push({
          boundary: `idle f0 ↔ ${state} enter f0`,
          category: "idle-enter",
          fromClip: idleCfg.image,
          toClip: sc.transitions.enter,
          ...cmp,
        });
      }
      if (enterClip && loopClip) {
        const cmp = compareFrames(enterClip.last, loopClip.first);
        rows.push({
          boundary: `${state} enter last ↔ loop f0`,
          category: "enter-loop",
          fromClip: sc.transitions.enter,
          toClip: sc.image,
          ...cmp,
        });
      }
    }

    for (const [fromSt, toSt] of CROSS_HUB_PAIRS) {
      const fromExit = manifest.states[fromSt]?.transitions?.exit;
      const toEnter = manifest.states[toSt]?.transitions?.enter;
      if (!fromExit || !toEnter) continue;
      const fromClip = await loadClip(fromExit);
      const toClip = await loadClip(toEnter);
      const cmp = compareFrames(fromClip.last, toClip.first);
      rows.push({
        boundary: `${fromSt} exit last ↔ ${toSt} enter f0`,
        category: "cross-hub",
        fromClip: fromExit,
        toClip: toEnter,
        ...cmp,
      });
    }

    const clipSummary = [];
    for (const [abs, info] of clipCache.entries()) {
      const rel = path.relative(themeDir, abs).replaceAll("\\", "/");
      clipSummary.push({
        clip: rel,
        frames: info.frameCount,
        blankFrames: info.blankIndices.length,
        blankIndices: info.blankIndices,
      });
    }

    results.push({ themeId, version: manifest.version || "", boundaries: rows, clips: clipSummary });

    markdownLines.push(`## Theme: \`${themeId}\` (v${manifest.version || "?"})`, "");
    markdownLines.push("| Boundary | dx (px) | dy (px) | dw (px) | dh (px) | IoU | shiftPx | Grade |");
    markdownLines.push("| --- | ---: | ---: | ---: | ---: | ---: | ---: | :---: |");
    for (const r of rows) {
      const badge = r.grade === "ok" ? "OK" : r.grade === "warn" ? "WARN" : "FAIL";
      markdownLines.push(
        `| ${r.boundary} | ${r.dx.toFixed(1)} | ${r.dy.toFixed(1)} | ${r.dw.toFixed(1)} | ${r.dh.toFixed(1)} | ${r.iou.toFixed(4)} | ${r.shiftPx.toFixed(1)} | **${badge}** |`,
      );
    }
    markdownLines.push("", "### Clip Integrity", "");
    markdownLines.push("| Clip | Frames | Blank Frames |");
    markdownLines.push("| --- | ---: | ---: |");
    for (const c of clipSummary) {
      markdownLines.push(`| \`${c.clip}\` | ${c.frames} | ${c.blankFrames} |`);
    }
    markdownLines.push("");
  }

  markdownLines.push(
    "## Theme Isolation Check",
    "",
    casualLeakage.length === 0
      ? "- `pink-casual`: **PASS** (zero transition entries leaked from `pink-maid`)."
      : `- \`pink-casual\`: **FAIL** (leaked transitions on: ${casualLeakage.join(", ")}).`,
    "",
  );

  const mdPath = path.join(OUT_DIR, "asset-fix-list.md");
  fs.writeFileSync(mdPath, markdownLines.join("\n"), "utf8");
  return { themes: results, casualLeakage, assetFixListPath: mdPath };
}

/* -------------------------------------------------------------------------- */
/*  CDP Client (Node 24 native WebSocket + fetch)                             */
/* -------------------------------------------------------------------------- */

class CdpClient {
  constructor(wsUrl) {
    this.ws = new WebSocket(wsUrl);
    this.nextId = 1;
    this.pending = new Map();
    this.listeners = new Map();
    this.openPromise = new Promise((resolve, reject) => {
      this.ws.addEventListener("open", resolve, { once: true });
      this.ws.addEventListener("error", reject, { once: true });
    });
    this.ws.addEventListener("message", (ev) => {
      const msg = JSON.parse(String(ev.data));
      if (msg.id && this.pending.has(msg.id)) {
        const { resolve, reject } = this.pending.get(msg.id);
        this.pending.delete(msg.id);
        if (msg.error) reject(new Error(`${msg.error.message} (${msg.error.code})`));
        else resolve(msg.result);
      } else if (msg.method) {
        const fns = this.listeners.get(msg.method);
        if (fns) for (const fn of fns) fn(msg.params);
      }
    });
  }
  async ready() {
    await this.openPromise;
  }
  send(method, params = {}) {
    const id = this.nextId++;
    return new Promise((resolve, reject) => {
      this.pending.set(id, { resolve, reject });
      this.ws.send(JSON.stringify({ id, method, params }));
    });
  }
  on(method, fn) {
    if (!this.listeners.has(method)) this.listeners.set(method, []);
    this.listeners.get(method).push(fn);
    return () => {
      const arr = this.listeners.get(method);
      if (arr) {
        const idx = arr.indexOf(fn);
        if (idx >= 0) arr.splice(idx, 1);
      }
    };
  }
  close() {
    try {
      this.ws.close();
    } catch {
      // ignore
    }
  }
}

function buildMyGoMockScript(themesPayload) {
  const jsonPayload = JSON.stringify(themesPayload);
  return `(() => {
    const payload = ${jsonPayload};
    const manifests = payload.manifests || {};
    const activeTheme = manifests["pink-maid"] || Object.values(manifests)[0];
    const listeners = new Map();
    const reports = [];
    window.__auditReports = reports;
    const emit = (ev, data) => {
      const fns = listeners.get(ev);
      if (!fns) return;
      for (const fn of Array.from(fns)) {
        try { fn(data); } catch (e) { console.error(e); }
      }
    };
    const state = {
      timer: {
        state: "idle",
        phase: "focus",
        nextPhase: "focus",
        mode: "countdown",
        activeTag: "编码",
        remainingSeconds: 1500,
        totalSeconds: 1500,
        elapsedSeconds: 0,
        completedFocusRounds: 0,
        roundsBeforeLongBreak: 4,
        progress: 0,
        nearEnd: false,
      },
      settings: {
        focusMinutes: 25,
        shortBreakMinutes: 5,
        longBreakMinutes: 15,
        roundsBeforeLongBreak: 4,
        autoStartBreak: false,
        autoStartFocus: false,
        soundEnabled: false,
        soundVolume: 0,
        activeTheme: activeTheme.id,
        openAtLogin: false,
        hotkeyToggle: "Ctrl+Alt+P",
        hotkeyVisibility: "Ctrl+Alt+H",
        hotkeyClickThrough: "Ctrl+Alt+T",
        timerMode: "countdown",
        tags: ["工作", "学习", "编码"],
        activeTag: "编码",
        appearance: "light",
        ambient: { enabled: false, followFocus: false, master: 0, tracks: { rain: 0, fireplace: 0, wind: 0, cafe: 0, pink: 0 } },
        focusGuard: { enabled: false, soundAlert: false, graceSeconds: 10, cooldownSeconds: 90, processes: [], titleKeywords: [] },
        dailyGoalMinutes: 100,
        wellnessReminders: false,
        wheelScaleMode: "ctrl",
        petOpacity: 1.0,
      },
      windowState: {
        x: 100, y: 100, hasPosition: true, scale: 1.0, locked: false, miniMode: false, clickThrough: false,
      },
      activeTheme,
      themes: payload.themes || [],
      stats: { today: { date: "2026-12-19", completedRounds: 0, focusSeconds: 0 }, week: [], heatmap: [], tags: [], recent: [] },
      dialogue: null,
      sound: null,
      themeVersion: payload.version || 1,
      guardSnoozed: false,
    };

    window.mygo = {
      call(method, ...args) {
        if (method === "App.GetBootstrap") return Promise.resolve(structuredClone(state));
        if (method === "App.MotionDebugCommand") {
          setTimeout(() => emit("motion:command", args[0]), 0);
          return Promise.resolve();
        }
        if (method === "App.MotionDebugReport") {
          reports.push(args[0]);
          emit("motion:report", args[0]);
          return Promise.resolve();
        }
        return Promise.resolve(undefined);
      },
      on(ev, fn) {
        if (!listeners.has(ev)) listeners.set(ev, new Set());
        listeners.get(ev).add(fn);
        return () => listeners.get(ev)?.delete(fn);
      },
    };
  })();`;
}

function analyzeCompositedFrames(rawFrames, scenarioId, dissolve, blendMs) {
  if (rawFrames.length === 0) {
    return {
      source: "composited",
      scenarioId,
      dissolve,
      blendMs,
      totalFrames: 0,
      blankFrames: 0,
      minCoreAlpha: 0,
      minCoreAlphaAt: null,
      maxFootJumpPx: 0,
      maxFootJumpAt: null,
      triptychCandidates: [],
      grade: "fail",
    };
  }

  // First pass: decode basic analysis & own eroded mask per frame
  const analyzed = rawFrames.map((f) => {
    const ownMask = buildCoreMask(f.img, 4);
    const info = analyzeAlphaFrame(f.img, ownMask);
    return { t: f.t, img: f.img, ownMask, info, blank: info.fgPixels === 0 };
  });

  // Identify settled opaque frames (near 1.0 interior alpha and stable)
  const isSettled = analyzed.map((a) => !a.blank && a.info.coreAlpha >= 0.98);

  let blankFrames = 0;
  let minCoreAlpha = 1;
  let minCoreAlphaAt = null;
  let minCoreAlphaIdx = -1;
  let maxFootJumpPx = 0;
  let maxFootJumpAt = null;
  let prevFootX = Number.NaN;
  let prevFootY = Number.NaN;

  const t0 = analyzed[0].t;
  const scale = analyzed[0].img.width > 0 ? CANVAS_SIZE / analyzed[0].img.width : 1;

  for (let i = 0; i < analyzed.length; i++) {
    const cur = analyzed[i];
    if (cur.blank) {
      blankFrames++;
      minCoreAlpha = 0;
      minCoreAlphaAt = Math.round(cur.t - t0);
      minCoreAlphaIdx = i;
      continue;
    }

    // Choose evalMask from intersection of nearest settled prev & next frames
    let prevIdx = -1;
    for (let j = i - 1; j >= 0; j--) {
      if (isSettled[j]) {
        prevIdx = j;
        break;
      }
    }
    let nextIdx = -1;
    for (let j = i + 1; j < analyzed.length; j++) {
      if (isSettled[j]) {
        nextIdx = j;
        break;
      }
    }

    let evalMask = cur.ownMask;
    if (prevIdx >= 0 && nextIdx >= 0 && analyzed[nextIdx].t - analyzed[prevIdx].t <= 1000) {
      const mA = analyzed[prevIdx].ownMask;
      const mB = analyzed[nextIdx].ownMask;
      const inter = new Uint8Array(mA.length);
      let cnt = 0;
      for (let k = 0; k < inter.length; k++) {
        if (mA[k] && mB[k]) {
          inter[k] = 1;
          cnt++;
        }
      }
      if (cnt >= 100) evalMask = inter;
    } else if (prevIdx >= 0) {
      evalMask = analyzed[prevIdx].ownMask;
    }

    let sum = 0;
    let cnt = 0;
    const data = cur.img.data;
    for (let k = 0; k < evalMask.length; k++) {
      if (evalMask[k]) {
        sum += data[k * 4 + 3] / 255;
        cnt++;
      }
    }
    const coreAlpha = cnt > 0 ? sum / cnt : cur.info.coreAlpha;
    if (coreAlpha < minCoreAlpha) {
      minCoreAlpha = coreAlpha;
      minCoreAlphaAt = Math.round(cur.t - t0);
      minCoreAlphaIdx = i;
    }

    const fx = cur.info.footX * scale;
    const fy = cur.info.footY * scale;
    if (Number.isFinite(prevFootX) && Number.isFinite(fx)) {
      const jump = Math.hypot(fx - prevFootX, fy - prevFootY);
      if (jump > maxFootJumpPx) {
        maxFootJumpPx = jump;
        maxFootJumpAt = Math.round(cur.t - t0);
      }
    }
    if (Number.isFinite(fx)) {
      prevFootX = fx;
      prevFootY = fy;
    }
  }

  let triptychPath = null;
  if (minCoreAlphaIdx >= 0 && minCoreAlpha < 0.96) {
    const before = analyzed[Math.max(0, minCoreAlphaIdx - 2)].img;
    const mid = analyzed[minCoreAlphaIdx].img;
    const after = analyzed[Math.min(analyzed.length - 1, minCoreAlphaIdx + 2)].img;
    triptychPath = path.join(OUT_DIR, `triptych-${dissolve}-${scenarioId}.png`);
    writeTriptychPng(triptychPath, [before, mid, after]);
  }

  const finalMin = Math.round(minCoreAlpha * 10000) / 10000;
  const finalJump = Math.round(maxFootJumpPx * 10) / 10;
  let grade = "ok";
  if (blankFrames > 0 || finalMin < 0.9) grade = "fail";
  else if (finalMin < 0.95 || finalJump > 16) grade = "warn";

  return {
    source: "composited",
    scenarioId,
    dissolve,
    blendMs,
    totalFrames: analyzed.length,
    blankFrames,
    minCoreAlpha: finalMin,
    minCoreAlphaAt,
    maxFootJumpPx: finalJump,
    maxFootJumpAt,
    triptychPath,
    grade,
  };
}

async function runScenarioInBrowser(cdp, scenarioId, dissolve, blendMs) {
  await cdp.send("Page.bringToFront").catch(() => {});
  const rectRes = await cdp.send("Runtime.evaluate", {
    expression: `(() => {
      const el = document.querySelector(".pet-media-stack");
      if (!el) return null;
      const r = el.getBoundingClientRect();
      const dpr = window.devicePixelRatio || 1;
      return { x: r.x * dpr, y: r.y * dpr, width: r.width * dpr, height: r.height * dpr };
    })()`,
    returnByValue: true,
  });
  const cropRect = rectRes?.result?.value;
  if (!cropRect || cropRect.width <= 0) {
    throw new Error("Could not locate .pet-media-stack bounding rect");
  }

  const captured = [];
  const offFrame = cdp.on("Page.screencastFrame", async (params) => {
    const t = performance.now();
    try {
      await cdp.send("Page.screencastFrameAck", { sessionId: params.sessionId });
    } catch {
      // session closing
    }
    try {
      const pngBuf = Buffer.from(params.data, "base64");
      const decoded = decodePng(pngBuf);
      const cropped = cropRgba(decoded, cropRect);
      captured.push({ t, img: cropped });
    } catch {
      // ignore malformed frame
    }
  });

  await cdp.send("Page.startScreencast", { format: "png", everyNthFrame: 1 });
  const runId = `cli-${dissolve}-${scenarioId}-${Date.now()}`;
  const totalBudgetMs = SCENARIOS[scenarioId].reduce((acc, s) => acc + s.delayMs, 0) + 6000;

  await cdp.send("Runtime.evaluate", {
    expression: `window.mygo.call("App.MotionDebugCommand", ${JSON.stringify({
      action: "run-scenario",
      runId,
      scenario: scenarioId,
      dissolve,
      blendMs,
    })})`,
  });

  // Poll for MotionDebugReport with matching runId (or fall back after budget timeout)
  const started = Date.now();
  let modelReport = null;
  while (Date.now() - started < totalBudgetMs) {
    await sleep(250);
    const check = await cdp.send("Runtime.evaluate", {
      expression: `(window.__auditReports || []).find(r => r && r.runId === ${JSON.stringify(runId)}) || null`,
      returnByValue: true,
    });
    if (check?.result?.value) {
      modelReport = check.result.value;
      break;
    }
  }

  await cdp.send("Page.stopScreencast").catch(() => {});
  offFrame();

  const composited = analyzeCompositedFrames(captured, scenarioId, dissolve, blendMs);
  return {
    runId,
    scenarioId,
    dissolve,
    blendMs,
    composited,
    modelReport: modelReport
      ? {
          ok: modelReport.ok,
          aborted: modelReport.aborted,
          reason: modelReport.reason,
          summary: modelReport.summary
            ? {
                ...modelReport.summary,
                samples: undefined, // keep report.json compact
              }
            : null,
        }
      : null,
  };
}

async function runCompositedAudit(baseUrl, themesPayload, opts) {
  const cdpPort = opts.cdpPort || (await getFreePort());
  fs.mkdirSync(PROFILE_DIR, { recursive: true });
  const edge = spawn(
    EDGE_PATH,
    [
      "--headless=new",
      `--remote-debugging-port=${cdpPort}`,
      "--window-size=640,800",
      "--no-first-run",
      "--no-default-browser-check",
      "--disable-gpu-sandbox",
      "--disable-backgrounding-occluded-windows",
      "--disable-renderer-backgrounding",
      "--disable-background-timer-throttling",
      "--disable-features=CalculateNativeWinOcclusion",
      "--autoplay-policy=no-user-gesture-required",
      `--user-data-dir=${PROFILE_DIR}`,
      "about:blank",
    ],
    { stdio: "ignore" },
  );

  try {
    let targets = null;
    for (let i = 0; i < 40; i++) {
      try {
        const res = await fetch(`http://127.0.0.1:${cdpPort}/json/list`);
        if (res.ok) {
          targets = await res.json();
          if (targets.some((t) => t.type === "page" && t.webSocketDebuggerUrl)) break;
        }
      } catch {
        // wait
      }
      await sleep(250);
    }
    const pageTarget = targets?.find((t) => t.type === "page" && t.webSocketDebuggerUrl);
    if (!pageTarget) throw new Error("Failed to connect to headless Edge CDP target");

    const cdp = new CdpClient(pageTarget.webSocketDebuggerUrl);
    await cdp.ready();

    const consoleErrors = [];
    const networkErrors = [];

    cdp.on("Runtime.consoleAPICalled", (p) => {
      if (p.type === "error") {
        consoleErrors.push(p.args?.map((a) => a.value ?? a.description ?? "").join(" ") || "console.error");
      }
    });
    cdp.on("Runtime.exceptionThrown", (p) => {
      consoleErrors.push(p.exceptionDetails?.text || "uncaught exception");
    });
    cdp.on("Network.loadingFailed", (p) => {
      if (p.canceled) return;
      if (p.type === "Media" || p.type === "XHR" || p.type === "Fetch" || p.type === "Script" || p.type === "Document") {
        networkErrors.push(`${p.type}: ${p.errorText}`);
      }
    });
    cdp.on("Network.responseReceived", (p) => {
      if (p.response?.status >= 400 && !p.response.url.includes("favicon.ico")) {
        networkErrors.push(`${p.response.status} ${p.response.url}`);
      }
    });

    await cdp.send("Page.enable");
    await cdp.send("Page.bringToFront").catch(() => {});
    await cdp.send("Runtime.enable");
    await cdp.send("Network.enable");
    await cdp.send("Emulation.setDefaultBackgroundColorOverride", {
      color: { r: 0, g: 0, b: 0, a: 0 },
    });
    await cdp.send("Page.addScriptToEvaluateOnNewDocument", {
      source: buildMyGoMockScript(themesPayload),
    });

    await cdp.send("Page.navigate", { url: `${baseUrl}/#/pet` });
    // Wait for PetPage + first WebM video frame to load & settle
    for (let i = 0; i < 40; i++) {
      const ready = await cdp.send("Runtime.evaluate", {
        expression: `(() => {
          const v = document.querySelector(".pet-media-stack video");
          return Boolean(v && v.readyState >= 2);
        })()`,
        returnByValue: true,
      });
      if (ready?.result?.value) break;
      await sleep(250);
    }
    await sleep(400);

    const runs = [];
    for (const sc of opts.scenarios) {
      if (!SCENARIOS[sc]) continue;
      console.log(`[cdp] Running scenario "${sc}" (staggered, ${opts.blendMs}ms)...`);
      const res = await runScenarioInBrowser(cdp, sc, "staggered", opts.blendMs);
      console.log(
        `  -> composited: frames=${res.composited.totalFrames}, minCoreAlpha=${res.composited.minCoreAlpha}, blank=${res.composited.blankFrames}, maxJump=${res.composited.maxFootJumpPx}px, grade=${res.composited.grade}`,
      );
      if (res.modelReport?.summary) {
        console.log(
          `  -> model:      frames=${res.modelReport.summary.totalFrames}, minCoreAlpha=${res.modelReport.summary.minCoreAlpha}, blank=${res.modelReport.summary.blankFrames}, rewinds=${res.modelReport.summary.rewindCount ?? 0}, maxJump=${res.modelReport.summary.maxFootJumpPx}px, maxLag=${res.modelReport.summary.maxSpliceLagMs}ms`,
        );
      } else {
        console.log(`  -> model:      (no MotionDebugReport received within timeout)`);
      }
      runs.push(res);
    }

    // Control run with linear dissolve to prove the composited probe catches the ~0.75 flash
    console.log(`[cdp] Running control "full-cycle" (linear, ${opts.linearBlendMs}ms)...`);
    const control = await runScenarioInBrowser(cdp, "full-cycle", "linear", opts.linearBlendMs);
    console.log(
      `  -> control composited: frames=${control.composited.totalFrames}, minCoreAlpha=${control.composited.minCoreAlpha}, blank=${control.composited.blankFrames}, grade=${control.composited.grade}`,
    );
    if (control.modelReport?.summary) {
      console.log(
        `  -> control model:      minCoreAlpha=${control.modelReport.summary.minCoreAlpha}, blank=${control.modelReport.summary.blankFrames}`,
      );
    }

    cdp.close();
    return { runs, control, consoleErrors, networkErrors };
  } finally {
    killTree(edge);
  }
}

/* -------------------------------------------------------------------------- */
/*  Main Entry                                                                */
/* -------------------------------------------------------------------------- */

async function main() {
  const opts = parseArgs(process.argv);
  fs.mkdirSync(OUT_DIR, { recursive: true });

  const port = opts.port || (await getFreePort());
  const baseUrl = `http://127.0.0.1:${port}`;
  const server = spawn("go", ["run", "./scripts/auditserver", "-port", String(port)], {
    cwd: REPO_ROOT,
    stdio: ["ignore", "pipe", "pipe"],
  });

  server.stderr.on("data", (d) => {
    const s = d.toString().trim();
    if (s) console.log(`[auditserver] ${s}`);
  });

  try {
    let themesPayload = null;
    for (let i = 0; i < 60; i++) {
      try {
        const res = await fetch(`${baseUrl}/api/themes`);
        if (res.ok) {
          themesPayload = await res.json();
          break;
        }
      } catch {
        // waiting for go run compile/start
      }
      await sleep(300);
    }
    if (!themesPayload) {
      throw new Error(`auditserver failed to start at ${baseUrl}`);
    }

    const report = {
      generatedAt: new Date().toISOString(),
      alignment: null,
      playback: null,
      exitReason: "ok",
    };

    if (!opts.skipAlignment) {
      report.alignment = await runAssetAlignmentAudit(themesPayload);
      console.log(`[align] Wrote ${report.alignment.assetFixListPath}`);
    }

    if (!opts.alignmentOnly) {
      report.playback = await runCompositedAudit(baseUrl, themesPayload, opts);
    }

    const reportPath = path.join(OUT_DIR, "report.json");
    fs.writeFileSync(reportPath, JSON.stringify(report, null, 2), "utf8");
    console.log(`[audit] Wrote ${reportPath}`);

    // Exit code rule: non-zero ONLY on playback regressions in default staggered mode
    // (minCoreAlpha < 0.95 or blankFrames > 0 or console/network errors).
    // Inherent asset dx/dy misalignment is reported as WARN (exit 0 if playback is clean).
    const failures = [];
    if (report.playback) {
      if (report.playback.consoleErrors.length > 0) {
        failures.push(`consoleErrors=${report.playback.consoleErrors.length}`);
      }
      if (report.playback.networkErrors.length > 0) {
        failures.push(`networkErrors=${report.playback.networkErrors.length}`);
      }
      for (const run of report.playback.runs) {
        if (run.composited.blankFrames > 0) {
          failures.push(`${run.scenarioId} composited blankFrames=${run.composited.blankFrames}`);
        }
        if (run.composited.minCoreAlpha < 0.95) {
          failures.push(`${run.scenarioId} composited minCoreAlpha=${run.composited.minCoreAlpha}`);
        }
        if (run.composited.totalFrames === 0) {
          failures.push(`${run.scenarioId} composited totalFrames=0`);
        }
        if ((run.modelReport?.summary?.rewindCount ?? 0) > 0) {
          failures.push(`${run.scenarioId} model rewindCount=${run.modelReport.summary.rewindCount}`);
        }
      }
    }

    if (failures.length > 0) {
      console.error(`[audit] FAIL (playback regressions): ${failures.join("; ")}`);
      process.exitCode = 1;
    } else {
      console.log("[audit] PASS (no playback regressions; asset alignment notes in asset-fix-list.md)");
    }
  } finally {
    killTree(server);
  }
}

main().catch((err) => {
  console.error("[audit] Fatal error:", err);
  process.exit(1);
});

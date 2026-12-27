#!/usr/bin/env bun
import { spawn, spawnSync } from "node:child_process";
import { createHash } from "node:crypto";
import { availableParallelism } from "node:os";
import {
  chmodSync,
  copyFileSync,
  existsSync,
  mkdirSync,
  readdirSync,
  readFileSync,
  rmSync,
  statSync,
} from "node:fs";
import { dirname, join, relative, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const root = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const frontendDir = join(root, "frontend");
const builtinRoot = join(root, "internal", "assets", "builtin_themes");
const distDir = join(root, "dist");

function parseArgs(argv) {
  const opts = {
    os: process.platform === "darwin" ? "darwin" : process.platform === "linux" ? "linux" : "windows",
    arch: process.arch === "arm64" ? "arm64" : "amd64",
    version: "",
    webmSize: 448,
    webmCrf: 32,
    jobs: Math.max(2, Math.min(availableParallelism(), 8)),
    skipTests: false,
    skipFrontend: false,
    pkg: false,
  };
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    if (a === "--os" && argv[i + 1]) {
      const v = argv[++i].toLowerCase();
      opts.os = v === "win32" ? "windows" : v;
    } else if (a === "--arch" && argv[i + 1]) {
      const v = argv[++i].toLowerCase();
      opts.arch = v === "x64" ? "amd64" : v;
    } else if (a === "--version" && argv[i + 1]) {
      opts.version = argv[++i].trim().replace(/^v/i, "");
    } else if (a === "--webm-size" && argv[i + 1]) {
      opts.webmSize = Number.parseInt(argv[++i], 10) || 0;
    } else if (a === "--webm-crf" && argv[i + 1]) {
      opts.webmCrf = Number.parseInt(argv[++i], 10) || 32;
    } else if (a === "--jobs" && argv[i + 1]) {
      opts.jobs = Math.max(1, Number.parseInt(argv[++i], 10) || 1);
    } else if (a === "--skip-tests") {
      opts.skipTests = true;
    } else if (a === "--skip-frontend") {
      opts.skipFrontend = true;
    } else if (a === "--package") {
      opts.pkg = true;
    }
  }
  if (!["windows", "darwin", "linux"].includes(opts.os)) {
    throw new Error(`Unsupported --os: ${opts.os}`);
  }
  if (!["amd64", "arm64"].includes(opts.arch)) {
    throw new Error(`Unsupported --arch: ${opts.arch}`);
  }
  return opts;
}

function run(cmd, args, options = {}) {
  const res = spawnSync(cmd, args, { stdio: "inherit", ...options });
  if (res.error) {
    throw new Error(`Failed to invoke ${cmd}: ${res.error.message}`);
  }
  if (res.status !== 0) {
    process.exit(res.status ?? 1);
  }
}

function runAsync(cmd, args, options = {}) {
  return new Promise((resolvePromise, rejectPromise) => {
    const child = spawn(cmd, args, { stdio: "inherit", ...options });
    child.on("error", (err) => rejectPromise(new Error(`Failed to invoke ${cmd}: ${err.message}`)));
    child.on("exit", (code) => {
      if (code !== 0) {
        rejectPromise(new Error(`${cmd} exited with code ${code ?? 1}`));
      } else {
        resolvePromise();
      }
    });
  });
}

async function runPool(items, concurrency, worker) {
  let cursor = 0;
  const workers = Array.from({ length: Math.min(concurrency, items.length) }, async () => {
    while (true) {
      const idx = cursor++;
      if (idx >= items.length) return;
      await worker(items[idx]);
    }
  });
  await Promise.all(workers);
}

function hasCommand(cmd) {
  const probe = spawnSync(cmd, ["-version"], { stdio: "ignore" });
  return !probe.error && probe.status === 0;
}

function walkWebmFiles(dir, out = []) {
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const full = join(dir, entry.name);
    if (entry.isDirectory()) {
      walkWebmFiles(full, out);
    } else if (entry.isFile() && entry.name.toLowerCase().endsWith(".webm")) {
      out.push(full);
    }
  }
  return out;
}

function sha256File(filePath) {
  return createHash("sha256").update(readFileSync(filePath)).digest("hex");
}

function fmtMB(bytes) {
  return `${(bytes / (1024 * 1024)).toFixed(2)} MB`;
}

function readMygoVersionFromGoMod() {
  const goMod = readFileSync(join(root, "go.mod"), "utf8");
  const m = goMod.match(/github\.com\/egoist\/mygo\s+(\S+)/);
  return m ? m[1] : "latest";
}

const opts = parseArgs(process.argv.slice(2));
const ext = opts.os === "windows" ? ".exe" : "";

if (!opts.skipFrontend) {
  console.log("==> [1/4] Building frontend (frontend/dist)...");
  if (!existsSync(join(frontendDir, "node_modules"))) {
    run("bun", ["install", "--frozen-lockfile"], { cwd: frontendDir });
  }
  run("bun", ["run", "build"], { cwd: frontendDir });
} else {
  console.log("==> [1/4] Skipping frontend build (--skip-frontend).");
}

if (!opts.skipTests) {
  console.log("==> [2/4] Running Go unit tests...");
  run("go", ["test", "-count=1", "./..."], { cwd: root });
} else {
  console.log("==> [2/4] Skipping Go unit tests (--skip-tests).");
}

const backupRoot = join(root, ".tmp", `media-backup-${process.pid}`);
const swapped = [];
const tempCreated = [];
const stagedResources = join(root, "resources");
let createdResourcesDir = false;

try {
  if (opts.webmSize > 0) {
    if (!hasCommand("ffmpeg")) {
      throw new Error("ffmpeg not found in PATH. Install ffmpeg or pass --webm-size 0.");
    }
    const webmFiles = walkWebmFiles(builtinRoot);
    const useHevcAlpha = opts.os === "darwin" && process.platform === "darwin";
    const cacheDir = useHevcAlpha
      ? join(root, ".tmp", "hevc-cache", `${opts.webmSize}-q80`)
      : join(root, ".tmp", "webm-cache", `${opts.webmSize}-crf${opts.webmCrf}-alt0`);
    mkdirSync(cacheDir, { recursive: true });
    mkdirSync(backupRoot, { recursive: true });

    const nullSink = process.platform === "win32" ? "NUL" : "/dev/null";
    let origBytes = 0;
    let outBytes = 0;

    const items = webmFiles.map((src) => {
      const hash = sha256File(src);
      const rel = relative(builtinRoot, src);
      const cacheOut = join(cacheDir, `${hash}${useHevcAlpha ? ".mov" : ".webm"}`);
      return { src, hash, rel, cacheOut, hit: existsSync(cacheOut) };
    });
    const toEncode = items.filter((it) => !it.hit);
    const cacheHits = items.length - toEncode.length;
    const encoded = toEncode.length;

    console.log(
      `==> [3/4] Optimizing ${webmFiles.length} builtin animations for ${opts.os}/${opts.arch} (${useHevcAlpha ? "HEVC-Alpha .mov" : `VP9 .webm ${opts.webmSize}px CRF ${opts.webmCrf}`}, jobs=${opts.jobs})...`,
    );

    const passTmpRoot = join(root, ".tmp", `media-pass-${process.pid}`);
    mkdirSync(passTmpRoot, { recursive: true });
    try {
      await runPool(toEncode, opts.jobs, async (item) => {
        const tmpOut = `${item.cacheOut}.tmp.${process.pid}.${item.hash.slice(0, 8)}${useHevcAlpha ? ".mov" : ".webm"}`;
        if (useHevcAlpha) {
          await runAsync("ffmpeg", [
            "-y",
            "-v",
            "error",
            "-c:v",
            "libvpx-vp9",
            "-i",
            item.src,
            "-vf",
            `scale=${opts.webmSize}:${opts.webmSize}:flags=lanczos`,
            "-c:v",
            "hevc_videotoolbox",
            "-pix_fmt",
            "yuva420p",
            "-alpha_quality",
            "0.8",
            "-tag:v",
            "hvc1",
            "-an",
            tmpOut,
          ]);
        } else {
          const passLog = join(passTmpRoot, item.hash);
          await runAsync("ffmpeg", [
            "-y",
            "-v",
            "error",
            "-c:v",
            "libvpx-vp9",
            "-i",
            item.src,
            "-vf",
            `scale=${opts.webmSize}:${opts.webmSize}:flags=lanczos`,
            "-c:v",
            "libvpx-vp9",
            "-pix_fmt",
            "yuva420p",
            "-auto-alt-ref",
            "0",
            "-b:v",
            "0",
            "-crf",
            String(opts.webmCrf),
            "-deadline",
            "good",
            "-cpu-used",
            "2",
            "-row-mt",
            "1",
            "-pass",
            "1",
            "-passlogfile",
            passLog,
            "-an",
            "-f",
            "null",
            nullSink,
          ]);
          await runAsync("ffmpeg", [
            "-y",
            "-v",
            "error",
            "-c:v",
            "libvpx-vp9",
            "-i",
            item.src,
            "-vf",
            `scale=${opts.webmSize}:${opts.webmSize}:flags=lanczos`,
            "-c:v",
            "libvpx-vp9",
            "-pix_fmt",
            "yuva420p",
            "-auto-alt-ref",
            "0",
            "-b:v",
            "0",
            "-crf",
            String(opts.webmCrf),
            "-deadline",
            "good",
            "-cpu-used",
            "2",
            "-row-mt",
            "1",
            "-pass",
            "2",
            "-passlogfile",
            passLog,
            "-an",
            tmpOut,
          ]);
        }
        copyFileSync(tmpOut, item.cacheOut);
        rmSync(tmpOut, { force: true });
      });

      for (const item of items) {
        origBytes += statSync(item.src).size;
        outBytes += statSync(item.cacheOut).size;
        const backup = join(backupRoot, item.rel);
        mkdirSync(dirname(backup), { recursive: true });
        copyFileSync(item.src, backup);
        swapped.push({ src: item.src, backup });

        if (useHevcAlpha) {
          const movDst = item.src.replace(/\.webm$/i, ".mov");
          copyFileSync(item.cacheOut, movDst);
          tempCreated.push(movDst);
          rmSync(item.src, { force: true });
        } else {
          copyFileSync(item.cacheOut, item.src);
        }
      }
    } finally {
      rmSync(passTmpRoot, { recursive: true, force: true });
    }

    const savedPct = origBytes > 0 ? ((1 - outBytes / origBytes) * 100).toFixed(1) : "0.0";
    console.log(
      `    Cache hit: ${cacheHits}, encoded: ${encoded} | Payload: ${fmtMB(origBytes)} -> ${fmtMB(outBytes)} (-${savedPct}%)`,
    );
  } else {
    console.log("==> [3/4] Embedding original builtin WebM assets (--webm-size 0).");
  }

  mkdirSync(distDir, { recursive: true });
  const goEnv = {
    ...process.env,
    CGO_ENABLED: "0",
    GOOS: opts.os,
    GOARCH: opts.arch,
  };

  const guiLdflags = [
    "-s",
    "-w",
    ...(opts.os === "windows" ? ["-H", "windowsgui"] : []),
    ...(opts.version ? ["-X", `maidoro/internal/app.appVersion=${opts.version}`] : []),
  ].join(" ");

  console.log(`==> [4/4] Building ${opts.os}/${opts.arch} binaries...`);
  const cliOut = join(distDir, `maidoro-cli-${opts.os}-${opts.arch}${ext}`);
  run("go", ["build", "-trimpath", "-ldflags", "-s -w", "-o", cliOut, "./cmd/maidoro-cli"], {
    cwd: root,
    env: goEnv,
  });
  if (opts.os !== "windows") {
    chmodSync(cliOut, 0o755);
  }
  if (opts.os === "windows" && opts.arch === "amd64") {
    copyFileSync(cliOut, join(distDir, "maidoro-cli.exe"));
  }

  const guiOut = join(distDir, `maidoro-${opts.os}-${opts.arch}${ext}`);
  run("go", ["build", "-trimpath", "-ldflags", guiLdflags, "-o", guiOut, "."], {
    cwd: root,
    env: goEnv,
  });
  if (opts.os !== "windows") {
    chmodSync(guiOut, 0o755);
  }
  if (opts.os === "darwin" && process.platform === "darwin") {
    run("codesign", ["-s", "-", "--force", guiOut]);
    run("codesign", ["-s", "-", "--force", cliOut]);
  }
  if (opts.os === "windows" && opts.arch === "amd64") {
    copyFileSync(guiOut, join(distDir, "maidoro.exe"));
  }

  console.log(
    `==> Built binaries: ${relative(root, guiOut)} (${fmtMB(statSync(guiOut).size)}), ${relative(root, cliOut)} (${fmtMB(statSync(cliOut).size)})`,
  );

  if (opts.pkg) {
    const mygoVer = readMygoVersionFromGoMod();
    if (!existsSync(stagedResources)) {
      createdResourcesDir = true;
    }
    const platformBinDir = join(stagedResources, `${opts.os}-${opts.arch}`, "bin");
    mkdirSync(platformBinDir, { recursive: true });
    const stagedCli = join(platformBinDir, `maidoro-cli${ext}`);
    copyFileSync(cliOut, stagedCli);
    if (opts.os !== "windows") {
      chmodSync(stagedCli, 0o755);
    }

    const pkgArgs = [
      "run",
      `github.com/egoist/mygo/cmd/mygo@${mygoVer}`,
      "build",
      "-platform",
      `${opts.os}/${opts.arch}`,
      "-skip-installer",
    ];
    if (opts.version) {
      pkgArgs.push("-version", opts.version);
    }
    console.log(`==> Packaging ${opts.os}/${opts.arch} via mygo build (${mygoVer})...`);
    run("go", pkgArgs, { cwd: root });
  }
} finally {
  for (const created of tempCreated) {
    rmSync(created, { force: true });
  }
  for (const item of swapped) {
    if (existsSync(item.backup)) {
      copyFileSync(item.backup, item.src);
    }
  }
  rmSync(backupRoot, { recursive: true, force: true });
  if (createdResourcesDir) {
    rmSync(stagedResources, { recursive: true, force: true });
  }
}

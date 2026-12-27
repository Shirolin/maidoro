#!/usr/bin/env bun
import { spawnSync } from "node:child_process";
import { mkdirSync, readFileSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const root = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const outDir = join(root, ".tmp", "linux-verify");
const binPath = join(outDir, "maidoro-linux-amd64");
const probePath = join(outDir, "probe.json");

const args = new Set(process.argv.slice(2));
const guiMode = args.has("--gui");

mkdirSync(outDir, { recursive: true });

console.log("[verify:linux] Cross-compiling linux/amd64 into .tmp/linux-verify...");
const build = spawnSync(
  "go",
  ["build", "-trimpath", "-ldflags=-s -w", "-o", binPath, "."],
  {
    cwd: root,
    stdio: "inherit",
    env: {
      ...process.env,
      CGO_ENABLED: "0",
      GOOS: "linux",
      GOARCH: "amd64",
    },
  },
);
if (build.status !== 0) {
  process.exit(build.status ?? 1);
}

const wslRoot = root
  .replace(/\\/g, "/")
  .replace(/^([A-Za-z]):/, (_, d) => `/mnt/${d.toLowerCase()}`);

const script = guiMode
  ? [
      "set -e",
      `cd "${wslRoot}"`,
      "chmod +x .tmp/linux-verify/maidoro-linux-amd64",
      'echo "[verify:linux] Launching live Linux window via WSLg (close or Ctrl+C to exit)..."',
      'GDK_BACKEND=x11 .tmp/linux-verify/maidoro-linux-amd64',
    ].join("; ")
  : [
      "set -e",
      `cd "${wslRoot}"`,
      "chmod +x .tmp/linux-verify/maidoro-linux-amd64",
      'rm -f .tmp/linux-verify/probe.json',
      'GDK_BACKEND=x11 dbus-run-session -- xvfb-run -a -s "-screen 0 1920x1080x24" .tmp/linux-verify/maidoro-linux-amd64 --smoke-probe .tmp/linux-verify/probe.json --auto-exit 6',
    ].join("; ");

const run = spawnSync("wsl", ["-e", "bash", "-lc", script], { stdio: "inherit" });
if (run.status !== 0) {
  process.exit(run.status ?? 1);
}

if (!guiMode) {
  const probe = JSON.parse(readFileSync(probePath, "utf8"));
  if (
    probe.platform !== "linux" ||
    !(probe.petWidth > 0) ||
    !(probe.petHeight > 0) ||
    !probe.mediaServerReady ||
    (probe.mediaHttpStatus !== 200 && probe.mediaHttpStatus !== 206)
  ) {
    console.error("[verify:linux] Smoke probe failed:", probe);
    process.exit(1);
  }
  console.log(
    `[verify:linux] OK (${probe.platform}/${probe.arch}) | pet=${probe.petWidth}x${probe.petHeight} | media=${probe.mediaHttpStatus} | tray=${probe.trayCreated}`,
  );
}

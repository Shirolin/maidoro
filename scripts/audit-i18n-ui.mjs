#!/usr/bin/env node
/**
 * Maidoro 5-Locale UI Overflow & Truncation Audit Script (zero external dependencies).
 *
 * Automatically starts a local Vite dev server on a free port, launches headless Edge/Chrome
 * via native CDP (WebSocket), and audits all 5 locales (zh-CN, zh-TW, en, ja, ko) across
 * all Settings sections, MotionDebugPanel modes, Stats, and the 4 auxiliary windows/flyouts
 * at their real desktop window dimensions (DPR=2).
 *
 * Usage:
 *   node scripts/audit-i18n-ui.mjs
 *   node scripts/audit-i18n-ui.mjs --locale=en,ja
 */

import { spawn, spawnSync } from "node:child_process";
import fs from "node:fs";
import net from "node:net";
import path from "node:path";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const REPO_ROOT = path.resolve(__dirname, "..");
const FRONTEND_DIR = path.join(REPO_ROOT, "frontend");
const VITE_BIN = path.join(FRONTEND_DIR, "node_modules", "vite", "bin", "vite.js");
const TMP_ROOT = path.join(REPO_ROOT, ".tmp");

const ALL_LOCALES = ["zh-CN", "zh-TW", "en", "ja", "ko"];

const VIEWPORTS = {
  settings: { width: 780, height: 620 },
  breakGuide: { width: 380, height: 368 },
  tasks: { width: 320, height: 380 },
  note: { width: 276, height: 108 },
  pet: { width: 340, height: 430 },
};

function parseArgs(argv) {
  const opts = { locales: [...ALL_LOCALES], help: false };
  for (let i = 2; i < argv.length; i++) {
    const arg = argv[i];
    if (arg === "--help" || arg === "-h") {
      opts.help = true;
    } else if (arg.startsWith("--locale=")) {
      const list = arg.slice("--locale=".length).split(",").map((s) => s.trim()).filter(Boolean);
      if (list.length > 0) opts.locales = list;
    } else if (arg === "--locale" && argv[i + 1]) {
      const list = argv[++i].split(",").map((s) => s.trim()).filter(Boolean);
      if (list.length > 0) opts.locales = list;
    }
  }
  const invalid = opts.locales.filter((loc) => !ALL_LOCALES.includes(loc));
  if (invalid.length > 0) {
    throw new Error(`Unsupported locale(s): ${invalid.join(", ")}. Supported: ${ALL_LOCALES.join(", ")}`);
  }
  return opts;
}

function printHelp() {
  console.log(`Usage: node scripts/audit-i18n-ui.mjs [--locale=zh-CN,zh-TW,en,ja,ko]

Options:
  --locale=<list>  Comma-separated locales to audit (default: all 5 locales)
  -h, --help       Show this help message`);
}

function findBrowserBinary() {
  const envCandidates = [process.env.EDGE_PATH, process.env.CHROME_PATH].filter(Boolean);
  const platformCandidates =
    process.platform === "win32"
      ? [
          "C:\\Program Files (x86)\\Microsoft\\Edge\\Application\\msedge.exe",
          "C:\\Program Files\\Microsoft\\Edge\\Application\\msedge.exe",
          "C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe",
          "C:\\Program Files (x86)\\Google\\Chrome\\Application\\chrome.exe",
        ]
      : process.platform === "darwin"
        ? [
            "/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
            "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
          ]
        : ["/usr/bin/microsoft-edge", "/usr/bin/google-chrome", "/usr/bin/chromium", "/usr/bin/chromium-browser"];

  for (const candidate of [...envCandidates, ...platformCandidates]) {
    if (candidate && fs.existsSync(candidate)) return candidate;
  }
  throw new Error(
    "Could not find Edge or Chrome executable. Set EDGE_PATH or CHROME_PATH environment variable.",
  );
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
  return new Promise((resolve) => setTimeout(resolve, ms));
}

function killTreeSync(proc) {
  if (!proc || proc.exitCode !== null) return;
  try {
    if (process.platform === "win32") {
      spawnSync("taskkill", ["/T", "/F", "/PID", String(proc.pid)], { stdio: "ignore" });
    } else {
      proc.kill("SIGKILL");
    }
  } catch {
    // ignore cleanup errors
  }
}

async function waitForHttp(url, timeoutMs = 15000) {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    try {
      const res = await fetch(url);
      if (res.ok) return;
    } catch {
      // server not ready yet
    }
    await sleep(150);
  }
  throw new Error(`Timed out waiting for ${url}`);
}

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
        if (fns) {
          for (const fn of fns) fn(msg.params);
        }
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
      if (!arr) return;
      const idx = arr.indexOf(fn);
      if (idx >= 0) arr.splice(idx, 1);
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

async function evalJs(cdp, expression) {
  const res = await cdp.send("Runtime.evaluate", {
    expression,
    awaitPromise: true,
    returnByValue: true,
  });
  if (res.exceptionDetails) {
    const desc = res.exceptionDetails.exception?.description || res.exceptionDetails.text;
    throw new Error(`Page evaluation error: ${desc}`);
  }
  return res.result?.value;
}

async function waitForSelector(cdp, selector, timeoutMs = 6000) {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    const found = await evalJs(cdp, `Boolean(document.querySelector(${JSON.stringify(selector)}))`);
    if (found) return;
    await sleep(80);
  }
  throw new Error(`Timed out waiting for selector: ${selector}`);
}

async function setViewport(cdp, width, height) {
  await cdp.send("Emulation.setDeviceMetricsOverride", {
    width,
    height,
    deviceScaleFactor: 2,
    mobile: false,
  });
  await sleep(120);
}

async function runDomAudit(cdp, expectedLocale, viewName) {
  return evalJs(
    cdp,
    `(() => {
      const expectedLocale = ${JSON.stringify(expectedLocale)};
      const viewName = ${JSON.stringify(viewName)};
      const actualLang = document.documentElement.lang || "";
      const docOverflowX = Math.max(0, document.documentElement.scrollWidth - document.documentElement.clientWidth);

      const scrollContainers = Array.from(document.querySelectorAll(".settings-scroll, .task-flyout-list"));
      let scrollOverflowX = 0;
      for (const sc of scrollContainers) {
        const ov = sc.scrollWidth - sc.clientWidth;
        if (ov > scrollOverflowX) scrollOverflowX = ov;
      }

      const issues = [];
      const isVisible = (el) => {
        const style = window.getComputedStyle(el);
        if (style.display === "none" || style.visibility === "hidden" || style.opacity === "0") return false;
        const r = el.getBoundingClientRect();
        return r.width > 0 && r.height > 0;
      };

      const checkElements = (selector, checkY = true) => {
        const nodes = document.querySelectorAll(selector);
        for (const el of nodes) {
          if (!isVisible(el)) continue;
          const ovX = Math.round(el.scrollWidth - el.clientWidth);
          const ovY = checkY ? Math.round(el.scrollHeight - el.clientHeight) : 0;
          if (ovX > 1 || ovY > 1) {
            const text = (el.textContent || "").replace(/\\s+/g, " ").trim().slice(0, 48);
            issues.push({
              selector,
              cls: el.className && typeof el.className === "string" ? el.className : el.tagName,
              text,
              ovX,
              ovY,
            });
          }
        }
      };

      // Strict checks: zero unintended horizontal or vertical clipping
      checkElements(".sidebar-nav-label", false);
      checkElements(".settings-tab", true);
      checkElements(".mode-seg-btn", true);
      checkElements(".btn", true);
      checkElements(".break-guide-btn", true);
      checkElements(".note-flyout-btn", true);
      checkElements(".note-flyout-hint", true);
      checkElements(".task-flyout-btn", true);
      checkElements(".motion-subhead > span:first-child", false);
      checkElements(".motion-state-btn", true);
      checkElements(".motion-state-btn-text", false);
      checkElements(".motion-state-code", false);
      checkElements(".motion-scenario-btn", true);
      checkElements(".motion-chip-toggle", true);

      // Overlap check for duration-item text vs stepper
      for (const item of document.querySelectorAll(".duration-item")) {
        if (!isVisible(item)) continue;
        const left = item.firstElementChild;
        const stepper = item.querySelector(".stepper");
        if (left && stepper && left !== stepper) {
          const lr = left.getBoundingClientRect();
          const sr = stepper.getBoundingClientRect();
          if (lr.right > sr.left + 1) {
            issues.push({
              selector: ".duration-item",
              cls: "duration-item-overlap",
              text: (left.textContent || "").replace(/\\s+/g, " ").trim().slice(0, 48),
              ovX: Math.round(lr.right - sr.left),
              ovY: 0,
            });
          }
        }
      }

      return {
        viewName,
        langMatch: actualLang === expectedLocale,
        actualLang,
        docOverflowX: Math.round(docOverflowX),
        scrollOverflowX: Math.round(scrollOverflowX),
        issues,
      };
    })()`,
  );
}

async function switchLocaleInSettings(cdp, locale) {
  await setViewport(cdp, VIEWPORTS.settings.width, VIEWPORTS.settings.height);
  await evalJs(cdp, `if (window.location.hash !== "#/settings") window.location.hash = "#/settings";`);
  await waitForSelector(cdp, ".settings-shell");

  // Ensure settings tab (first tab) is active
  await evalJs(
    cdp,
    `(() => {
      const tabs = document.querySelectorAll(".settings-tab");
      if (tabs[0] && !tabs[0].classList.contains("is-active")) tabs[0].click();
    })()`,
  );
  await sleep(100);

  // Click 3rd sidebar button (Appearance) where the language select lives
  await evalJs(
    cdp,
    `(() => {
      const navs = document.querySelectorAll(".sidebar-nav-btn");
      if (navs[2]) navs[2].click();
    })()`,
  );
  await waitForSelector(cdp, "select.select-control");

  // Change language select via React-compatible setter + change event
  await evalJs(
    cdp,
    `(() => {
      const sel = document.querySelector("select.select-control");
      if (!sel) throw new Error("Language select not found");
      const setter = Object.getOwnPropertyDescriptor(HTMLSelectElement.prototype, "value").set;
      setter.call(sel, ${JSON.stringify(locale)});
      sel.dispatchEvent(new Event("change", { bubbles: true }));
    })()`,
  );

  // Wait for document.documentElement.lang to match
  const deadline = Date.now() + 4000;
  while (Date.now() < deadline) {
    const lang = await evalJs(cdp, `document.documentElement.lang`);
    if (lang === locale) break;
    await sleep(60);
  }
  await sleep(180);
}

async function auditLocale(cdp, locale, errors) {
  const results = [];
  const snapshotErrors = () => ({ c: errors.console.length, p: errors.page.length });

  await switchLocaleInSettings(cdp, locale);

  const checkView = async (viewName, setupFn) => {
    const before = snapshotErrors();
    await setupFn();
    await sleep(160);
    const res = await runDomAudit(cdp, locale, viewName);
    const newConsole = errors.console.slice(before.c);
    const newPage = errors.page.slice(before.p);
    res.consoleErrors = newConsole;
    res.pageErrors = newPage;
    res.ok =
      res.langMatch &&
      res.docOverflowX <= 1 &&
      res.scrollOverflowX <= 1 &&
      res.issues.length === 0 &&
      newConsole.length === 0 &&
      newPage.length === 0;
    results.push(res);
  };

  // 1-4. Settings sidebar sections
  const clickNav = async (idx) => {
    await evalJs(
      cdp,
      `(() => {
        const tabs = document.querySelectorAll(".settings-tab");
        if (tabs[0] && !tabs[0].classList.contains("is-active")) tabs[0].click();
      })()`,
    );
    await sleep(60);
    await evalJs(
      cdp,
      `(() => {
        const navs = document.querySelectorAll(".sidebar-nav-btn");
        if (navs[${idx}]) navs[${idx}].click();
        const sc = document.querySelector(".settings-scroll");
        if (sc) sc.scrollTop = 0;
      })()`,
    );
  };

  await checkView("settings:focus", () => clickNav(0));
  await checkView("settings:audio", () => clickNav(1));
  await checkView("settings:appearance", () => clickNav(2));
  await checkView("settings:advanced", () => clickNav(3));

  // 5. MotionDebugPanel - state mode
  await checkView("settings:motion-state", async () => {
    await evalJs(
      cdp,
      `(() => {
        if (!document.querySelector(".motion-panel")) {
          // Find the motion debug toggle button (last non-danger card toggle before danger zone)
          const cards = Array.from(document.querySelectorAll(".settings-card:not(.is-danger-zone)"));
          const motionCard = cards[cards.length - 1];
          const btn = motionCard && motionCard.querySelector("button.btn");
          if (btn) btn.click();
        }
      })()`,
    );
    await waitForSelector(cdp, ".motion-panel");
    await evalJs(
      cdp,
      `(() => {
        const panel = document.querySelector(".motion-panel");
        const modeBtns = panel && panel.querySelectorAll(".motion-stage-toolbar .mode-seg-btn");
        if (modeBtns && modeBtns[0]) modeBtns[0].click();
        if (panel) panel.scrollIntoView({ block: "start" });
      })()`,
    );
  });

  // 6. MotionDebugPanel - single-clip inspector mode
  await checkView("settings:motion-clip", async () => {
    await evalJs(
      cdp,
      `(() => {
        const panel = document.querySelector(".motion-panel");
        const modeBtns = panel && panel.querySelectorAll(".motion-stage-toolbar .mode-seg-btn");
        if (modeBtns && modeBtns[1]) modeBtns[1].click();
      })()`,
    );
    await waitForSelector(cdp, ".motion-clip-list");
  });

  // 7. Stats tab
  await checkView("settings:stats", async () => {
    await evalJs(
      cdp,
      `(() => {
        const tabs = document.querySelectorAll(".settings-tab");
        if (tabs[1]) tabs[1].click();
      })()`,
    );
    await waitForSelector(cdp, ".bond-card");
  });

  // 8. BreakGuidePage (380x368)
  await checkView("break-guide", async () => {
    await setViewport(cdp, VIEWPORTS.breakGuide.width, VIEWPORTS.breakGuide.height);
    await evalJs(cdp, `window.location.hash = "#/break-guide";`);
    await waitForSelector(cdp, ".break-guide-card");
  });

  // 9. TaskFlyoutPage (320x380)
  await checkView("tasks", async () => {
    await setViewport(cdp, VIEWPORTS.tasks.width, VIEWPORTS.tasks.height);
    await evalJs(cdp, `window.location.hash = "#/tasks";`);
    await waitForSelector(cdp, ".task-flyout-card");
  });

  // 10. NoteFlyoutPage (276x108)
  await checkView("note", async () => {
    await setViewport(cdp, VIEWPORTS.note.width, VIEWPORTS.note.height);
    await evalJs(cdp, `window.location.hash = "#/note";`);
    await waitForSelector(cdp, ".note-flyout-card");
  });

  // 11. PetPage (340x430)
  await checkView("pet", async () => {
    await setViewport(cdp, VIEWPORTS.pet.width, VIEWPORTS.pet.height);
    await evalJs(cdp, `window.location.hash = "#/pet";`);
    await waitForSelector(cdp, ".pet-capsule");
  });

  return results;
}

async function main() {
  const opts = parseArgs(process.argv);
  if (opts.help) {
    printHelp();
    process.exit(0);
  }

  if (!fs.existsSync(VITE_BIN)) {
    throw new Error(`Vite binary not found at ${VITE_BIN}. Run 'bun install' or 'npm install' in frontend/.`);
  }

  const browserBin = findBrowserBinary();
  const vitePort = await getFreePort();
  const cdpPort = await getFreePort();
  const profileDir = path.join(TMP_ROOT, `i18n-audit-profile-${process.pid}`);
  fs.mkdirSync(profileDir, { recursive: true });

  let viteProc = null;
  let browserProc = null;
  let cdp = null;

  const cleanup = () => {
    if (cdp) {
      cdp.close();
      cdp = null;
    }
    killTreeSync(browserProc);
    killTreeSync(viteProc);
    browserProc = null;
    viteProc = null;
    try {
      fs.rmSync(profileDir, { recursive: true, force: true });
    } catch {
      // ignore temp cleanup errors
    }
  };

  process.on("SIGINT", () => {
    cleanup();
    process.exit(130);
  });
  process.on("SIGTERM", () => {
    cleanup();
    process.exit(143);
  });

  try {
    // 1. Start Vite dev server directly via Node
    viteProc = spawn(process.execPath, [VITE_BIN, "--host", "127.0.0.1", "--port", String(vitePort), "--strictPort"], {
      cwd: FRONTEND_DIR,
      stdio: ["ignore", "pipe", "pipe"],
    });
    const baseUrl = `http://127.0.0.1:${vitePort}`;
    await waitForHttp(`${baseUrl}/`, 15000);

    // 2. Launch headless Edge/Chrome with remote debugging
    browserProc = spawn(
      browserBin,
      [
        "--headless=new",
        "--disable-gpu",
        "--no-first-run",
        "--no-default-browser-check",
        "--disable-extensions",
        "--mute-audio",
        `--remote-debugging-port=${cdpPort}`,
        `--user-data-dir=${profileDir}`,
        `${baseUrl}/#/settings`,
      ],
      { stdio: ["ignore", "ignore", "ignore"] },
    );

    await waitForHttp(`http://127.0.0.1:${cdpPort}/json/version`, 15000);

    // Connect to the settings page target
    let targetWs = "";
    const targetDeadline = Date.now() + 8000;
    while (Date.now() < targetDeadline && !targetWs) {
      const pages = await (await fetch(`http://127.0.0.1:${cdpPort}/json/list`)).json();
      const page = pages.find((p) => p.type === "page" && p.webSocketDebuggerUrl && p.url.startsWith(baseUrl));
      if (page) targetWs = page.webSocketDebuggerUrl;
      else await sleep(120);
    }
    if (!targetWs) {
      throw new Error("Could not attach to headless browser page target");
    }

    cdp = new CdpClient(targetWs);
    await cdp.ready();
    await cdp.send("Page.enable");
    await cdp.send("Runtime.enable");
    await cdp.send("Log.enable");

    const errors = { console: [], page: [] };
    cdp.on("Runtime.consoleAPICalled", (params) => {
      if (params.type === "error") {
        const msg = (params.args || []).map((a) => a.value ?? a.description ?? "").join(" ");
        errors.console.push(msg || "console.error");
      }
    });
    cdp.on("Runtime.exceptionThrown", (params) => {
      const desc =
        params.exceptionDetails?.exception?.description ||
        params.exceptionDetails?.text ||
        "Uncaught exception";
      errors.page.push(desc);
    });

    await waitForSelector(cdp, ".settings-shell", 10000);
    await sleep(300);

    const allResults = [];
    let failedCount = 0;

    console.log(`Maidoro i18n UI Audit (${opts.locales.join(", ")})`);
    console.log("=".repeat(64));

    for (const locale of opts.locales) {
      const localeResults = await auditLocale(cdp, locale, errors);
      const localeFailed = localeResults.filter((r) => !r.ok);
      failedCount += localeFailed.length;
      allResults.push({ locale, results: localeResults });

      const statusIcon = localeFailed.length === 0 ? "PASS" : "FAIL";
      console.log(
        `[${statusIcon}] ${locale.padEnd(5)} | ${localeResults.length - localeFailed.length}/${localeResults.length} views passed`,
      );
      for (const r of localeFailed) {
        console.log(
          `   x ${r.viewName}: lang=${r.actualLang} (match=${r.langMatch}), docOvX=${r.docOverflowX}, scrollOvX=${r.scrollOverflowX}, consoleErr=${r.consoleErrors.length}, pageErr=${r.pageErrors.length}`,
        );
        for (const iss of r.issues) {
          console.log(`     - [${iss.selector}] "${iss.text}" (ovX=${iss.ovX}px, ovY=${iss.ovY}px)`);
        }
        for (const ce of r.consoleErrors) console.log(`     - console.error: ${ce}`);
        for (const pe of r.pageErrors) console.log(`     - pageerror: ${pe}`);
      }
    }

    const totalViews = allResults.reduce((sum, item) => sum + item.results.length, 0);
    console.log("=".repeat(64));
    console.log(`Summary: ${totalViews - failedCount}/${totalViews} views passed across ${opts.locales.length} locale(s).`);

    cleanup();
    process.exit(failedCount === 0 ? 0 : 1);
  } catch (err) {
    console.error(`[FATAL] ${err instanceof Error ? err.message : String(err)}`);
    cleanup();
    process.exit(1);
  }
}

void main();

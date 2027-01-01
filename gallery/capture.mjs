import { execFileSync, spawn } from "node:child_process";
import { copyFileSync, existsSync, mkdirSync, readFileSync, unlinkSync, writeFileSync } from "node:fs";
import { createServer } from "node:net";
import { join, resolve } from "node:path";
import { setTimeout as sleep } from "node:timers/promises";
import { chromium } from "playwright-core";

const exec = (command, ...args) => execFileSync(command, args, { encoding: "utf8", timeout: 180000 }).trim();
const sim = (...args) => exec("xcrun", "simctl", ...args);
const products = resolve("bin/gallery/Xcode/Build/Products");
const bundle = "com.sourcehaven.sail.gallery";

async function until(test, message, timeout = 30000) {
  const end = Date.now() + timeout;
  while (Date.now() < end) {
    if (await test()) return;
    await sleep(120);
  }
  throw Error(message);
}

function installPlan(work, dir, stories) {
  for (const file of new Set(stories.map(s => s.fixture + ".rela"))) copyFileSync(join(work, file), join(dir, file));
  writeFileSync(join(dir, "plan.json"), JSON.stringify(stories));
}

function checkFailure(dir) {
  const failure = join(dir, "failure");
  if (existsSync(failure)) throw Error(readFileSync(failure, "utf8"));
}

export async function ios(work, out, stories) {
  const runtime = JSON.parse(sim("list", "runtimes", "-j")).runtimes
    .filter(r => r.isAvailable && /\.iOS-[\d-]+$/.test(r.identifier)).at(-1);
  if (!runtime) throw Error("Install an iOS simulator runtime in Xcode.");
  const device = sim("create", "Sail Gallery", process.env.IOS_DEVICE || "iPhone 17e", runtime.identifier);
  try {
    sim("boot", device);
    sim("bootstatus", device, "-b");
    sim("install", device, join(products, "Debug-iphonesimulator/Sail.app"));
    const dir = join(sim("get_app_container", device, bundle, "data"), "Documents");
    installPlan(work, dir, stories);
    sim("status_bar", device, "override", "--time", "9:41");
    sim("launch", device, bundle);
    const ready = join(dir, "ready");
    for (const { id } of stories) {
      await until(() => {
        checkFailure(dir);
        return existsSync(ready) && readFileSync(ready, "utf8") === id;
      }, "iOS did not render " + id);
      sim("io", device, "screenshot", join(out, id + ".png"));
      unlinkSync(ready);
    }
  } finally {
    try { sim("shutdown", device); } finally { sim("delete", device); }
  }
}

export async function macos(work, out, stories) {
  // Close the library between installations. Each batch exercises multiple
  // routes, but windows and document sessions never leak into another fixture.
  for (const fixture of new Set(stories.map(s => s.fixture))) {
    const group = stories.filter(s => s.fixture === fixture);
    const dir = resolve(work, "mac-" + fixture);
    mkdirSync(dir);
    installPlan(work, dir, group);
    execFileSync(join(products, "Debug/Sail.app/Contents/MacOS/Sail"), [], {
      env: { ...process.env, SAIL_GALLERY_DIR: dir }, timeout: 30000 + 23000 * group.length,
      killSignal: "SIGKILL",
    });
    checkFailure(dir);
    for (const { id } of group) copyFileSync(join(dir, id + ".png"), join(out, id + ".png"));
  }
}

async function freePort() {
  const socket = createServer();
  await new Promise((ok, fail) => socket.once("error", fail).listen(0, "127.0.0.1", ok));
  const port = socket.address().port;
  await new Promise(ok => socket.close(ok));
  return port;
}

export async function web(work, out, stories) {
  const browser = await chromium.launch(process.env.CHROME ? { executablePath: process.env.CHROME } : { channel: "chrome" });
  try {
    for (const fixture of new Set(stories.map(s => s.fixture))) {
      const port = await freePort();
      const base = "http://127.0.0.1:" + port;
      const server = spawn("bin/gallery/server", ["-project", join(work, fixture), "-bind", "127.0.0.1", "-port", String(port)],
        { stdio: ["ignore", "ignore", "inherit"] });
      let launchError;
      server.on("error", err => { launchError = err; });
      try {
        await until(async () => {
          if (launchError) throw launchError;
          if (server.exitCode !== null) throw Error("Server failed for " + fixture);
          return fetch(base).then(r => r.ok, () => false);
        }, "Server not ready for " + fixture);
        for (const { id, route, app, expect } of stories.filter(s => s.fixture === fixture)) {
          const page = await browser.newPage({ viewport: { width: 1250, height: 800 }, colorScheme: "light" });
          const errors = [];
          page.on("pageerror", e => errors.push(e.message));
          try {
            const entity = route.split("/")[4];
            const list = entity === "project" ? "projects" : app;
            if (route.includes("/entity/")) {
              await page.goto(base + "/s/main/list/" + list);
              await page.locator(`a[href^="${route}?"]`).first().click({ timeout: 10000 });
            } else {
              await page.goto(base + route);
            }
            const selector = route.includes("/entity/") ? ".hy-region-title" : ".hy-header .hy-title";
            await page.locator(selector).first().waitFor({ timeout: 10000 });
            await page.evaluate(() => document.fonts.ready);
            await sleep(450);
            if (expect && !(await page.locator(selector).first().innerText()).includes(expect)) errors.push("wrong title");
            if (errors.length) throw Error(errors.join(", "));
            await page.screenshot({ path: join(out, id + ".png"), animations: "disabled" });
          } catch (e) {
            throw Error(id + ": " + e.message);
          } finally { await page.close(); }
        }
      } finally {
        if (server.pid && server.exitCode === null) {
          server.kill();
          await until(() => server.exitCode !== null || server.signalCode !== null, "Server did not stop");
        }
      }
    }
  } finally { await browser.close(); }
}

// A private tmux server provides an actual terminal, including wrapping,
// focus and key hints. Preserve cell styles for the searchable HTML preview.
export async function tui(work, out, stories) {
  const tmux = (...args) => exec("tmux", "-L", "sail-gallery-" + process.pid, "-f", "/dev/null", ...args);
  for (const { id, route, fixture } of stories) {
    const file = join(work, id + ".tui.rela");
    copyFileSync(join(work, fixture + ".rela"), file);
    tmux("new-session", "-d", "-s", "gallery", "-x", "120", "-y", "36",
      "env", "-u", "NO_COLOR", "TERM=xterm-256color", "COLORTERM=truecolor",
      resolve("bin/gallery/terminal"), "--project", resolve(file), "--open", route);
    try {
      let text;
      await until(() => {
        text = tmux("capture-pane", "-p", "-t", "gallery");
        return text.length > 200 && !text.includes("Loading…");
      }, "Terminal did not render " + id);
      await sleep(450);
      writeFileSync(join(out, id + ".ansi"), tmux("capture-pane", "-ep", "-t", "gallery") + "\n");
    } finally { tmux("kill-session", "-t", "gallery"); }
  }
}

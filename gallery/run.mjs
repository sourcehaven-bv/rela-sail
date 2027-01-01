import { execFileSync } from "node:child_process";
import { copyFileSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { resolve, join } from "node:path";
import { parseArgs } from "node:util";
import * as capture from "./capture.mjs";
import { report } from "./report.mjs";
import { catalog, materialize } from "./stories.mjs";

const { values } = parseArgs({ options: {
  platforms: { type: "string", default: process.platform === "darwin" ? "macos,web,ios,tui" : "web,tui" },
  only: { type: "string" },
  date: { type: "string", default: new Intl.DateTimeFormat("sv-SE").format(new Date()) },
  list: { type: "boolean" }, check: { type: "boolean" }, reuse: { type: "boolean" },
  name: { type: "string", default: "site" },
} });
const { fixtures, stories } = catalog();
const selected = values.only?.split(",");
const plan = stories.filter(s => !selected || selected.includes(s.id) || selected.includes(s.app));
const platforms = [...new Set(values.platforms.split(","))];
const day = values.date;
if (!/^[\w-]+$/.test(values.name) || values.name === "Xcode") throw Error("Choose a simple report name");
if (!/^\d{4}-\d{2}-\d{2}$/.test(day) || new Date(day).toISOString().slice(0, 10) !== day) throw Error("Use YYYY-MM-DD");
for (const key of selected ?? []) {
  if (!plan.some(s => s.id === key || s.app === key)) throw Error("Unknown story or template " + key);
}
for (const key of platforms) if (!Object.hasOwn(capture, key)) throw Error("Unknown platform " + key);
if (values.list) {
  for (const s of plan) console.log(s.id.padEnd(24), s.name);
  process.exit(0);
}

const root = resolve("bin/gallery");
mkdirSync(root, { recursive: true });
const work = mkdtempSync(join(root, "run-"));
const run = (...args) => execFileSync(args[0], args.slice(1), { stdio: "inherit" });
try {
  for (const key of new Set(plan.map(s => s.fixture))) materialize(work, key, fixtures.get(key), day);
  writeFileSync(join(work, "plan.json"), JSON.stringify(plan));
  run("go", "run", "-tags", "sqlite", "./gallery", work);
  console.log("Validated", plan.length, "stories.");
  if (!values.check) {
    if (!values.reuse) {
      if (platforms.includes("web")) {
        run("just", "build-web");
        run("go", "build", "-tags", "sqlite", "-o", join(root, "server"), "./cmd/rela-sail");
      }
      if (platforms.includes("tui")) run("go", "build", "-tags", "sqlite", "-o", join(root, "terminal"), "./cmd/rela-sail-tui");
      const apple = platforms.filter(p => p === "ios" || p === "macos");
      if (apple.length) run("bash", "gallery/build-apple.sh", ...apple);
    }
    const site = join(root, values.name);
    for (const key of platforms) {
      console.log("Capturing", key);
      const dir = join(work, "shots", key);
      mkdirSync(dir, { recursive: true });
      await capture[key](work, dir, plan);
    }
    const revision = execFileSync("git", ["rev-parse", "--short", "HEAD"], { encoding: "utf8" }).trim();
    const shots = join(work, "shots");
    report(shots, { day, platforms, stories: plan, revision });
    for (const key of platforms) {
      mkdirSync(join(site, key), { recursive: true });
      for (const { id } of plan) {
        for (const suffix of key === "tui" ? [".ansi", ".html"] : [".png"]) {
          const file = join(key, id + suffix);
          copyFileSync(join(shots, file), join(site, file));
        }
      }
    }
    for (const f of ["manifest.json", "index.html"]) copyFileSync(join(shots, f), join(site, f));
    console.log("Gallery:", join(site, "index.html"));
  }
} finally {
  rmSync(work, { recursive: true, force: true });
}

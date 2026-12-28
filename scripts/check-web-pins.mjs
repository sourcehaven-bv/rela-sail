// Run before npm ci. Git dependencies may run prepare during installation.
import { readFileSync, appendFileSync } from "node:fs";
import { execFileSync } from "node:child_process";
import assert from "node:assert/strict";

const root = "internal/halyardui/web/";
const read = name => JSON.parse(readFileSync(root + name, "utf8"));
const manifest = read("package.json");
const lock = read("package-lock.json").packages;
const base = process.argv[2];
const previous = base && JSON.parse(execFileSync("git",
  ["show", base + ":" + root + "package-lock.json"], { encoding: "utf8" })).packages;
const allowed = {};
for (const repo of ["halyard", "halyard-components"]) {
  const name = "@sourcehaven/" + repo;
  const source = "sourcehaven-bv/" + repo;
  const spec = manifest.dependencies[name];
  const sha = spec.split("#")[1];
  assert.match(sha, /^[a-f0-9]{40}$/, name + " requires a full commit");
  assert.equal(spec, "github:" + source + "#" + sha);
  assert.equal(lock[""].dependencies[name], spec);
  allowed[spec] = true;
  const key = "node_modules/" + name;
  const pin = lock[key];
  const prefix = "git+ssh://git@github.com/" + source + ".git#";
  assert.equal(pin.resolved, prefix + sha);
  const old = previous?.[key];
  if (!old || old.resolved === pin.resolved) continue;
  const from = old.resolved.split("#").at(-1);
  assert.match(from, /^[a-f0-9]{40}$/);
  const url = old.resolved.startsWith(prefix)
    ? "https://github.com/" + source + "/compare/" + from + "..." + sha
    : "https://github.com/" + source + "/commit/" + sha;
  console.log("Review", url);
  if (process.env.GITHUB_STEP_SUMMARY) {
    appendFileSync(process.env.GITHUB_STEP_SUMMARY, "- Review [" + name + " changes](" + url + ")\n");
  }
  if (old.integrity && old.integrity === pin.integrity) {
    // Identical output is possible for a change outside the shipped package.
    console.warn("::warning::" + name + " changed revision with unchanged integrity. Check the packed output.");
  }
}
assert.deepEqual(manifest.allowScripts, allowed, "Review changes to the install script allowlist");

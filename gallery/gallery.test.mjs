import { test } from "node:test";
import assert from "node:assert/strict";
import { mkdirSync, mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { catalog, materialize } from "./stories.mjs";
import { report } from "./report.mjs";

function temporary(t) {
  const dir = mkdtempSync(join(tmpdir(), "sail-gallery-"));
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  return dir;
}

test("every template has empty and populated stories with distinct capture paths", () => {
  const { stories, fixtures } = catalog();
  assert.equal(new Set(stories.map(s => s.id)).size, stories.length);
  for (const story of stories) {
    assert.match(story.id, /^[a-z0-9-]+$/);
    assert.equal(fixtures.get(story.fixture).app, story.app);
  }
  for (const app of ["tasks", "notes", "inventory", "contacts", "recipes"]) {
    assert.ok(stories.some(s => s.app === app && s.count === 0));
    assert.ok(stories.some(s => s.app === app && s.count > 5));
  }
});

test("only records with a configured split list start inside that list", () => {
  const { stories } = catalog();
  const reader = id => stories.find(s => s.id === id).reader;
  assert.equal(reader("tasks-summary"), "tasks");
  assert.equal(reader("contacts-name"), "contacts");
  assert.equal(reader("tasks-project"), undefined);
  assert.equal(reader("tasks-new"), undefined);
});

test("busy project crosses month boundaries and keeps its linked tasks", t => {
  const root = temporary(t);
  const key = "tasks-busy";
  materialize(root, key, catalog().fixtures.get(key), "2027-01-01");
  const task = readFileSync(join(root, key, "entities/tasks/TAS-0001.md"), "utf8");
  assert.match(task, /2026-12-22/);
  assert.match(task, /## Before the next crossing/);
  assert.equal(readdirSync(join(root, key, "relations")).length, 27);
});

test("reports reject missing captures and escape terminal data", t => {
  const dir = temporary(t);
  const story = catalog().stories[0];
  const manifest = { stories: [story], platforms: ["tui"], day: "2027-01-01", revision: "test" };
  assert.throws(() => report(dir, manifest), /ENOENT/);
  mkdirSync(join(dir, "tui"));
  const file = "tui/" + story.id + ".ansi";
  writeFileSync(join(dir, file), "\x1b[38;2;101;213;194m" + "<example>".repeat(30) + "\x1b[0m");
  report(dir, manifest);
  const html = readFileSync(join(dir, "index.html"), "utf8");
  assert.match(html, /&lt;example&gt;/);
  assert.ok(html.includes(`data-copy="${story.id}"`));
  assert.ok(html.includes(`data-copy="${story.id} / Terminal"`));
  assert.match(readFileSync(join(dir, "tui", story.id + ".html"), "utf8"), /rgb\(101,\s*213,\s*194\)/);
  assert.match(JSON.parse(readFileSync(join(dir, "manifest.json"))).shots[file], /^[a-f0-9]{64}$/);
});

test("contacts mix real image attachments with initials", t => {
  const root = temporary(t);
  const key = "contacts-sample";
  materialize(root, key, catalog().fixtures.get(key), "2027-01-01");
  const dir = join(root, key);
  assert.equal(readdirSync(join(dir, "attachments")).length, 3);
  assert.doesNotMatch(readFileSync(join(dir, "entities/contacts/CON-0002.md"), "utf8"), /photo:/);
  for (const id of readdirSync(join(dir, "attachments"))) {
    const path = "attachments/" + id + "/photo/portrait.png";
    assert.ok(readFileSync(join(dir, "entities/contacts", id + ".md"), "utf8").includes(path));
    assert.equal(readFileSync(join(dir, path)).subarray(1, 4).toString(), "PNG");
  }
});

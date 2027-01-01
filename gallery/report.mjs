import { readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { createHash } from "node:crypto";

const escape = text => String(text).replaceAll("&", "&amp;").replaceAll("<", "&lt;").replaceAll(">", "&gt;").replaceAll('"', "&quot;");
const names = { macos: "macOS", web: "Web", ios: "iPhone", tui: "Terminal" };

export function report(dir, manifest) {
  const { stories, platforms, day, revision } = manifest;
  const shots = {};
  const cards = stories.map(s => {
    const cells = platforms.map(platform => {
      const terminal = platform === "tui";
      const file = platform + "/" + s.id + (terminal ? ".txt" : ".png");
      const data = readFileSync(join(dir, file));
      if (terminal ? data.length < 200 : data.length < 24 || data.toString("hex", 0, 8) !== "89504e470d0a1a0a") throw Error("Invalid capture " + file);
      shots[file] = createHash("sha256").update(data).digest("hex");
      const preview = terminal ? '<pre tabindex="0">' + escape(data.toString()) + '</pre>'
        : '<img loading="lazy" width="' + data.readUInt32BE(16) + '" height="' + data.readUInt32BE(20) + '" src="' + file + '" alt="' + escape(s.name) + ' on ' + names[platform] + '">';
      return `<figure class="${platform}"><figcaption>${names[platform]} <a href="${file}" target="_blank" rel="noopener">Full size ↗</a></figcaption>
        ${terminal ? preview : '<a href="' + file + '" target="_blank" rel="noopener">' + preview + '</a>'}</figure>`;
    }).join("");
    return `<section id="${s.id}" data-app="${s.app}" data-density="${s.density}">
      <div class="meta">${s.app} · ${s.density} · ${s.count} ${s.count === 1 ? "record" : "records"}</div>
      <h2><a href="#${s.id}">${escape(s.name)}</a></h2><code>${escape(s.route)}</code>
      <div class="captures">${cells}</div></section>`;
  }).join("\n");
  const options = key => [...new Set(stories.map(s => s[key]))].map(x => `<option value="${x}">${x}</option>`).join("");
  const toggles = platforms.map(key => `<label><input type="checkbox" checked value="${key}"> ${names[key]}</label>`).join("");
  const template = readFileSync(new URL("site.html", import.meta.url), "utf8");
  const values = { cards, toggles, apps: options("app"), sizes: options("density"), day, revision: escape(revision) };
  writeFileSync(join(dir, "index.html"), template.replace(/@@(\w+)@@/g, (_, key) => values[key]));
  writeFileSync(join(dir, "manifest.json"), JSON.stringify({ ...manifest, shots }, null, 2));
}

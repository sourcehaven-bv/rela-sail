import { AnsiUp } from "ansi_up";
import { readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { createHash } from "node:crypto";

const escape = text => String(text).replaceAll("&", "&amp;").replaceAll("<", "&lt;").replaceAll(">", "&gt;").replaceAll('"', "&quot;");
const names = { macos: "macOS", web: "Web", ios: "iPhone", tui: "Terminal" };

function copyButton(id, platform) {
  const ref = platform ? id + " / " + names[platform] : id;
  return `<button type="button" data-copy="${escape(ref)}" aria-label="Copy ${escape(ref)}" title="Copy ${escape(ref)}">
    ${platform ? "" : escape(id)}<svg width="15" height="15" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" aria-hidden="true">
      <rect x="5.5" y="5.5" width="9" height="9" rx="2"/><path d="M10.5 4V3a1.5 1.5 0 0 0-1.5-1.5H3A1.5 1.5 0 0 0 1.5 3v6A1.5 1.5 0 0 0 3 10.5h1"/>
    </svg></button>`;
}

function terminalPreview(data) {
  const renderer = new AnsiUp();
  // Use a legible bright black for secondary labels on the dark surface.
  renderer.ansi_colors[1][0].rgb = [147, 166, 185];
  return '<pre tabindex="0">' + renderer.ansi_to_html(data.toString()) + '</pre>';
}

export function report(dir, manifest) {
  const { stories, platforms, day, revision } = manifest;
  const shots = {};
  const cards = stories.map(s => {
    const cells = platforms.map(platform => {
      const terminal = platform === "tui";
      const file = platform + "/" + s.id + (terminal ? ".ansi" : ".png");
      const data = readFileSync(join(dir, file));
      if (terminal ? data.length < 200 : data.length < 24 || data.toString("hex", 0, 8) !== "89504e470d0a1a0a") throw Error("Invalid capture " + file);
      shots[file] = createHash("sha256").update(data).digest("hex");
      const preview = terminal ? terminalPreview(data)
        : '<img loading="lazy" width="' + data.readUInt32BE(16) + '" height="' + data.readUInt32BE(20) + '" src="' + file + '" alt="' + escape(s.name) + ' on ' + names[platform] + '">';
      const full = terminal ? file.replace(/\.ansi$/, ".html") : file;
      if (terminal) {
        writeFileSync(join(dir, full), `<!doctype html><meta charset="utf-8"><title>${escape(s.name)}</title>
          <style>body{background:#122435;color:#eef6fa}pre{padding:16px;font:14px/1.3 ui-monospace,monospace}</style>${preview}`);
      }
      return `<figure class="${platform}"><figcaption><span>${names[platform]} ${copyButton(s.id, platform)}</span> <a href="${full}" target="_blank" rel="noopener">Full size ↗</a></figcaption>
        ${terminal ? preview : '<a href="' + file + '" target="_blank" rel="noopener">' + preview + '</a>'}</figure>`;
    }).join("");
    return `<section id="${s.id}" data-app="${s.app}" data-density="${s.density}">
      <div class="meta">${s.app} · ${s.density} · ${s.count} ${s.count === 1 ? "record" : "records"}</div>
      <h2><a href="#${s.id}">${escape(s.name)}</a>${copyButton(s.id)}</h2><code>${escape(s.route)}</code>
      <div class="captures">${cells}</div></section>`;
  }).join("\n");
  const options = key => [...new Set(stories.map(s => s[key]))].map(x => `<option value="${x}">${x}</option>`).join("");
  const toggles = platforms.map(key => `<label><input type="checkbox" checked value="${key}"> ${names[key]}</label>`).join("");
  const template = readFileSync(new URL("site.html", import.meta.url), "utf8");
  const values = { cards, toggles, apps: options("app"), sizes: options("density"), day, revision: escape(revision) };
  writeFileSync(join(dir, "index.html"), template.replace(/@@(\w+)@@/g, (_, key) => values[key]));
  writeFileSync(join(dir, "manifest.json"), JSON.stringify({ ...manifest, shots }, null, 2));
}

import { html, render } from "lit";
import { ref } from "lit/directives/ref.js";
import type { Page } from "@sourcehaven/halyard";
import type { Renderers, View } from "@sourcehaven/halyard/lit";
import { T, icon, checkLens, CHECK_OK, claimedActions, decodeTableV1 } from "@sourcehaven/halyard-components";

type Presentation = {
  id: string;
  layout?: string;
  heading?: string;
  subtitle?: string;
  badges?: string[];
  trailing?: string;
  preview?: string;
  thumbnail?: string;
  leading?: string;
  symbol?: string;
  density?: string;
};

// Only bare row gestures open the detail. Keep native controls, links,
// selection, text editing and modified clicks in the table renderer.
export function followRow(event: MouseEvent | KeyboardEvent) {
  const target = event.target;
  if (!(target instanceof Element) || event.defaultPrevented || event.altKey || event.shiftKey || event.ctrlKey || event.metaKey) return;
  if (!target.closest('.sail-collection:is([data-layout="split"], [data-layout="comparison"])')) return;
  const row = target.closest<HTMLElement>("tr[data-hy-block]");
  if (!row || target.closest("a, button, input, select, textarea, hyc-cell-edit, [contenteditable]")) return;
  let next = row;
  if (event instanceof KeyboardEvent) {
    if (target !== row || event.isComposing || !["ArrowDown", "ArrowUp", "Enter"].includes(event.key)) return;
    if (event.key !== "Enter") {
      const rows = Array.from(row.closest("table")?.querySelectorAll<HTMLElement>("tr[data-hy-block]") ?? []);
      const sibling = rows[rows.indexOf(row) + (event.key === "ArrowDown" ? 1 : -1)];
      if (!sibling) return;
      next = sibling;
    }
  } else if (event.button !== 0 || window.getSelection()?.type === "Range") return;
  const link = next.querySelector<HTMLAnchorElement>("a.hy-title-link");
  if (!link) return;
  event.preventDefault();
  next.focus();
  link.click();
}

const modes = ["table", "split", "comparison"];

// Keep Halyard's selection, sort, filter, drag, inline editing and region
// navigation. The list is the same table with the configured cells reflowed.
export function collectionLayouts(r: Renderers) {
  const table = r.viewOf("lens", T.table);
  if (!table) return;
  r.lens(T.table, decodeTableV1, (it) => {
    const content = table(it) as View;
    const style = it.page.props?.presentation as Presentation | undefined;
    if (!style || typeof style.id !== "string") return content;
    const key = "sail:list:" + it.page.path.split("?")[0];
    let choice = "";
    try { choice = localStorage.getItem(key) ?? ""; } catch { /* private browsing */ }
    if (!modes.includes(choice)) choice = "";
    const mode = choice || style.layout || "automatic";
    const change = (event: Event) => {
      const picker = event.currentTarget as HTMLSelectElement;
      const container = picker.closest<HTMLElement>(".sail-collection");
      if (container) container.dataset.layout = picker.value || style.layout || "automatic";
      try {
        if (picker.value) localStorage.setItem(key, picker.value);
        else localStorage.removeItem(key);
      } catch { /* Keep the local choice until this view is replaced. */ }
    };
    let observer: MutationObserver | undefined;
    return html`<div class="sail-collection" @click=${followRow} @keydown=${followRow} data-layout=${mode} data-density=${style.density || "auto"} ${ref((node) => {
      observer?.disconnect();
      if (!node) return;
      const refresh = () => decorateRows(node, it.page, style);
      observer = new MutationObserver(refresh);
      observer.observe(node, { childList: true, subtree: true, attributes: true, attributeFilter: ["data-hy-block", "data-field"] });
      refresh();
    })}>
      <label class="sail-layout">Layout
        <select @change=${change}>
          <option value="" .selected=${!choice}>App default</option>
          <option value="table" .selected=${choice === "table"}>Table</option>
          <option value="split" .selected=${choice === "split"}>List &amp; Detail</option>
          <option value="comparison" .selected=${choice === "comparison"}>Table &amp; Detail</option>
        </select>
      </label>
      ${content}
    </div>`;
  }, { check: (page) => checkLens(page) === CHECK_OK, claims: (page) => claimedActions(T.table, page) });
}

export function decorateRows(node: Element, page: Page, style: Presentation) {
  const toolbar = node.querySelector(".hyc-toolbar");
  if (toolbar) {
    const extra = toolbar.querySelectorAll<HTMLInputElement>(".hyc-search ~ .hyc-search input");
    const existing = toolbar.querySelector<HTMLButtonElement>(".sail-fields");
    if (!extra.length) existing?.remove();
    else if (!existing) {
      const toggle = document.createElement("button");
      toggle.type = "button";
      toggle.className = "sail-fields";
      toggle.textContent = "Filter";
      toggle.setAttribute("aria-expanded", String([...extra].some(input => input.value)));
      toggle.onclick = () => {
        const show = toggle.getAttribute("aria-expanded") !== "true";
        toggle.setAttribute("aria-expanded", String(show));
        if (show) toolbar.querySelector<HTMLInputElement>(".hyc-search ~ .hyc-search input")?.focus();
      };
      toolbar.querySelector(".hyc-search")?.after(toggle);
    }
  }
  const blocks = new Map(page.blocks.map(b => [b.id, b]));
  for (const row of node.querySelectorAll<HTMLElement>(".hy-table tbody tr[data-hy-block]")) {
    const block = blocks.get(row.dataset.hyBlock ?? "");
    if (!block) continue;
    const title = row.querySelector<HTMLElement>(".hy-col-title");
    if (title) {
      const text = block.props?.text;
      title.dataset.excerpt = style.preview === "body" && typeof text === "string" ? text : "";
      title.dataset.initials = (style.leading === "image" || (!style.leading && style.thumbnail && style.thumbnail !== "none")) && !title.querySelector("img.hy-thumb") ? (block.label ?? "").split(/\s+/).slice(0, 2).map(s => s[0]).join("").toUpperCase() : "";
      const symbol = style.leading === "icon" ? style.symbol : "";
      let mark = title.querySelector<HTMLElement>(".sail-row-icon");
      if (!symbol) {
        mark?.remove();
      } else if (mark?.dataset.name !== symbol) {
        mark ??= document.createElement("span");
        mark.className = "sail-row-icon";
        mark.dataset.name = symbol;
        render(icon(symbol, 18), mark);
        title.prepend(mark);
      }
    }
    let simple = !title?.dataset.excerpt;
    for (const cell of row.querySelectorAll<HTMLElement>("td[data-field]")) {
      const key = cell.dataset.field;
      if (!key) continue;
      cell.dataset.role = key === style.heading ? "heading" : key === style.trailing ? "trailing" :
        key === style.subtitle ? "subtitle" : key === style.preview ? "preview" :
        Array.isArray(style.badges) && style.badges.includes(key) ? "badge" : "other";
      if (["badge", "subtitle", "preview"].includes(cell.dataset.role) && cell.textContent?.trim()) simple = false;
    }
    row.dataset.simple = String(simple);
  }
}

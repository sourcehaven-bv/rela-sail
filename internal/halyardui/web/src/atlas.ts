import { html, nothing } from "lit";
import type { Page } from "@sourcehaven/halyard";
import type { Host, Renderers } from "@sourcehaven/halyard/lit";
import { T, downloadMenu, expandOnly, panelActions, type PanelShortcut } from "@sourcehaven/halyard-components";

export function panelTools(registry: Renderers, atlas: boolean) {
  const flyout = registry.regionOptions(T.flyout);
  if (flyout) {
    const overlay = { ...flyout, adjacent: true, tools: atlas ? toolbar : expandOnly };
    registry.region(T.flyout, overlay);
  }
  if (!atlas) {
    const inspector = registry.regionOptions(T.inspector);
    if (inspector) registry.region(T.inspector, { ...inspector, adjacent: true });
    return;
  }
  const options = registry.regionOptions(T.inspector);
  if (!options) return;
  const inspector = { ...options, adjacent: true, tools: toolbar };
  registry.region(T.inspector, inspector);
  Object.assign(registry, { coloredChoiceMenu: true, pageMenuItems: itemMenu, foldEmptyInputs: (page: Page) => page.lens === T.item && page.subject === "entity" });
}

// The download actions of the export blocks, as one menu. The markup
// remains the fallback for clients without a page menu.
export function exportMenu(page: Page, host: Host) {
  const section = page.markup?.find(m => m.id === "tab:export");
  if (!section || page.subject !== "entity") return nothing;
  const items = page.blocks.filter(b => b.id.startsWith("export:")).flatMap(b =>
    host.blockActions(b.id).filter(a => a.kind === T.download).map(action => {
      const format = b.id.slice("export:".length);
      return { action, subject: b.id, label: format === "docx" ? "Word (.docx)" : format.toUpperCase() };
    }));
  return downloadMenu(host, section.label ?? "", items);
}

function uploadsFor(page: Page, host: Host) {
  return page.blocks.filter(b => b.id.startsWith("files:")).flatMap(b =>
    host.blockActions(b.id).filter(a => a.id.startsWith("attach:")).map(action => ({ action, subject: b.id })));
}

function itemMenu(page: Page, host: Host) {
  const links = exportMenu(page, host);
  const uploads = uploadsFor(page, host);
  if (uploads.length !== 1) return links;
  const { action, subject } = uploads[0]!;
  return html`<button type="button" class="hy-menu-item hy-add-file" @click=${() => host.perform(action, subject)}>${action.label}</button>${links}`;
}

export function toolbar(page: Page, host: Host) {
  const uploads = uploadsFor(page, host);
  const upload = uploads.length === 1 ? uploads[0] : undefined;
  const post = host.markupActions("tab:comments").find(a => a.id === "c:post" && a.kind === "open");
  const shortcuts: PanelShortcut[] = [];
  if (post) shortcuts.push({ icon: "message-square", action: post, subject: "tab:comments" });
  if (upload) shortcuts.push({ icon: "paperclip", ...upload });
  return panelActions(host, shortcuts, exportMenu(page, host));
}

// Halyard owns each autosave form's expanded state. Let one divider drive
// the peer buttons within the same item, including after a live refresh.
export function groupEmptyFields(root: HTMLElement) {
  let syncing = false;
  const toggle = 'form[data-hy-form^="form:props:"] > button.hy-show-empty';
  root.addEventListener("click", event => {
    if (syncing || !(event.target instanceof Element)) return;
    const button = event.target.closest<HTMLButtonElement>(toggle);
    const item = button?.closest(".hy-item");
    if (!item || !button) return;
    syncing = true;
    try {
      for (const other of item.querySelectorAll<HTMLButtonElement>(toggle)) {
        if (other !== button && other.closest(".hy-item") === item &&
            other.getAttribute("aria-expanded") === button.getAttribute("aria-expanded")) other.click();
      }
    } finally {
      syncing = false;
    }
  }, true);
}

import { nothing } from "lit";
import type { Page } from "@sourcehaven/halyard";
import type { Host, Renderers } from "@sourcehaven/halyard/lit";
import { T, downloadMenu, expandOnly, panelActions, type PanelShortcut } from "@sourcehaven/halyard-components";

export function panelTools(registry: Renderers, atlas: boolean) {
  const flyout = registry.regionOptions(T.flyout);
  if (flyout) {
    const overlay = { ...flyout, tools: atlas ? toolbar : expandOnly };
    registry.region(T.flyout, overlay);
  }
  if (!atlas) return;
  const options = registry.regionOptions(T.inspector);
  if (!options) return;
  const inspector = { ...options, adjacent: true, tools: toolbar };
  registry.region(T.inspector, inspector);
  Object.assign(registry, { pageMenuItems: exportMenu, foldEmptyInputs: (page: Page) => page.lens === T.item && page.subject === "entity" });
}

// One entry per export block with a download@1 action. The section stays
// the fallback for clients without a page menu.
export function exportMenu(page: Page, host: Host) {
  const section = page.markup?.find(m => m.id === "tab:export");
  if (!section || page.subject !== "entity") return nothing;
  const items = page.blocks.filter(b => b.id.startsWith("export:")).flatMap(b => {
    const format = b.id.slice("export:".length);
    const label = format === "docx" ? "Word (.docx)" : format.toUpperCase();
    return host.blockActions(b.id).filter(a => a.kind === T.download).map(action => ({ action, subject: b.id, label }));
  });
  return downloadMenu(host, section.label ?? "", items);
}

export function toolbar(page: Page, host: Host) {
  // Only offer a shortcut if the destination file property is unambiguous.
  const uploads = page.blocks.filter(b => b.id.startsWith("files:")).flatMap(b =>
    host.blockActions(b.id).filter(a => a.id.startsWith("attach:")).map(action => ({ action, subject: b.id })));
  const upload = uploads.length === 1 ? uploads[0] : undefined;
  const post = host.markupActions("tab:comments").find(a => a.id === "c:post" && a.kind === "open");
  const shortcuts: PanelShortcut[] = [];
  if (post) shortcuts.push({ icon: "message-square", action: post, subject: "tab:comments" });
  if (upload) shortcuts.push({ icon: "paperclip", ...upload });
  return panelActions(host, shortcuts, exportMenu(page, host));
}

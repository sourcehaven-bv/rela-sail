import { html, nothing } from "lit";
import { validPath, type Page } from "@sourcehaven/halyard";
import type { Host, Renderers } from "@sourcehaven/halyard/lit";
import { T, actionButton, icon, markdown, viewOf } from "@sourcehaven/halyard-components";

export function panelTools(registry: Renderers, atlas: boolean) {
  registry.markContent = commentContent;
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

// Keep the server's download links and file transport. The markup remains
// the fallback for clients without a page menu.
export function exportMenu(page: Page, host: Host) {
  const section = page.markup?.find(m => m.id === "tab:export");
  if (!section || page.subject !== "entity") return nothing;
  const files = host.files();
  const links = page.links?.filter(l => l.kind === T.download && l.from === page.subject && l.to.startsWith("export:"));
  if (!files || !links?.length || links.some(l => typeof l.props?.path !== "string" || !validPath(l.props.path))) return nothing;
  const error = document.documentElement.lang === "nl" ? "Download mislukt" : "Download failed";
  return html`<div class="hy-menu-section sail-exports" role="group" aria-label=${section.label}>
    <div class="hy-menu-heading">${section.label}</div>
    ${links.map(link => {
      const format = link.to.slice("export:".length);
      const label = format === "docx" ? "Word (.docx)" : format.toUpperCase();
      return html`<button type="button" class="hy-menu-item" role="menuitem" data-link=${link.id}
        @click=${async (e: Event) => {
          const button = e.currentTarget as HTMLButtonElement;
          const alert = button.nextElementSibling as HTMLElement;
          alert.hidden = true;
          button.disabled = true;
          try {
            await files.download(String(link.props!.path), String(link.props!.name ?? ""));
            button.closest("details")?.removeAttribute("open");
          } catch {
            alert.hidden = false;
          } finally {
            button.disabled = false;
          }
        }}>${icon("download", 14)}${label}</button>
        <span class="hy-field-problem" role="alert" hidden>${error}</span>`;
    })}
  </div>`;
}

function closeMenu(e: Event) {
  if ((e.target as Element).closest(".sail-exports")) return;
  if ((e.target as Element).closest("button, a")) (e.currentTarget as HTMLElement).closest("details")?.removeAttribute("open");
}

function expandButton(host: Host, expand: { label: string; to?: string }) {
  const path = expand.to;
  if (!path) return nothing;
  // A normal region action keeps same-path query changes inside the panel.
  return html`<button type="button" class="hy-icon-button" title=${expand.label} aria-label=${expand.label}
      @click=${() => host.open(path)}>${icon("maximize-2", 16)}</button>`;
}

function expandOnly(_page: Page, host: Host) {
  const expand = host.pageActions().find(a => a.id === "open-page");
  return expand ? expandButton(host, expand) : nothing;
}

export function toolbar(page: Page, host: Host) {
  const actions = host.pageActions();
  const expand = actions.find(a => a.id === "open-page");
  if (!expand?.to) return nothing;
  const other = actions.filter(a => a !== expand);
  // Only offer a shortcut if the destination file property is unambiguous.
  const uploads = page.blocks.filter(b => b.id.startsWith("files:")).flatMap(b =>
    host.blockActions(b.id).filter(a => a.id.startsWith("attach:")).map(action => ({ action, subject: b.id })));
  const upload = uploads.length === 1 ? uploads[0] : undefined;
  const post = host.markupActions("tab:comments").find(a => a.id === "c:post" && a.kind === "open");
  const view = viewOf(host);
  const draw = (a: typeof other[number]) => actionButton(view, a, {}, true);
  const menu = (host as Host & { menuItems?: (actions: typeof other, drawItem: typeof draw, extra: ReturnType<typeof exportMenu>) => unknown }).menuItems;
  const exports = exportMenu(page, host);
  const label = document.documentElement.lang === "nl" ? "Acties" : "Actions";
  return html`<div class="hy-region-actions">
    ${post ? html`<button type="button" class="hy-icon-button" title=${post.label}
      aria-label=${post.label} @click=${() => host.perform(post, "tab:comments")}>${icon("message-square", 16)}</button>` : nothing}
    ${upload ? html`<button type="button" class="hy-icon-button" title=${upload.action.label}
      aria-label=${upload.action.label} @click=${() => host.perform(upload.action, upload.subject)}>${icon("paperclip", 16)}</button>` : nothing}
    ${other.length || exports !== nothing ? html`<details class="hy-menu">
      <summary class="hy-icon-button" aria-label=${label} title=${label}>${icon("ellipsis", 18)}</summary>
      <div class="hy-menu-list" @click=${{ handleEvent: closeMenu, capture: true }}>
        ${menu ? menu(other, draw, exports) : [other.map(draw), exports]}
      </div>
    </details>` : nothing}
    ${expandButton(host, expand)}
  </div>`;
}

// Sail pairs each cm: passage mark with a c: message on the same page.
// Only use the message delivered for this viewer, even for overlapping marks.
export function commentContent(page: Page, id: string, host: Host) {
  if (!id.startsWith("cm:")) return nothing;
  const message = page.blocks.find(b => b.type === T.message && b.id === "c:" + id.slice(3));
  const { markdown: source, text } = message?.props ?? {};
  if (typeof source === "string" && source) {
    return html`<div class="sail-mark-comment">${markdown(viewOf(host), source)}</div>`;
  }
  return typeof text === "string" && text ? html`<p class="sail-mark-comment">${text}</p>` : nothing;
}

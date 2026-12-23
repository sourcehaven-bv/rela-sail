import { html, nothing } from "lit";

interface Preview {
  repository?: string;
  pr?: number;
  commit?: string;
  instructions?: string;
}

export async function desktopPreview(loc: Location): Promise<Preview | null> {
  if (loc.protocol !== "wails:" && loc.hostname !== "wails.localhost") return null;
  const response = await fetch("/_sail/preview");
  if (!response.ok) throw new Error("Cannot read preview metadata");
  return response.json();
}

async function reset(event: Event) {
  const button = event.currentTarget as HTMLButtonElement;
  button.disabled = true;
  try {
    const response = await fetch("/_sail/reset", { method: "POST" });
    if (response.status === 200) location.reload();
    else if (!response.ok) window.alert(await response.text());
  } finally {
    button.disabled = false;
  }
}

export function previewFooter(preview: Preview | null) {
  if (!preview) return nothing;
  return html`<section class="sail-preview">
    <strong>Preview ${preview.pr ? "#" + preview.pr : ""}</strong>
    <div>${preview.repository}</div>
    ${preview.instructions ? html`<p>${preview.instructions}</p>` : nothing}
    <p>Changes last until you close this window.</p>
    <button type="button" @click=${reset}>Reset preview</button>
  </section>`;
}

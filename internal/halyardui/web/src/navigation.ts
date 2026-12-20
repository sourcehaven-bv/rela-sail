import type { Page, SearchResult } from "@sourcehaven/halyard";

type Visit = Pick<Page, "title" | "path">;
const list = /^\/(?:s\/[^/]+\/)?(?:list|board|screen|dashboard)\//;
const entity = /^\/(?:s\/[^/]+\/)?entity\/[^/]+\/[^/?]+$/;
const preference = /^(q|sort|group|group_by|filter_.+)$/;

function controls(query: URLSearchParams) {
  return new URLSearchParams([...query].filter(([key]) => preference.test(key)));
}

// A fragment is client-only. Wails reserves its fragment for routing.
function destinations(hash: string) {
  if (!hash.startsWith("#sail=")) return [];
  return new URLSearchParams(hash.slice(1)).getAll("sail")
    .filter(p => p.startsWith("/") && !p.startsWith("//") && p.length <= 2048).slice(0, 4);
}

export function navigationTools() {
  const recent: SearchResult[] = [];
  let previous = "";
  let pending = destinations(location.hash);
  let emitted = location.hash;
  const web = /^https?:$/.test(location.protocol);

  function remember({ title, path }: Visit) {
    const [base = "", query] = path.split("?");
    if (list.test(base)) {
      const params = new URLSearchParams(query);
      if (params.has("world")) return;
      const key = "sail:view:" + base;
      const value = controls(params).toString();
      try {
        if (value) localStorage.setItem(key, value);
        else localStorage.removeItem(key);
      } catch { /* Storage is optional. */ }
    }
    // Titles stay in this app instance. Do not retain forms, searches or drafts.
    if (!title || !entity.test(base) || new URLSearchParams(query).has("world")) return;
    const i = recent.findIndex(item => item.path === base);
    if (i >= 0) recent.splice(i, 1);
    recent.unshift({ path: base, label: title, detail: "Recent" });
    if (recent.length > 8) recent.pop();
  }

  return {
    recent: () => recent,
    // Apply preferences only on a fresh menu choice. Shared URLs and Back win.
    menu(path: string) {
      if (!list.test(path) || path.includes("?")) return path;
      try {
        const query = controls(new URLSearchParams(localStorage.getItem("sail:view:" + path) ?? ""));
        if (query.size) return path + "?" + query;
      } catch { /* Private mode. */ }
      return path;
    },
    restore(_page: Visit, panels: Visit[]) {
      if (!web) return null;
      if (location.hash !== emitted) {
        emitted = location.hash;
        pending = destinations(emitted);
      }
      return pending.find(path => !panels.some(panel => panel.path === path)) ?? null;
    },
    visit(page: Visit, panels: Visit[]) {
      pending = [];
      const signature = JSON.stringify([page, ...panels].map(p => [p.path, p.title]));
      if (signature !== previous) {
        previous = signature;
        remember(page);
        panels.forEach(remember);
      }
      if (!web || (location.hash && !location.hash.startsWith("#sail="))) return;
      const params = new URLSearchParams();
      for (const { path } of panels) {
        if (new URLSearchParams(path.split("?")[1]).has("panel")) params.append("sail", path);
      }
      const hash = params.size ? "#" + params : "";
      if (location.hash === hash) return;
      history.replaceState(history.state, "", location.pathname + location.search + hash);
      emitted = hash;
    },
  };
}

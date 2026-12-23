import type { Page, SearchResult } from "@sourcehaven/halyard";

type Visit = Pick<Page, "title" | "path">;
const list = /^\/(?:s\/[^/]+\/)?(?:list|board|screen|dashboard)\//;
const entity = /^\/(?:s\/[^/]+\/)?entity\/[^/]+\/[^/?]+$/;
const preference = /^(sort|group|group_by)$/;
const transient = /^(q|filter_.+)$/;

function controls(query: URLSearchParams, allowed = preference) {
  return new URLSearchParams([...query].filter(([key]) => allowed.test(key)));
}

// A fragment is client-only. Wails reserves its fragment for routing.
function destinations(hash: string) {
  if (!hash.startsWith("#sail=")) return [];
  return new URLSearchParams(hash.slice(1)).getAll("sail")
    .filter(local).slice(0, 4);
}

// Only same-origin paths. "//" and "/\" are protocol-relative in browsers.
function local(path: string) {
  return /^\/(?![\/\\])/.test(path) && path.length <= 2048
    && !/[\u0000-\u001f\u007f-\u009f\u2028\u2029]/.test(path);
}

export function navigationTools() {
  const recent: SearchResult[] = [];
  // A browser profile or desktop origin can be shared across users and projects.
  const filters = new Map<string, string>();
  let previous = "";
  let pending = destinations(location.hash);
  let emitted = location.hash;
  const web = /^https?:$/.test(location.protocol);

  function remember({ title, path }: Visit) {
    const [base = "", query] = path.split("?");
    if (list.test(base)) {
      const params = new URLSearchParams(query);
      if (params.has("world")) return;
      const current = controls(params, transient).toString();
      if (current) filters.set(base, current);
      else filters.delete(base);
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
      const query = new URLSearchParams(filters.get(path));
      try {
        const key = "sail:view:" + path;
        const saved = localStorage.getItem(key);
        if (saved) {
          const layout = controls(new URLSearchParams(saved));
          for (const [name, value] of layout) query.append(name, value);
          // Drop search terms from older builds without replaying them.
          if (layout.toString() !== saved) {
            if (layout.size) localStorage.setItem(key, layout.toString());
            else localStorage.removeItem(key);
          }
        }
      } catch { /* Private mode. */ }
      return query.size ? path + "?" + query : path;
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

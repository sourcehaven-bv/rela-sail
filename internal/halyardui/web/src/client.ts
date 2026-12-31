import { collectionLayouts } from "./collection";
import { panelTools } from "./atlas";
import { HalyardClient } from "@sourcehaven/halyard";
import { Renderers } from "@sourcehaven/halyard/lit";
import { clientCaps, registerComponents, registerMarkdownEditor } from "@sourcehaven/halyard-components";

/** The path of rela's Halyard HTTP binding (halyardui.Prefix). */
export const API_PATH = "/api/halyard";

/**
 * Wraps fetch so every call carries the page's origin. rela answers 403 to an
 * /api/ request without Origin or Referer. The wrapper sets Origin, which a
 * runtime outside the browser sends as is. A browser drops it as a forbidden
 * header and omits Origin on a same-origin GET such as the page or the
 * stream, so the wrapper also pins the referrer policy to same-origin: the
 * Referer then always names this origin, whatever policy the document has.
 * rela authenticates with its session cookie, so the wrapper sends
 * same-origin credentials.
 */
export function originFetch(origin: string, inner: typeof fetch): typeof fetch {
  return (input, init) => {
    const headers = new Headers(init?.headers);
    headers.set("Origin", origin);
    return inner(input, { ...init, headers, credentials: "same-origin", referrerPolicy: "same-origin" });
  };
}

/** What `<halyard-app>` needs for rela: its binding on this origin, the fetch, the renderers and the image resolver. */
export interface AppWiring {
  /** The base URL of rela's binding. */
  base: string;
  /** The fetch for every request: same-origin cookies and the page's origin. */
  fetch: typeof fetch;
  /** The halyard-components renderers. The client sends their caps. */
  renderers: Renderers;
  /** Resolves a server path of a Markdown image under the binding. */
  asset: (path: string) => string;
}

/** Builds the wiring of the app. */
export function wire(loc: Pick<Location, "href" | "origin">, inner: typeof fetch): AppWiring {
  const binding = new URL(API_PATH, loc.href);
  if (binding.protocol === "wails:" && binding.host === "localhost") {
    // Halyard accepts HTTP(S) base URLs. Use a reserved origin for URL
    // construction and send only requests for this binding to the webview.
    const base = "https://sail.invalid" + API_PATH;
    return {
      base,
      renderers: renderers(),
      asset: (path) => binding.href + path,
      fetch: async (input, init) => {
        const url = new URL(input instanceof Request ? input.url : String(input));
        if (!url.href.startsWith(base + "/")) throw new Error("Unexpected desktop URL");
        return inner(new URL(url.pathname + url.search, binding).href, init);
      },
    };
  }
  const base = binding.href;
  return {
    base,
    fetch: originFetch(loc.origin, inner),
    renderers: renderers(),
    asset: (path) => base + path,
  };
}

/** Builds a client on rela's binding with the caps of the web client, for scripts and tests. */
export function createClient(loc: Pick<Location, "href" | "origin">, inner: typeof fetch): HalyardClient {
  const w = wire(loc, inner);
  return new HalyardClient({ base: w.base, caps: clientCaps(w.renderers), fetch: w.fetch });
}

/** The halyard-components renderers plus the Markdown editor for `longtext` inputs with `format: markdown`. */
function renderers(): Renderers {
  const r = registerComponents(new Renderers());
  collectionLayouts(r);
  panelTools(r, import.meta.env.VITE_SAIL_THEME === "atlas");
  registerMarkdownEditor(r);
  return r;
}

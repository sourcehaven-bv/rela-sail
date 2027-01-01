import { linkedActions } from "./linked-actions";
import { groupEmptyFields } from "./atlas";
import { navigationTools } from "./navigation";
import type {} from "@sourcehaven/halyard/lit/app";
import "@sourcehaven/halyard-components/style.css";
import "./sail.css";
import "./atlas.css";
import { html } from "lit";
import { wire } from "./client";
import { desktopPreview, previewFooter } from "./preview";
import { inspectorEnabled } from "./inspector";

// The Halyard web client with the halyard-components renderers, on rela's
// binding. Page paths are URL paths; rela's server serves this shell for
// every path outside /api/.
//
// Every property is set once, before the element is defined: Lit applies
// values set before the upgrade, so the client starts once with all of them
// instead of restarting on each assignment. Nothing sets them again.
if (import.meta.env.VITE_SAIL_THEME === "atlas") document.documentElement.classList.add("hy-atlas", "hy-harbor");
const inspect = inspectorEnabled();
const w = wire(location, globalThis.fetch.bind(globalThis));
const app = document.querySelector("halyard-app")!;
linkedActions(app);
if (import.meta.env.VITE_SAIL_THEME === "atlas") groupEmptyFields(app);
app.navigationTools = navigationTools();
app.setAttribute("data-table-preferences", "");
app.renderers = w.renderers;
app.fetch = w.fetch;
app.asset = w.asset;
const preview = await desktopPreview(location);
app.footer = () => html`${previewFooter(preview)}<hyc-theme-switch></hyc-theme-switch>`;
// A Wails custom scheme has no HTTP origin for path-based history.
if (location.protocol === "wails:") app.routing = "hash";
app.server = w.base;
await import("@sourcehaven/halyard/lit/app");

if (import.meta.env.DEV || inspect) {
  void import("@sourcehaven/halyard/lit/inspect-edit");
}

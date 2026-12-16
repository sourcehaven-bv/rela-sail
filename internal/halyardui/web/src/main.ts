import type {} from "@sourcehaven/halyard/lit/app";
import "@sourcehaven/halyard-components/style.css";
import "./sail.css";
import { html } from "lit";
import { wire } from "./client";

// The Halyard web client with the halyard-components renderers, on rela's
// binding. Page paths are URL paths; rela's server serves this shell for
// every path outside /api/.
//
// Every property is set once, before the element is defined: Lit applies
// values set before the upgrade, so the client starts once with all of them
// instead of restarting on each assignment. Nothing sets them again.
const w = wire(location, globalThis.fetch.bind(globalThis));
const app = document.querySelector("halyard-app")!;
app.renderers = w.renderers;
app.fetch = w.fetch;
app.asset = w.asset;
app.footer = () => html`<hyc-theme-switch></hyc-theme-switch>`;
app.server = w.base;
await import("@sourcehaven/halyard/lit/app");

// The inspection toolbar with its edit mode: always in development, and in a production build
// once the URL has `?inspect` (kept for the tab; `?inspect=0` turns it off).
const inspectParam = new URLSearchParams(location.search).get("inspect");
if (inspectParam !== null) {
  if (inspectParam === "0") sessionStorage.removeItem("halyard-inspect");
  else sessionStorage.setItem("halyard-inspect", "1");
}
if (import.meta.env.DEV || sessionStorage.getItem("halyard-inspect") === "1") {
  void import("@sourcehaven/halyard/lit/inspect-edit");
}

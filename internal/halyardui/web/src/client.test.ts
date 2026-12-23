import { PageSession, SubmitQueue, type Frame, type Page } from "@sourcehaven/halyard";
import { Renderers } from "@sourcehaven/halyard/lit";
import { clientCaps, registerComponents } from "@sourcehaven/halyard-components";
import { describe, expect, it } from "vitest";
import { API_PATH, createClient, wire } from "./client";

const ORIGIN = "http://127.0.0.1:8080";
const LOC = { href: `${ORIGIN}/`, origin: ORIGIN };

const page = (position: string, title: string): Page => ({
  halyard: "1",
  path: "/entity/ticket/T-1",
  title: "T-1",
  position,
  blocks: [{ id: "title", type: "entry@1", label: title, v: { title: "v1" } }],
  actions: [
    {
      id: "set:title",
      label: "Set title",
      scope: { level: "field", target: "title", field: "title" },
      touches: ["title"],
      kind: "submit",
    },
  ],
});

const sse = (frames: Frame[]): Response =>
  new Response(frames.map((f) => `event: frame\ndata: ${JSON.stringify(f)}\n\n`).join(""), {
    headers: { "Content-Type": "text/event-stream" },
  });

interface Call {
  url: URL;
  init: RequestInit;
}

function fakeServer(): { calls: Call[]; fetch: typeof fetch } {
  const calls: Call[] = [];
  const fetch: typeof globalThis.fetch = async (input, init = {}) => {
    const url = new URL(String(input));
    calls.push({ url, init });
    switch (url.pathname) {
      case `${API_PATH}/shell`:
        return Response.json({ halyard: "1", title: "rela" });
      case `${API_PATH}/page`:
        return Response.json(page("p1", "Old"));
      case `${API_PATH}/stream`:
        return sse([{ position: "p2", base: "p1", patch: { blocks: [page("p2", "New").blocks[0]!] } }]);
      default:
        return Response.json({ outcome: "stored", frame: { position: "p1", page: page("p1", "Old") } });
    }
  };
  return { calls, fetch };
}

describe("createClient", () => {
  it("sends the origin and the client's caps on every call", async () => {
    const srv = fakeServer();
    const client = createClient(LOC, srv.fetch);
    await client.shell();
    await client.page("/entity/ticket/T-1");
    await client.submit({ path: "/entity/ticket/T-1", position: "p1", action: "save" });
    await client.stream("/entity/ticket/T-1", "p1", () => undefined);
    expect(srv.calls.map((c) => c.url.pathname)).toEqual(
      ["shell", "page", "submit", "stream"].map((p) => `${API_PATH}/${p}`),
    );
    const want = srv.calls[0]!.url.searchParams.get("caps");
    expect(want).toBeTruthy();
    for (const c of srv.calls) {
      expect(c.url.origin).toBe(ORIGIN);
      expect(new Headers(c.init.headers).get("Origin")).toBe(ORIGIN);
      expect(c.init.referrerPolicy).toBe("same-origin");
      expect(c.url.searchParams.get("caps")).toBe(want);
    }
  });

  it("keeps a page live over one stream and applies its frames", async () => {
    const srv = fakeServer();
    const session = new PageSession(new SubmitQueue(createClient(LOC, srv.fetch)), "/entity/ticket/T-1");
    const ctl = new AbortController();
    const applied = new Promise<void>((resolve) => {
      session.subscribe((s) => {
        if (s.confirmed?.position === "p2") resolve();
      });
    });
    await session.load(ctl.signal);
    void session.watch(ctl.signal);
    await applied;
    ctl.abort();
    expect(session.page?.blocks[0]?.label).toBe("New");
    expect(srv.calls.filter((c) => c.url.pathname.endsWith("/stream"))).toHaveLength(1);
  });

  it("sends the version tokens of a block as preconditions", async () => {
    const srv = fakeServer();
    const session = new PageSession(new SubmitQueue(createClient(LOC, srv.fetch)), "/entity/ticket/T-1");
    await session.load();
    const action = session.page!.actions![0]!;
    await session.submit(action, { subject: "title", field: "title", values: { value: "New" } });
    const call = srv.calls.find((c) => c.url.pathname.endsWith("/submit"))!;
    expect(JSON.parse(String(call.init.body)).preconditions).toEqual({ title: "v1" });
  });
});

describe("flyout", () => {
  it("advertises flyout@1 so the binding keeps the flyout region", () => {
    expect(clientCaps(wire(LOC, globalThis.fetch).renderers)).toContain("halyard-components.flyout@1");
  });
});

describe("desktop binding", () => {
  it("uses the embedded handler for the full request, including query and body", async () => {
    const loc = { href: "wails://localhost/", origin: "null" };
    const srv = fakeServer();
    const desktop = wire(loc, srv.fetch);
    const client = createClient(loc, srv.fetch);
    await client.page("/entity/ticket/T-1");
    await client.submit({ path: "/entity/ticket/T-1", position: "p1", action: "save" });
    expect(srv.calls[0]!.url.href).toMatch(/^wails:\/\/localhost\/api\/halyard\/page\?/);
    expect(srv.calls[0]!.url.searchParams.get("path")).toBe("/entity/ticket/T-1");
    expect(JSON.parse(String(srv.calls[1]!.init.body)).action).toBe("save");
    expect(desktop.asset("/image")).toBe("wails://localhost/api/halyard/image");
    await expect(desktop.fetch("https://other.invalid/api/halyard/page")).rejects.toThrow();
    await expect(desktop.fetch(desktop.base + "/../outside")).rejects.toThrow();
  });
});

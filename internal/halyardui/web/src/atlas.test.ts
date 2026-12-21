import type { Page } from "@sourcehaven/halyard";
import type { Host } from "@sourcehaven/halyard/lit";
import { panelTools, exportMenu, toolbar } from "./atlas";
import { render } from "lit";
import { describe, expect, it, vi } from "vitest";

function panel(expand: boolean, destinations = 1) {
  const open = vi.fn();
  const perform = vi.fn();
  const host = { open, perform, markupActions: () => [], pageActions: () => expand ? pageActions : [], blockActions: () => [{ id: "attach:file", label: "Attach" }] };
  const page = { blocks: Array.from({ length: destinations }, (_, i) => ({ id: "files:" + i })) };
  const pageActions = [{ id: "open-page", label: "Expand", to: "/entity/task/T-1" }];
  const root = document.createElement("div");
  render(toolbar(page as Page, host as unknown as Host), root);
  return { root, open, perform };
}

describe("Atlas inspector", () => {
  it("expands onto the screen and attaches to the offered block", () => {
    const { root, open, perform } = panel(true);
    root.querySelector<HTMLButtonElement>('[title="Expand"]')!.click();
    expect(open).toHaveBeenCalledWith("/entity/task/T-1");
    root.querySelector<HTMLButtonElement>('[title="Attach"]')!.click();
    expect(perform).toHaveBeenCalledWith(expect.objectContaining({ id: "attach:file" }), "files:0");
  });

  it("leaves ambiguous upload destinations to the individual sections", () => {
    expect(panel(true, 2).root.querySelector('[title="Attach"]')).toBeNull();
  });

  it("omits the toolbar when the page offers no expand action", () => {
    expect(panel(false).root.querySelector("button")).toBeNull();
  });
});

it("opens the comment form with its section as subject", () => {
  const post = { id: "c:post", kind: "open", label: "Comment" };
  const host = {
    pageActions: () => [{ id: "open-page", label: "Expand", to: "/item" }],
    markupActions: (id: string) => id === "tab:comments" ? [post] : [],
    perform: vi.fn(),
  };
  const root = document.createElement("div");
  render(toolbar({ blocks: [] } as unknown as Page, host as unknown as Host), root);
  root.querySelector<HTMLButtonElement>('[title="Comment"]')!.click();
  expect(host.perform).toHaveBeenCalledWith(post, "tab:comments");
});

describe("Atlas export menu", () => {
  function menu(kind = "halyard-components.download@1") {
    const perform = vi.fn();
    const pdf = { id: "dl:pdf", kind, label: "Download", props: { path: "/download/export/test?transform=pdf" } };
    const docx = { id: "dl:docx", kind, label: "Download", props: { path: "/download/export/test?transform=docx" } };
    const host = { perform, blockActions: (id: string) => id === "export:pdf" ? [pdf] : id === "export:docx" ? [docx] : [] } as unknown as Host;
    const page = {
      subject: "entity", markup: [{ id: "tab:export", label: "Export" }],
      blocks: [{ id: "entity" }, { id: "export:pdf" }, { id: "export:docx" }],
    } as unknown as Page;
    const root = document.createElement("details");
    root.append(document.createElement("summary"));
    render(exportMenu(page, host), root);
    root.open = true;
    return { root, perform, pdf };
  }

  it("runs the download action of each export block and closes the menu", () => {
    const { root, perform, pdf } = menu();
    const buttons = [...root.querySelectorAll("button")];
    expect(buttons.map(b => b.textContent?.trim())).toEqual(["PDF", "Word (.docx)"]);
    buttons[0]!.click();
    expect(perform).toHaveBeenCalledWith(pdf, "export:pdf");
    expect(root.open).toBe(false);
  });

  it("leaves blocks without a download action to the original section", () => {
    expect(menu("open").root.querySelector(".hyc-exports")).toBeNull();
  });
});

it("offers full-page navigation in a flyout without the Atlas theme", () => {
  const region = vi.fn();
  const registry = { regionOptions: () => ({ placement: "overlay" }), region };
  panelTools(registry as unknown as Parameters<typeof panelTools>[0], false);
  const tools = region.mock.calls[0]![1].tools;
  const open = vi.fn();
  const root = document.createElement("div");
  render(tools({}, { open, pageActions: () => [
    { id: "open-page", label: "Open as page", to: "/list/tasks?q=test" },
  ] }), root);
  root.querySelector<HTMLButtonElement>('[aria-label="Open as page"]')!.click();
  expect(open).toHaveBeenCalledWith("/list/tasks?q=test");
});

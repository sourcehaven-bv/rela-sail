import type { Page } from "@sourcehaven/halyard";
import type { Host } from "@sourcehaven/halyard/lit";
import { commentContent, panelTools, exportMenu, toolbar } from "./atlas";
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
  function menu(path: string) {
    const download = vi.fn();
    const host = { files: () => ({ download }) } as unknown as Host;
    const page = {
      subject: "entity", markup: [{ id: "tab:export", label: "Export" }],
      links: [{ kind: "halyard-components.download@1", id: "dl:pdf", from: "entity", to: "export:pdf", props: { path } }],
    } as unknown as Page;
    const root = document.createElement("details");
    root.append(document.createElement("summary"));
    render(exportMenu(page, host), root);
    root.open = true;
    return { root, download };
  }

  it("uses the file transport and keeps the menu open for retry after failure", async () => {
    const path = "/download/export/test?transform=pdf";
    const { root, download } = menu(path);
    const button = root.querySelector("button")!;
    expect(button.textContent?.trim()).toBe("PDF");
    download.mockRejectedValueOnce(new Error());
    button.click();
    await Promise.resolve();
    expect(root.open).toBe(true);
    expect(root.querySelector<HTMLElement>('[role="alert"]')!.hidden).toBe(false);
    button.click();
    await Promise.resolve();
    expect(download).toHaveBeenLastCalledWith(path, "");
    expect(root.open).toBe(false);
  });

  it("leaves unsupported links to the original section", () => {
    expect(menu("https://example.com/file").root.querySelector(".sail-exports")).toBeNull();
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

it("shows only the matching passage comment and clears missing messages", () => {
  const page = { blocks: [
    { type: "halyard-components.message@1", id: "c:a", props: { text: "Other" } },
    { type: "halyard-components.message@1", id: "c:b", props: { markdown: "**Reply**" } },
  ] } as unknown as Page;
  const root = document.createElement("div");
  const show = (id: string) => render(commentContent(page, id, {} as Host), root);
  show("cm:b");
  expect(root.querySelector("strong")?.textContent).toBe("Reply");
  expect(root.textContent).not.toContain("Other");
  show("cm:a");
  expect(root.textContent).toBe("Other");
  show("cm:missing");
  expect(root.textContent).toBe("");
});

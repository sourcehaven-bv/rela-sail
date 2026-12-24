import type { Page } from "@sourcehaven/halyard";
import type { Host } from "@sourcehaven/halyard/lit";
import { panelTools, exportMenu, toolbar, groupEmptyFields } from "./atlas";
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
  function menu(offered: boolean) {
    const action = { id: "dl:pdf", kind: "halyard-components.download@1", label: "Download", scope: { level: "block", target: "export:pdf" }, props: { path: "/download/export/test?transform=pdf" } };
    const host = { blockActions: (id: string) => (offered && id === "export:pdf" ? [action] : []), perform: vi.fn() };
    const page = {
      subject: "entity", markup: [{ id: "tab:export", label: "Export" }],
      blocks: [{ id: "export:pdf", type: "halyard.entry@1", label: "Export as pdf" }],
    } as unknown as Page;
    const root = document.createElement("details");
    root.append(document.createElement("summary"));
    render(exportMenu(page, host as unknown as Host), root);
    root.open = true;
    return { root, host, action };
  }

  it("runs the block's download action and closes the menu", () => {
    const { root, host, action } = menu(true);
    const button = root.querySelector("button")!;
    expect(button.textContent?.trim()).toBe("PDF");
    button.click();
    expect(host.perform).toHaveBeenCalledWith(action, "export:pdf");
    expect(root.open).toBe(false);
  });

  it("leaves the section alone when no download is offered", () => {
    expect(menu(false).root.querySelector(".hyc-exports")).toBeNull();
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

it("expands empty fields only in the current item and skips expanded forms", () => {
  const root = document.createElement("div");
  const form = '<form data-hy-form="form:props:a"><button type="button" class="hy-show-empty" aria-expanded="false"></button></form>';
  root.innerHTML = '<div class="hy-item">' + form.repeat(3) + '</div><div class="hy-item">' + form + '</div>';
  groupEmptyFields(root);
  const buttons = [...root.querySelectorAll("button")];
  buttons[1]!.setAttribute("aria-expanded", "true");
  for (const b of buttons) b.onclick = () => { b.setAttribute("aria-expanded", String(b.getAttribute("aria-expanded") !== "true")); };
  buttons[2]!.click();
  expect(buttons.map(b => b.getAttribute("aria-expanded"))).toEqual(["true", "true", "true", "false"]);
  buttons[2]!.click();
  expect(buttons.every(b => b.getAttribute("aria-expanded") === "false")).toBe(true);
});

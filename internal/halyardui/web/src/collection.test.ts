import { describe, expect, it } from "vitest";
import type { Page } from "@sourcehaven/halyard";
import { decorateRows, followRow } from "./collection";

describe("collection presentation", () => {
  it("moves through records while leaving controls and ordinary tables alone", () => {
    const list = document.createElement("div");
    list.className = "sail-collection";
    list.innerHTML = '<table><tbody><tr tabindex="0" data-hy-block="a"><td><button>More</button></td></tr><tr tabindex="0" data-hy-block="b"><td><a class="hy-title-link">Next</a></td></tr></tbody></table>';
    let opens = 0;
    list.querySelector("a")!.onclick = () => { opens++; };
    list.addEventListener("keydown", followRow);
    const down = () => new KeyboardEvent("keydown", { key: "ArrowDown", bubbles: true });
    list.querySelector("tr")!.dispatchEvent(down());
    list.dataset.layout = "split";
    list.querySelector("button")!.dispatchEvent(down());
    expect(opens).toBe(0);
    list.querySelector("tr")!.dispatchEvent(down());
    expect(opens).toBe(1);
  });

  it("reflows existing cells and clears stale excerpts when switching views", () => {
    const node = document.createElement("div");
    node.innerHTML = '<table class="hy-table"><tbody><tr data-hy-block="T-1"><th class="hy-col-title">Trip</th><td data-field="status">Open</td><td data-field="due">Today</td></tr></tbody></table>';
    const page: Page = { halyard: "1", path: "/list/trips", title: "Trips", position: "1", blocks: [{ id: "T-1", type: "entry@1", label: "Boat trip", props: { text: "<em>New</em>" } }] };
    const title = node.querySelector<HTMLElement>("th")!;
    decorateRows(node, page, { id: "trips", badges: ["status"], trailing: "due", preview: "body", thumbnail: "initials" });
    expect(title.dataset.initials).toBe("BT");
    expect(title.dataset.excerpt).toBe("<em>New</em>");
    expect(title.innerHTML).toBe("Trip");
    expect(node.querySelector('[data-role="badge"]')?.textContent).toBe("Open");
    expect(node.querySelector('[data-role="trailing"]')?.textContent).toBe("Today");
    for (let i = 0; i < 2; i++) decorateRows(node, page, { id: "trips", leading: "icon", symbol: "folder" });
    expect(title.querySelectorAll(".sail-row-icon svg")).toHaveLength(1);
    expect(title.dataset.initials).toBe("");
    decorateRows(node, page, { id: "trips" });
    expect(title.querySelector(".sail-row-icon")).toBeNull();
    expect(title.dataset.excerpt).toBe("");
    expect(title.dataset.initials).toBe("");
    expect(node.querySelector('[data-role="badge"]')).toBeNull();
  });
});

it("keeps a single scoped search disclosure across row updates and reveals active criteria", () => {
  const node = document.createElement("div");
  node.innerHTML = '<div class="hyc-toolbar"><label class="hyc-search"><input></label><label class="hyc-search"><input value="Crew"></label></div>';
  const page: Page = { halyard: "1", path: "/notes", title: "Notes", position: "1", blocks: [] };
  const refresh = () => decorateRows(node, page, { id: "notes" });
  refresh();
  refresh();
  expect(node.querySelectorAll(".sail-fields")).toHaveLength(1);
  const control = node.querySelector<HTMLButtonElement>(".sail-fields")!;
  expect(control.getAttribute("aria-expanded")).toBe("true");
  control.click();
  expect(control.getAttribute("aria-expanded")).toBe("false");
  node.querySelector(".hyc-search:last-child")!.remove();
  refresh();
  expect(node.querySelector(".sail-fields")).toBeNull();
});

it("only strikes out completed records and keeps a separate action target", () => {
  const node = document.createElement("div");
  node.innerHTML = '<table class="hy-table"><tbody><tr data-hy-block="id"><th class="hy-col-title">Trip</th><td class="hy-row-actions"><button data-action="row:uncheck"></button></td></tr></tbody></table>';
  const page: Page = { halyard: "1", path: "/trips", title: "Trips", position: "1", blocks: [{ id: "id", type: "entry@1", label: "Trip", props: { checked: true, controlLabel: "Pinned" } }] };
  const row = node.querySelector("tr")!;
  let clicks = 0;
  row.querySelector("button")!.onclick = () => { clicks++; };
  for (const leading of ["completion", "checkbox", "flag", "favourite", "pin", "switch"]) {
    decorateRows(node, page, { id: "trips", leading });
    expect(row.dataset.completed).toBe(String(leading === "completion"));
    expect(row.querySelectorAll(".sail-row-control")).toHaveLength(1);
    row.querySelector<HTMLButtonElement>(".hyc-row-toggle")!.click();
  }
  expect(clicks).toBe(6);
  row.querySelector(".hy-row-actions")!.remove();
  decorateRows(node, page, { id: "trips", leading: "pin" });
  expect(row.querySelector<HTMLButtonElement>(".hyc-row-toggle")!.disabled).toBe(true);
});

import { expect, it } from "vitest";
import { linkedActions } from "./linked-actions";

it("discloses secondary actions without replacing the live controls", () => {
  const root = document.createElement("section");
  root.innerHTML = `<div class="hy-relations--list"><div class="hy-relation-items">
    <article class="hy-block" aria-label="Plan"><div data-field="_status"></div>
      <div class="hy-actions" aria-label="Actions"><button data-action="linked:complete"></button>
      <button data-action="order:later"></button></div>
    </article>
    <article class="hy-block"><div data-field="_status"></div>
      <div class="hy-actions"><button data-action="linked:complete"></button></div>
    </article>
  </div></div>`;
  const live = root.querySelector("[data-action]");
  const stop = linkedActions(root);
  expect(root.querySelectorAll(".sail-more")).toHaveLength(1);
  const toggle = root.querySelector<HTMLButtonElement>(".sail-more")!;
  expect(toggle.getAttribute("aria-expanded")).toBe("false");
  toggle.click();
  expect(toggle.getAttribute("aria-expanded")).toBe("true");
  expect(root.querySelector("[data-action]")).toBe(live);
  stop();
});

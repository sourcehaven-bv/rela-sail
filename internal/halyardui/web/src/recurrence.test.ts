import { describe, expect, it, vi } from "vitest";
import { render } from "lit";
import type { InputControl } from "@sourcehaven/halyard/lit";
import { recurrence, parseRule, ruleText } from "./recurrence";

describe("recurrence", () => {
  it.each([
    "FREQ=DAILY",
    "DTSTART:20261221T000000Z\nFREQ=WEEKLY;INTERVAL=2;BYDAY=MO,WE",
    "FREQ=MONTHLY;BYMONTHDAY=15",
    "FREQ=YEARLY;BYMONTH=2;BYMONTHDAY=29",
  ])("round trips %s", (value) => {
    expect(ruleText(parseRule(value)!)).toBe(value);
  });
  it.each([
    "FREQ=WEEKLY;BYDAY=2MO",
    "FREQ=DAILY;COUNT=4",
    "DTSTART:20260230T000000Z\nFREQ=DAILY",
    "FREQ=DAILY;FREQ=WEEKLY",
    "FREQ=DAILY;INTERVAL=0",
    "FREQ=MONTHLY;BYMONTHDAY=-1",
  ])("leaves %s in text mode", (value) => {
    expect(parseRule(value)).toBeUndefined();
  });
  it("updates dependent fields without waiting for a page refresh", async () => {
    const root = document.createElement("div");
    document.body.append(root);
    const set = vi.fn(),
      keep = vi.fn();
    try {
      render(
        recurrence({
          value: "RRULE:FREQ=DAILY",
          id: "schedule",
          set,
          keep,
        } as unknown as InputControl),
        root,
      );
      await Promise.resolve();
      expect(set).not.toHaveBeenCalled();
      const select = root.querySelector("select")!;
      select.value = "WEEKLY";
      select.dispatchEvent(new Event("change"));
      await Promise.resolve();
      root.querySelector<HTMLInputElement>("input[type=checkbox]")!.click();
      expect(set).toHaveBeenLastCalledWith("FREQ=WEEKLY;BYDAY=MO");
      expect(keep).toHaveBeenCalledTimes(2);
    } finally {
      root.remove();
    }
  });
});

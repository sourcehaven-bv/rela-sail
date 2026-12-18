import { afterEach, expect, it } from "vitest";
import { inspectorEnabled } from "./inspector";

afterEach(() => {
  sessionStorage.removeItem("halyard-inspect");
  history.replaceState(null, "", "/");
});

it("leaves the bare home route for Halyard and remembers inspection until disabled", () => {
  history.replaceState(null, "", "/?inspect");
  expect(inspectorEnabled()).toBe(true);
  expect(location.pathname + location.search).toBe("/");
  expect(inspectorEnabled()).toBe(true);

  history.replaceState(null, "", "/?inspect=0");
  expect(inspectorEnabled()).toBe(false);
  expect(location.pathname + location.search).toBe("/");
  expect(inspectorEnabled()).toBe(false);
});

it("keeps the deep link, filters, fragment and history state", () => {
  history.replaceState({ tab: 1 }, "", "/list/tasks?q=two+words&inspect=1&sort=-title#results");
  expect(inspectorEnabled()).toBe(true);
  expect(location.pathname + location.search + location.hash).toBe("/list/tasks?q=two+words&sort=-title#results");
  expect(history.state).toEqual({ tab: 1 });
});

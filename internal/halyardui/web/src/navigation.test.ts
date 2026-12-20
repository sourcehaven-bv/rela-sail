import { beforeEach, expect, it } from "vitest";
import { navigationTools } from "./navigation";

const list = { title: "Work", path: "/s/team/list/work?q=blue&filter_status=open&sort=due&offset=2" };
const detail = { title: "Compass", path: "/s/team/entity/task/one?panel=1" };

beforeEach(() => {
  localStorage.clear();
  history.replaceState({ screen: 1 }, "", list.path);
});

it("remembers controls for menu choices only, scoped to a space", () => {
  const nav = navigationTools();
  nav.visit(list, []);
  expect(nav.menu("/s/team/list/work")).toBe("/s/team/list/work?q=blue&filter_status=open&sort=due");
  expect(nav.menu("/s/team/list/work?q=x")).toBe("/s/team/list/work?q=x");
  expect(nav.menu("/s/other/list/work")).toBe("/s/other/list/work");
  nav.visit({ ...list, path: "/s/team/list/work" }, []);
  expect(nav.menu("/s/team/list/work")).toBe("/s/team/list/work");
});

it("round trips a panel without overwriting filters or browser history state", () => {
  const nav = navigationTools();
  nav.visit(list, [detail]);
  expect(location.pathname + location.search).toBe(list.path);
  expect(history.state).toEqual({ screen: 1 });
  const next = navigationTools();
  expect(next.restore(list, [])).toBe(detail.path);
  expect(next.restore(list, [detail])).toBeNull();
  next.visit(list, [detail]);
  next.visit(list, []);
  expect(location.hash).toBe("");
  expect(next.restore(list, [])).toBeNull();
});

it("keeps recent items local and omits form paths and panel parameters", () => {
  const nav = navigationTools();
  nav.visit(list, [detail]);
  nav.visit({ title: "Edit", path: "/s/team/form/edit" }, []);
  nav.visit(list, [detail]);
  expect(nav.recent()).toEqual([{ path: "/s/team/entity/task/one", label: "Compass", detail: "Recent" }]);
  expect(navigationTools().recent()).toEqual([]);
});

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

it("keeps search and filter values out of the next project or user session", () => {
  const path = "/s/team/list/work";
  const key = "sail:view:" + path;
  const nav = navigationTools();
  nav.visit(list, []);
  expect(localStorage.getItem(key)).toBe("sort=due");
  expect(navigationTools().menu(path)).toBe(path + "?sort=due");
  localStorage.setItem(key, "q=private&filter_owner=someone&group=status");
  expect(navigationTools().menu(path)).toBe(path + "?group=status");
  expect(localStorage.getItem(key)).toBe("group=status");
});

it("restores only local paths from the fragment", () => {
  const hostile = ["//evil.example/x", "/\\evil.example/x", "https://evil.example/", "javascript:alert(1)",
    "/s/team/entity/task/one\nx", "/s/team/entity/task/one\u2028x", "/" + "a".repeat(2048)];
  const params = new URLSearchParams(hostile.map(p => ["sail", p]));
  params.append("sail", detail.path);
  history.replaceState(null, "", list.path + "#" + params);
  expect(navigationTools().restore(list, [])).toBe(detail.path);
});

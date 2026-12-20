import os

from fixture import get, serve, submit

caps = "nav@1,many@1,edit@1"


class Difference(Exception):
    pass


def check(ok, reason):
    if not ok:
        raise Difference(reason)


def run(build, scenario):
    with serve(build=build) as (b, _p):

        def read(path):
            return get(b, path, caps)

        def write(path, action, subject="", values=None):
            page = read(path)
            data = {
                "path": path,
                "position": page["position"],
                "action": action,
                "subject": subject,
                "values": values or {},
            }
            if subject == "form:save":
                data["preconditions"] = next(
                    m for m in page["markup"] if m["id"] == subject
                ).get("v", {})
            r = submit(b, data, caps)
            if r.get("outcome") != "stored":
                raise ValueError((scenario, build, r.get("outcome"), r.get("refused")))
            return r

        def rows():
            return {
                x["id"]: x["label"]
                for x in read("/list/open")["blocks"]
                if x["id"].startswith("TKT-")
            }

        before = rows()
        if len(before) != 4:
            raise ValueError(before)
        edit = "/form/edit_ticket/TKT-1"
        if scenario == "duplicate":
            r = write(
                "/form/new_ticket",
                "save",
                "form:save",
                {"p:title": "one new ticket", "p:status": "open", "p:points": "3"},
            )
            check(rows() == {**before, r["focus"]: "one new ticket"}, scenario)
        elif scenario in ["wrong-delete", "broken-undo"]:
            r = write("/list/open", "delete", "TKT-2")
            check(
                rows() == {k: v for k, v in before.items() if k != "TKT-2"},
                "wrong-delete",
            )
            write(r["to"], "undo")
            check(rows() == before, "broken-undo")
        elif scenario == "old-list":
            write(edit, "save", "form:save", {"p:title": "renamed"})
            check(rows() == {**before, "TKT-1": "renamed"}, scenario)
        elif scenario == "relation":
            write(edit, "save", "form:save", {"r:implements": "feature:FEAT-2"})
            values = {
                x["props"]["name"]: x["props"].get("value")
                for x in read(edit)["blocks"]
                if "name" in x.get("props", {})
            }
            check(values["r:implements"] == "feature:FEAT-2", scenario)


for name in ["duplicate", "wrong-delete", "broken-undo", "old-list", "relation"]:
    run("clean", name)
    if os.environ["MODE"] == "short":
        continue
    for i in range(2):
        try:
            run(name, name)
        except Difference as e:
            if str(e) != name:
                raise
        else:
            raise ValueError("survivor " + name)
    print(name, "clean passed, mutation reproduced twice", flush=True)

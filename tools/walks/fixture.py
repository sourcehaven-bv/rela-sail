import contextlib
import json
import os
import socket
import subprocess
import tempfile
import time
import urllib.parse as url
import urllib.request as req
from pathlib import Path

root = Path(os.environ["BIN_DIR"])


def make(p):
    d = Path(os.environ["SAIL"]) / "internal/halyardui"
    for src, name, constant in [
        ("local_helpers_test.go", "schema", "ticketSchema"),
        ("local_nav_test.go", "app", "navDataEntry"),
    ]:
        (p / (name + ".yaml")).write_text(
            (d / src).read_text().split("const " + constant + " = `")[1].split("`")[0]
        )
    with (p / "schema.yaml").open("a") as f:
        f.write("    max_outgoing: 1\n")
    with (p / "app.yaml").open("a") as f:
        f.write("""forms:
  new_ticket:
    entity_type: ticket
    title: New ticket
    fields:
      - property: title
      - property: status
      - property: points
    relations:
      - relation: implements
        direction: outgoing
  edit_ticket:
    entity_type: ticket
    title: Edit ticket
    fields:
      - property: title
      - property: status
      - property: points
    relations:
      - relation: implements
        direction: outgoing
""")
    for typ, prefix, n in [("ticket", "TKT", 4), ("feature", "FEAT", 3)]:
        folder = p / "entities" / (typ + "s")
        folder.mkdir(parents=True)
        for i in range(1, n + 1):
            (folder / f"{prefix}-{i}.md").write_text(
                f"---\nid: {prefix}-{i}\ntype: {typ}\ntitle: {typ} {i}\n"
                + (
                    ("status: " + ("open" if i < 3 else "done") + f"\npoints: {i}\n")
                    if typ == "ticket"
                    else ""
                )
                + "---\n"
            )
    (p / "relations").mkdir()
    (p / "relations/TKT-1--implements--FEAT-1.md").write_text(
        "---\nfrom: TKT-1\nrelation: implements\nto: FEAT-1\n---\n"
    )


@contextlib.contextmanager
def serve(port=0, build="clean", role=None, coverage=None):
    with tempfile.TemporaryDirectory(dir=root) as td:
        p = Path(td) / "project"
        p.mkdir()
        make(p)
        if role:
            (p / "acl.yaml").write_text("""roles:
  viewer: {read: [ticket, feature]}
  editor: {read: ["*"], create: ["*"], update: ["*"], delete: ["*"]}
assignments:
  alice: viewer
  carol: editor
""")
        if not port:
            with socket.socket() as sock:
                sock.bind(("127.0.0.1", 0))
                port = sock.getsockname()[1]
        base = f"http://127.0.0.1:{port}/api/halyard"
        with open(Path(td) / "log", "w+") as log:
            exe = root / build
            srv = subprocess.Popen(
                [exe, "-project", p, "-port", str(port), "-bind", "127.0.0.1"],
                cwd=td,
                env={
                    "HOME": td,
                    **({"GOCOVERDIR": str(coverage)} if coverage else {}),
                    "PATH": os.environ["PATH"],
                    "RELA_DEV_USER": role or "alice",
                },
                stdout=log,
                stderr=subprocess.STDOUT,
            )
            try:
                for _ in range(100):
                    if srv.poll() is not None:
                        break
                    try:
                        with req.urlopen(base + "/shell", timeout=2):
                            break
                    except OSError as e:
                        err = e
                        time.sleep(0.1)
                else:
                    raise RuntimeError(err)
                if srv.poll() is not None:
                    log.seek(0)
                    raise RuntimeError(log.read()[-1500:])
                yield base, p
            finally:
                srv.terminate()
                srv.wait(timeout=10)


def get(base, path, caps=""):
    return json.load(
        req.urlopen(
            base + "/page?" + url.urlencode({"path": path, "caps": caps}), timeout=5
        )
    )


def submit(base, s, caps=""):
    return json.load(
        req.urlopen(
            req.Request(
                base + "/submit?" + url.urlencode({"caps": caps}),
                json.dumps(s).encode(),
                {"Content-Type": "application/json"},
            ),
            timeout=5,
        )
    )

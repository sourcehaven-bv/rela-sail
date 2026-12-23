"""Check SwiftPM pins and the separately fetched components tree against OSV."""
import json
import re
import subprocess
import sys
from pathlib import Path
from urllib.request import Request, urlopen

swift = Path(__file__).resolve().parents[1] / "swift"
pins = json.loads((swift / "Package.resolved").read_text())["pins"]
revisions = {pin["identity"]: pin["state"]["revision"] for pin in pins}
if not revisions or len(revisions) != len(pins):
    sys.exit("Empty or duplicate SwiftPM pins")
project = (swift / "project.yml").read_text()
if re.findall(r"^ +revision: (\w+)$", project, re.M) != [revisions["halyard"]]:
    sys.exit("Regenerate Package.resolved for the Halyard revision")
generate = (swift / "generate.sh").read_text()
components, = re.findall(r"^revision=(\w+)$", generate, re.M)
revisions["halyard-components"] = components

def upstream(url, version):
    """Compare release pins to stable tags and revision pins to the default branch."""
    if not re.fullmatch(r"https://github.com/[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+", url):
        sys.exit("Unexpected Swift package repository")
    refs = ["--tags", "--refs", url] if version else [url, "HEAD"]
    output = subprocess.check_output(["git", "ls-remote", *refs], text=True, timeout=30)
    if not version:
        head, ref = output.split()
        if ref != "HEAD" or not re.fullmatch("[0-9a-f]{40}", head):
            sys.exit("Invalid upstream HEAD")
        return head
    tags = re.findall(r"refs/tags/(v?\d+\.\d+\.\d+)$", output, re.M)
    if not tags:
        sys.exit(f"No stable release tags for {url}")
    return max(tags, key=lambda tag: tuple(map(int, tag.lstrip("v").split("."))))


queries = []
for name, revision in revisions.items():
    if not re.fullmatch("[0-9a-f]{40}", revision):
        sys.exit(f"Invalid revision for {name}")
    print(name, revision, file=sys.stderr)
    queries.append({"commit": revision})
for pin in pins:
    if version := pin["state"].get("version"):
        # OSV names SwiftURL packages without the scheme.
        name = pin["location"].removeprefix("https://").removesuffix(".git")
        queries.append({"package": {"ecosystem": "SwiftURL", "name": name}, "version": version})

if sys.argv[1:] == ["--updates"]:
    print("## Swift dependency review")
    for pin in pins + [{"identity": "halyard-components",
                        "location": "https://github.com/vloothuis-lieuwes/halyard-components",
                        "state": {}}]:
        name = pin["identity"]
        url = pin["location"].removesuffix(".git")
        version = pin["state"].get("version")
        target = upstream(url, version)
        current = version or revisions[name]
        if current == target.removeprefix("v"):
            print(f"- {name} matches upstream")
        else:
            print(f"- [{name} · `{current[:12]}` vs `{target[:12]}`]({url}/compare/{revisions[name]}...{target})")
    sys.exit(0)

request = Request("https://api.osv.dev/v1/querybatch", json.dumps({"queries": queries}).encode(),
                  {"Content-Type": "application/json"})
with urlopen(request, timeout=30) as response:
    results = json.load(response)["results"]
if len(results) != len(queries):
    sys.exit("Incomplete response from OSV")
failed = False
for query, result in zip(queries, results):
    if not isinstance(result, dict) or result.get("next_page_token") or result.get("error"):
        sys.exit(f"Incomplete OSV result for {query}")
    for advisory in result.get("vulns", []):
        print(query, advisory["id"])
        failed = True
if failed:
    sys.exit("Review Swift advisories before updating or releasing Sail")

"""Check SwiftPM pins and the separately fetched components tree against OSV."""
import json
import re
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

queries = []
for name, revision in revisions.items():
    if not re.fullmatch("[0-9a-f]{40}", revision):
        sys.exit(f"Invalid revision for {name}")
    print(name, revision)
    queries.append({"commit": revision})
for pin in pins:
    if version := pin["state"].get("version"):
        url = pin["location"].removesuffix(".git")
        queries.append({"package": {"ecosystem": "SwiftURL", "name": url}, "version": version})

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

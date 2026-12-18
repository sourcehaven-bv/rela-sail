import json
import subprocess

from fixture import root, serve

for name in ["alice", "carol"]:
    with serve(role=name) as (b, p):
        for path, id in [("/entity/ticket/TKT-1", "edit"), ("/list/open", "delete")]:
            file = root / (name + ".json")
            file.write_text(
                json.dumps(
                    [
                        {
                            "role": name,
                            "actor": 0,
                            "path": path,
                            "action": id,
                            "hidden": name == "alice",
                        }
                    ]
                )
            )
            args = [
                root / "halyard",
                "explore",
                "-roles",
                file,
                "-path",
                path,
                "-steps",
                "0",
                b,
            ]
            subprocess.run(args, check=True, timeout=30)

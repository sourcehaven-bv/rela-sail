import os
import socket
import socketserver
import subprocess
import tempfile
import threading

from fixture import root, serve

with socket.socket() as sock:
    sock.bind(("127.0.0.1", 0))
    port = sock.getsockname()[1]
active = None


class Reset(socketserver.StreamRequestHandler):
    def handle(self):
        global active
        name = self.rfile.readline().decode().strip()
        if name not in ["clean", "title", "points", "status", "mapping", "stale"]:
            raise ValueError(name)
        if active:
            active.__exit__(None, None, None)
        active = serve(port=port, build=name)
        active.__enter__()
        self.wfile.write(b"ok")


with (
    tempfile.TemporaryDirectory() as td,
    socketserver.UnixStreamServer(td + "/reset", Reset) as srv,
):
    threading.Thread(target=srv.serve_forever, daemon=True).start()
    try:
        subprocess.run(
            [
                root / "bench",
                td + "/reset",
                f"http://127.0.0.1:{port}/api/halyard",
                *(
                    ["pairs", "harvest", "recovery"]
                    if os.environ["MODE"] == "full"
                    else ["short"]
                ),
            ],
            check=True,
            timeout=960,
        )
    finally:
        srv.shutdown()
        if active:
            active.__exit__(None, None, None)

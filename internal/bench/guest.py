import base64
import json
import os
import resource
import socket
import stat
import subprocess
import sys
import tempfile
import threading
from http.server import BaseHTTPRequestHandler, HTTPServer
from pathlib import Path

if os.getuid() != 1000 or {name for _, name in socket.if_nameindex()} != {"lo"}:
    sys.exit("unexpected guest isolation")
resource.setrlimit(resource.RLIMIT_NPROC, (256, 256))
resource.setrlimit(resource.RLIMIT_FSIZE, (32 << 20, 32 << 20))

agent, model, prompt, path = json.loads(sys.stdin.readline())


class Handler(BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def do_POST(self):
        size = int(self.headers.get("Content-Length", "-1"))
        if self.path.split("?")[0] != path or not 0 < size <= 384 << 10:
            self.send_error(403)
            return
        body = self.rfile.read(size)
        print(json.dumps({"Request": base64.b64encode(body).decode()}), flush=True)
        data = base64.b64decode(json.loads(sys.stdin.readline()))
        self.send_response(200)
        kind = (
            "text/event-stream"
            if data.lstrip().startswith((b"data:", b"event:", b":"))
            else "application/json"
        )
        self.send_header("Content-Type", kind)
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)


home = Path("/home/runner")
home.mkdir()
os.environ.update(HOME=str(home), DISABLE_AUTOUPDATER="1", DISABLE_TELEMETRY="1")
os.mkdir("/tmp/work")
os.chdir("/tmp/work")
Path("solution.py").write_text("def solve(xs):\n    raise NotImplementedError\n")
url = "http://127.0.0.1:8123"
server = HTTPServer(("127.0.0.1", 8123), Handler)
threading.Thread(target=server.serve_forever, daemon=True).start()
if agent == "mouse":
    os.environ["OPENROUTER_API_KEY"] = "offline"
    config = home / ".config/mouse/config.json"
    config.parent.mkdir(parents=True)
    config.write_text(json.dumps({"Provider": "OpenRouter", "Model": model}))
    args = ["--run", "--full-access"]
elif agent == "codex":
    provider = (
        'model_providers.bench={ name="Bench", base_url="'
        + url
        + '/v1", wire_api="responses" }'
    )
    args = [
        "exec",
        "--ephemeral",
        "--skip-git-repo-check",
        "--sandbox",
        "danger-full-access",
        "-c",
        provider,
        "-c",
        'model_provider="bench"',
        "-c",
        'web_search="disabled"',
        "-m",
        model.partition("/")[2],
        "-",
    ]
elif agent == "claude":
    os.environ.update(
        ANTHROPIC_BASE_URL=url,
        ANTHROPIC_API_KEY="",
        ANTHROPIC_AUTH_TOKEN="offline",
        CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC="1",
    )
    args = [
        "-p",
        "--bare",
        "--no-session-persistence",
        "--permission-mode",
        "bypassPermissions",
        "--model",
        model,
    ]
else:
    sys.exit("unknown harness")

with Path("/opt/bench", agent).open("rb") as binary:
    while binary.read(1024 * 1024):
        pass
print(json.dumps({"Ready": True}), flush=True)
if json.loads(sys.stdin.readline()) is not True:
    sys.exit("missing start signal")
with tempfile.TemporaryFile() as log:
    proc = subprocess.run(
        ["/opt/bench/" + agent, *args],
        input=prompt.encode(),
        stdout=log,
        stderr=log,
        check=False,
    )
    log.seek(0)
    diagnostic = log.read(2500).decode(errors="replace")
source = b""
try:
    fd = os.open("solution.py", os.O_NOFOLLOW | os.O_RDONLY | os.O_NONBLOCK)
    if stat.S_ISREG(os.fstat(fd).st_mode):
        source = os.read(fd, 65537)
except OSError:
    pass
print(
    json.dumps(
        {
            "Done": True,
            "Source": base64.b64encode(source).decode(),
            "Exit": proc.returncode,
            "Log": diagnostic,
        }
    )
)

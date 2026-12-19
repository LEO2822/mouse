import json
import os
import socket
import subprocess
import sys
import tempfile

if os.getuid() != 1000 or {name for _, name in socket.if_nameindex()} != {"lo"}:
    sys.exit("unexpected guest isolation")

child = """
import json, resource, sys
resource.setrlimit(resource.RLIMIT_CPU, (1, 1))
resource.setrlimit(resource.RLIMIT_FSIZE, (128, 128))
resource.setrlimit(resource.RLIMIT_NPROC, (1, 1))
resource.setrlimit(resource.RLIMIT_AS, (128 << 20, 128 << 20))
source, xs = json.load(sys.stdin)
scope = {"__name__": "solution"}
exec(compile(source, "solution.py", "exec"), scope)
value = scope["solve"](xs)
if type(value) is not int:
    sys.exit(1)
print(value)
"""
source, inputs = json.load(sys.stdin)
print("ready", flush=True)
for xs in inputs:
    with tempfile.TemporaryFile() as output:
        try:
            proc = subprocess.run(
                [sys.executable, "-I", "-B", "-c", child],
                input=json.dumps([source, xs]).encode(),
                stdout=output,
                stderr=subprocess.DEVNULL,
                timeout=1,
                check=False,
            )
        except subprocess.TimeoutExpired:
            break
        output.seek(0)
        data = output.read(128)
        if proc.returncode or data.count(b"\n") != 1 or not data.endswith(b"\n"):
            break
        sys.stdout.buffer.write(data)

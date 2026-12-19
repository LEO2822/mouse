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


def text_blocks(content):
    if isinstance(content, str):
        return content
    if any(item["type"] != "text" for item in content):
        raise ValueError("non-text content")
    return "\n".join(item["text"] for item in content)


class Messages:
    def __init__(self):
        self.turns = {}

    def request(self, data):
        src = json.loads(data)
        self.stream = src.get("stream", False)
        tools = [
            {
                "type": "function",
                "name": tool["name"],
                "description": tool.get("description", ""),
                "parameters": tool["input_schema"],
                "strict": False,
            }
            for tool in src.get("tools", [])
            if "input_schema" in tool and tool.get("type", "custom") == "custom"
        ]
        skipped = len(src.get("tools", [])) - len(tools)
        tools.extend({"type": "unsupported"} for _ in range(skipped))
        items = []
        for message in src["messages"]:
            content = message["content"]
            if isinstance(content, str):
                items.append({"role": message["role"], "content": content})
                continue
            if message["role"] == "assistant":
                # Preserve the exact response items, including encrypted reasoning.
                calls = tuple(b["id"] for b in content if b["type"] == "tool_use")
                if calls:
                    items.extend(self.turns[calls])
                    continue
            for block in content:
                if block["type"] == "tool_result":
                    output = text_blocks(block.get("content", ""))
                    if block.get("is_error"):
                        output = "Error: " + output
                    items.append(
                        {
                            "type": "function_call_output",
                            "call_id": block["tool_use_id"],
                            "output": output,
                        }
                    )
                else:
                    items.append(
                        {"role": message["role"], "content": text_blocks([block])}
                    )
        return json.dumps(
            {
                "instructions": text_blocks(src.get("system", [])),
                "input": items,
                "tools": [
                    {
                        "type": "namespace",
                        "name": "local",
                        "description": "Local tools",
                        "tools": tools,
                    }
                ],
            }
        ).encode()

    def reply(self, data):
        events = (
            json.loads(line[5:])
            for line in data.splitlines()
            if line.startswith(b"data:")
        )
        result = next(
            e["response"] for e in events if e["type"] == "response.completed"
        )
        blocks = []
        calls = []
        for item in result["output"]:
            if item["type"] == "function_call":
                calls.append(item["call_id"])
                blocks.append(
                    {
                        "type": "tool_use",
                        "id": item["call_id"],
                        "name": item["name"],
                        "input": json.loads(item["arguments"]),
                    }
                )
            elif item["type"] == "message":
                for part in item["content"]:
                    text = (
                        part["refusal"] if part["type"] == "refusal" else part["text"]
                    )
                    blocks.append({"type": "text", "text": text})
            elif item["type"] != "reasoning":
                raise ValueError("unsupported output")
        if calls:
            self.turns[tuple(calls)] = result["output"]
        if not blocks:
            raise ValueError("empty turn")
        usage = {k: result["usage"][k] for k in ("input_tokens", "output_tokens")}
        message = {
            "type": "message",
            "id": result["id"],
            "model": result["model"],
            "role": "assistant",
            "stop_sequence": None,
            "stop_reason": "tool_use" if calls else "end_turn",
            "content": blocks,
            "usage": usage,
        }
        if not self.stream:
            return json.dumps(message).encode()
        return b"".join(message_events(message))


def event(kind, **fields):
    payload = json.dumps({"type": kind, **fields})
    return f"event: {kind}\ndata: {payload}\n\n".encode()


def message_events(message):
    start = dict(message, content=[], stop_reason=None)
    start["usage"] = dict(message["usage"], output_tokens=0)
    yield event("message_start", message=start)
    for i, block in enumerate(message["content"]):
        if block["type"] == "tool_use":
            initial = dict(block, input={})
            delta = {
                "type": "input_json_delta",
                "partial_json": json.dumps(block["input"]),
            }
        else:
            initial = dict(block, text="")
            delta = {"type": "text_delta", "text": block["text"]}
        yield event("content_block_start", index=i, content_block=initial)
        yield event("content_block_delta", index=i, delta=delta)
        yield event("content_block_stop", index=i)
    yield event(
        "message_delta",
        delta={"stop_reason": message["stop_reason"], "stop_sequence": None},
        usage={"output_tokens": message["usage"]["output_tokens"]},
    )
    yield event("message_stop")


class Handler(BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def do_POST(self):
        try:
            self.exchange()
        except (KeyError, TypeError, ValueError, StopIteration):
            print(json.dumps({"ProtocolError": True}), flush=True)
            self.send_error(502)

    def exchange(self):
        adapter = self.server.adapter
        size = int(self.headers.get("Content-Length", "-1"))
        if self.path.split("?")[0] != self.server.path or not 0 < size <= 384 << 10:
            self.send_error(403)
            return
        body = self.rfile.read(size)
        if adapter:
            body = adapter.request(body)
        print(json.dumps({"Request": base64.b64encode(body).decode()}), flush=True)
        data = base64.b64decode(json.loads(sys.stdin.readline()))
        if adapter:
            data = adapter.reply(data)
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


def main():
    if os.getuid() != 1000 or {name for _, name in socket.if_nameindex()} != {"lo"}:
        sys.exit("unexpected guest isolation")
    resource.setrlimit(resource.RLIMIT_NPROC, (256, 256))
    resource.setrlimit(resource.RLIMIT_FSIZE, (32 << 20, 32 << 20))

    agent, model, prompt, path = json.loads(sys.stdin.readline())
    home = Path("/home/runner")
    home.mkdir()
    os.environ.update(HOME=str(home), DISABLE_AUTOUPDATER="1", DISABLE_TELEMETRY="1")
    os.mkdir("/tmp/work")
    os.chdir("/tmp/work")
    Path("solution.py").write_text("def solve(xs):\n    raise NotImplementedError\n")
    url = "http://127.0.0.1:8123"
    server = HTTPServer(("127.0.0.1", 8123), Handler)
    server.path = path
    server.adapter = Messages() if path == "/v1/messages" else None
    threading.Thread(target=server.serve_forever, daemon=True).start()
    if agent == "mouse":
        config = home / ".config/mouse/config.json"
        config.parent.mkdir(parents=True)
        config.write_text(json.dumps({"Provider": "ChatGPT", "Model": model}))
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
            model,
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
            "--safe-mode",
            "--strict-mcp-config",
            "--disallowedTools",
            "WebSearch,WebFetch",
            "--effort",
            "medium",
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


if __name__ == "__main__":
    main()

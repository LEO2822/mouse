import json
import unittest

from guest import Messages


def completed(output):
    data = {
        "id": "reply",
        "model": "test",
        "usage": {"input_tokens": 5, "output_tokens": 7},
        "output": output,
    }
    return (
        b"data: "
        + json.dumps({"type": "response.completed", "response": data}).encode()
    )


class TestMessages(unittest.TestCase):
    def test_parallel_calls(self):
        client = Messages()
        request = {
            "system": [{"type": "text", "text": "instructions"}],
            "messages": [{"role": "user", "content": "prompt"}],
            "tools": [
                {"name": "read", "input_schema": {"type": "object"}},
                {"name": "blocked", "type": "web_search"},
            ],
        }
        body = json.loads(client.request(json.dumps(request)))
        self.assertEqual(body["instructions"], "instructions")
        tools = body["tools"][0]["tools"]
        self.assertEqual(tools[0]["name"], "read")
        self.assertEqual(tools[1], {"type": "unsupported"})
        output = [{"type": "reasoning", "encrypted_content": "opaque"}]
        for name in ("a", "b"):
            output.append(
                {
                    "type": "function_call",
                    "name": "read",
                    "call_id": name,
                    "arguments": json.dumps({"path": name}),
                }
            )
        reply = json.loads(client.reply(completed(output)))
        self.assertEqual(reply["stop_reason"], "tool_use")
        self.assertEqual([item["id"] for item in reply["content"]], ["a", "b"])
        request["messages"].append(reply)
        request["messages"].append(
            {
                "role": "user",
                "content": [
                    {
                        "type": "tool_result",
                        "tool_use_id": "b",
                        "is_error": True,
                        "content": [{"type": "text", "text": "missing"}],
                    },
                    {"type": "tool_result", "tool_use_id": "a", "content": "ok"},
                ],
            }
        )
        history = json.loads(client.request(json.dumps(request)))["input"]
        self.assertEqual(history[1:4], output)
        self.assertEqual(history[4]["output"], "Error: missing")
        self.assertEqual(history[4]["call_id"], "b")
        self.assertEqual(history[5]["output"], "ok")
        with self.assertRaises(KeyError):
            Messages().request(json.dumps(request))

    def test_streamed_refusal(self):
        client = Messages()
        client.request('{"stream":true,"messages":[]}')
        parts = [{"type": "refusal", "refusal": "declined"}]
        reply = client.reply(completed([{"type": "message", "content": parts}]))
        events = [
            json.loads(line[5:])
            for line in reply.splitlines()
            if line.startswith(b"data:")
        ]
        self.assertEqual(events[0]["message"]["usage"]["input_tokens"], 5)
        self.assertEqual(events[2]["delta"]["text"], "declined")
        self.assertEqual(events[-2]["delta"]["stop_reason"], "end_turn")
        self.assertEqual(events[-1]["type"], "message_stop")

    def test_unsupported_turns(self):
        client = Messages()
        with self.assertRaises(ValueError):
            client.request(
                '{"messages":[{"role":"user","content":[{"type":"image"}]}]}'
            )
        with self.assertRaises(ValueError):
            client.reply(completed([]))


if __name__ == "__main__":
    unittest.main()

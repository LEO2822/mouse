package agent

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestResponses(t *testing.T) {
	data := `data: {"type":"response.output_text.delta","delta":"Hello"}
data: {"type":"response.output_item.done","item":{"type":"function_call"}}
data: {"type":"response.completed","response":{"usage":{"input_tokens":8,"output_tokens":2},"output":[{"type":"reasoning","encrypted_content":"opaque"},{"type":"function_call","call_id":"a","name":"bash","namespace":"local","arguments":"{}"}]}}
`
	m, u, e := chatStream(strings.NewReader(data), func(string) {})
	if e != nil || m.Text != "Hello" || u.In != 8 || len(m.Calls) != 1 {
		t.Fatal(m, u, e)
	}
	b, _ := json.Marshal(chatBody("test", []Message{m, {ResultID: "a", Text: "ok", Role: "tool"}}))
	for _, want := range []string{"opaque", "function_call_output", `"store":false`, `"stream":true`, "namespace"} {
		if !strings.Contains(string(b), want) {
			t.Fatal(string(b))
		}
	}
	if _, _, e := chatStream(strings.NewReader(`data: {"type":"response.failed"}`), func(string) {}); e == nil {
		t.Fatal("ignored failure")
	}
}

package bench

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var fake = map[string][]string{
	"mouse": {
		`data: {"usage":{"prompt_tokens":100,"completion_tokens":5},"choices":[{"delta":{"tool_calls":[{"index":0,"id":"id","function":{"name":"bash","arguments":"{\"command\":\"echo 'def solve(xs): return sum(xs)' > solution.py\"}"}}]},"finish_reason":"tool_calls"}]}

`,
		`data: {"usage":{"prompt_tokens":100,"completion_tokens":5},"choices":[{"delta":{"content":"done"},"finish_reason":"stop"}]}

`},
	"codex": {
		`event: response.created
data: {"type":"response.created","response":{"id":"resp_1"}}

event: response.output_item.done
data: {"type":"response.output_item.done","item":{"type":"function_call","name":"exec_command","arguments":"{\"cmd\":\"echo 'def solve(xs): return sum(xs)' > solution.py\"}","call_id":"call_a","id":"fc_a"}}

event: response.completed
data: {"type":"response.completed","response":{"id":"resp_1","status":"completed","usage":{"input_tokens":100,"output_tokens":5,"total_tokens":105}}}

`,
		`event: response.output_item.done
data: {"type":"response.output_item.done","item":{"type":"message","role":"assistant","content":[{"type":"output_text","text":"done"}]}}

event: response.completed
data: {"type":"response.completed","response":{"id":"resp_2","status":"completed","usage":{"input_tokens":100,"output_tokens":5,"total_tokens":105}}}

`},
	"claude": {
		`event: message_start
data: {"type":"message_start","message":{"id":"msg_a","type":"message","role":"assistant","model":"test","content":[],"stop_reason":null,"usage":{"input_tokens":50,"output_tokens":0}}}

event: content_block_start
data: {"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"toolu_1","name":"Bash","input":{}}}

event: content_block_delta
data: {"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta","partial_json":"{\"command\":\"echo 'def solve(xs): return sum(xs)' > solution.py\"}"}}

event: content_block_stop
data: {"type":"content_block_stop","index":0}

event: message_delta
data: {"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":12}}

event: message_stop
data: {"type":"message_stop"}

`,
		`event: message_start
data: {"type":"message_start","message":{"id":"msg_b","type":"message","role":"assistant","model":"test","content":[],"stop_reason":null,"usage":{"input_tokens":50,"output_tokens":0}}}

event: content_block_start
data: {"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}

event: content_block_delta
data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"done"}}

event: content_block_stop
data: {"type":"content_block_stop","index":0}

event: message_delta
data: {"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":1}}

event: message_stop
data: {"type":"message_stop"}

`},
}

func TestGuestVM(t *testing.T) {
	if os.Getenv("MOUSE_VM_TEST") != "1" {
		t.Skip("needs Apple Container and Linux binaries")
	}
	bin, _ := filepath.Abs("../../dist/bench")
	for _, name := range []string{"mouse", "codex", "claude"} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 35*time.Second)
			defer cancel()
			r := relay{key: "test-only-key", model: "openai/gpt-5.2"}
			r.client = &http.Client{Transport: transport(func(req *http.Request) (*http.Response, error) {
				data := fake[name][min(1, r.Requests-1)]
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(data))}, nil
			})}
			f, err := r.solve(ctx, bin, name, "Implement solve(xs) returning the sum in solution.py")
			if err != nil || f.Exit != 0 || !strings.Contains(string(f.Source), "return sum(xs)") || r.Requests != 2 {
				t.Fatalf("%v status=%d calls=%d source=%q log=%q", err, f.Exit, r.Requests, f.Source, f.Log)
			}
		})
	}
}

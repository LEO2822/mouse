package agent

import (
	"strings"
	"testing"
)

func TestRouterStream(t *testing.T) {
	data := `: keepalive
data: {"choices":[{"delta":{"content":"Look"}}]}
data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"id","function":{"name":"bash","arguments":"{\"command\":"}}]}}]}
data: {"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"\"pwd\"}"}}]},"finish_reason":"tool_calls"}]}
data: {"choices":[],"usage":{"prompt_tokens":22,"completion_tokens":4}}
data: [DONE]
`
	var text string
	m, u, e := routerStream(strings.NewReader(data), func(s string) { text += s })
	if e != nil || text != "Look" || u.Out != 4 || len(m.Calls) != 1 || m.Calls[0].Args != `{"command":"pwd"}` {
		t.Fatal(m, u, e)
	}
	if _, _, e := routerStream(strings.NewReader(strings.Split(data, "Look")[0]+"Look\"}}]}"), func(string) {}); e == nil {
		t.Fatal("accepted interrupted response")
	}
}

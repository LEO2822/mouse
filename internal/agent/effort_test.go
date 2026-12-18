package agent

import (
	"context"
	"net/http"
	"slices"
	"testing"

	"mouse/internal/auth"
)

func TestReasoningCatalog(t *testing.T) {
	mock(t, func(r *http.Request) string {
		if r.URL.Path == "/v1/models" {
			return `{"models":[{"visibility":"list","slug":"chat","supported_reasoning_levels":[{"effort":"high"},{"effort":"low"},{"effort":"low"},{"effort":"ultra"},{"effort":"persistent"}]}]}`
		}
		return `{"data":[
        {"id":"auto","supported_parameters":["tools"]},
        {"id":"restricted","supported_parameters":["tools"],"reasoning":{"supported_efforts":["high","none","ultra","medium"],"mandatory":true}},
        {"id":"all","supported_parameters":["tools"],"reasoning":{"supported_efforts":null}},
        {"id":"budget","supported_parameters":["tools","reasoning"],"reasoning":{"supports_max_tokens":true}}
    ]}`
	})
	for _, tc := range []struct {
		name string
		want [][]string
	}{
		{auth.Chat, [][]string{{"low", "high", "ultra", "persistent"}}},
		{auth.Router, [][]string{nil, {"medium", "high", "ultra"}, {"none", "minimal", "low", "medium", "high", "xhigh", "max"}, nil}},
	} {
		got, err := (Provider{Name: tc.name}).Models(context.Background(), "example")
		if err != nil || len(got) != len(tc.want) {
			t.Fatal(got, err)
		}
		for i, m := range got {
			if !slices.Equal(m.Efforts, tc.want[i]) {
				t.Fatalf("%s: %v", m.ID, m.Efforts)
			}
		}
	}
}

func TestRequestEffort(t *testing.T) {
	for _, name := range []string{auth.Chat, auth.Router} {
		for _, level := range []string{"", "low", "xhigh", "none", "ultra"} {
			for _, compact := range []bool{false, true} {
				p := Provider{Name: name, Model: "example", Effort: level}
				_, body := p.requestBody(nil, compact)
				effort, sent := body["reasoning"].(object)
				if sent != (level != "") || sent && effort["effort"] != level {
					t.Fatal(name, level, body)
				}
				if _, tools := body["tools"]; tools == compact {
					t.Fatal("unexpected tool setting")
				}
			}
		}
	}
}

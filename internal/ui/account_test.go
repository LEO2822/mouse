package ui

import (
	"mouse/internal/agent"
	"mouse/internal/auth"
	"testing"
)

func TestConfig(t *testing.T) {
	d := t.TempDir()
	a, e := openAccount(d, "here")
	if e != nil || a.Mode != agent.Restricted {
		t.Fatal(e)
	}
	a.config = config{Provider: auth.Chat, Model: "fast", Mode: agent.Full}
	if e = a.save(); e != nil {
		t.Fatal(e)
	}
	b, e := openAccount(d, "here")
	if e != nil || b.Mode != agent.Restricted || b.Model != "fast" || b.Provider != auth.Chat {
		t.Fatal(e, b)
	}
}

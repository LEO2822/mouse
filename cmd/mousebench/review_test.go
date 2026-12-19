package main

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"

	"mouse/internal/bench"
)

func TestReviewIsolation(t *testing.T) {
	for _, k := range []string{"ANTHROPIC_API_KEY", "ANTHROPIC_BASE_URL", "ANTHROPIC_AUTH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN", "CLAUDE_CONFIG_DIR", "OPENROUTER_API_KEY", "BASH_ENV"} {
		t.Setenv(k, "excluded")
	}
	if strings.Contains(strings.Join(reviewEnvironment(), " "), "excluded") {
		t.Fatal("inherited credentials or settings")
	}
	const subscription = `{"loggedIn":true,"authMethod":"claude.ai","apiProvider":"firstParty","subscriptionType":"max"}`
	const success = `{"type":"result","subtype":"success","is_error":false,"modelUsage":{"fixed":{}},"result":"Pilot only"}`
	for _, tc := range []struct {
		status, reply string
		calls         int
		ok            bool
	}{
		{subscription, success, 2, true},
		{subscription, `[{"type":"system"},` + success + `]`, 2, true},
		{subscription, `[{"type":"system"}]`, 2, false},
		{strings.Replace(subscription, "claude.ai", "api-key", 1), success, 1, false},
		{strings.Replace(subscription, "firstParty", "other", 1), success, 1, false},
		{subscription, strings.Replace(success, "false", "true", 1), 2, false},
		{subscription, strings.Replace(success, "fixed", "other", 1), 2, false},
		{subscription, "", 2, false},
	} {
		calls := 0
		got, err := ask(bench.Audit{Pilot: true}, "fixed", func(data []byte, args ...string) ([]byte, error) {
			calls++
			if calls == 1 {
				if len(data) != 0 || !slices.Equal(args, []string{"auth", "status", "--json"}) {
					t.Fatal("expected login check")
				}
				return []byte(tc.status), nil
			}
			if !bytes.Contains(data, []byte(`"Pilot":true`)) || bytes.Contains(data, []byte(`"Trials"`)) || !bytes.Contains(data, []byte(`"Positions"`)) {
				t.Fatal("missing anonymous report")
			}
			for _, arg := range []string{"--safe-mode", "--restricted", "--strict-mcp-config", "--no-session-persistence", "--disable-slash-commands", "dontAsk"} {
				if !slices.Contains(args, arg) {
					t.Fatalf("missing %s", arg)
				}
			}
			i := slices.Index(args, "--tools")
			if i < 0 || args[i+1] != "" {
				t.Fatal("tools enabled")
			}
			if tc.reply == "" {
				return nil, errors.New("private diagnostic")
			}
			return []byte(tc.reply), nil
		})
		if calls != tc.calls || (err == nil) != tc.ok || (tc.ok && got != "Pilot only") || (err != nil && (got != "" || strings.Contains(err.Error(), "private"))) {
			t.Fatal(got, err, calls)
		}
	}
}

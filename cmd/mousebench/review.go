package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"mouse/internal/bench"
)

const instructions = `Review a coding harness experiment. The controller checked matching tasks, seeds, executables, model and usage. A pilot combines all participants into one total and checks connectivity only. A full run groups outcomes by first, second or third position, rotating clients evenly. FilteredTrials counts trials with tools removed. UnmeasuredTrials lacks filtering data.
Flag any limit, filtering or run order concerns. Do not change scores or name a winner. Give up to three plain English bullets, 60 words total.`

func review(report bench.Audit, model string) (string, error) {
	if !regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,127}$`).MatchString(model) {
		return "", errors.New("supply a fixed reviewer model ID")
	}
	path, err := exec.LookPath("claude")
	if err != nil {
		return "", err
	}
	dir, err := os.MkdirTemp("", "mouse-review-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	return ask(report, model, func(input []byte, args ...string) ([]byte, error) {
		cmd := exec.CommandContext(ctx, path, args...)
		cmd.WaitDelay = 2 * time.Second
		cmd.Dir = dir
		cmd.Stdin = bytes.NewReader(input)
		cmd.Env = reviewEnvironment()
		return cmd.Output()
	})
}

func reviewEnvironment() []string {
	env := []string{"PATH=/usr/bin:/bin:/usr/sbin:/sbin:/opt/homebrew/bin", "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1"}
	for _, name := range []string{"HOME", "LOGNAME", "USER", "TMPDIR"} {
		if value := os.Getenv(name); value != "" {
			env = append(env, name+"="+value)
		}
	}
	return env
}

func ask(report bench.Audit, model string, run func([]byte, ...string) ([]byte, error)) (string, error) {
	var account struct {
		LoggedIn                                  bool
		AuthMethod, APIProvider, SubscriptionType string
	}
	status, err := run(nil, "auth", "status", "--json")
	if err != nil || json.Unmarshal(status, &account) != nil || !account.LoggedIn || account.AuthMethod != "claude.ai" || account.APIProvider != "firstParty" || account.SubscriptionType == "" {
		return "", errors.New("sign in to the native review client with your subscription")
	}
	body, err := json.Marshal(map[string]any{"audit": report.Summary(), "limits": bench.Limits()})
	if err != nil {
		return "", err
	}
	data, err := run(body, "-p", "--safe-mode", "--restricted", "--strict-mcp-config", "--no-session-persistence",
		"--permission-mode", "dontAsk", "--disable-slash-commands", "--tools", "", "--disallowedTools", "mcp__*",
		"--max-turns", "1", "--output-format", "json", "--model", model, "--system-prompt", instructions)
	if err != nil {
		return "", errors.New("subscription review did not finish, check model access and usage")
	}
	data = bytes.TrimSpace(data)
	if bytes.HasPrefix(data, []byte("[")) {
		var events []json.RawMessage
		if json.Unmarshal(data, &events) != nil || len(events) == 0 {
			return "", errors.New("missing review events")
		}
		data = events[len(events)-1]
	}
	var answer struct {
		Type            string
		Error           *bool `json:"is_error"`
		Subtype, Result string
		ModelUsage      map[string]json.RawMessage
	}
	if json.Unmarshal(data, &answer) != nil || answer.Type != "result" || answer.Error == nil || *answer.Error || answer.Subtype != "success" || strings.TrimSpace(answer.Result) == "" {
		return "", errors.New("could not complete subscription review, check model access and plan usage")
	}
	if len(answer.ModelUsage) != 1 || answer.ModelUsage[model] == nil {
		return "", errors.New("reviewer did not confirm the requested model")
	}
	return answer.Result, nil
}

package bench

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

const (
	requestCap    = 16
	requestBytes  = 384 << 10
	responseBytes = 4 << 20
	tokenCap      = 200000
	replyCap      = 4096
	activeLimit   = 5 * time.Minute
)

func Limits() map[string]int {
	return map[string]int{
		"requests": requestCap, "tokens": tokenCap, "outputPerRequest": replyCap, "activeSeconds": int(activeLimit.Seconds()),
	}
}

var errBudget = errors.New("attempt budget exhausted")
var errContent = errors.New("unsupported input content")

type usage struct {
	Requests, Input, Output  int
	Reported                 int
	DurationMS, RelayMS      int64
	ServedModel              string
	PeakTools, FilteredTools int
}

type relay struct {
	usage
	model  string
	token  func(context.Context) (string, error)
	client *http.Client
}

// Rebuild requests. The guest never chooses a URL, headers, provider routing,
// extensions, remote tools or model. Only text coding tasks are supported.
func (r *relay) payload(raw []byte) ([]byte, error) {
	var src map[string]any
	if len(raw) > requestBytes {
		return nil, errBudget
	}
	if json.Unmarshal(raw, &src) != nil || src == nil {
		return nil, errContent
	}
	input, ok := src["input"].([]any)
	if !ok || len(input) == 0 || !textOnly(input) {
		return nil, errContent
	}
	dst := map[string]any{"model": r.model, "stream": true}
	if instructions, ok := src["instructions"].(string); ok {
		dst["instructions"] = instructions
	}
	dst["reasoning"] = map[string]string{"effort": "medium"}
	dst["store"] = false
	dst["include"] = []string{"reasoning.encrypted_content"}
	if tools, ok := src["tools"].([]any); ok {
		var safe, flat []any
		kept := 0
		for _, item := range tools {
			tool, ok := item.(map[string]any)
			if !ok {
				r.FilteredTools++
				continue
			}
			switch tool["type"] {
			case "function", "custom":
				flat = append(flat, tool)
				kept++
			case "namespace":
				children, _ := tool["tools"].([]any)
				var local []any
				for _, child := range children {
					item, _ := child.(map[string]any)
					if item["type"] == "function" || item["type"] == "custom" {
						local = append(local, item)
					}
				}
				if len(local) > 0 {
					tool["tools"] = local
					safe = append(safe, tool)
				}
				kept += len(local)
				r.FilteredTools += len(children) - len(local)
			default:
				r.FilteredTools++
			}
		}
		r.PeakTools = max(r.PeakTools, kept)
		if len(flat) > 0 {
			safe = append(safe, map[string]any{"type": "namespace", "name": "functions", "description": "Local tools", "tools": flat})
		}
		if len(safe) > 0 {
			dst["tools"] = safe
		}
	}
	dst["input"] = input
	return json.Marshal(dst)
}

func textOnly(v any) bool {
	switch x := v.(type) {
	case []any:
		for _, item := range x {
			if !textOnly(item) {
				return false
			}
		}
	case map[string]any:
		switch x["type"] {
		case nil, "input_text", "output_text", "summary_text", "message", "reasoning", "function_call", "function_call_output", "custom_tool_call", "custom_tool_call_output":
		default:
			return false
		}
		for _, key := range []string{"content", "output", "summary"} {
			if !textOnly(x[key]) {
				return false
			}
		}
	}
	return true
}

func (r *relay) exchange(ctx context.Context, raw []byte) ([]byte, error) {
	if r.Requests >= requestCap || r.Input+r.Output >= tokenCap {
		return nil, errBudget
	}
	body, err := r.payload(raw)
	if err != nil {
		return nil, err
	}
	key, err := r.token(ctx)
	if err != nil || key == "" {
		return nil, errors.New("plan sign-in unavailable, reconnect with /provider in Mouse")
	}
	req, err := http.NewRequestWithContext(ctx, "POST", "https://api.openai.com/v1/responses", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	r.Requests++
	res, err := r.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("model service HTTP %d", res.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, responseBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > responseBytes {
		return nil, errors.New("excessive model stream")
	}
	if bytes.Contains(data, []byte(key)) {
		return nil, errors.New("unexpected credential in response")
	}
	return r.clientStream(data)
}

func (r *relay) clientStream(data []byte) ([]byte, error) {
	var stream bytes.Buffer
	var complete bool
	for line := range bytes.SplitSeq(data, []byte("\n")) {
		payload, ok := bytes.CutPrefix(line, []byte("data:"))
		if !ok || bytes.Equal(bytes.TrimSpace(payload), []byte("[DONE]")) {
			continue
		}
		var event struct {
			Type     string
			Error    any
			Response struct {
				Model, Status string
				Output        []json.RawMessage
				Reasoning     struct{ Effort string }
				Usage         struct {
					Input  int `json:"input_tokens"`
					Output int `json:"output_tokens"`
				}
			}
		}
		if json.Unmarshal(payload, &event) != nil || complete || event.Error != nil {
			return nil, errors.New("invalid plan stream")
		}
		switch event.Type {
		case "error", "response.failed", "response.incomplete":
			return nil, errors.New("plan request failed, check model access and usage limits")
		case "response.completed":
			answer := event.Response
			if answer.Model == "" || answer.Model != r.model {
				return nil, errors.New("service did not confirm the requested model")
			}
			if (answer.Status != "" && answer.Status != "completed") || (answer.Reasoning.Effort != "" && answer.Reasoning.Effort != "medium") {
				return nil, errors.New("unexpected plan response")
			}
			in, out := answer.Usage.Input, answer.Usage.Output
			if in <= 0 || out <= 0 {
				return nil, errors.New("missing provider token usage")
			}
			r.ServedModel = answer.Model
			r.Reported++
			r.Input += in
			r.Output += out
			if out > replyCap || r.Input+r.Output > tokenCap {
				return nil, errBudget
			}
			if !validOutput(answer.Output) {
				return nil, errors.New("unsupported model output")
			}
			complete = true
		}
		if err := writeEvent(&stream, event.Type, payload); err != nil {
			return nil, err
		}
	}

	if !complete {
		return nil, errors.New("missing completed plan response")
	}
	return stream.Bytes(), nil
}

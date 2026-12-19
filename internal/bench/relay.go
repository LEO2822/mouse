package bench

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

const (
	requestCap    = 16
	requestBytes  = 384 << 10
	responseBytes = 4 << 20
	tokenCap      = 200000
)

var errBudget = errors.New("attempt budget exhausted")
var errContent = errors.New("unsupported input content")

type usage struct {
	Requests, Input, Output int
	Reported                int
	DurationMS, RelayMS     int64
	CostUSD                 *float64
}

// A partial price must not be reported as the total.
func totalCost(count int, previous, price *float64) *float64 {
	if count == 1 {
		return price
	}
	if previous == nil || price == nil {
		return nil
	}
	total := *previous + *price
	return &total
}

type relay struct {
	usage
	model, key, path string
	client           *http.Client
}

// Rebuild requests. The guest never chooses a URL, headers, provider routing,
// extensions, remote tools or model. Only text coding tasks are supported.
func (r *relay) payload(raw []byte) ([]byte, error) {
	var src map[string]any
	if len(raw) > requestBytes || json.Unmarshal(raw, &src) != nil || src == nil {
		return nil, errBudget
	}
	dst := map[string]any{"model": r.model, "stream": true}
	for _, k := range []string{"messages", "input", "instructions", "system", "tools"} {
		if v, ok := src[k]; ok {
			dst[k] = v
		}
	}
	switch r.path {
	case "/v1/responses":
		dst["reasoning"] = map[string]string{"effort": "medium"}
		dst["max_output_tokens"] = 4096
		dst["store"] = false
		dst["include"] = []string{"reasoning.encrypted_content"}
	case "/v1/messages":
		dst["output_config"] = map[string]string{"effort": "medium"}
		dst["max_tokens"] = 4096
		dst["stream"] = src["stream"] == true
	default:
		return nil, errors.New("unknown protocol")
	}
	if tools, ok := dst["tools"].([]any); ok {
		var safe []any
		for _, item := range tools {
			tool, ok := item.(map[string]any)
			if !ok {
				continue
			}
			switch tool["type"] {
			case "function", "custom":
				safe = append(safe, tool)
			case "namespace":
				children, _ := tool["tools"].([]any)
				var local []any
				for _, child := range children {
					item, _ := child.(map[string]any)
					if item["type"] == "function" || item["type"] == "custom" {
						local = append(local, item)
					}
				}
				if len(local) > 0 && r.path == "/v1/responses" {
					tool["tools"] = local
					safe = append(safe, tool)
				}
			case nil:
				if r.path == "/v1/messages" && tool["input_schema"] != nil {
					safe = append(safe, tool)
				}
			}
		}
		dst["tools"] = safe
	} else {
		delete(dst, "tools")
	}
	for _, key := range []string{"input", "messages", "system"} {
		if !textOnly(dst[key]) {
			return nil, errContent
		}
	}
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
		case nil, "text", "input_text", "output_text", "summary_text", "message", "reasoning", "thinking", "redacted_thinking", "tool_use", "tool_result", "function_call", "function_call_output", "custom_tool_call", "custom_tool_call_output":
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
	req, err := http.NewRequestWithContext(ctx, "POST", "https://openrouter.ai/api"+r.path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+r.key)
	req.Header.Set("Content-Type", "application/json")
	if r.path == "/v1/messages" {
		req.Header.Set("anthropic-version", "2023-06-01")
	}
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
		return nil, errBudget
	}
	if bytes.Contains(data, []byte(r.key)) {
		return nil, errors.New("unexpected credential in response")
	}
	type counts struct {
		Input      int      `json:"input_tokens"`
		Output     int      `json:"output_tokens"`
		Read       int      `json:"cache_read_input_tokens"`
		Created    int      `json:"cache_creation_input_tokens"`
		Prompt     int      `json:"prompt_tokens"`
		Completion int      `json:"completion_tokens"`
		Cost       *float64 `json:"cost"`
	}
	var in, out int
	var price *float64
	for line := range strings.SplitSeq(string(data), "\n") {
		var event struct {
			Error             any
			Type              string
			Usage             counts
			Message, Response struct{ Usage counts }
		}
		if json.Unmarshal([]byte(strings.TrimPrefix(line, "data:")), &event) != nil {
			continue
		}
		if event.Error != nil || event.Type == "response.failed" {
			return nil, errors.New("model service failed")
		}
		for _, u := range []counts{event.Usage, event.Response.Usage, event.Message.Usage} {
			if u.Cost != nil {
				price = u.Cost
			}
			in = max(in, u.Input+u.Read+u.Created, u.Prompt)
			out = max(out, u.Output, u.Completion)
		}
	}
	if in <= 0 || out <= 0 {
		return nil, errors.New("missing provider token usage")
	}
	r.Reported++
	r.CostUSD = totalCost(r.Requests, r.CostUSD, price)
	r.Input += in
	r.Output += out
	if r.Input+r.Output > tokenCap {
		return nil, errBudget
	}
	return data, nil
}

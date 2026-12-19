package bench

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
)

// Only forward fields the clients need. Discard service metadata and SSE comments.
var streamType = regexp.MustCompile(`^response[.][a-z_.]+$`)

func writeEvent(out *bytes.Buffer, kind string, payload []byte) error {
	if !streamType.MatchString(kind) {
		return nil
	}
	fields, err := selectFields(payload, "type", "sequence_number", "item", "item_id", "output_index", "content_index", "summary_index", "part", "delta", "text", "arguments", "response")
	if err != nil {
		return err
	}
	if raw, ok := fields["response"]; ok {
		body, err := selectFields(raw, "id", "status", "model", "output", "usage")
		if err != nil {
			return err
		}
		if usage, ok := body["usage"]; ok && !bytes.Equal(usage, []byte("null")) {
			counts, err := selectFields(usage, "input_tokens", "output_tokens", "total_tokens", "input_tokens_details", "output_tokens_details")
			if err != nil {
				return err
			}
			body["usage"], err = json.Marshal(counts)
			if err != nil {
				return err
			}
		}
		fields["response"], err = json.Marshal(body)
		if err != nil {
			return err
		}
	}
	encoded, err := json.Marshal(fields)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "event: %s\ndata: %s\n\n", kind, encoded)
	if out.Len() > responseBytes {
		return errors.New("excessive model stream")
	}
	return nil
}

func selectFields(raw []byte, allowed ...string) (map[string]json.RawMessage, error) {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil, errors.New("invalid stream object")
	}
	keep := map[string]json.RawMessage{}
	for _, name := range allowed {
		if v, ok := obj[name]; ok {
			keep[name] = v
		}
	}
	return keep, nil
}

// A malformed result invalidates the run before any client can act on it.
func validOutput(output []json.RawMessage) bool {
	usable := false
	for _, raw := range output {
		var item struct {
			Type, Name, Arguments string
			CallID                string `json:"call_id"`
			Content               []struct{ Type, Text, Refusal string }
		}
		if json.Unmarshal(raw, &item) != nil {
			return false
		}
		switch item.Type {
		case "function_call", "custom_tool_call":
			if item.Name == "" || item.CallID == "" {
				return false
			}
			if item.Type == "function_call" {
				var args map[string]json.RawMessage
				if json.Unmarshal([]byte(item.Arguments), &args) != nil || args == nil {
					return false
				}
			}
			usable = true
		case "message":
			for _, p := range item.Content {
				switch p.Type {
				case "output_text":
					usable = usable || p.Text != ""
				case "refusal":
					usable = usable || p.Refusal != ""
				default:
					return false
				}
			}
		case "reasoning":
		default:
			return false
		}
	}
	return usable
}

package agent

import (
	"encoding/json"
	"errors"
	"io"
	"strings"
)

func routerBody(model string, h []Message) object {
	messages := []object{{"role": "system", "content": instructions}}
	for _, m := range h {
		item := object{"role": m.Role, "content": m.Text}
		if m.ResultID != "" {
			item["tool_call_id"] = m.ResultID
		}
		if len(m.Reasoning) > 0 {
			item["reasoning_details"] = m.Reasoning
		}
		if len(m.Calls) > 0 {
			var calls []object
			for _, c := range m.Calls {
				calls = append(calls, object{"id": c.ID, "type": "function", "function": object{"name": c.Name, "arguments": c.Args}})
			}
			item["tool_calls"] = calls
		}
		messages = append(messages, item)
	}
	return object{"model": model, "stream": true, "messages": messages, "tools": []object{{"type": "function", "function": function()}}, "stream_options": object{"include_usage": true}}
}

func routerStream(r io.Reader, emit func(string)) (Message, Usage, error) {
	m := Message{Role: "assistant"}
	var u Usage
	var text strings.Builder
	var details []json.RawMessage
	done := false
	err := stream(r, func(data []byte) error {
		var chunk struct {
			Error json.RawMessage
			Usage *struct {
				In  int `json:"prompt_tokens"`
				Out int `json:"completion_tokens"`
			}
			Choices []struct {
				Finish string `json:"finish_reason"`
				Delta  struct {
					Content string
					Reason  []json.RawMessage `json:"reasoning_details"`
					Calls   []struct {
						ID       string
						Index    int
						Function struct{ Name, Arguments string }
					} `json:"tool_calls"`
				}
			}
		}
		if err := json.Unmarshal(data, &chunk); err != nil {
			return err
		}
		if len(chunk.Error) > 0 && string(chunk.Error) != "null" {
			return errors.New("provider stream failed")
		}
		if chunk.Usage != nil {
			u = Usage{chunk.Usage.In, chunk.Usage.Out}
		}
		for _, c := range chunk.Choices {
			if done {
				return errors.New("unexpected extra choice")
			}
			d := c.Delta
			if d.Content != "" {
				text.WriteString(d.Content)
				emit(d.Content)
			}
			details = append(details, d.Reason...)
			for _, part := range d.Calls {
				if part.Index < 0 || part.Index >= 32 {
					return errors.New("invalid tool index")
				}
				for len(m.Calls) <= part.Index {
					m.Calls = append(m.Calls, Call{})
				}
				call := &m.Calls[part.Index]
				if part.ID != "" {
					call.ID = part.ID
				}
				if part.Function.Name != "" {
					call.Name = part.Function.Name
				}
				if len(call.Args)+len(part.Function.Arguments) > 65536 {
					return errors.New("command too large")
				}
				call.Args += part.Function.Arguments
			}
			switch c.Finish {
			case "":
			case "stop", "tool_calls":
				done = true
			default:
				return errors.New("model stopped before completing its response")
			}
		}
		return nil
	})
	m.Text = text.String()
	if len(details) > 0 {
		m.Reasoning, _ = json.Marshal(details)
	}
	if err == nil && !done {
		err = io.ErrUnexpectedEOF
	}
	return m, u, err
}

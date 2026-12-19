package agent

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"

	"mouse/internal/auth"
)

func (p Provider) Complete(ctx context.Context, h []Message, send func(Event)) (Message, Usage, error) {
	return p.complete(ctx, h, send, false)
}

func (p Provider) complete(ctx context.Context, h []Message, send func(Event), compact bool) (Message, Usage, error) {
	var key string
	if benchmarkGuest != "1" {
		var err error
		key, err = p.Store.Token(ctx, p.Name)
		if err != nil {
			return Message{}, Usage{}, err
		}
	}
	path, body := p.requestBody(h, compact)
	parse := routerStream
	if p.Name == auth.Chat {
		parse = chatStream
	}
	r, err := p.openStream(ctx, path, key, body, send)
	if err != nil {
		return Message{}, Usage{}, err
	}
	defer r.Close()
	stop := context.AfterFunc(ctx, func() { r.Close() })
	defer stop()
	msg, u, err := parse(r, func(s string) { send(Event{Delta: s}) })
	if ctx.Err() != nil {
		return Message{Role: "assistant", Text: msg.Text}, u, ctx.Err()
	}
	if err == nil && strings.TrimSpace(msg.Text) == "" && len(msg.Calls) == 0 {
		err = errors.New("empty model reply")
	}
	for _, c := range msg.Calls {
		if c.ID == "" || c.Name != "bash" {
			return Message{}, u, errors.New("unexpected tool request")
		}
	}
	return msg, u, err
}

func (p Provider) requestBody(h []Message, compact bool) (string, object) {
	path, build := "/chat/completions", routerBody
	if p.Name == auth.Chat {
		path, build = "/responses", chatBody
	}
	body := build(p.Model, h)
	if p.Effort != "" {
		body["reasoning"] = object{"effort": p.Effort}
	}
	if compact {
		delete(body, "tools")
		if p.Name == auth.Chat {
			body["instructions"] = summaryPrompt
		} else {
			body["messages"].([]object)[0]["content"] = summaryPrompt
		}
	}
	return path, body
}

func chatBody(model string, h []Message) object {
	var input []any
	for _, m := range h {
		switch {
		case m.ResultID != "":
			input = append(input, object{"type": "function_call_output", "call_id": m.ResultID, "output": m.Text})
		case len(m.Items) > 0:
			for _, item := range m.Items {
				input = append(input, item)
			}
		default:
			input = append(input, object{"role": m.Role, "content": m.Text})
		}
	}
	tool := function()
	tool["type"] = "function"
	return object{"model": model, "instructions": instructions, "input": input, "stream": true, "store": false, "include": []string{"reasoning.encrypted_content"}, "tools": []object{{"type": "namespace", "name": "local", "description": "Local shell", "tools": []object{tool}}}}
}

func chatStream(r io.Reader, emit func(string)) (Message, Usage, error) {
	m := Message{Role: "assistant"}
	var u Usage
	var text strings.Builder
	done := false
	err := stream(r, func(data []byte) error {
		var e struct {
			Type, Delta string
			Response    struct {
				Output []json.RawMessage
				Usage  struct {
					In  int `json:"input_tokens"`
					Out int `json:"output_tokens"`
				}
			}
		}
		if err := json.Unmarshal(data, &e); err != nil {
			return err
		}
		switch e.Type {
		case "response.output_text.delta", "response.refusal.delta":
			text.WriteString(e.Delta)
			emit(e.Delta)
		case "error", "response.failed", "response.incomplete":
			return errors.New("ChatGPT could not finish. Check plan usage and model access")
		case "response.completed":
			if done {
				return errors.New("duplicate completion")
			}
			done = true
			u = Usage{e.Response.Usage.In, e.Response.Usage.Out}
			m.Items = e.Response.Output
			for _, raw := range m.Items {
				var item struct {
					Type, Name, Arguments, Namespace string
					ID                               string `json:"call_id"`
				}
				if err := json.Unmarshal(raw, &item); err != nil {
					return err
				}
				if item.Type == "function_call" {
					if item.Namespace != "" && item.Namespace != "local" {
						return errors.New("unexpected tool namespace")
					}
					m.Calls = append(m.Calls, Call{item.ID, item.Name, item.Arguments})
				}
			}
		}
		return nil
	})
	if err == nil && !done {
		err = io.ErrUnexpectedEOF
	}
	m.Text = text.String()
	return m, u, err
}

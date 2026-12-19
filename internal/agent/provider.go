package agent

import (
	"bufio"
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"time"

	"mouse/internal/auth"
)

type Provider struct {
	Limits                 Limits
	Window, PreviousTokens int
	Name, Model, Effort    string
	Store                  auth.Store
}
type Model struct {
	ID, Label string
	Efforts   []string
	Context   int
}
type object = map[string]any
type Call struct{ ID, Name, Args string }
type Message struct {
	Role, Text, ResultID string
	Calls                []Call
	Items                []json.RawMessage
	Reasoning            json.RawMessage
}
type Usage struct{ In, Out int }

//go:embed system.md
var instructions string

func function() object {
	return object{
		"name": "bash", "description": "Execute a Bash command in the working directory", "strict": true,
		"parameters": object{
			"type": "object",
			"properties": object{
				"command":          object{"type": "string"},
				"independent_read": object{"type": "boolean", "description": "True only for read-only checks that can run concurrently with other reads. False for writes, dependencies or uncertainty."},
			},
			"required": []string{"command", "independent_read"}, "additionalProperties": false,
		},
	}
}

var httpClient = &http.Client{Timeout: 5 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// Only the isolated Linux benchmark executable sets this at link time.
var benchmarkGuest string

func (p Provider) request(ctx context.Context, path, key string, body object) (io.ReadCloser, error) {
	base := "https://openrouter.ai/api/v1"
	if p.Name == auth.Chat {
		base = "https://api.openai.com/v1"
	}
	if benchmarkGuest == "1" {
		base, key = "http://127.0.0.1:8123/v1", "offline"
	}
	method := "GET"
	var reader io.Reader
	if body != nil {
		method = "POST"
		data, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, base+path, reader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	if body != nil {
		req.Header.Set("Accept", "text/event-stream")
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != 200 {
		resp.Body.Close()
		switch resp.StatusCode {
		case 401, 403:
			return nil, auth.ErrLogin
		case 402:
			return nil, errors.New("provider requires more credits")
		case 408, 429, 500, 502, 503, 504:
			return nil, temporaryError{fmt.Errorf("%s: %s", p.Name, resp.Status), resp.Header.Get("Retry-After")}
		}
		return nil, fmt.Errorf("%s %s: %s", p.Name, path, resp.Status)
	}
	return resp.Body, nil
}

func (p Provider) Models(ctx context.Context, key string) ([]Model, error) {
	if p.Name == auth.Router {
		b, e := p.request(ctx, "/key", key, nil)
		if e != nil {
			return nil, e
		}
		b.Close()
	}
	b, e := p.request(ctx, "/models", key, nil)
	if e != nil {
		return nil, e
	}
	defer b.Close()
	var list struct {
		Data []struct {
			ID        string
			Context   int      `json:"context_length"`
			Params    []string `json:"supported_parameters"`
			Reasoning struct {
				Efforts   json.RawMessage `json:"supported_efforts"`
				Mandatory bool            `json:"mandatory"`
			} `json:"reasoning"`
		}
		Models []struct {
			Slug, Visibility string
			Levels           []struct {
				Effort string `json:"effort"`
			} `json:"supported_reasoning_levels"`
			Label   string `json:"display_name"`
			Context int    `json:"context_window"`
		}
	}
	if e = json.NewDecoder(io.LimitReader(b, 16<<20)).Decode(&list); e != nil {
		return nil, e
	}
	var models []Model
	for _, m := range list.Data {
		if m.ID != "" && slices.Contains(m.Params, "tools") {
			var supported []string
			if string(m.Reasoning.Efforts) == "null" {
				supported = effortLevels
			} else if len(m.Reasoning.Efforts) > 0 {
				if json.Unmarshal(m.Reasoning.Efforts, &supported) != nil {
					supported = nil
				}
			}
			models = append(models, Model{ID: m.ID, Label: m.ID, Context: m.Context, Efforts: orderedEfforts(supported, m.Reasoning.Mandatory)})
		}
	}
	for _, m := range list.Models {
		if m.Visibility == "list" && m.Slug != "" {
			var supported []string
			for _, level := range m.Levels {
				supported = append(supported, level.Effort)
			}
			models = append(models, Model{ID: m.Slug, Label: m.Label, Context: m.Context, Efforts: orderedEfforts(supported, false)})
		}
	}
	if len(models) == 0 {
		return nil, errors.New("no available models with tool support")
	}
	return models, nil
}

var effortLevels = []string{"none", "minimal", "low", "medium", "high", "xhigh", "max"}

// orderedEfforts sorts known levels; levels Mouse does not know yet (such as "ultra") follow in provider order.
func orderedEfforts(supported []string, mandatory bool) []string {
	var out []string
	for _, level := range effortLevels {
		if (level != "none" || !mandatory) && slices.Contains(supported, level) {
			out = append(out, level)
		}
	}
	for _, level := range supported {
		if level != "" && !slices.Contains(out, level) && !slices.Contains(effortLevels, level) {
			out = append(out, level)
		}
	}
	return out
}

func stream(r io.Reader, consume func([]byte) error) error {
	s := bufio.NewScanner(io.LimitReader(r, 32<<20))
	s.Buffer(nil, 4<<20)
	for s.Scan() {
		data, ok := bytes.CutPrefix(s.Bytes(), []byte("data:"))
		if !ok {
			continue
		}
		data = bytes.TrimSpace(data)
		if bytes.Equal(data, []byte("[DONE]")) {
			break
		}
		if len(data) > 0 {
			if err := consume(data); err != nil {
				return err
			}
		}
	}
	return s.Err()
}

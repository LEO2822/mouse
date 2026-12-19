package bench

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

func TestPilotVM(t *testing.T) {
	if os.Getenv("MOUSE_VM_TEST") != "1" {
		t.Skip("needs prepared benchmark binaries")
	}
	client := &http.Client{Transport: transport(func(req *http.Request) (*http.Response, error) {
		body, _ := io.ReadAll(req.Body)
		for name := range paths {
			if req.URL.Path == "/v1/responses" && identifies(name, body) {
				index := 0
				if bytes.Contains(body, []byte("return sum(xs)")) {
					index = 1
				}
				data := fake[name][index]
				if name == "codex" {
					data = strings.ReplaceAll(data, `"input_tokens":100`, `"input_tokens":101`)
					data = strings.ReplaceAll(data, `"total_tokens":105`, `"total_tokens":106`)
				}
				time.Sleep(35 * time.Millisecond)
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(data))}, nil
			}
		}
		t.Fatal("unknown protocol")
		return nil, nil
	})}
	var log bytes.Buffer
	sum := task{"smoke", "Return the sum.", func(xs []int) int {
		n := 0
		for _, x := range xs {
			n += x
		}
		return n
	}}
	scores, err := run(t.Context(), relay{token: testToken, model: "test", client: client}, []task{sum}, 3, "../../dist/bench", &log, os.Stderr)
	if err != nil {
		t.Fatalf("%v %.600s", err, log.String())
	}
	for name, tokens := range map[string]int{"mouse": 630, "codex": 636, "claude": 339} {
		s := scores[name]
		if s.Passed != 3 || s.Attempts != 3 || s.Tokens != tokens || s.DurationMS-s.ActiveMS < 210 {
			t.Fatalf("%+v %.800s", scores, log.String())
		}
	}
	records := json.NewDecoder(&log)
	for round := range 3 {
		var seed uint64
		for i := range agents {
			var a attempt
			if err := records.Decode(&a); err != nil {
				t.Fatal(err)
			}
			if i != 0 && a.Seed != seed || a.Agent != agents[(round+i)%3] || a.Requests != 2 || a.Round != round+1 || a.SourceSHA256 == "" {
				t.Fatal(a)
			}
			seed = a.Seed
		}
	}
}

func TestNoImplicitLiveRun(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("OPENROUTER_API_KEY", "ignored")
	if _, err := Run(t.Context(), "fixed", "unused", true, io.Discard, io.Discard); err == nil || !strings.Contains(err.Error(), "/provider") {
		t.Fatal("missing plan should fail before staging", err)
	}
	for _, model := range []string{"test/model:online", "test/model", "auto", "", "bad\nmodel"} {
		scores, err := Run(t.Context(), model, "unused", false, io.Discard, io.Discard)
		if scores != nil || err == nil || !strings.Contains(err.Error(), "fixed plan model") {
			t.Fatal(model, err)
		}
	}
}

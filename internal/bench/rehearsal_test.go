package bench

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// This is a deterministic test of the scoreboard, never a model ranking.
func TestFullRehearsalVM(t *testing.T) {
	if os.Getenv("MOUSE_FULL_REHEARSAL") != "1" {
		t.Skip("opt-in 90-attempt offline rehearsal")
	}
	ref, err := os.ReadFile("testdata/references.py")
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	client := &http.Client{Transport: transport(func(req *http.Request) (*http.Response, error) {
		step := calls % 2
		index := calls / 2
		calls++
		if index >= 90 {
			t.Fatal("extra request")
		}
		task := suite[(index/3)%10]
		body, _ := io.ReadAll(req.Body)
		if step == 0 && !bytes.Contains(body, []byte(task.spec)) {
			t.Fatalf("attempt %d: wrong task", index)
		}
		for name := range paths {
			if req.URL.Path != "/v1/responses" || !identifies(name, body) {
				continue
			}
			script := string(ref) + "\nsolve = " + task.name
			if index%3 == 0 {
				script = "def solve(xs): return 0"
			}
			command := "echo " + base64.StdEncoding.EncodeToString([]byte(script)) + " | base64 -d > solution.py"
			event := strings.ReplaceAll(fake[name][step], "echo 'def solve(xs): return sum(xs)' > solution.py", command)
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(event))}, nil
		}
		return nil, fmt.Errorf("unexpected endpoint %s", req.URL.Path)
	})}
	var records bytes.Buffer
	scores, err := run(t.Context(), relay{token: testToken, model: "test", client: client}, suite, 3, "../../dist/bench", &records, os.Stderr)
	if err != nil {
		t.Fatal(err)
	}
	if calls != 180 {
		t.Fatalf("got %d requests", calls)
	}
	report, err := Inspect(bytes.NewReader(records.Bytes()))
	if err != nil || report.Pilot || len(report.Trials) != 90 {
		t.Fatalf("rehearsal audit: %v, %d rows", err, len(report.Trials))
	}
	dec := json.NewDecoder(&records)
	var seed uint64
	for i := range 90 {
		var a attempt
		if err := dec.Decode(&a); err != nil {
			t.Fatal(err)
		}
		round, task, position := i/30, i/3%10, i%3
		expected := "pass"
		if position == 0 {
			seed = a.Seed
			expected = "fail"
		}
		if a.Agent != agents[(round+task+position)%3] || a.Round != round+1 || a.Task != suite[task].name || a.Seed != seed || a.Status != expected || a.Requests != 2 {
			t.Errorf("attempt %d: %s %s %s %q", i, a.Agent, a.Task, a.Status, a.Detail)
		}
		if a.PeakTools != report.Trials[i].PeakTools || (a.Agent == "mouse" && a.PeakTools != 1) || (a.Agent != "mouse" && a.PeakTools < 2) {
			t.Errorf("attempt %d: unexpected tool count %d for %s", i, a.PeakTools, a.Agent)
		}
	}
	for _, name := range agents {
		s := scores[name]
		if s.Passed != 20 || s.Attempts != 30 || s.Tokens == 0 || s.ActiveMS <= 0 || s.ActiveMS > s.DurationMS {
			t.Errorf("unexpected totals for %s: %+v", name, s)
		}
	}
}

func TestAttemptCutoffsVM(t *testing.T) {
	if os.Getenv("MOUSE_VM_TEST") != "1" {
		t.Skip("needs Apple Container and Linux binaries")
	}
	bin, err := filepath.Abs("../../dist/bench")
	if err != nil {
		t.Fatal(err)
	}
	for _, reason := range []error{errTimeout, errBudget, errContent, context.Canceled} {
		t.Run(reason.Error(), func(t *testing.T) {
			ctx, cancel := context.WithCancelCause(t.Context())
			defer cancel(nil)
			r := relay{token: testToken, model: "test"}
			r.client = &http.Client{Transport: transport(func(req *http.Request) (*http.Response, error) {
				if reason != errBudget {
					cancel(reason)
					return nil, ctx.Err()
				}
				data := `data: {"type":"response.completed","response":{"model":"test","usage":{"input_tokens":200000,"output_tokens":10}}}`
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(data))}, nil
			})}
			a := attempt{Agent: "mouse", Prompt: "solve"}
			err := a.evaluate(ctx, &r, bin, nil)
			if reason == context.Canceled || reason == errContent {
				if !errors.Is(err, reason) {
					t.Fatal(err)
				}
			} else if err != nil || a.Status != "fail" || !strings.HasPrefix(a.Detail, reason.Error()) {
				t.Fatal(a, err)
			}
		})
	}
}

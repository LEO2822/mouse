package agent

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func (d *directions) bash(ctx context.Context, dir, mode, cmd string, send func(Event)) (string, bool) {
	args, _ := json.Marshal(bashInput{Command: cmd})
	var turn Turn
	if err := d.commands(ctx, dir, mode, []Call{{ID: "one", Args: string(args)}}, &turn, send); err != nil {
		return err.Error(), false
	}
	return turn.Messages[0].Text, turn.Runs == 1
}

func TestBash(t *testing.T) {
	d := t.TempDir()
	no := func(e Event) {
		if e.Approval != nil {
			e.Approval <- false
		}
	}
	ctx := context.Background()
	if _, ran := new(directions).bash(ctx, d, Restricted, "touch marker", no); ran {
		t.Fatal("ran denied command")
	}
	t.Setenv("OPENROUTER_API_KEY", "fake")
	out, ran := new(directions).bash(ctx, d, Full, "echo \"$OPENROUTER_API_KEY\"; exit 4", no)
	if !ran || strings.Contains(out, "fake") || !strings.HasPrefix(out, "exit status 4") {
		t.Fatal(out)
	}
	raw, err := run(ctx, d, "printf '%40000s' x", false, "")
	if text := raw.String(); err != nil || len(text) > maxOutput+100 || !strings.Contains(text, "clipped") {
		t.Fatal(len(text), err)
	}
	short, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
	defer cancel()
	if _, e := run(short, d, "sleep 10 & wait", false, ""); e != context.DeadlineExceeded {
		t.Fatal(e)
	}
}

func TestOutputKeepsLateErrors(t *testing.T) {
	full := strings.Repeat("01234567", maxOutput/8)
	var b output
	b.Write([]byte(full))
	if b.String() != full {
		t.Fatal("changed output at the limit")
	}
	all := full + "failure near the end\n"
	for _, chunk := range []int{1, 1023, maxOutput - 7, len(all)} {
		var out output
		for i := 0; i < len(all); i += chunk {
			out.Write([]byte(all[i:min(i+chunk, len(all))]))
		}
		got := out.String()
		if len(got) > maxOutput || !strings.HasPrefix(got, all[:outputHead]) ||
			!strings.HasSuffix(got, all[len(all)-outputTail:]) || !strings.Contains(got, "20501 bytes omitted") {
			t.Fatalf("incorrect clipping with chunk size %d", chunk)
		}
	}
}

func TestBashReportsPipelineFailure(t *testing.T) {
	out, err := run(t.Context(), t.TempDir(), "(printf '%70000s' x; echo failure; exit 7) | cat", false, "")
	if text := out.String(); err == nil || err.Error() != "exit status 7" || !strings.HasSuffix(text, "failure\n") {
		t.Fatalf("missing last error, length %d, status %v", len(text), err)
	}
}

func TestShellEnvironment(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "project with spaces")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	init := filepath.Join(dir, "init.sh")
	if err := os.WriteFile(init, []byte("echo unexpected"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BASH_ENV", init)
	t.Setenv("OpenAI_Api_Key", "do-not-inherit")
	t.Setenv("mouse_LOG_DIR", "wrong")
	out, err := run(t.Context(), dir, `test -n "$BASH_VERSION" && test -z "$OpenAI_Api_Key$mouse_LOG_DIR" &&
		printf 'a b\n' > "two words" && grep 'a b' "$MOUSE_LOG_DIR/two words"`, false, dir)
	if err != nil || out.String() != "a b\n" {
		t.Fatalf("incorrect shell setup: %v, %q", err, out.String())
	}
}

func TestIsolation(t *testing.T) {
	if !isolation() {
		t.Skip("macOS only")
	}
	root := t.TempDir()
	d := filepath.Join(root, "workspace")
	if err := os.Mkdir(d, 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"outside", "workspace/inside"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("test"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	ctx := context.Background()
	out, e := run(ctx, d, "cat inside", true, "")
	if strings.Contains(out.String(), "sandbox_apply: Operation not permitted") {
		t.Skip("nested sandbox")
	}
	if e != nil || out.String() != "test" {
		t.Fatal(e, out.String())
	}
	t.Setenv("TMPDIR", root)
	var logs commandLogs
	name, err := logs.save([]byte("saved"))
	if err != nil {
		t.Fatal(err)
	}
	path := `"$MOUSE_LOG_DIR/` + name + `"`
	out, e = run(ctx, d, "cat "+path, true, logs.dir)
	if e != nil || out.String() != "saved" {
		t.Fatal(e, out.String())
	}
	for _, cmd := range []string{"echo write > inside", "cat ../outside", "touch new", "echo write > " + path} {
		if _, err := run(ctx, d, cmd, true, logs.dir); err == nil {
			t.Fatal("sandbox allowed", cmd)
		}
	}
	asked := false
	_, ran := new(directions).bash(ctx, d, Auto, "echo write > inside", func(e Event) {
		if e.Approval != nil {
			asked = true
			e.Approval <- false
		}
	})
	if !asked || ran {
		t.Fatal("did not ask before switching out of sandbox")
	}
	if b, _ := os.ReadFile(filepath.Join(d, "inside")); string(b) != "test" {
		t.Fatal("unexpected write")
	}
	_, ran = new(directions).bash(ctx, d, Auto, "echo write > inside", func(e Event) {
		if e.Approval != nil {
			e.Approval <- true
		}
	})
	if b, _ := os.ReadFile(filepath.Join(d, "inside")); !ran || string(b) != "write\n" {
		t.Fatal("approved command did not run")
	}
}

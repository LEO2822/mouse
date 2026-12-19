package agent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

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
	out, err := run(ctx, d, "printf '%40000s' x", false)
	if err != nil || len(out) > maxOutput+100 || !strings.Contains(out, "clipped") {
		t.Fatal(len(out), err)
	}
	short, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
	defer cancel()
	if _, e := run(short, d, "sleep 10 & wait", false); e != context.DeadlineExceeded {
		t.Fatal(e)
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
	out, e := run(ctx, d, "cat inside", true)
	if strings.Contains(out, "sandbox_apply: Operation not permitted") {
		t.Skip("nested sandbox")
	}
	if e != nil || out != "test" {
		t.Fatal(e, out)
	}
	for _, cmd := range []string{"echo write > inside", "cat ../outside", "touch new"} {
		if _, err := run(ctx, d, cmd, true); err == nil {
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

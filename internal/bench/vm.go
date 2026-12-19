package bench

import (
	"bytes"
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"time"
	"unicode/utf8"
)

const image = "docker.io/library/python@sha256:608ead88b4be5e5f73e861b3fc7cc07076c9565a907051140a252e4d7be36534"
const maxSource = 64 << 10

//go:embed grade.py
var gradeScript string

func virtualMachine(ctx context.Context, script string, extra ...string) (*exec.Cmd, func() error) {
	name := "mouse-" + strings.ToLower(rand.Text())
	args := []string{"run", "--rm", "--name", name, "--progress", "none", "--network", "none", "--no-dns",
		"--cpus", "4", "--memory", "4G", "--read-only", "--tmpfs", "/tmp:size=256m", "--user", "1000:1000", "--cap-drop", "ALL", "-i"}
	args = append(args, extra...)
	args = append(args, image, "python3", "-I", "-B", "-c", script)
	cmd := exec.CommandContext(ctx, "container", args...)
	cmd.WaitDelay = 2 * time.Second
	return cmd, func() error {
		if cmd.Process == nil || cmd.ProcessState != nil && cmd.ProcessState.Success() {
			return nil
		}
		cleanup, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		b, err := exec.CommandContext(cleanup, "container", "delete", "--force", name).CombinedOutput()
		if err != nil && !bytes.Contains(b, []byte("not found")) && !bytes.Contains(b, []byte("notFound")) {
			return fmt.Errorf("check cleanup of %s: %w", name, err)
		}
		return nil
	}
}

// The VM sees inputs only. A submission cannot award itself a pass.
func grade(ctx context.Context, source string, cases []sample) (bool, error) {
	if len(source) == 0 || len(source) > maxSource || !utf8.ValidString(source) || len(cases) == 0 {
		return false, nil
	}
	inputs := make([]json.RawMessage, len(cases))
	var want bytes.Buffer
	for i, c := range cases {
		inputs[i] = json.RawMessage(c.input)
		fmt.Fprintln(&want, c.want)
	}
	payload, err := json.Marshal([]any{source, inputs})
	if err != nil {
		return false, err
	}
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	cmd, cleanup := virtualMachine(ctx, gradeScript)
	cmd.Stdin = bytes.NewReader(payload)
	var out, diagnostic bounded
	cmd.Stdout, cmd.Stderr = &out, &diagnostic
	err = cmd.Run()
	if e := cleanup(); e != nil {
		return false, e
	}
	if ctx.Err() != nil {
		return false, ctx.Err()
	}
	if err != nil || !bytes.HasPrefix(out.data, []byte("ready\n")) {
		return false, fmt.Errorf("grading VM: %v %.500q", err, diagnostic.data)
	}
	return !out.overflow && bytes.Equal(out.data[len("ready\n"):], want.Bytes()), nil
}

type bounded struct {
	data     []byte
	overflow bool
}

func (b *bounded) Write(p []byte) (int, error) {
	n := min(len(p), maxSource-len(b.data))
	b.data = append(b.data, p[:n]...)
	b.overflow = b.overflow || n < len(p)
	return len(p), nil
}

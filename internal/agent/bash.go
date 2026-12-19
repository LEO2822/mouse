package agent

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
)

const (
	Restricted = "restricted"
	Auto       = "auto"
	Full       = "full access"
	maxOutput  = 32 << 10
	sandbox    = "/usr/bin/sandbox-exec"
	readOnly   = `(version 1)
(deny default)
(import "system.sb")
(allow process-exec process-fork sysctl-read file-read-metadata)
(allow file-read* (subpath "/bin") (subpath "/usr/bin") (literal "/dev/null") (subpath (param "ROOT")))`
)

type output struct {
	Buffer    bytes.Buffer
	truncated bool
}

func (o *output) Write(p []byte) (int, error) {
	n := len(p)
	if n > maxOutput-o.Buffer.Len() {
		p = p[:maxOutput-o.Buffer.Len()]
		o.truncated = true
	}
	o.Buffer.Write(p)
	return n, nil
}

func isolation() bool {
	if runtime.GOOS != "darwin" {
		return false
	}
	_, err := os.Stat(sandbox)
	return err == nil
}

func run(ctx context.Context, dir, command string, isolated bool) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	args := []string{"/bin/bash", "--noprofile", "--norc", "-c", command}
	if isolated {
		root, err := filepath.EvalSymlinks(dir)
		if err != nil {
			return "", err
		}
		args = append([]string{sandbox, "-p", readOnly, "-D", "ROOT=" + root}, args...)
	}
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Dir = dir
	cmd.Env = []string{"PATH=/usr/bin:/bin", "LANG=en_US.UTF-8", "TERM=dumb", "HOME=" + dir}
	if !isolated {
		cmd.Env = nil
		for _, pair := range os.Environ() {
			if !strings.HasPrefix(pair, "OPENROUTER_API_KEY=") && !strings.HasPrefix(pair, "OPENAI_API_KEY=") {
				cmd.Env = append(cmd.Env, pair)
			}
		}
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = time.Second
	var buf output
	cmd.Stdout, cmd.Stderr = &buf, &buf
	err := cmd.Run()
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if buf.truncated {
		buf.Buffer.WriteString("\n[output clipped at 32 KiB]")
	}
	return buf.Buffer.String(), err
}

func (d *directions) bash(ctx context.Context, dir, mode, cmd string, send func(Event)) (string, bool) {
	ask := func() bool {
		answer := make(chan bool, 1)
		send(Event{Command: cmd, Approval: answer})
		select {
		case d.next = <-d.inbox:
			return false
		case ok := <-answer:
			return ok
		case <-ctx.Done():
			return false
		}
	}
	isolated := mode == Auto && isolation()
	if !isolated && mode != Full && !ask() {
		return "Denied by user. Do not retry.", false
	}
	if ctx.Err() != nil {
		return "Stopped", false
	}
	send(Event{Command: cmd})
	out, err := d.execute(ctx, dir, cmd, isolated)
	if isolated && err != nil && ctx.Err() == nil && (strings.Contains(out, "Operation not permitted") || strings.Contains(out, "Permission denied")) {
		if !ask() || ctx.Err() != nil {
			return "Denied outside the read-only sandbox. Do not retry.", false
		}
		send(Event{Command: cmd})
		out, err = d.execute(ctx, dir, cmd, false)
		isolated = false
	}
	if d.next.Text != "" {
		return "Running in the background. Do not repeat the command.", true
	}
	return commandResult(out, err, isolated), true
}
func commandResult(out string, err error, isolated bool) string {
	status := "exit 0"
	if err != nil {
		status = err.Error()
		if isolated {
			status += " (read-only sandbox, no network)"
		}
		if errors.Is(err, context.DeadlineExceeded) {
			status = "timed out after 2 minutes"
		}
	}
	return fmt.Sprintf("%s\n%s", status, out)
}

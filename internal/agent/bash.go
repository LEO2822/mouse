package agent

import (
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
	data []byte
	size int
}

const (
	outputHead = 8 << 10
	outputTail = 4 << 10
)

func (o *output) Write(p []byte) (int, error) {
	n := len(p)
	o.size += n
	keep := min(n, maxOutput-len(o.data))
	o.data = append(o.data, p[:keep]...)
	if rest := p[keep:]; len(rest) > 0 {
		// Reuse the end of the full buffer for late diagnostics.
		tail := o.data[maxOutput-outputTail:]
		if len(rest) >= len(tail) {
			copy(tail, rest[len(rest)-len(tail):])
		} else {
			copy(tail, tail[len(rest):])
			copy(tail[len(tail)-len(rest):], rest)
		}
	}
	return n, nil
}

func (o *output) String() string {
	if o.size <= maxOutput {
		return string(o.data)
	}
	return fmt.Sprintf("%s\n[output clipped: %d bytes omitted. Narrow the command for details.]\n%s",
		o.data[:outputHead], o.size-outputHead-outputTail, o.data[maxOutput-outputTail:])
}

func isolation() bool {
	if runtime.GOOS != "darwin" {
		return false
	}
	_, err := os.Stat(sandbox)
	return err == nil
}

func run(ctx context.Context, dir, command string, isolated bool) (output, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	args := []string{"/bin/bash", "--noprofile", "--norc", "-o", "pipefail", "-c", command}
	if isolated {
		root, err := filepath.EvalSymlinks(dir)
		if err != nil {
			return output{}, err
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
		return output{}, ctx.Err()
	}
	return buf, err
}

func (d *directions) ask(ctx context.Context, cmd string, send func(Event)) bool {
	answer := make(chan bool, 1)
	send(Event{Command: cmd, Approval: answer})
	select {
	case d.next = <-d.inbox:
		return false
	case ok := <-answer:
		return ok && ctx.Err() == nil
	case <-ctx.Done():
		return false
	}
}

func (d *directions) finishJob(ctx context.Context, dir string, j job, send func(Event)) (string, bool) {
	for !d.pending() {
		var r commandOutput
		select {
		case r = <-j.done:
		case d.next = <-d.inbox:
			continue
		}
		denied := j.isolated && r.err != nil && r.permissionDenied()
		if !denied || ctx.Err() != nil {
			return r.result(j.isolated), true
		}
		if !d.ask(ctx, j.command, send) {
			return "Denied outside the read-only sandbox. Do not retry.", false
		}
		send(Event{Command: j.command})
		j = startJob(ctx, dir, j.command, false)
	}
	d.jobs = append(d.jobs, j)
	return "Running in the background. Do not repeat the command.", true
}

func (o *output) permissionDenied() bool {
	text := o.String()
	return strings.Contains(text, "Operation not permitted") || strings.Contains(text, "Permission denied")
}

func (r commandOutput) result(isolated bool) string {
	status := "exit 0"
	if err := r.err; err != nil {
		status = err.Error()
		if isolated {
			status += " (read-only sandbox, no network)"
		}
		if errors.Is(err, context.DeadlineExceeded) {
			status = "timed out after 2 minutes"
		}
	}
	return fmt.Sprintf("%s\n%s", status, r.String())
}

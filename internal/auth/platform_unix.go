//go:build !windows

package auth

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"syscall"
)

func lockAccount(f *os.File) error {
	return syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
}

func openBrowser(ctx context.Context, uri string) error {
	browser := "xdg-open"
	if runtime.GOOS == "darwin" {
		browser = "/usr/bin/open"
	}
	return exec.CommandContext(ctx, browser, uri).Run()
}

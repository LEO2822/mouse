package auth

import (
	"context"
	"os"

	"golang.org/x/sys/windows"
)

func lockAccount(f *os.File) error {
	return windows.LockFileEx(windows.Handle(f.Fd()),
		windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY,
		0, 1, 0, &windows.Overlapped{})
}

func openBrowser(ctx context.Context, uri string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	url, err := windows.UTF16PtrFromString(uri)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, nil, url, nil, nil, windows.SW_SHOWNORMAL)
}

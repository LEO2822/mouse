package agent

import (
	"fmt"
	"os"
	"path/filepath"
)

const (
	maxLog      = 1 << 20
	previewEdge = 1 << 10
)

// Only the turn's result collector creates logs. Workers get a snapshot of dir.
type commandLogs struct{ dir string }

func (l *commandLogs) preview(o *output) string {
	if o.size <= maxOutput || o.size > maxLog {
		return o.String()
	}
	name, err := l.save(o.data)
	if err != nil {
		return o.String()
	}
	return fmt.Sprintf("%s\n[output clipped: %d bytes omitted. Full output saved at \"$MOUSE_LOG_DIR/%s\". Search it with Bash if needed this turn.]\n%s",
		o.data[:previewEdge], o.size-2*previewEdge, name, o.data[o.size-previewEdge:])
}

func (l *commandLogs) save(data []byte) (string, error) {
	if l.dir == "" {
		base, err := filepath.EvalSymlinks(os.TempDir())
		if err != nil {
			return "", err
		}
		if !filepath.IsAbs(base) {
			return "", os.ErrInvalid
		}
		l.dir, err = os.MkdirTemp(base, "mouse-logs-")
		if err != nil {
			return "", err
		}
	}
	f, err := os.CreateTemp(l.dir, "output-*.txt")
	if err != nil {
		return "", err
	}
	_, err = f.Write(data)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(f.Name())
		return "", err
	}
	return filepath.Base(f.Name()), nil
}

func (l *commandLogs) close() error {
	if l.dir == "" {
		return nil
	}
	return os.RemoveAll(l.dir)
}

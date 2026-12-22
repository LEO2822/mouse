package agent

import (
	"bytes"
	"context"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"mouse/internal/auth"
)

func setLogTemp(t *testing.T, root string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Setenv("TMP", root)
	} else {
		t.Setenv("TMPDIR", root)
	}
}

func TestLogBoundaries(t *testing.T) {
	root := t.TempDir()
	setLogTemp(t, root)
	raw := bytes.Repeat([]byte("abc\x00def\n"), maxLog/8+1)
	for _, n := range []int{maxOutput, maxOutput + 1, maxLog, maxLog + 1} {
		var o output
		for i := 0; i < n; i += 513 {
			o.Write(raw[i:min(i+513, n)])
		}
		var logs commandLogs
		got := logs.preview(&o)
		if n == maxOutput || n > maxLog {
			if logs.dir != "" || got != o.String() || !strings.HasSuffix(got, string(raw[n-outputTail:n])) {
				t.Fatal("unexpected clipping or file at", n)
			}
			continue
		}
		if !strings.HasPrefix(got, string(raw[:1024])) || !strings.HasSuffix(got, string(raw[n-1024:n])) || len(got) > 2300 {
			t.Fatal("incorrect preview at", n)
		}
		files, err := os.ReadDir(logs.dir)
		if err != nil || len(files) != 1 {
			t.Fatal(files, err)
		}
		resolved, err := filepath.EvalSymlinks(root)
		if err != nil || filepath.Dir(logs.dir) != resolved {
			t.Fatal("unexpected log location", logs.dir, err)
		}
		name := filepath.Join(logs.dir, files[0].Name())
		data, err := os.ReadFile(name)
		if err != nil || !bytes.Equal(data, raw[:n]) {
			t.Fatal("incorrect log at", n, err)
		}
		for path, perm := range map[string]os.FileMode{logs.dir: 0700, name: 0600} {
			if info, err := os.Stat(path); err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != perm {
				t.Fatal("unexpected permissions", path, err)
			}
		}
		if err := logs.close(); err != nil {
			t.Fatal(err)
		}
	}
	setLogTemp(t, filepath.Join(root, "missing"))
	var o output
	o.Write(raw[:maxOutput+1])
	if got := new(commandLogs).preview(&o); got != o.String() {
		t.Fatal("promised a missing file")
	}
}

func TestReadSavedLog(t *testing.T) {
	dir := t.TempDir()
	setLogTemp(t, t.TempDir())
	t.Setenv("MOUSE_LOG_DIR", "unrelated")
	d := new(directions)
	ignore := func(Event) {}
	out, _ := d.bash(t.Context(), dir, Full, "printf '%18000s\\n' start; echo detail >&2; printf '%18000s\\n' end; exit 7", ignore)
	_, rest, ok := strings.Cut(out, "Full output saved at ")
	path, _, _ := strings.Cut(rest, ". Search")
	if !ok || !strings.HasPrefix(out, "exit status 7") || strings.Contains(out, "detail\n") {
		t.Fatal("missing failure preview", out)
	}
	got, _ := d.bash(t.Context(), dir, Full, "grep '^detail$' "+path, ignore)
	if got != "exit 0\ndetail\n" {
		t.Fatal(got)
	}
}

func testTurnRemovesLogs(t *testing.T) {
	dir, root := t.TempDir(), t.TempDir()
	setLogTemp(t, root)
	mock(t, func(*http.Request) string {
		return `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"a","function":{"name":"bash","arguments":"{\"command\":\"printf '%40000s' x\"}"}}]},"finish_reason":"tool_calls"}]}`
	})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	_, err := (Provider{Name: auth.Router}).Run(ctx, dir, Full, "test", nil, nil, func(e Event) {
		if strings.Contains(e.Result, "$MOUSE_LOG_DIR") {
			cancel()
		}
	})
	if err != context.Canceled {
		t.Fatal(err)
	}
	if files, err := os.ReadDir(root); err != nil || len(files) != 0 {
		t.Fatal("left logs behind", files, err)
	}
}

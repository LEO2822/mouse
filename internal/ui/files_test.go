package ui

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"mouse/internal/platform"
)

func TestProjectFiles(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	for name, data := range map[string]string{"read me.txt": "hello", ".env": "secret", "private.pem": "key", "big": strings.Repeat("x", fileLimit+1), "binary": "a\x00b", "ignored": "private", ".gitignore": "ignored\n"} {
		if err := root.WriteFile(name, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(dir, "read me.txt"), filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{".env", "../read me.txt", "/etc/passwd", "big", "binary", "link", "private.pem", "./link", "."} {
		if _, err := readText(root, name); err == nil {
			t.Errorf("allowed %q", name)
		}
	}
	if got, err := readText(root, "read me.txt"); got != "hello" || err != nil {
		t.Fatal(got, err)
	}
	if !slices.Contains(projectFiles(dir), "read me.txt") {
		t.Fatal("no local files")
	}
	if err := exec.Command(platform.Git(), "init", "-q", dir).Run(); err != nil {
		t.Fatal(err)
	}
	if got := projectFiles(dir); !slices.Equal(got, []string{"big", "binary", "read me.txt"}) {
		t.Fatal(got)
	}
}

func TestNestedProjectFiles(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "src"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "src", "with spaces.go"), []byte("package demo"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := projectFiles(dir); !slices.Equal(got, []string{"src/with spaces.go"}) {
		t.Fatal(got)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if got, err := readText(root, "src/with spaces.go"); err != nil || got != "package demo" {
		t.Fatal(got, err)
	}
}

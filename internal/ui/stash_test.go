package ui

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestStashStorage(t *testing.T) {
	root := t.TempDir()
	open := func(dir string) stash {
		s, err := openStash(root, dir)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	s := open("project")
	other := open("project")
	for i, st := range []*stash{&s, &other} {
		if err := st.save([]string{"first", "line one\n@notes.md"}[i]); err != nil {
			t.Fatal(err)
		}
	}
	s = open("project")
	if len(s.items) != 2 || s.items[0].text != "line one\n@notes.md" || len(open("elsewhere").items) != 0 {
		t.Fatal(s)
	}
	info, err := os.Stat(filepath.Join(s.dir, s.items[0].name))
	if err != nil || runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0 {
		t.Fatal(info, err)
	}
	if err := s.remove(); err != nil {
		t.Fatal(err)
	}
	if err := other.remove(); err == nil {
		t.Fatal("restored twice")
	}
	s = open("project")
	if len(s.items) != 1 || s.items[0].text != "first" {
		t.Fatal(s)
	}
}

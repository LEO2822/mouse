package main

import (
	"os"
	"path/filepath"
	"testing"

	"mouse/internal/auth"
)

func TestSavedModel(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := savedModel(); err == nil {
		t.Fatal("accepted absent configuration")
	}
	path := filepath.Join(root, "mouse", "config.json")
	for _, tc := range []struct{ config, want string }{
		{`{"Provider":"` + auth.Router + `","Model":"other/fixed"}`, ""},
		{`{"Provider":"` + auth.Chat + `","Model":"selected"}`, "selected"},
		{`{"Provider":"` + auth.Chat + `"}`, ""},
	} {
		if err := os.WriteFile(path, []byte(tc.config), 0600); err != nil {
			t.Fatal(err)
		}
		got, err := savedModel()
		if got != tc.want || (err == nil) != (tc.want != "") {
			t.Fatal(got, err)
		}
	}
}

package auth

import (
	"bytes"
	"github.com/zalando/go-keyring"
	"os"
	"path/filepath"
	"testing"
)

func TestStore(t *testing.T) {
	keyring.MockInit()
	s := Store{t.TempDir()}
	t.Setenv("OPENROUTER_API_KEY", "")
	if err := s.SaveKey("example"); err != nil {
		t.Fatal(err)
	}
	if v, e := s.RouterKey(); v != "example" || e != nil {
		t.Fatal(v, e)
	}
	t.Setenv("OPENROUTER_API_KEY", "override")
	if v, _ := s.RouterKey(); v != "override" {
		t.Fatal(v)
	}
	token := session{Refresh: "long-secret", Access: string(bytes.Repeat([]byte("z"), 8192))}
	if err := s.save(token); err != nil {
		t.Fatal(err)
	}
	saved, e := s.load()
	if e != nil || saved != token {
		t.Fatal("wrong token", e)
	}
	file := filepath.Join(s.Dir, "account.enc")
	data, _ := os.ReadFile(file)
	if bytes.Contains(data, []byte(token.Refresh)) {
		t.Fatal("unencrypted")
	}
	data[0] ^= 1
	if err := os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.load(); err == nil {
		t.Fatal("accepted corrupted data")
	}
}

package auth

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/zalando/go-keyring"
)

const (
	Router  = "OpenRouter"
	Chat    = "ChatGPT"
	service = "mouse.cli"
)

var ErrLogin = errors.New("connect your account with /provider")

type Store struct{ Dir string }
type session struct {
	Client, Subject, Access, Refresh string
	Expires                          time.Time
}

func (s Store) RouterKey() (string, error) {
	if v := strings.TrimSpace(os.Getenv("OPENROUTER_API_KEY")); v != "" {
		return v, nil
	}
	v, err := keyring.Get(service, Router)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", ErrLogin
	}
	return v, err
}

func (s Store) SaveKey(key string) error {
	if key == "" || strings.ContainsAny(key, " \t\r\n") {
		return errors.New("invalid API key")
	}
	return keyring.Set(service, Router, key)
}

// A rotated refresh token must be read and replaced under the same lock.
func (s Store) locked(fn func() error) error {
	f, err := os.OpenFile(filepath.Join(s.Dir, "auth.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return errors.New("another Mouse session is signing in or refreshing. Try again shortly")
	}
	return fn()
}

// Keychain's command line limits secret size. Keep a fixed-size key there.
func vault(create bool) (cipher.AEAD, error) {
	encoded, err := keyring.Get(service, Chat)
	if errors.Is(err, keyring.ErrNotFound) {
		if !create {
			return nil, ErrLogin
		}
		key := make([]byte, 32)
		rand.Read(key)
		encoded = base64.StdEncoding.EncodeToString(key)
		err = keyring.Set(service, Chat, encoded)
	}
	if err != nil {
		return nil, err
	}
	key, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

func (s Store) load() (session, error) {
	var t session
	buf, err := os.ReadFile(filepath.Join(s.Dir, "account.enc"))
	if errors.Is(err, os.ErrNotExist) {
		return t, ErrLogin
	}
	if err != nil {
		return t, err
	}
	box, err := vault(false)
	if err != nil {
		return t, err
	}
	data, err := box.Open(nil, nil, buf, nil)
	if err != nil {
		return t, ErrLogin
	}
	err = json.Unmarshal(data, &t)
	return t, err
}

func (s Store) save(t session) error {
	box, err := vault(true)
	if err != nil {
		return err
	}
	data, err := json.Marshal(t)
	if err != nil {
		return err
	}
	return Atomic(s.Dir, "account.enc", box.Seal(nil, nil, data, nil))
}

func Atomic(dir, name string, data []byte) error {
	f, err := os.CreateTemp(dir, ".mouse-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), filepath.Join(dir, name))
}

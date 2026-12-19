package ui

import (
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"mouse/internal/auth"
)

const stashLimit = 20

type stashed struct {
	name, text string
	saved      time.Time
}

type stash struct {
	dir   string
	items []stashed
	open  bool
	pos   int
}

func openStash(root, project string) (stash, error) {
	key := sha256.Sum256([]byte(project))
	s := stash{dir: filepath.Join(root, "stash", fmt.Sprintf("%x", key[:12]))}
	err := s.reload()
	return s, err
}

func (s *stash) reload() error {
	entries, err := os.ReadDir(s.dir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	var items []stashed
	for _, entry := range slices.Backward(entries) {
		if !entry.Type().IsRegular() || !strings.HasSuffix(entry.Name(), ".txt") {
			continue
		}
		info, err := entry.Info()
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if info.Size() > 4*32768 {
			continue
		}
		data, err := os.ReadFile(filepath.Join(s.dir, entry.Name()))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		items = append(items, stashed{entry.Name(), string(data), info.ModTime()})
		if len(items) == stashLimit {
			break
		}
	}
	s.items = items
	s.pos = 0
	return nil
}

func (s *stash) save(text string) error {
	if err := s.reload(); err != nil {
		return err
	}
	if len(s.items) >= stashLimit {
		s.open = true
		return errors.New("Stash full · remove a draft first")
	}
	if err := os.MkdirAll(s.dir, 0700); err != nil {
		return err
	}
	now := time.Now()
	name := fmt.Sprintf("%020d-%s.txt", now.UnixNano(), rand.Text())
	if err := auth.Atomic(s.dir, name, []byte(text)); err != nil {
		return err
	}
	s.items = append([]stashed{{name, text, now}}, s.items...)
	return nil
}

func (s *stash) remove() error {
	if err := os.Remove(filepath.Join(s.dir, s.items[s.pos].name)); err != nil {
		return err
	}
	s.items = slices.Delete(s.items, s.pos, s.pos+1)
	if len(s.items) == 0 {
		s.open = false
	}
	s.pos = max(0, min(s.pos, len(s.items)-1))
	return nil
}

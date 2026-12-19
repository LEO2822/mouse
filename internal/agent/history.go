package agent

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"time"
)

const historyBytes = 256 << 10

type History struct {
	path      string
	turns     []record
	lastReply string
	tokens    int
}
type record struct {
	messages []Message
	size     int
}

func projectKey(dir, provider string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(dir+"\x00"+provider)))[:24]
}
func NewHistory(root, dir, provider string) History {
	name := fmt.Sprintf("%s-%d-%s.jsonl", projectKey(dir, provider), time.Now().UnixNano(), rand.Text())
	return History{path: filepath.Join(root, "sessions", name)}
}

func (h History) Messages() []Message {
	var m []Message
	for _, r := range h.turns {
		m = append(m, r.messages...)
	}
	return m
}

func (h History) LastReply() string { return h.lastReply }

func (h History) ContextTokens() int { return h.tokens }

func (h *History) keep(t Turn, size int) {
	if t.Compacted {
		h.turns = nil
	}
	if n := len(t.Messages); n > 0 && (!t.Compacted || n > 1) {
		last := t.Messages[n-1]
		if last.Role == "assistant" && len(last.Calls) == 0 && last.Text != "" {
			h.lastReply = last.Text
		}
	}
	h.turns = append(h.turns, record{t.Messages, size})
	h.tokens = t.ContextTokens
	total := 0
	for i := len(h.turns) - 1; i >= 0; i-- {
		total += h.turns[i].size
		if total > historyBytes {
			clear(h.turns[:i+1])
			h.turns = h.turns[i+1:]
			h.tokens = 0
			break
		}
	}
	if h.tokens <= 0 || t.Compacted {
		size := len(instructions)
		for _, r := range h.turns {
			size += messageBytes(r.messages)
		}
		h.tokens = (size + 3) / 4
	}
}

func (h *History) Append(t Turn) error {
	data, err := json.Marshal(t)
	if err != nil {
		return err
	}
	size := len(data) + 1
	if t.summary != "" {
		// Store the complete transcript followed by a small resume point.
		t = Turn{Messages: t.input(nil), Compacted: true}
		checkpoint, err := json.Marshal(t)
		if err != nil {
			return err
		}
		size = len(checkpoint) + 1
		data = append(append(data, '\n'), checkpoint...)
	}
	if err = os.MkdirAll(filepath.Dir(h.path), 0700); err != nil {
		return err
	}
	f, err := os.OpenFile(h.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(append(data, '\n'))
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr == nil {
		h.keep(t, size)
	}
	return closeErr
}

func Resume(root, dir, provider string) (History, error) {
	var h History
	files, err := filepath.Glob(filepath.Join(root, "sessions", projectKey(dir, provider)+"-*.jsonl"))
	if err != nil {
		return h, err
	}
	if len(files) == 0 {
		return h, errors.New("no saved session here for this provider")
	}
	h.path = files[len(files)-1]
	f, err := os.Open(h.path)
	if err != nil {
		return h, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return h, err
	}
	start := max(0, info.Size()-historyBytes-1)
	data, err := io.ReadAll(io.NewSectionReader(f, start, historyBytes+1))
	if err != nil {
		return h, err
	}
	if start > 0 {
		_, data, _ = bytes.Cut(data, []byte("\n"))
	}
	for line := range bytes.SplitSeq(data, []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		var t Turn
		if err = json.Unmarshal(line, &t); err != nil {
			return History{}, err
		}
		h.keep(t, len(line)+1)
	}
	if len(h.turns) == 0 {
		return h, errors.New("no complete turn fits in the history limit")
	}
	h.turns = slices.Clip(h.turns)
	return h, nil
}

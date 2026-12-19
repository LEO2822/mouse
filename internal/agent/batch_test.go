package agent

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func readCalls(commands ...string) []Call {
	var calls []Call
	for i, cmd := range commands {
		args, _ := json.Marshal(bashInput{Command: cmd, IndependentRead: true})
		calls = append(calls, Call{ID: strconv.Itoa(i), Name: "bash", Args: string(args)})
	}
	return calls
}

func TestReadBatchBoundaries(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	dir := t.TempDir()
	calls := readCalls("while [[ ! -f ready ]]; do sleep 0.05; done; echo first",
		"echo second; exit 9", "echo third", "echo fourth", "echo fifth", "", "cat marker")
	// A call without the new hint must finish before the next read.
	calls[5].Args = `{"command":"echo sixth > marker"}`
	var turn Turn
	var active, started int
	err := new(directions).commands(ctx, dir, Full, calls, &turn, func(e Event) {
		if e.Result != "" {
			active--
			if active != e.Remaining {
				t.Errorf("remaining %d, want %d", e.Remaining, active)
			}
			return
		}
		started++
		active++
		if active > 4 || (started >= 6 && active != 1) {
			t.Errorf("call %d started with %d active", started, active)
		}
		if started == 4 {
			if err := os.WriteFile(filepath.Join(dir, "ready"), nil, 0600); err != nil {
				t.Error(err)
			}
		}
	})
	if err != nil || turn.Runs != 7 || len(turn.Messages) != 7 || active != 0 {
		t.Fatal(err, turn)
	}
	for i, want := range []string{"exit 0\nfirst", "exit status 9\nsecond", "exit 0\nthird", "exit 0\nfourth", "exit 0\nfifth", "exit 0", "exit 0\nsixth"} {
		if m := turn.Messages[i]; m.ResultID != calls[i].ID || strings.TrimSpace(m.Text) != want {
			t.Fatal(i, m)
		}
	}
}

func TestBatchReview(t *testing.T) {
	for _, mode := range []string{Restricted, Auto} {
		dir := t.TempDir()
		var turn Turn
		var asked []string
		calls := readCalls("touch denied", "touch allowed")
		err := new(directions).commands(t.Context(), dir, mode, calls, &turn, func(e Event) {
			if e.Approval != nil {
				asked = append(asked, e.Command)
				e.Approval <- e.Command == "touch allowed"
			}
		})
		if err != nil || strings.Join(asked, ",") != "touch denied,touch allowed" || turn.Runs != 1 {
			t.Fatal(mode, err, asked, turn)
		}
		if _, err := os.Stat(filepath.Join(dir, "denied")); !os.IsNotExist(err) {
			t.Fatal("denied write ran")
		}
		if _, err := os.Stat(filepath.Join(dir, "allowed")); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSteerReadBatch(t *testing.T) {
	inbox := make(chan FollowUp, 1)
	d := directions{inbox: inbox}
	var turn Turn
	calls := readCalls("echo a", "echo b", "echo c", "echo d", "echo e")
	err := d.commands(t.Context(), t.TempDir(), Full, calls, &turn, func(e Event) {
		if e.Command == "echo d" && e.Result == "" {
			inbox <- FollowUp{Text: "redirect"}
		}
	})
	if err != nil || len(d.jobs) != 4 || turn.Runs != 4 || turn.Messages[4].Text != skipped {
		t.Fatal(err, turn)
	}
	d.collect(&turn, func(Event) {}, true)
	for i, ch := range "abcd" {
		if m := turn.Messages[i]; m.ResultID != calls[i].ID || m.Text != "exit 0\n"+string(ch)+"\n" {
			t.Fatal(m)
		}
	}
}

func TestBatchLimits(t *testing.T) {
	var turn Turn
	calls := readCalls("echo a", "echo b", "echo c")
	d := new(directions)
	dir := t.TempDir()
	ignore := func(Event) {}
	if err := d.commands(t.Context(), dir, Full, append(calls, Call{Args: "{}"}), &turn, ignore); err == nil || turn.Runs != 0 {
		t.Fatal("started a malformed batch")
	}
	turn.Runs = 30
	if err := d.commands(t.Context(), dir, Full, calls, &turn, ignore); err == nil || turn.Runs != 32 {
		t.Fatal(err, turn)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	turn = Turn{}
	err := d.commands(ctx, dir, Full, readCalls("sleep 20", "sleep 21", "sleep 22", "sleep 23", "echo extra"), &turn, func(e Event) {
		if e.Command == "sleep 23" {
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) || turn.Runs != 4 {
		t.Fatal(err, turn)
	}
}

package agent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func readCalls(commands ...string) []Call {
	var calls []Call
	for i, cmd := range commands {
		args, _ := json.Marshal(bashInput{Command: cmd, IndependentRead: true})
		calls = append(calls, Call{ID: strconv.Itoa(i), Name: "bash", Args: string(args)})
	}
	return calls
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

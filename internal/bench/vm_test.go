package bench

import (
	"os"
	"testing"
)

func TestGradingVM(t *testing.T) {
	if os.Getenv("MOUSE_VM_TEST") != "1" {
		t.Skip("needs Apple Container")
	}
	for _, tc := range []struct {
		src string
		ok  bool
	}{
		{"return sum(xs)", true},
		{"return 0", false},
		{"print('PASS');return sum(xs)", false},
		{"while True: pass", false},
		{"print('x'*100000)", false},
		{"import socket;socket.create_connection(('192.0.2.1',80),.1);return sum(xs)", false},
	} {
		got, err := grade(t.Context(), "def solve(xs):\n    "+tc.src, []sample{{"[]", "0"}, {"[2,3]", "5"}})
		if err != nil || got != tc.ok {
			t.Errorf("%s: pass=%v err=%v", tc.src, got, err)
		}
	}
}

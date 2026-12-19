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

func TestReferencesVM(t *testing.T) {
	if os.Getenv("MOUSE_VM_TEST") != "1" {
		t.Skip("needs Apple Container")
	}
	code, err := os.ReadFile("testdata/references.py")
	if err != nil {
		t.Fatal(err)
	}
	for i, task := range suite {
		t.Run(task.name, func(t *testing.T) {
			cases := task.cases(95178)
			ok, err := grade(t.Context(), string(code)+"\nsolve = "+task.name, cases)
			if err != nil || !ok {
				t.Fatalf("reference pass=%t err=%v", ok, err)
			}
			ok, err = grade(t.Context(), "def solve(xs): return 0", cases)
			if err != nil || ok {
				t.Fatalf("constant pass=%t err=%v", ok, err)
			}
			other := suite[(i+1)%len(suite)]
			ok, err = grade(t.Context(), string(code)+"\nsolve = "+other.name, cases)
			if err != nil || ok {
				t.Fatalf("wrong reference %s pass=%t err=%v", other.name, ok, err)
			}
		})
	}
}

package bench

import (
	"slices"
	"testing"
)

func TestSuite(t *testing.T) {
	want := map[string]int{"ledger": 18, "streak": 3, "retries": 1, "peaks": 2, "inventory": 4, "retention": 2, "refunds": 0, "cache": 5, "settlement": 0, "dispatch": 4}
	for _, task := range suite {
		v, ok := want[task.name]
		if !ok || task.answer([]int{1, 2, 3, 1, 4, 2}) != v {
			t.Fatalf("unexpected result for %s", task.name)
		}
		delete(want, task.name)
		a, b := task.cases(77), task.cases(78)
		if len(a) != 32 || !slices.Equal(a, task.cases(77)) || slices.Equal(a, b) {
			t.Fatal(task.name)
		}
		for _, c := range a {
			if c.input == "[2,-2,0,2]" {
				t.Fatal("example leaked into hidden cases")
			}
		}
	}
	if len(want) != 0 {
		t.Fatal(want)
	}
}

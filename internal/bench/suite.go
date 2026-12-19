// Package bench keeps the grading oracle and hidden cases on the host.
package bench

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"slices"
	"strconv"
)

type task struct {
	name, spec string
	answer     func([]int) int
}

var suite = []task{
	{"ledger", "Start with 5 credits. Apply signed changes in order, skipping any change that would make the balance negative. Return the final balance (5 for an empty list).", func(xs []int) int {
		b := 5
		for _, x := range xs {
			if b+x >= 0 {
				b += x
			}
		}
		return b
	}},
	{"streak", "Return the longest contiguous strictly increasing run length. Equal values break a run.", func(xs []int) int {
		best, n := 0, 0
		for i, x := range xs {
			if i == 0 || x <= xs[i-1] {
				n = 0
			}
			n++
			best = max(best, n)
		}
		return best
	}},
	{"retries", "Count events whose value has already appeared in the preceding three positions.", func(xs []int) int {
		n := 0
		for i, x := range xs {
			if slices.Contains(xs[max(0, i-3):i], x) {
				n++
			}
		}
		return n
	}},
	{"peaks", "Count flat or single peaks. Each maximal run of equal values counts once if both outside neighbors exist and are lower.", func(xs []int) int {
		n := 0
		for i := 0; i < len(xs); {
			j := i + 1
			for j < len(xs) && xs[i] == xs[j] {
				j++
			}
			if i > 0 && j < len(xs) && xs[i-1] < xs[i] && xs[j] < xs[i] {
				n++
			}
			i = j
		}
		return n
	}},
	{"inventory", "Positive x adds one item of type x. Negative x removes one item of type -x if present. Zero clears stock. Return the greatest number of distinct types stocked simultaneously.", func(xs []int) int {
		stock := map[int]int{}
		best := 0
		for _, x := range xs {
			switch {
			case x == 0:
				clear(stock)
			case x > 0:
				stock[x]++
			case stock[-x] > 1:
				stock[-x]--
			default:
				delete(stock, -x)
			}
			best = max(best, len(stock))
		}
		return best
	}},
	{"retention", "Return the length of the longest contiguous slice with at most two distinct values.", func(xs []int) int {
		best := 0
		for i := range xs {
			seen := map[int]bool{}
			for j, x := range xs[i:] {
				seen[x] = true
				if len(seen) > 2 {
					break
				}
				best = max(best, j+1)
			}
		}
		return best
	}},
	{"refunds", "Count unordered pairs of distinct indices whose values sum to zero. Count every pair, including pairs of zeros.", func(xs []int) int {
		n := 0
		for i, x := range xs {
			for _, y := range xs[:i] {
				if x+y == 0 {
					n++
				}
			}
		}
		return n
	}},
	{"cache", "Simulate an initially empty least-recently-used cache with capacity 3. Each integer accesses a key. Return the number of misses.", func(xs []int) int {
		var cache []int
		misses := 0
		for _, x := range xs {
			if i := slices.Index(cache, x); i >= 0 {
				cache = slices.Delete(cache, i, i+1)
			} else {
				misses++
				if len(cache) == 3 {
					cache = cache[1:]
				}
			}
			cache = append(cache, x)
		}
		return misses
	}},
	{"settlement", "Return the length of the longest contiguous slice with sum zero, or 0 if none.", func(xs []int) int {
		best := 0
		for i := range xs {
			s := 0
			for j, x := range xs[i:] {
				s += x
				if s == 0 {
					best = max(best, j+1)
				}
			}
		}
		return best
	}},
	{"dispatch", "Two workers start idle at time 0. Job i arrives at time i (zero-based), lasts abs(value)+1, and is assigned to the worker free earliest. Return the sum of all waiting times.", func(xs []int) int {
		a, b, wait := 0, 0, 0
		for i, x := range xs {
			if a > b {
				a, b = b, a
			}
			wait += max(0, a-i)
			a = max(a, i) + max(x, -x) + 1
		}
		return wait
	}},
}

func (t task) prompt() string {
	return fmt.Sprintf("Implement solve(xs) in solution.py using Python 3.13 standard library. Input is a list of 0 to 64 integers between -9 and 9 inclusive. Return one integer, zero for an empty list unless specified otherwise. %s Only solution.py is submitted. No network. Example: solve([2, -2, 0, 2]) == %d.", t.spec, t.answer([]int{2, -2, 0, 2}))
}

type sample struct{ input, want string }

func (t task) cases(seed uint64) []sample {
	r := rand.New(rand.NewPCG(seed, 1))
	inputs := [][]int{{}, {0}, {-9}, {9, 9, 9}, {0, 0, 0, 0}, {-6, 3, 3, -3, -3}, {1, 2, 3, 1, 4, 2}, {-2, 1, 1, 1, -2, 3, 3, 0}}
	for i := 1; i <= 24; i++ {
		xs := make([]int, r.IntN(60)+5)
		radius := 1 + r.IntN(9)
		for j := range xs {
			xs[j] = r.IntN(2*radius+1) - radius
		}
		inputs = append(inputs, xs)
	}
	out := make([]sample, len(inputs))
	for i, xs := range inputs {
		raw, _ := json.Marshal(xs)
		out[i] = sample{string(raw), strconv.Itoa(t.answer(xs))}
	}
	return out
}

package bench

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"testing"
)

func TestInspect(t *testing.T) {
	var records []attempt
	for round := range len(agents) {
		for i, item := range suite {
			for j := range agents {
				name := agents[(round+i+j)%len(agents)]
				const private = "Do not send this"
				records = append(records, attempt{
					Task: item.name, Agent: name, Model: "fixed", Round: round + 1, Seed: uint64(i + 155),
					Prompt: item.prompt(), Image: image, BinarySHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(name))),
					Status: "pass", Source: private, Log: private, SourceSHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(private))),
					usage: usage{Requests: 2, Reported: 2, Input: 50, Output: 2, ServedModel: "fixed", DurationMS: 55, RelayMS: 10},
				})
			}
		}
	}
	check := func(rows []attempt, valid bool) {
		t.Helper()
		var b bytes.Buffer
		for _, row := range rows {
			if err := json.NewEncoder(&b).Encode(row); err != nil {
				t.Fatal(err)
			}
		}
		a, err := Inspect(&b)
		if (err == nil) != valid {
			t.Fatalf("rows=%d valid=%t got %v", len(rows), valid, err)
		}
		if err != nil {
			return
		}
		if len(a.Trials) != len(rows) || a.Pilot != (len(rows) == 3) || a.Trials[0].ActiveMS != 45 || a.Trials[0].Participant == a.Trials[1].Participant || (!a.Pilot && a.Trials[1].Participant != a.Trials[3].Participant) {
			t.Fatal("wrong anonymized schedule")
		}
		raw, _ := json.Marshal(a)
		for _, s := range []string{rows[0].Source, rows[0].Prompt, rows[0].BinarySHA256, "fixed", "Seed", "Agent", "Log", "Source"} {
			if bytes.Contains(raw, []byte(s)) {
				t.Fatalf("private field %q", s)
			}
		}
	}
	check(records, true)
	check(records[:3], true)
	check(records[:2], false)
	check(records[:len(records)-1], false)
	for _, reason := range []error{errTimeout, errBudget} {
		rows := append([]attempt{}, records[:3]...)
		rows[1].Status, rows[1].Detail, rows[1].Source, rows[1].SourceSHA256 = "fail", reason.Error(), "", ""
		rows[1].usage = usage{DurationMS: activeLimit.Milliseconds()}
		check(rows, true)
		rows[1].Input = 1
		check(rows, false)
		rows[1].usage = usage{}
		rows[1].Detail = ""
		check(rows, false)
	}
	for _, mutate := range []func(*attempt){
		func(a *attempt) { a.Agent = agents[2] }, func(a *attempt) { a.Seed++ },
		func(a *attempt) { a.ServedModel = "other" }, func(a *attempt) { a.Prompt += "edited" },
		func(a *attempt) { a.BinarySHA256 = records[0].BinarySHA256 }, func(a *attempt) { a.Status = "invalid" },
		func(a *attempt) { a.Source += "altered" }, func(a *attempt) { a.Reported-- },
		func(a *attempt) { a.DurationMS = 1 }, func(a *attempt) { a.Output = tokenCap },
	} {
		rows := append([]attempt{}, records...)
		mutate(&rows[3])
		check(rows, false)
	}
}

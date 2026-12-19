package bench

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
)

type Audit struct {
	Pilot  bool
	Trials []observation
}

type observation struct {
	Round, Task, Participant, Requests, Input, Output int
	PeakTools, FilteredTools                          int
	ToolsMeasured                                     bool
	BudgetFailure, Timeout                            bool
	ActiveMS                                          int64
	Pass                                              bool
}

type position struct {
	Attempts, Passed, BudgetFailures, Timeouts int
}

type overview struct {
	Pilot                            bool
	Positions                        []position
	FilteredTrials, UnmeasuredTrials int
}

// Every position in a full run contains each harness equally often. The pilot
// uses one combined bucket because position alone would identify the client.
func (a Audit) Summary() overview {
	n := len(agents)
	if a.Pilot {
		n = 1
	}
	s := overview{Pilot: a.Pilot, Positions: make([]position, n)}
	for i, trial := range a.Trials {
		p := &s.Positions[i%n]
		p.Attempts++
		if trial.Pass {
			p.Passed++
		}
		if trial.Timeout {
			p.Timeouts++
		}
		if trial.BudgetFailure {
			p.BudgetFailures++
		}
		if !trial.ToolsMeasured {
			s.UnmeasuredTrials++
		} else if trial.FilteredTools > 0 {
			s.FilteredTrials++
		}
	}
	return s
}

// Inspect a trusted controller log for consistency, without running submitted code.
func Inspect(in io.Reader) (Audit, error) {
	names := rand.Perm(len(agents))
	binaries := map[string]string{}
	var model string
	var seed uint64
	var audit Audit
	scan := bufio.NewScanner(in)
	scan.Buffer(nil, 1<<20)
	for scan.Scan() {
		n := len(audit.Trials)
		group, pos := n/len(agents), n%len(agents)
		round, i := group/len(suite), group%len(suite)
		who := (round + i + pos) % len(agents)
		var row struct {
			attempt
			PeakTools, FilteredTools *int
		}
		if round >= len(agents) || json.Unmarshal(scan.Bytes(), &row) != nil {
			return Audit{}, fmt.Errorf("invalid record %d", n+1)
		}
		a := row.attempt
		measured := row.PeakTools != nil && row.FilteredTools != nil
		if measured {
			a.PeakTools, a.FilteredTools = *row.PeakTools, *row.FilteredTools
			if a.PeakTools < 0 || a.FilteredTools < 0 {
				return Audit{}, fmt.Errorf("invalid tool counts in record %d", n+1)
			}
		}
		if n == 0 {
			model = a.Model
		}
		if pos == 0 {
			seed = a.Seed
		}
		if a.Round != round+1 || a.Task != suite[i].name || a.Prompt != suite[i].prompt() || a.Agent != agents[who] ||
			a.Seed != seed || a.Image != image || model == "" || a.Model != model {
			return Audit{}, fmt.Errorf("unmatched conditions in record %d", n+1)
		}
		hash, err := hex.DecodeString(a.BinarySHA256)
		if err != nil || len(hash) != sha256.Size || (group > 0 && binaries[a.Agent] != a.BinarySHA256) {
			return Audit{}, fmt.Errorf("invalid or changed executable in record %d", n+1)
		}
		if group == 0 {
			for _, other := range binaries {
				if a.BinarySHA256 == other {
					return Audit{}, errors.New("two harnesses used the same executable")
				}
			}
		}
		binaries[a.Agent] = a.BinarySHA256
		beforeRequest := a.Status == "fail" && (a.Detail == errTimeout.Error() || a.Detail == errBudget.Error()) &&
			a.Requests == 0 && a.Input == 0 && a.Output == 0 && a.ServedModel == "" && a.Source == ""
		if a.Reported != a.Requests || a.RelayMS < 0 || a.DurationMS < a.RelayMS ||
			(!beforeRequest && (a.Requests < 1 || a.Requests > requestCap || a.Input <= 0 || a.Output <= 0 || a.ServedModel != model)) {
			return Audit{}, fmt.Errorf("incomplete accounting in record %d", n+1)
		}
		if a.Status != "pass" && a.Status != "fail" {
			return Audit{}, fmt.Errorf("unscored record %d", n+1)
		}
		if a.Source != "" && (len(a.Source) > maxSource || fmt.Sprintf("%x", sha256.Sum256([]byte(a.Source))) != a.SourceSHA256) {
			return Audit{}, fmt.Errorf("invalid submission in record %d", n+1)
		}
		if a.Status == "pass" && (a.Source == "" || a.Detail != "" || a.Input > tokenCap || a.Output > replyCap*a.Requests || a.Input+a.Output > tokenCap || a.DurationMS-a.RelayMS > activeLimit.Milliseconds()) {
			return Audit{}, fmt.Errorf("invalid pass in record %d", n+1)
		}
		audit.Trials = append(audit.Trials, observation{
			Round: a.Round, Task: i + 1, Participant: names[who] + 1, Requests: a.Requests,
			Input: a.Input, Output: a.Output, ActiveMS: a.DurationMS - a.RelayMS, Pass: a.Status == "pass",
			PeakTools: a.PeakTools, FilteredTools: a.FilteredTools, ToolsMeasured: measured,
			BudgetFailure: a.Detail == errBudget.Error(), Timeout: a.Detail == errTimeout.Error(),
		})
	}
	if err := scan.Err(); err != nil {
		return Audit{}, err
	}
	audit.Pilot = len(audit.Trials) == len(agents)
	if !audit.Pilot && len(audit.Trials) != len(suite)*len(agents)*len(agents) {
		return Audit{}, errors.New("incomplete benchmark schedule")
	}
	return audit, nil
}

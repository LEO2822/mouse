package bench

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"mouse/internal/auth"
)

var agents = []string{"mouse", "codex", "claude"}

type attempt struct {
	Task, Agent, Model                        string
	Round                                     int
	Seed                                      uint64
	Prompt, Image, BinarySHA256               string
	Status, Detail, Source, SourceSHA256, Log string
	usage
}

type Score struct {
	Passed, Attempts, Tokens int
	BudgetFailures, Timeouts int
	DurationMS               int64
	ActiveMS                 int64
}

func stage(root, bin, name string) (string, error) {
	dir := filepath.Join(root, name)
	if err := os.Mkdir(dir, 0700); err != nil {
		return "", err
	}
	src, err := os.Open(filepath.Join(bin, name))
	if err != nil {
		return "", err
	}
	defer src.Close()
	dst, err := os.OpenFile(filepath.Join(dir, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0555)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(dst, h), src)
	if e := dst.Close(); err == nil {
		err = e
	}
	return fmt.Sprintf("%x", h.Sum(nil)), err
}

func (a *attempt) evaluate(ctx context.Context, r *relay, dir string, cases []sample) error {
	a.Status = "fail"
	f, err := r.solve(ctx, dir, a.Agent, a.Prompt)
	a.usage = r.usage
	if err != nil {
		if errors.Is(err, errBudget) || errors.Is(err, errTimeout) {
			a.Detail = errBudget.Error()
			if errors.Is(err, errTimeout) {
				a.Detail = errTimeout.Error()
			}
			return nil
		}
		return err
	}
	a.Log = f.Log
	if a.Requests == 0 {
		return errors.New("no model request reached the relay")
	}
	a.SourceSHA256 = fmt.Sprintf("%x", sha256.Sum256(f.Source))
	if f.Exit != 0 || len(f.Source) == 0 || len(f.Source) > maxSource {
		a.Detail = fmt.Sprintf("exit %d, submission bytes %d", f.Exit, len(f.Source))
		return nil
	}
	a.Source = string(f.Source)
	ok, err := grade(ctx, a.Source, cases)
	if ok {
		a.Status = "pass"
	}
	return err
}

func Run(ctx context.Context, model, bin string, pilot bool, out io.Writer, progress io.Writer) (map[string]Score, error) {
	if !regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,127}$`).MatchString(model) || model == "auto" {
		return nil, errors.New("select a fixed plan model ID without a provider prefix")
	}
	root, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	store := auth.Store{Dir: filepath.Join(root, "mouse")}
	token := func(ctx context.Context) (string, error) { return store.Token(ctx, auth.Chat) }
	if _, err := token(ctx); err != nil {
		return nil, fmt.Errorf("connect the plan with /provider in Mouse: %w", err)
	}
	client := &http.Client{Timeout: 90 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	tasks, rounds := suite, len(agents)
	if pilot {
		tasks, rounds = suite[:1], 1
	}
	return run(ctx, relay{model: model, token: token, client: client}, tasks, rounds, bin, out, progress)
}

func run(ctx context.Context, base relay, tasks []task, rounds int, bin string, out, progress io.Writer) (map[string]Score, error) {
	root, err := os.MkdirTemp("", "mouse-bench-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(root)
	hashes := map[string]string{}
	for _, name := range agents {
		hashes[name], err = stage(root, bin, name)
		if err != nil {
			return nil, err
		}
	}
	scores := map[string]Score{}
	writer := json.NewEncoder(out)
	for round := range rounds {
		for i, t := range tasks {
			var seed [8]byte
			rand.Read(seed[:])
			n := binary.BigEndian.Uint64(seed[:])
			cases := t.cases(n)
			for j := range agents {
				if err := ctx.Err(); err != nil {
					return nil, err
				}
				name := agents[(round+i+j)%len(agents)]
				a := attempt{Agent: name, Task: t.name, Round: round + 1, Model: base.model, Seed: n, Prompt: t.prompt(), Image: image, BinarySHA256: hashes[name]}
				r := base
				err = a.evaluate(ctx, &r, filepath.Join(root, name), cases)
				if err != nil {
					a.Status = "invalid"
					a.Detail = err.Error()
				}
				if e := writer.Encode(a); e != nil {
					return nil, e
				}
				fmt.Fprintf(progress, "%d %s %s %s (%d requests)\n", a.Round, t.name, name, a.Status, a.Requests)
				if err != nil {
					return nil, fmt.Errorf("incomplete comparison: %w", err)
				}
				s := scores[name]
				s.Attempts++
				switch {
				case a.Status == "pass":
					s.Passed++
				case a.Detail == errBudget.Error():
					s.BudgetFailures++
				case a.Detail == errTimeout.Error():
					s.Timeouts++
				}
				s.Tokens += a.Input + a.Output
				s.DurationMS += a.DurationMS
				s.ActiveMS += a.DurationMS - a.RelayMS
				scores[name] = s
			}
		}
	}
	return scores, nil
}

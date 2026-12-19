package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"mouse/internal/auth"
	"mouse/internal/bench"
	"mouse/internal/ui"
)

func main() {
	audit := flag.String("audit", "", "check an existing private log locally")
	reviewer := flag.String("review-with", "", "send anonymous audit numbers to a fixed model through the signed-in review client")
	model := flag.String("model", "", "fixed plan model ID for every harness (default: the saved Mouse plan model)")
	live := flag.Bool("live", false, "use the saved Mouse plan login for all attempts")
	full := flag.Bool("full", false, "run all 90 attempts instead of the 3-attempt pilot")
	out := flag.String("out", "dist/results-"+time.Now().UTC().Format("20060102T150405Z")+".jsonl", "new private attempt log")
	flag.Parse()
	if flag.NArg() != 0 || (*audit != "" && (*live || *full || *model != "")) || (*audit == "" && (!*live || *reviewer != "")) {
		flag.Usage()
		os.Exit(2)
	}
	var err error
	if *audit != "" {
		err = inspect(*audit, *reviewer)
	} else {
		err = run(*model, *out, !*full)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func savedModel() (string, error) {
	root, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	p, err := ui.SavedProvider(filepath.Join(root, "mouse"), "")
	if err != nil || p.Name != auth.Chat {
		return "", errors.New("select a plan model in Mouse or pass --model with a saved plan login")
	}
	return p.Model, nil
}

func inspect(path, reviewer string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	report, err := bench.Inspect(f)
	if err != nil {
		return err
	}
	if reviewer == "" {
		return json.NewEncoder(os.Stdout).Encode(report)
	}
	note, err := review(report, reviewer)
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(map[string]any{"audit": report, "reviewer": reviewer, "advice": note})
}

func run(model, out string, pilot bool) error {
	if model == "" {
		var err error
		model, err = savedModel()
		if err != nil {
			return err
		}
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	f, err := os.OpenFile(out, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, "Attempt log", out)
	fmt.Fprintf(os.Stderr, "Fixed model %q\n", model)
	scores, err := bench.Run(ctx, model, "dist/bench", pilot, f, os.Stderr)
	if e := f.Close(); e != nil {
		return e
	}
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(map[string]any{"pilot": pilot, "model": model, "limits": bench.Limits(), "scores": scores})
}

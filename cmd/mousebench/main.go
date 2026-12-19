package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"mouse/internal/bench"
)

func main() {
	audit := flag.String("audit", "", "check an existing private log locally")
	reviewer := flag.String("review-with", "", "send anonymous audit numbers to a fixed model through the signed-in review client")
	model := flag.String("model", "", "fixed plan model ID for every harness")
	live := flag.Bool("live", false, "use the saved Mouse plan login for all attempts")
	full := flag.Bool("full", false, "run all 90 attempts instead of the 3-attempt pilot")
	out := flag.String("out", "dist/results-"+time.Now().UTC().Format("20060102T150405Z")+".jsonl", "new private attempt log")
	flag.Parse()
	if flag.NArg() != 0 || (*audit != "" && (*live || *full || *model != "")) || (*audit == "" && (!*live || *model == "" || *reviewer != "")) {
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
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	f, err := os.OpenFile(out, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, "Attempt log", out)
	scores, err := bench.Run(ctx, model, "dist/bench", pilot, f, os.Stderr)
	if e := f.Close(); e != nil {
		return e
	}
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(map[string]any{"pilot": pilot, "model": model, "limits": bench.Limits(), "scores": scores})
}

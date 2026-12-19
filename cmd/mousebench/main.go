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
	model := flag.String("model", "", "fixed plan model ID for every harness")
	live := flag.Bool("live", false, "use the saved Mouse plan login for all attempts")
	full := flag.Bool("full", false, "run all 90 attempts instead of the 3-attempt pilot")
	out := flag.String("out", "dist/results-"+time.Now().UTC().Format("20060102T150405Z")+".jsonl", "new private attempt log")
	flag.Parse()
	if !*live || *model == "" || flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	if err := run(*model, *out, !*full); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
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
	return json.NewEncoder(os.Stdout).Encode(map[string]any{"pilot": pilot, "model": model, "scores": scores})
}

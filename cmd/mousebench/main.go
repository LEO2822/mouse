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
	model := flag.String("model", "", "fixed provider/model for all three harnesses")
	live := flag.Bool("live", false, "authorize 90 metered attempts via OpenRouter")
	out := flag.String("out", "dist/results-"+time.Now().UTC().Format("20060102T150405Z")+".jsonl", "new private attempt log")
	flag.Parse()
	if !*live || *model == "" || flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	if err := run(*model, *out); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(model, out string) error {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	f, err := os.OpenFile(out, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, "Attempt log", out)
	scores, err := bench.Run(ctx, model, os.Getenv("OPENROUTER_API_KEY"), "dist/bench", f, os.Stderr)
	if e := f.Close(); e != nil {
		return e
	}
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(scores)
}

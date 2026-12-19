package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	tea "charm.land/bubbletea/v2"
	"mouse/internal/agent"
	"mouse/internal/ui"
)

func main() {
	version := flag.Bool("version", false, "print the version")
	once := flag.Bool("run", false, "read one prompt from stdin and print JSON")
	full := flag.Bool("full-access", false, "allow unsandboxed Bash for this --run invocation")
	timeout := flag.Duration("timeout", 10*time.Minute, "time limit after reading the --run prompt")
	var limits agent.Limits
	flag.IntVar(&limits.Steps, "max-steps", agent.DefaultSteps, "maximum model requests per turn")
	flag.IntVar(&limits.Commands, "max-commands", agent.DefaultCommands, "maximum Bash commands per turn")
	flag.Parse()
	if *version {
		fmt.Println("mouse", ui.Version)
		return
	}
	if flag.NArg() != 0 || *full && !*once || *timeout <= 0 {
		flag.Usage()
		os.Exit(2)
	}
	if err := run(limits, *once, *full, *timeout); err != nil {
		fmt.Fprintln(os.Stderr, "mouse:", err)
		os.Exit(1)
	}
}
func run(limits agent.Limits, once, full bool, timeout time.Duration) error {
	if limits.Steps <= 0 || limits.Commands <= 0 {
		return fmt.Errorf("--max-steps and --max-commands must be positive")
	}
	root, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	root = filepath.Join(root, "mouse")
	if once {
		return runOnce(context.Background(), root, dir, limits, full, timeout, os.Stdin, os.Stdout)
	}
	app, err := ui.New(root, dir)
	if err != nil {
		return err
	}
	app.Limits = limits
	_, err = tea.NewProgram(app).Run()
	return err
}

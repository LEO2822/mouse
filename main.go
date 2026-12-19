package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	tea "charm.land/bubbletea/v2"
	"mouse/internal/agent"
	"mouse/internal/ui"
)

func main() {
	version := flag.Bool("version", false, "print the version")
	var limits agent.Limits
	flag.IntVar(&limits.Steps, "max-steps", agent.DefaultSteps, "maximum model requests per turn")
	flag.IntVar(&limits.Commands, "max-commands", agent.DefaultCommands, "maximum Bash commands per turn")
	flag.Parse()
	if *version {
		fmt.Println("mouse", ui.Version)
		return
	}
	if err := run(limits); err != nil {
		fmt.Fprintln(os.Stderr, "mouse:", err)
		os.Exit(1)
	}
}
func run(limits agent.Limits) error {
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
	app, err := ui.New(filepath.Join(root, "mouse"), dir)
	if err != nil {
		return err
	}
	app.Limits = limits
	_, err = tea.NewProgram(app).Run()
	return err
}

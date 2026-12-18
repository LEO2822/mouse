package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	tea "charm.land/bubbletea/v2"
	"mouse/internal/ui"
)

func main() {
	version := flag.Bool("version", false, "print the version")
	flag.Parse()
	if *version {
		fmt.Println("mouse", ui.Version)
		return
	}
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "mouse:", err)
		os.Exit(1)
	}
}
func run() error {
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
	_, err = tea.NewProgram(app).Run()
	return err
}

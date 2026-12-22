//go:build !windows

package platform

func Bash() (string, error) { return "/bin/bash", nil }

func Git() string { return "git" }

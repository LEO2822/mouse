package platform

import (
	"errors"
	"os"
	"path/filepath"
)

func gitRoot() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	for _, root := range []string{
		filepath.Join(filepath.Dir(exe), "runtime"),
		filepath.Join(os.Getenv("ProgramFiles"), "Git"),
		filepath.Join(os.Getenv("LocalAppData"), "Programs", "Git"),
	} {
		if !filepath.IsAbs(root) {
			continue
		}
		if f, err := os.Stat(filepath.Join(root, "usr", "bin", "bash.exe")); err == nil && f.Mode().IsRegular() {
			return root
		}
	}
	return ""
}

func Bash() (string, error) {
	root := gitRoot()
	if root == "" {
		return "", errors.New("Bash is missing. Run the Mouse Windows installer to restore it")
	}
	return filepath.Join(root, "usr", "bin", "bash.exe"), nil
}

func Git() string {
	if root := gitRoot(); root != "" {
		return filepath.Join(root, "cmd", "git.exe")
	}
	return "git"
}

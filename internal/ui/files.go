package ui

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"mouse/internal/platform"
)

const fileLimit = 64 << 10

func projectPath(path string) bool {
	if strings.HasPrefix(path, ":") || !fs.ValidPath(path) || !filepath.IsLocal(path) || strings.ContainsAny(path, "\n\r\t\"\\") || clean(path) != path {
		return false
	}
	for part := range strings.SplitSeq(strings.ToLower(path), "/") {
		if strings.HasPrefix(part, ".") {
			return false
		}
		switch part {
		case "node_modules", "vendor", "dist", "build", "target", "id_rsa", "id_ed25519", "credentials.json", "secrets.json":
			return false
		}
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".key", ".pem", ".p12", ".pfx", ".env":
		return false
	}
	return true
}

func ignoredFiles(dir string, paths []string) (map[string]bool, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	for p := filepath.Clean(dir); ; p = filepath.Dir(p) {
		if _, err := os.Lstat(filepath.Join(p, ".git")); !errors.Is(err, fs.ErrNotExist) {
			break
		}
		if p == filepath.Dir(p) {
			return nil, nil
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, platform.Git(), "-c", "core.fsmonitor=false", "check-ignore", "--stdin", "-z")
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(strings.Join(paths, "\x00") + "\x00")
	data, err := cmd.Output()
	if err != nil {
		if cmd.ProcessState != nil && cmd.ProcessState.ExitCode() == 1 {
			return nil, nil
		}
		return nil, errors.New("Could not check Git ignore rules")
	}
	ignored := map[string]bool{}
	for path := range strings.SplitSeq(string(data), "\x00") {
		ignored[path] = true
	}
	return ignored, nil
}

func projectFiles(dir string) []string {
	var paths []string
	seen := 0
	filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || path == dir {
			return nil
		}
		seen++
		if seen > 12000 {
			return fs.SkipAll
		}
		name, err := filepath.Rel(dir, path)
		name = filepath.ToSlash(name)
		if err != nil || !projectPath(name) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.Type().IsRegular() {
			paths = append(paths, name)
		}
		return nil
	})
	ignored, err := ignoredFiles(dir, paths)
	if err != nil {
		return nil
	}
	result := paths[:0]
	for _, path := range paths {
		if !ignored[path] {
			result = append(result, path)
		}
	}
	return result
}

func readText(root *os.Root, name string) (string, error) {
	if !projectPath(name) {
		return "", errors.New("choose a visible project file")
	}
	for p := name; p != "."; p = filepath.Dir(p) {
		info, err := root.Lstat(p)
		if err != nil || info.Mode()&os.ModeSymlink != 0 || p == name && !info.Mode().IsRegular() {
			return "", errors.New("choose a regular project file")
		}
	}
	f, err := root.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return "", err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, fileLimit+1))
	if err != nil {
		return "", err
	}
	if len(data) > fileLimit {
		return "", fmt.Errorf("file exceeds %d KiB", fileLimit>>10)
	}
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return "", errors.New("choose a UTF-8 text file")
	}
	return string(data), nil
}

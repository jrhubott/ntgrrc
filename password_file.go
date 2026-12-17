package main

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// defaultPasswordFile is where login looks for switch passwords, one "host=password" line per switch,
// with "*" as the host for a password shared by all switches
func defaultPasswordFile() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".config", "ntgrrc", "passwords")
}

// lookupPassword returns the password for host from the password file; a missing file is not an error
func lookupPassword(path string, host string) (password string, found bool, err error) {
	if path == "" {
		return "", false, nil
	}
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	if runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0 {
		return "", false, fmt.Errorf("password file %s can be read by other users; run: chmod 600 %s", path, path)
	}

	file, err := os.Open(path)
	if err != nil {
		return "", false, err
	}
	defer file.Close()

	var wildcard string
	var hasWildcard bool
	scanner := bufio.NewScanner(file)
	for lineNo := 1; scanner.Scan(); lineNo++ {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		entryHost, entryPassword, ok := strings.Cut(line, "=")
		if !ok {
			return "", false, fmt.Errorf("password file %s, line %d: expected 'host=password'", path, lineNo)
		}
		entryHost = strings.TrimSpace(entryHost)
		entryPassword = strings.TrimSpace(entryPassword)
		if entryHost == host {
			return entryPassword, true, nil
		}
		if entryHost == "*" {
			wildcard, hasWildcard = entryPassword, true
		}
	}
	if err := scanner.Err(); err != nil {
		return "", false, err
	}
	return wildcard, hasWildcard, nil
}

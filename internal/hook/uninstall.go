package hook

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/AndrewADev/bight/internal/git"
)

var ErrNotInstalled = errors.New("bight: hook not installed")

// Uninstall removes bight's block from the repo's post-checkout hook.
func Uninstall(repo *git.Repo) error {
	return uninstall(filepath.Join(repo.HooksDir(), "post-checkout"))
}

func uninstall(hookPath string) error {

	info, err := os.Stat(hookPath)
	if err != nil {
		if os.IsNotExist(err) {
			return ErrNotInstalled
		}
		return fmt.Errorf("reading hook: %w", err)
	}

	data, err := os.ReadFile(hookPath)
	if err != nil {
		return fmt.Errorf("reading hook: %w", err)
	}

	filtered, found := stripHookBlock(strings.Split(string(data), "\n"))
	if !found {
		return ErrNotInstalled
	}

	// If nothing meaningful remains beyond a shebang, remove the file entirely.
	meaningful := false
	for _, line := range filtered {
		t := strings.TrimSpace(line)
		if t != "" && t != "#!/bin/sh" {
			meaningful = true
			break
		}
	}
	if !meaningful {
		return os.Remove(hookPath)
	}

	return os.WriteFile(hookPath, []byte(strings.Join(filtered, "\n")), info.Mode())
}

// stripHookBlock removes bight's lines from a hook script: the marker-delimited
// block written by current installs, or the single invocation line written by
// installs before the markers existed (see isLegacyLine). The second return value reports whether
// anything was removed.
func stripHookBlock(lines []string) ([]string, bool) {
	filtered := make([]string, 0, len(lines))
	found := false
	inBlock := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		switch {
		case trimmed == blockBegin:
			inBlock = true
			found = true
		case trimmed == blockEnd:
			inBlock = false
		case inBlock:
		case isLegacyLine(line):
			found = true
		default:
			filtered = append(filtered, line)
		}
	}
	return filtered, found
}

// isLegacyLine reports whether line is the invocation written by installs
// before the markers existed: the path to a binary named bight followed by
// post-checkout "$@".
func isLegacyLine(line string) bool {
	exe, ok := strings.CutSuffix(strings.TrimSpace(line), ` post-checkout "$@"`)
	return ok && filepath.Base(exe) == "bight"
}

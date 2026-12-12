// Package worktreeinclude reads and writes .worktreeinclude files: lists of
// .gitignore-syntax patterns naming the ignored files that worktree tools
// copy into a new worktree. A file is selected when it matches a pattern and
// the repository's own ignore rules ignore it.
package worktreeinclude

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"slices"
	"strings"
)

// FileName is the name of the file at the root of a worktree.
const FileName = ".worktreeinclude"

// Match returns the untracked files under root that match a pattern in
// includeFile and are ignored by the repository's ignore rules. Paths are
// slash-separated, relative to root and sorted. includeFile must be an
// absolute path.
func Match(root, includeFile string) ([]string, error) {
	candidates, err := lsIgnored(root, "--exclude-from="+includeFile)
	if err != nil {
		return nil, err
	}
	if len(candidates) == 0 {
		return nil, nil
	}
	args := append([]string{"--exclude-standard", "--"}, candidates...)
	matched, err := lsIgnored(root, args...)
	if err != nil {
		return nil, err
	}
	slices.Sort(matched)
	return slices.Compact(matched), nil
}

// lsIgnored lists the untracked files under root that the exclude options
// in args select, with pathspecs taken literally.
func lsIgnored(root string, args ...string) ([]string, error) {
	cmd := exec.Command("git", append([]string{"-C", root, "ls-files", "-z", "--others", "--ignored"}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_LITERAL_PATHSPECS=1")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, gitError("git ls-files", err, stderr.String())
	}
	var paths []string
	for p := range strings.SplitSeq(string(out), "\x00") {
		if p != "" {
			paths = append(paths, p)
		}
	}
	return paths, nil
}

// IsIgnored reports whether the repository's ignore rules ignore p, a
// slash-separated path relative to root. A tracked file is not ignored.
func IsIgnored(root, p string) (bool, error) {
	cmd := exec.Command("git", "-C", root, "check-ignore", "-q", "--", p)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err == nil {
		return true, nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
		return false, nil
	}
	return false, gitError("git check-ignore", err, stderr.String())
}

func gitError(name string, err error, stderr string) error {
	if msg := strings.TrimSpace(stderr); msg != "" {
		return fmt.Errorf("%s: %s", name, msg)
	}
	return fmt.Errorf("%s: %w", name, err)
}

// Pattern returns the line that matches p, a slash-separated path relative
// to the repository root, with gitignore special characters escaped. A path
// without a slash matches at any depth, as Claude Code's own examples do.
func Pattern(p string) string {
	p = path.Clean(p)
	var sb strings.Builder
	for i, r := range p {
		switch {
		case strings.ContainsRune(`*?[\`, r):
			sb.WriteByte('\\')
		case i == 0 && (r == '#' || r == '!'):
			sb.WriteByte('\\')
		}
		sb.WriteRune(r)
	}
	out := sb.String()
	if trimmed := strings.TrimRight(out, " "); len(trimmed) < len(out) {
		out = trimmed + strings.Repeat(`\ `, len(out)-len(trimmed))
	}
	return out
}

// Contains reports whether data has a line equal to Pattern(p) or to its
// root-anchored form "/"+Pattern(p).
func Contains(data []byte, p string) bool {
	want := Pattern(p)
	for line := range strings.SplitSeq(string(data), "\n") {
		line = strings.TrimSuffix(line, "\r")
		if line == want || line == "/"+want {
			return true
		}
	}
	return false
}

// Append returns data with one line per path added at the end, starting on
// a new line.
func Append(data []byte, paths []string) []byte {
	out := slices.Clone(data)
	if len(out) > 0 && out[len(out)-1] != '\n' {
		out = append(out, '\n')
	}
	for _, p := range paths {
		out = append(out, Pattern(p)...)
		out = append(out, '\n')
	}
	return out
}

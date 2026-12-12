package git

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func mkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0755); err != nil {
		t.Fatal(err)
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

// makeMainRepo creates <dir>/.git with hooks/ and a HEAD on branch.
func makeMainRepo(t *testing.T, dir, branch string) {
	t.Helper()
	mkdir(t, filepath.Join(dir, ".git", "hooks"))
	writeFile(t, filepath.Join(dir, ".git", "HEAD"), "ref: refs/heads/"+branch+"\n")
}

// makeLinkedWorktree registers a worktree named name under main's .git and
// returns the per-worktree git dir. HEAD is set to branch.
func makeLinkedWorktree(t *testing.T, main, name, branch string) string {
	t.Helper()
	worktreeGitDir := filepath.Join(main, ".git", "worktrees", name)
	mkdir(t, worktreeGitDir)
	writeFile(t, filepath.Join(worktreeGitDir, "commondir"), "../..")
	writeFile(t, filepath.Join(worktreeGitDir, "HEAD"), "ref: refs/heads/"+branch+"\n")
	return worktreeGitDir
}

func TestDiscover_LinkedWorktreeRelativeGitdir(t *testing.T) {
	parent := t.TempDir()
	main := filepath.Join(parent, "main")
	makeMainRepo(t, main, "main")
	worktreeGitDir := makeLinkedWorktree(t, main, "wt", "wt-branch")

	wt := filepath.Join(parent, "wt")
	mkdir(t, wt)
	// Relative to the .git file's directory, as written by worktree.useRelativePaths.
	writeFile(t, filepath.Join(wt, ".git"), "gitdir: ../main/.git/worktrees/wt\n")

	repo, err := Discover(wt)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if repo.GitDir != worktreeGitDir {
		t.Errorf("GitDir = %q, want %q", repo.GitDir, worktreeGitDir)
	}
	if want := filepath.Join(main, ".git"); repo.CommonDir != want {
		t.Errorf("CommonDir = %q, want %q", repo.CommonDir, want)
	}
	if repo.Branch != "wt-branch" {
		t.Errorf("Branch = %q, want %q", repo.Branch, "wt-branch")
	}
}

func TestDiscover_BadGitFileFormat(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, ".git"), "not-a-gitdir-line")

	_, err := Discover(dir)
	if err == nil || !strings.Contains(err.Error(), "unexpected format") {
		t.Errorf("expected format error, got %v", err)
	}
}

func TestDiscover_MissingHead(t *testing.T) {
	dir := t.TempDir()
	mkdir(t, filepath.Join(dir, ".git"))

	_, err := Discover(dir)
	if err == nil || !strings.Contains(err.Error(), "HEAD") {
		t.Errorf("expected HEAD error, got %v", err)
	}
}

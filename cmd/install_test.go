package cmd

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AndrewADev/bight/internal/git"
)

func TestPromptInitConfig_NonTTYBailsOut(t *testing.T) {
	// Isolate from any real ~/.bight.yml and from the worktree's .bight.yml
	// so config.Load() returns os.ErrNotExist.
	t.Setenv("HOME", t.TempDir())
	t.Chdir(t.TempDir())

	withStubPrompt(t, false, "")

	if err := promptInitConfig(nil); err != nil {
		t.Fatalf("promptInitConfig: %v", err)
	}

	if _, err := os.Stat(".bight.yml"); !os.IsNotExist(err) {
		t.Errorf("expected no .bight.yml to be written under non-TTY, stat err=%v", err)
	}
}

func TestPromptInitConfig_TTYCreatesConfig(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Chdir(t.TempDir())

	// Accept "Create .bight.yml?" (Y), accept default project, default env
	// file, decline seed, decline add vars.
	withStubPrompt(t, true, strings.Join([]string{
		"y", // Create .bight.yml?
		"",  // Project name (default)
		"",  // Env file path (default)
		"n", // Seed from another path?
		"n", // Add env vars?
		"",
	}, "\n"))

	if err := promptInitConfig(nil); err != nil {
		t.Fatalf("promptInitConfig: %v", err)
	}

	if _, err := os.Stat(".bight.yml"); err != nil {
		t.Errorf("expected .bight.yml to be written under TTY: %v", err)
	}
}

// initRepoWithWorktreeinclude creates a git repository in a temp dir with an
// ignored .env selected by .worktreeinclude, changes into it and returns it.
func initRepoWithWorktreeinclude(t *testing.T) *git.Repo {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	t.Setenv("HOME", t.TempDir())
	dir := t.TempDir()
	if out, err := exec.Command("git", "init", dir).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	for name, content := range map[string]string{
		".gitignore":       ".env\n",
		".worktreeinclude": ".env\n",
		".env":             "DB_NAME=app\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)
	repo, err := git.Discover(".")
	if err != nil {
		t.Fatal(err)
	}
	return repo
}

func TestPromptInitConfig_ImportsWorktreeinclude(t *testing.T) {
	repo := initRepoWithWorktreeinclude(t)
	withStubPrompt(t, true, strings.Join([]string{
		"y",      // import them?
		"myproj", // Project name
		"",
	}, "\n"))

	if err := promptInitConfig(repo); err != nil {
		t.Fatalf("promptInitConfig: %v", err)
	}

	got, err := os.ReadFile(".bight.yml")
	if err != nil {
		t.Fatal(err)
	}
	want := "project: myproj\nenv_files:\n  - path: .env\n    copy: .env\n"
	if string(got) != want {
		t.Errorf(".bight.yml = %q, want %q", got, want)
	}
}

func TestPromptInitConfig_DeclinedImportFallsThrough(t *testing.T) {
	repo := initRepoWithWorktreeinclude(t)
	out := withStubPrompt(t, true, strings.Join([]string{
		"n", // import them?
		"n", // Create .bight.yml?
		"",
	}, "\n"))

	if err := promptInitConfig(repo); err != nil {
		t.Fatalf("promptInitConfig: %v", err)
	}

	if !strings.Contains(out.String(), "Create .bight.yml?") {
		t.Errorf("expected the regular setup prompt after declining, got %q", out.String())
	}
	if _, err := os.Stat(".bight.yml"); !os.IsNotExist(err) {
		t.Errorf("expected no .bight.yml, stat err=%v", err)
	}
}

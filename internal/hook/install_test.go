package hook

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func readHook(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading hook: %v", err)
	}
	return string(data)
}

func TestInstallFresh(t *testing.T) {
	dir := makeHooksDir(t)
	path := hookFile(dir)

	if err := install(path, "/usr/local/bin/bight"); err != nil {
		t.Fatalf("install() error: %v", err)
	}

	want := hookScript("/usr/local/bin/bight")
	if got := readHook(t, path); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0755 {
		t.Errorf("permissions = %o, want %o", got, 0755)
	}
}

func TestInstallReinstallReplacesBlock(t *testing.T) {
	dir := makeHooksDir(t)
	path := hookFile(dir)

	if err := install(path, "/old/bight"); err != nil {
		t.Fatalf("first install() error: %v", err)
	}
	if err := install(path, "/new/bight"); err != nil {
		t.Fatalf("second install() error: %v", err)
	}

	want := hookScript("/new/bight")
	if got := readHook(t, path); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestInstallReplacesLegacyLine(t *testing.T) {
	dir := makeHooksDir(t)
	path := hookFile(dir)
	writeHook(t, path, "#!/bin/sh\n/some/other/tool run \"$@\"\n/old/bight post-checkout \"$@\"\n")

	if err := install(path, "/new/bight"); err != nil {
		t.Fatalf("install() error: %v", err)
	}

	content := readHook(t, path)
	if strings.Contains(content, "/old/bight") {
		t.Errorf("legacy line still present:\n%s", content)
	}
	if n := strings.Count(content, blockBegin); n != 1 {
		t.Errorf("found %d bight blocks, want 1:\n%s", n, content)
	}
	if !strings.Contains(content, "/some/other/tool") {
		t.Error("other hook content was removed")
	}
}

func TestInstallPreservesForeignContent(t *testing.T) {
	dir := makeHooksDir(t)
	path := hookFile(dir)
	writeHook(t, path, "#!/bin/sh\n/some/other/tool run \"$@\"\n")

	if err := install(path, "/usr/local/bin/bight"); err != nil {
		t.Fatalf("install() error: %v", err)
	}

	want := "#!/bin/sh\n" + hookBlock("/usr/local/bin/bight") + "/some/other/tool run \"$@\"\n"
	if got := readHook(t, path); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestInstallKeepsExistingShebang(t *testing.T) {
	dir := makeHooksDir(t)
	path := hookFile(dir)
	writeHook(t, path, "#!/bin/bash\n/some/other/tool run \"$@\"\n")

	if err := install(path, "/usr/local/bin/bight"); err != nil {
		t.Fatalf("install() error: %v", err)
	}

	content := readHook(t, path)
	if !strings.HasPrefix(content, "#!/bin/bash\n") {
		t.Errorf("existing shebang not kept:\n%s", content)
	}
	if strings.Contains(content, shebang) {
		t.Errorf("default shebang added alongside existing one:\n%s", content)
	}
}

func TestInstallAddsMissingShebang(t *testing.T) {
	dir := makeHooksDir(t)
	path := hookFile(dir)
	writeHook(t, path, "/some/other/tool run \"$@\"\n")

	if err := install(path, "/usr/local/bin/bight"); err != nil {
		t.Fatalf("install() error: %v", err)
	}

	want := "#!/bin/sh\n" + hookBlock("/usr/local/bin/bight") + "/some/other/tool run \"$@\"\n"
	if got := readHook(t, path); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestInstallMakesHookExecutable(t *testing.T) {
	dir := makeHooksDir(t)
	path := hookFile(dir)
	writeHook(t, path, "#!/bin/sh\n/some/other/tool run \"$@\"\n")
	if err := os.Chmod(path, 0640); err != nil {
		t.Fatal(err)
	}

	if err := install(path, "/usr/local/bin/bight"); err != nil {
		t.Fatalf("install() error: %v", err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0750 {
		t.Errorf("permissions = %o, want %o", got, 0750)
	}
}

func TestInstallThenUninstallRoundTrip(t *testing.T) {
	dir := makeHooksDir(t)
	path := hookFile(dir)
	original := "#!/bin/sh\n/some/other/tool run \"$@\"\n"
	writeHook(t, path, original)

	if err := install(path, "/usr/local/bin/bight"); err != nil {
		t.Fatalf("install() error: %v", err)
	}
	if err := uninstall(path); err != nil {
		t.Fatalf("uninstall() error: %v", err)
	}

	if got := readHook(t, path); got != original {
		t.Errorf("got:\n%s\nwant:\n%s", got, original)
	}
}

// fakeBight writes an executable at path that records its arguments to logFile.
func fakeBight(t *testing.T, path, logFile string) {
	t.Helper()
	script := "#!/bin/sh\necho \"$0 $*\" > " + logFile + "\n"
	if err := os.WriteFile(path, []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
}

func runHook(t *testing.T, exe string) (string, error) {
	t.Helper()
	hookPath := filepath.Join(t.TempDir(), "post-checkout")
	if err := os.WriteFile(hookPath, []byte(hookScript(exe)), 0755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("sh", hookPath, "aaa", "bbb", "1")
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestHookScript_UsesInstalledPath(t *testing.T) {
	dir := t.TempDir()
	logFile := filepath.Join(dir, "log")
	exe := filepath.Join(dir, "bight")
	fakeBight(t, exe, logFile)

	if out, err := runHook(t, exe); err != nil {
		t.Fatalf("hook failed: %v\n%s", err, out)
	}
	got, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatalf("installed binary was not invoked: %v", err)
	}
	want := exe + " post-checkout aaa bbb 1\n"
	if string(got) != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestHookScript_MissingBinaryExitsZero(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "gone", "bight")

	out, err := runHook(t, missing)
	if err != nil {
		t.Fatalf("expected exit 0, got %v\n%s", err, out)
	}
	want := "bight: " + missing + " not found; run 'bight install' again\n"
	if out != want {
		t.Errorf("got %q, want %q", out, want)
	}
}

func TestHookScript_NonExecutableBinaryExitsZero(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "bight")
	if err := os.WriteFile(exe, []byte("#!/bin/sh\n"), 0644); err != nil {
		t.Fatal(err)
	}

	out, err := runHook(t, exe)
	if err != nil {
		t.Fatalf("expected exit 0, got %v\n%s", err, out)
	}
	want := "bight: " + exe + " is not executable\n"
	if out != want {
		t.Errorf("got %q, want %q", out, want)
	}
}

func TestHookScript_QuotesSpecialCharacters(t *testing.T) {
	dir := filepath.Join(t.TempDir(), `it's "$HOME" \ `+"`x`")
	if err := os.Mkdir(dir, 0755); err != nil {
		t.Fatal(err)
	}
	logFile := filepath.Join(t.TempDir(), "log")
	exe := filepath.Join(dir, "bight")
	fakeBight(t, exe, logFile)

	if out, err := runHook(t, exe); err != nil {
		t.Fatalf("hook failed: %v\n%s", err, out)
	}
	got, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatalf("installed binary was not invoked: %v", err)
	}
	want := exe + " post-checkout aaa bbb 1\n"
	if string(got) != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestShellQuote(t *testing.T) {
	tests := []struct{ in, want string }{
		{"/usr/local/bin/bight", `'/usr/local/bin/bight'`},
		{"/a b/bight", `'/a b/bight'`},
		{"/it's/bight", `'/it'\''s/bight'`},
		{"", `''`},
	}
	for _, tt := range tests {
		if got := shellQuote(tt.in); got != tt.want {
			t.Errorf("shellQuote(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestHookScript_Shellcheck(t *testing.T) {
	shellcheck, err := exec.LookPath("shellcheck")
	if err != nil {
		t.Skip("shellcheck not installed")
	}
	cmd := exec.Command(shellcheck, "-s", "sh", "-")
	cmd.Stdin = strings.NewReader(hookScript("/usr/local/bin/bight"))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Errorf("shellcheck: %v\n%s", err, out)
	}
}

func TestInstallKeepsGitLFSLine(t *testing.T) {
	dir := makeHooksDir(t)
	path := hookFile(dir)
	lfs := `command -v git-lfs >/dev/null 2>&1 || { echo >&2 "git-lfs missing"; exit 2; }
git lfs post-checkout "$@"`
	writeHook(t, path, "#!/bin/sh\n"+lfs+"\n")

	if err := install(path, "/usr/local/bin/bight"); err != nil {
		t.Fatalf("install() error: %v", err)
	}

	want := "#!/bin/sh\n" + hookBlock("/usr/local/bin/bight") + lfs + "\n"
	if got := readHook(t, path); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestInstallRejectsNonShellHook(t *testing.T) {
	for _, shebangLine := range []string{"#!/usr/bin/python3", "#!/usr/bin/env python3", "#!/usr/bin/env -S node --no-warnings"} {
		t.Run(shebangLine, func(t *testing.T) {
			dir := makeHooksDir(t)
			path := hookFile(dir)
			original := shebangLine + "\nprint('hi')\n"
			writeHook(t, path, original)

			err := install(path, "/usr/local/bin/bight")
			if err == nil || !strings.Contains(err.Error(), "not a POSIX shell") {
				t.Errorf("expected POSIX shell error, got %v", err)
			}
			if got := readHook(t, path); got != original {
				t.Errorf("hook modified:\n%s", got)
			}
		})
	}
}

func TestInstallAcceptsEnvShell(t *testing.T) {
	dir := makeHooksDir(t)
	path := hookFile(dir)
	writeHook(t, path, "#!/usr/bin/env bash\n/some/other/tool run \"$@\"\n")

	if err := install(path, "/usr/local/bin/bight"); err != nil {
		t.Fatalf("install() error: %v", err)
	}
	if got := readHook(t, path); !strings.HasPrefix(got, "#!/usr/bin/env bash\n"+blockBegin+"\n") {
		t.Errorf("block not inserted after shebang:\n%s", got)
	}
}

func TestShebangInterpreter(t *testing.T) {
	tests := []struct{ line, want string }{
		{"#!/bin/sh", "sh"},
		{"#!/bin/bash -e", "bash"},
		{"#! /bin/sh", "sh"},
		{"#!/usr/bin/env bash", "bash"},
		{"#!/usr/bin/env -S bash -e", "bash"},
		{"#!/usr/bin/env LC_ALL=C sh", "sh"},
		{"#!/usr/bin/python3", "python3"},
		{"#!", ""},
	}
	for _, tt := range tests {
		if got := shebangInterpreter(tt.line); got != tt.want {
			t.Errorf("shebangInterpreter(%q) = %q, want %q", tt.line, got, tt.want)
		}
	}
}

func TestInstalledHookRunsBeforeExec(t *testing.T) {
	dir := makeHooksDir(t)
	path := hookFile(dir)
	writeHook(t, path, "#!/bin/sh\nexec true\n")
	logFile := filepath.Join(t.TempDir(), "log")
	exe := filepath.Join(t.TempDir(), "bight")
	fakeBight(t, exe, logFile)

	if err := install(path, exe); err != nil {
		t.Fatalf("install() error: %v", err)
	}
	if out, err := exec.Command("sh", path, "aaa", "bbb", "1").CombinedOutput(); err != nil {
		t.Fatalf("hook failed: %v\n%s", err, out)
	}
	if _, err := os.Stat(logFile); err != nil {
		t.Errorf("bight was not invoked: %v", err)
	}
}

func TestInstalledHookContinuesAfterBightFails(t *testing.T) {
	dir := makeHooksDir(t)
	path := hookFile(dir)
	marker := filepath.Join(t.TempDir(), "ran")
	writeHook(t, path, "#!/bin/sh -e\ntouch "+marker+"\n")
	exe := filepath.Join(t.TempDir(), "bight")
	if err := os.WriteFile(exe, []byte("#!/bin/sh\nexit 1\n"), 0755); err != nil {
		t.Fatal(err)
	}

	if err := install(path, exe); err != nil {
		t.Fatalf("install() error: %v", err)
	}
	if out, err := exec.Command(path, "aaa", "bbb", "1").CombinedOutput(); err != nil {
		t.Fatalf("hook failed: %v\n%s", err, out)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Errorf("rest of hook did not run: %v", err)
	}
}

func TestCheck(t *testing.T) {
	quoted := "/Users/me/it's/bight"
	tests := []struct {
		name, content, exe string
		wantErr            bool
	}{
		{"single-quoted path", hookScript(quoted), quoted, false},
		{"double-quoted path", "#!/bin/sh\nBIGHT=\"/usr/local/bin/bight\"\n", "/usr/local/bin/bight", false},
		{"other binary", hookScript("/other/bight"), quoted, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := hookFile(makeHooksDir(t))
			writeHook(t, path, tt.content)
			if err := check(path, tt.exe); (err != nil) != tt.wantErr {
				t.Errorf("check() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestCheckNoHook(t *testing.T) {
	if err := check(hookFile(makeHooksDir(t)), "/usr/local/bin/bight"); err == nil {
		t.Error("expected error for missing hook")
	}
}

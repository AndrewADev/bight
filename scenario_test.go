package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/rogpeppe/go-internal/testscript"
)

// requireGitEnv, when set to a non-empty value, turns a missing git binary
// into a test failure.
const requireGitEnv = "BIGHT_TEST_REQUIRE_GIT"

// gitBinaryEnv names the git binary the scenarios run: a path, or a command
// name looked up on PATH. Empty selects "git".
const gitBinaryEnv = "BIGHT_TEST_GIT"

// minGitVersion is the oldest git release the suite accepts. The zero value
// accepts every release.
var minGitVersion = gitVersion{}

// gitProfile is a named set of git defaults under which every scenario in
// testdata/script runs.
type gitProfile struct {
	name string
	// env holds environment variables for git, as NAME=value.
	env []string
	// config holds git config entries passed through GIT_CONFIG_COUNT.
	config []configEntry
}

type configEntry struct{ key, value string }

var gitProfiles = []gitProfile{
	{
		name: "current",
	},
}

// identityName and identityEmail are the author and committer of every
// commit a script makes.
const (
	identityName  = "Bight Scenario"
	identityEmail = "scenario@bight.test"
)

// baseConfig is the git config every profile starts from. Git older than
// 2.31 does not read GIT_CONFIG_COUNT and runs without these entries.
var baseConfig = []configEntry{
	{"user.name", identityName},
	{"user.email", identityEmail},
}

type gitVersion struct{ major, minor int }

// configEnvGit is the first git release that reads GIT_CONFIG_COUNT.
var configEnvGit = gitVersion{2, 31}

func (v gitVersion) atLeast(floor gitVersion) bool {
	return v.major > floor.major || (v.major == floor.major && v.minor >= floor.minor)
}

var gitVersionPattern = regexp.MustCompile(`(\d+)\.(\d+)`)

// parseGitVersion extracts major.minor from text such as
// "git version 2.39.5 (Apple Git-154)", "git version 2.43.0.windows.1",
// "git version 2.48.0-rc1" or "2.48".
func parseGitVersion(text string) (gitVersion, error) {
	m := gitVersionPattern.FindStringSubmatch(text)
	if m == nil {
		return gitVersion{}, fmt.Errorf("no version number in %q", text)
	}
	major, _ := strconv.Atoi(m[1])
	minor, _ := strconv.Atoi(m[2])
	return gitVersion{major, minor}, nil
}

// resolveGit returns the absolute path of the git binary under test.
func resolveGit() (string, error) {
	name := os.Getenv(gitBinaryEnv)
	if name == "" {
		name = "git"
	}
	found, err := exec.LookPath(name)
	if err != nil {
		return "", err
	}
	return filepath.Abs(found)
}

// gitShimDir creates a directory holding one entry, a symlink named git
// (git.exe for a .exe binary) that points at gitPath.
func gitShimDir(t *testing.T, gitPath string) string {
	t.Helper()
	dir := t.TempDir()
	name := "git"
	if strings.EqualFold(filepath.Ext(gitPath), ".exe") {
		name = "git.exe"
	}
	if err := os.Symlink(gitPath, filepath.Join(dir, name)); err != nil {
		t.Fatalf("linking %s: %v", gitPath, err)
	}
	return dir
}

// installedGitVersion runs `git version` with the binary at gitPath and
// returns its output line and the release parsed from it.
func installedGitVersion(gitPath string) (string, gitVersion, error) {
	out, err := exec.Command(gitPath, "version").Output()
	if err != nil {
		return "", gitVersion{}, fmt.Errorf("running %s version: %w", gitPath, err)
	}
	line, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
	version, err := parseGitVersion(line)
	return line, version, err
}

// insideRepo reports whether dir or one of its parents holds a .git entry.
func insideRepo(dir string) bool {
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		dir = resolved
	}
	for {
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			return true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return false
		}
		dir = parent
	}
}

// scriptTempDir returns the directory testscript creates work directories in.
func scriptTempDir() string {
	if dir := os.Getenv("GOTMPDIR"); dir != "" {
		return dir
	}
	return os.TempDir()
}

func TestMain(m *testing.M) {
	testscript.Main(m, map[string]func(){
		"bight": main,
	})
}

// skipOrFail skips t, or fails it when requireGitEnv is set.
func skipOrFail(t *testing.T, msg string) {
	t.Helper()
	if os.Getenv(requireGitEnv) != "" {
		t.Fatalf("%s (%s is set)", msg, requireGitEnv)
	}
	t.Skip(msg)
}

// TestScenarios runs every script in testdata/script against a real git
// binary, once per git profile. It prints the version of that binary once.
func TestScenarios(t *testing.T) {
	gitPath, err := resolveGit()
	if err != nil {
		if os.Getenv(gitBinaryEnv) != "" {
			t.Fatalf("resolving %s: %v", gitBinaryEnv, err)
		}
		skipOrFail(t, fmt.Sprintf("scenario tests need a git binary on PATH: %v", err))
	}
	versionLine, installed, err := installedGitVersion(gitPath)
	if err != nil {
		t.Fatalf("reading the installed git version: %v", err)
	}
	fmt.Printf("scenario tests: %s (%s)\n", versionLine, gitPath)
	if !installed.atLeast(minGitVersion) {
		t.Fatalf("%s at %s is older than git %d.%d, the minimum the suite accepts",
			versionLine, gitPath, minGitVersion.major, minGitVersion.minor)
	}
	shimDir := ""
	if os.Getenv(gitBinaryEnv) != "" {
		shimDir = gitShimDir(t, gitPath)
	}
	tempInRepo := insideRepo(scriptTempDir())
	for _, p := range gitProfiles {
		t.Run(p.name, func(t *testing.T) {
			if len(p.config) > 0 && !installed.atLeast(configEnvGit) {
				t.Skipf("profile %s sets git config through GIT_CONFIG_COUNT, which %s does not read", p.name, versionLine)
			}
			testscript.Run(t, testscript.Params{
				Dir:                 filepath.Join("testdata", "script"),
				RequireExplicitExec: true,
				RequireUniqueNames:  true,
				Setup: func(env *testscript.Env) error {
					useGit(env, shimDir)
					return p.setup(env)
				},
				Condition: func(cond string) (bool, error) {
					if cond == "temp-in-repo" {
						return tempInRepo, nil
					}
					return gitCondition(installed, cond)
				},
				Cmds: map[string]func(ts *testscript.TestScript, neg bool, args []string){
					"append": appendFile,
				},
			})
		})
	}
}

// useGit puts shimDir, when set, first on the script's PATH and forwards
// GIT_EXEC_PATH from the test process.
func useGit(env *testscript.Env, shimDir string) {
	if shimDir != "" {
		env.Setenv("PATH", shimDir+string(os.PathListSeparator)+env.Getenv("PATH"))
	}
	if execPath := os.Getenv("GIT_EXEC_PATH"); execPath != "" {
		env.Setenv("GIT_EXEC_PATH", execPath)
	}
}

// setup points HOME at $WORK/home, disables user and system git config,
// fixes the commit identity and dates and exports the profile's git defaults.
func (p gitProfile) setup(env *testscript.Env) error {
	home := filepath.Join(env.WorkDir, "home")
	if err := os.MkdirAll(home, 0o755); err != nil {
		return err
	}
	env.Setenv("HOME", home)
	env.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	env.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, role := range []string{"AUTHOR", "COMMITTER"} {
		env.Setenv("GIT_"+role+"_NAME", identityName)
		env.Setenv("GIT_"+role+"_EMAIL", identityEmail)
	}
	env.Setenv("GIT_AUTHOR_DATE", "2026-01-01T00:00:00Z")
	env.Setenv("GIT_COMMITTER_DATE", "2026-01-01T00:00:00Z")

	config := append(append([]configEntry{}, baseConfig...), p.config...)
	env.Setenv("GIT_CONFIG_COUNT", strconv.Itoa(len(config)))
	for i, entry := range config {
		env.Setenv(fmt.Sprintf("GIT_CONFIG_KEY_%d", i), entry.key)
		env.Setenv(fmt.Sprintf("GIT_CONFIG_VALUE_%d", i), entry.value)
	}
	for _, kv := range p.env {
		name, value, _ := strings.Cut(kv, "=")
		env.Setenv(name, value)
	}
	return nil
}

// gitCondition evaluates [git:<major>.<minor>], true when the installed git
// is that release or newer.
func gitCondition(installed gitVersion, cond string) (bool, error) {
	text, ok := strings.CutPrefix(cond, "git:")
	if !ok {
		return false, fmt.Errorf("unknown condition %q", cond)
	}
	floor, err := parseGitVersion(text)
	if err != nil {
		return false, err
	}
	return installed.atLeast(floor), nil
}

// appendFile implements `append <file> <source>`: the content of source is
// added to the end of file.
func appendFile(ts *testscript.TestScript, neg bool, args []string) {
	if neg || len(args) != 2 {
		ts.Fatalf("usage: append file source")
	}
	target := ts.MkAbs(args[0])
	info, err := os.Stat(target)
	ts.Check(err)
	f, err := os.OpenFile(target, os.O_APPEND|os.O_WRONLY, info.Mode())
	ts.Check(err)
	_, err = f.WriteString(ts.ReadFile(args[1]))
	ts.Check(err)
	ts.Check(f.Close())
}

func TestParseGitVersion(t *testing.T) {
	tests := []struct {
		text string
		want gitVersion
	}{
		{"git version 2.52.0", gitVersion{2, 52}},
		{"git version 2.39.5 (Apple Git-154)", gitVersion{2, 39}},
		{"git version 2.43.0.windows.1", gitVersion{2, 43}},
		{"git version 2.48.0-rc1", gitVersion{2, 48}},
		{"git version 2.48.0.rc2.32.g1a2b3c", gitVersion{2, 48}},
		{"git version 2.47.GIT", gitVersion{2, 47}},
		{"git version 2.17.1", gitVersion{2, 17}},
		{"git version 3.0.0", gitVersion{3, 0}},
		{"2.48", gitVersion{2, 48}},
	}
	for _, tt := range tests {
		got, err := parseGitVersion(tt.text)
		if err != nil {
			t.Errorf("parseGitVersion(%q): %v", tt.text, err)
			continue
		}
		if got != tt.want {
			t.Errorf("parseGitVersion(%q) = %v, want %v", tt.text, got, tt.want)
		}
	}
	if _, err := parseGitVersion("git version unknown"); err == nil {
		t.Error(`parseGitVersion("git version unknown") returned no error`)
	}
}

func TestGitShimDir(t *testing.T) {
	tests := []struct{ gitPath, want string }{
		{"/opt/git/bin/git", "git"},
		{"/opt/git/bin/git-2.17.1", "git"},
		{`C:\Git\cmd\git.exe`, "git.exe"},
	}
	for _, tt := range tests {
		entries, err := os.ReadDir(gitShimDir(t, tt.gitPath))
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 1 || entries[0].Name() != tt.want {
			t.Errorf("gitShimDir(%q) holds %v, want one entry %q", tt.gitPath, entries, tt.want)
		}
	}
}

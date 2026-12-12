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

// baseConfig is the git config every profile starts from.
var baseConfig = []configEntry{
	{"user.name", "Bight Scenario"},
	{"user.email", "scenario@bight.test"},
}

type gitVersion struct{ major, minor int }

func (v gitVersion) atLeast(floor gitVersion) bool {
	return v.major > floor.major || (v.major == floor.major && v.minor >= floor.minor)
}

var gitVersionPattern = regexp.MustCompile(`(\d+)\.(\d+)`)

// parseGitVersion extracts major.minor from text such as
// "git version 2.39.3 (Apple Git-146)" or "2.48".
func parseGitVersion(text string) (gitVersion, error) {
	m := gitVersionPattern.FindStringSubmatch(text)
	if m == nil {
		return gitVersion{}, fmt.Errorf("no version number in %q", text)
	}
	major, _ := strconv.Atoi(m[1])
	minor, _ := strconv.Atoi(m[2])
	return gitVersion{major, minor}, nil
}

// installedGitVersion runs `git version` with the binary at gitPath.
func installedGitVersion(gitPath string) (gitVersion, error) {
	out, err := exec.Command(gitPath, "version").Output()
	if err != nil {
		return gitVersion{}, fmt.Errorf("running %s version: %w", gitPath, err)
	}
	return parseGitVersion(string(out))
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
// binary, once per git profile.
func TestScenarios(t *testing.T) {
	gitPath, err := exec.LookPath("git")
	if err != nil {
		skipOrFail(t, fmt.Sprintf("scenario tests need a git binary on PATH: %v", err))
	}
	installed, err := installedGitVersion(gitPath)
	if err != nil {
		t.Fatalf("reading the installed git version: %v", err)
	}
	tempInRepo := insideRepo(scriptTempDir())
	for _, p := range gitProfiles {
		t.Run(p.name, func(t *testing.T) {
			testscript.Run(t, testscript.Params{
				Dir:                 filepath.Join("testdata", "script"),
				RequireExplicitExec: true,
				RequireUniqueNames:  true,
				Setup:               p.setup,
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

// setup points HOME at $WORK/home, disables user and system git config and
// exports the profile's git defaults.
func (p gitProfile) setup(env *testscript.Env) error {
	home := filepath.Join(env.WorkDir, "home")
	if err := os.MkdirAll(home, 0o755); err != nil {
		return err
	}
	env.Setenv("HOME", home)
	env.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	env.Setenv("GIT_CONFIG_NOSYSTEM", "1")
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

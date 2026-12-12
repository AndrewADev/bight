package hook

import (
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"text/template"

	"github.com/AndrewADev/bight/internal/git"
)

const (
	blockBegin = "# bight:begin"
	blockEnd   = "# bight:end"
	shebang    = "#!/bin/sh"
)

// hookTemplate renders the marker-delimited section bight owns inside the
// hook. The section checks the binary recorded at install before running it;
// a missing or non-executable binary prints a hint. Neither that nor a failing
// bight stops the rest of the hook from running.
//
//go:embed hook.sh.tmpl
var hookTemplate string

var hookTmpl = template.Must(template.New("hook").
	Funcs(template.FuncMap{"shquote": shellQuote}).
	Parse(hookTemplate))

// hookBlock renders bight's hook section for the binary at exe. It panics if
// the template fails to execute.
func hookBlock(exe string) string {
	var b strings.Builder
	if err := hookTmpl.Execute(&b, struct{ Begin, End, Exe string }{blockBegin, blockEnd, exe}); err != nil {
		panic(err)
	}
	return b.String()
}

// hookScript renders the complete hook written when no post-checkout hook
// exists.
func hookScript(exe string) string {
	return shebang + "\n" + hookBlock(exe)
}

// posixShells are the interpreters a hook can name for bight to add its
// block to it.
var posixShells = map[string]bool{
	"sh": true, "bash": true, "dash": true, "ash": true, "ksh": true, "mksh": true, "zsh": true,
}

// shellQuote wraps s in single quotes for POSIX sh, escaping embedded single
// quotes.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// Install writes the post-checkout hook into the repo's hooks directory.
func Install(repo *git.Repo) error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("resolving binary path: %w", err)
	}

	hooksDir := repo.HooksDir()
	if _, err := os.Stat(hooksDir); errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%s not found — are you in a git repo?", hooksDir)
	}

	return install(filepath.Join(hooksDir, "post-checkout"), exe)
}

// install writes bight's block into the hook at hookPath. A missing hook is
// created from hookScript. An existing hook keeps its shebang and other
// content; any prior bight block or legacy invocation line is removed and the
// block is inserted directly after the shebang. Its mode is kept, with the
// execute bit added wherever the read bit is set. A hook whose shebang names
// an interpreter other than a POSIX shell is left unchanged and an error is
// returned.
func install(hookPath, exe string) error {
	info, err := os.Stat(hookPath)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			if err := os.WriteFile(hookPath, []byte(hookScript(exe)), 0755); err != nil {
				return fmt.Errorf("writing hook: %w", err)
			}
			return nil
		}
		return fmt.Errorf("reading hook: %w", err)
	}

	data, err := os.ReadFile(hookPath)
	if err != nil {
		return fmt.Errorf("reading hook: %w", err)
	}

	filtered, _ := stripHookBlock(strings.Split(string(data), "\n"))
	first := shebang
	if len(filtered) > 0 && strings.HasPrefix(filtered[0], "#!") {
		first = filtered[0]
		filtered = filtered[1:]
		if interp := shebangInterpreter(first); !posixShells[interp] {
			return fmt.Errorf("%s runs with %q, not a POSIX shell; call %q with the hook's arguments from it", hookPath, interp, exe+" post-checkout")
		}
	}
	rest := strings.TrimRight(strings.Join(filtered, "\n"), "\n")

	var b strings.Builder
	b.WriteString(first)
	b.WriteString("\n")
	b.WriteString(hookBlock(exe))
	if rest != "" {
		b.WriteString(rest)
		b.WriteString("\n")
	}

	if err := os.WriteFile(hookPath, []byte(b.String()), 0755); err != nil {
		return fmt.Errorf("writing hook: %w", err)
	}
	if perm := info.Mode().Perm(); executable(perm) != perm {
		if err := os.Chmod(hookPath, executable(perm)); err != nil {
			return fmt.Errorf("setting hook mode: %w", err)
		}
	}
	return nil
}

// executable adds the execute bit to perm wherever it has the read bit.
func executable(perm fs.FileMode) fs.FileMode {
	return perm | (perm&0444)>>2
}

// shebangInterpreter returns the base name of the interpreter a shebang line
// names, looking past /usr/bin/env and its options.
func shebangInterpreter(line string) string {
	fields := strings.Fields(strings.TrimPrefix(line, "#!"))
	if len(fields) == 0 {
		return ""
	}
	interp := filepath.Base(fields[0])
	if interp != "env" {
		return interp
	}
	for _, f := range fields[1:] {
		if !strings.HasPrefix(f, "-") && !strings.Contains(f, "=") {
			return filepath.Base(f)
		}
	}
	return ""
}

// Check returns an error if the post-checkout hook is not installed or does
// not reference the current binary path.
func Check(repo *git.Repo) error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("resolving binary path: %w", err)
	}

	return check(filepath.Join(repo.HooksDir(), "post-checkout"), exe)
}

func check(hookPath, exe string) error {
	data, err := os.ReadFile(hookPath)
	if err != nil {
		return fmt.Errorf("hook not found")
	}

	content := string(data)
	if !strings.Contains(content, exe) && !strings.Contains(content, shellQuote(exe)) {
		return fmt.Errorf("hook exists but does not reference current binary")
	}
	return nil
}

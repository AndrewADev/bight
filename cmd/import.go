package cmd

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/AndrewADev/bight/internal/config"
	"github.com/AndrewADev/bight/internal/git"
	"github.com/AndrewADev/bight/internal/output"
	"github.com/AndrewADev/bight/internal/worktreeinclude"
	"github.com/spf13/cobra"
)

func importCmd() *cobra.Command {
	var format string
	var dryRun bool

	cmd := &cobra.Command{
		Use:   "import",
		Short: "Add env_files entries from another tool's file",
		Long: `Adds env_files entries to the repo config from another tool's file. Without
a repo config, .bight.yml is created at the worktree root.

Formats (--format, default worktreeinclude):

  worktreeinclude  Reads .worktreeinclude at the root of the current worktree
                   and selects the files in the main worktree that match one
                   of its patterns and are ignored by git. Each selected file
                   without an env_files entry gets one, seeded from the same
                   path in the main worktree:

                     - path: .env
                       copy: .env`,
		Example:      "  bight import\n  bight import --dry-run",
		Args:         cobra.NoArgs,
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := checkFormat(format); err != nil {
				return err
			}
			repo, err := enterRepo()
			if err != nil {
				return err
			}
			matched, err := matchWorktreeinclude(repo)
			if errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("no %s found at %s", worktreeinclude.FileName, repo.Root)
			}
			if err != nil {
				return err
			}
			return importPaths(repo, matched, dryRun)
		},
	}

	addFormatFlag(cmd, &format)
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "Print the env_files entries that would be added without modifying any files")
	return cmd
}

// matchWorktreeinclude returns the files in the main worktree that the
// .worktreeinclude at repo.Root selects. The error wraps os.ErrNotExist when
// there is no .worktreeinclude.
func matchWorktreeinclude(repo *git.Repo) ([]string, error) {
	includeFile := filepath.Join(repo.Root, worktreeinclude.FileName)
	if _, err := os.Stat(includeFile); err != nil {
		return nil, err
	}
	return worktreeinclude.Match(repo.MainRoot(), includeFile)
}

func importPaths(repo *git.Repo, matched []string, dryRun bool) error {
	prefix := "bight"
	if dryRun {
		prefix = "bight " + output.Dim("(dry-run)")
	}
	if len(matched) == 0 {
		fmt.Printf("%s: %s selects no ignored files\n", prefix, worktreeinclude.FileName)
		return nil
	}

	cfgPath, exists, err := repoConfigFile(repo.MainRoot())
	if err != nil {
		return err
	}

	existing := map[string]bool{}
	var data []byte
	if exists {
		data, err = os.ReadFile(cfgPath)
		if err != nil {
			return err
		}
		cfg, _, err := config.LoadFrom(cfgPath)
		if err != nil {
			return fmt.Errorf("%s: %w", cfgPath, err)
		}
		for _, ef := range cfg.EnvFiles {
			existing[path.Clean(filepath.ToSlash(ef.Path))] = true
		}
	}

	display := displayPath(cfgPath)
	var added []string
	for _, p := range matched {
		if existing[p] {
			fmt.Println(output.Dim(fmt.Sprintf("bight: %s already in %s, skipped", p, display)))
			continue
		}
		added = append(added, p)
	}
	if len(added) == 0 {
		return nil
	}

	if dryRun {
		fmt.Printf("%s: would add to %s:\n%s", prefix, display, config.CopyEntries(added, "  "))
		return nil
	}

	var out []byte
	if exists {
		out, err = config.AppendCopyEntries(data, added)
	} else {
		var s string
		s, err = config.GenerateCopies(filepath.Base(repo.MainRoot()), added)
		out = []byte(s)
	}
	if err != nil {
		return fmt.Errorf("%s: %w", display, err)
	}
	if err := writeFilePreservingMode(cfgPath, out); err != nil {
		return err
	}
	if !exists {
		fmt.Println(output.Green("bight: created " + display))
	}
	for _, p := range added {
		fmt.Printf("bight: %s %s added %s %s\n", display, output.Dim("→"), output.Cyan(p), output.Dim("(copy: "+p+")"))
	}
	return nil
}

// repoConfigFile returns the repo config file bight reads: --config,
// BIGHT_CONFIG, .bight.yml or .bight.yaml in the working directory, then in
// mainRoot. exists is false when none of them exists; path is then the
// --config or BIGHT_CONFIG value, or .bight.yml in the working directory.
func repoConfigFile(mainRoot string) (p string, exists bool, err error) {
	explicit := configPath
	if explicit == "" {
		explicit = os.Getenv(envConfigPath)
	}
	if explicit != "" {
		ok, err := fileExists(explicit)
		return explicit, ok, err
	}
	for _, dir := range []string{".", mainRoot} {
		for _, name := range []string{".bight.yml", ".bight.yaml"} {
			candidate := filepath.Join(dir, name)
			ok, err := fileExists(candidate)
			if err != nil || ok {
				return candidate, ok, err
			}
		}
	}
	return ".bight.yml", false, nil
}

func fileExists(p string) (bool, error) {
	_, err := os.Stat(p)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return false, err
}

// writeFilePreservingMode writes data to p, keeping p's permissions when it
// exists and using 0644 otherwise.
func writeFilePreservingMode(p string, data []byte) error {
	mode := os.FileMode(0o644)
	if info, err := os.Stat(p); err == nil {
		mode = info.Mode().Perm()
	}
	return os.WriteFile(p, data, mode)
}

// displayPath returns p relative to the working directory when it lies
// inside it, and p otherwise.
func displayPath(p string) string {
	cwd, err := os.Getwd()
	if err != nil {
		return p
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return p
	}
	rel, err := filepath.Rel(cwd, abs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return p
	}
	return rel
}

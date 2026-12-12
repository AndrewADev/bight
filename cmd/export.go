package cmd

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/AndrewADev/bight/internal/config"
	"github.com/AndrewADev/bight/internal/output"
	"github.com/AndrewADev/bight/internal/worktreeinclude"
	"github.com/spf13/cobra"
)

func exportCmd() *cobra.Command {
	var format string
	var toStdout bool

	cmd := &cobra.Command{
		Use:   "export",
		Short: "Write env_files entries to another tool's file",
		Long: `Writes env_files entries to another tool's file.

Formats (--format, default worktreeinclude):

  worktreeinclude  Appends a line to .worktreeinclude at the root of the
                   current worktree for each env_files entry whose copy
                   source is the same path in the main worktree (path: .env
                   with copy: .env). Lines already present are kept as they
                   are. Entries without a copy source, or seeded from another
                   path, have no .worktreeinclude form and are reported as
                   skipped. A warning names exported files that git does not
                   ignore, since tools that read .worktreeinclude copy only
                   ignored files.

With --stdout, the output for every exportable entry is printed and no file
is written.`,
		Example:      "  bight export\n  bight export --stdout",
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
			cfg, _, _, err := loadConfig(repo.MainRoot())
			if errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("no .bight.yml or .bight.yaml found at repo root")
			}
			if err != nil {
				return err
			}

			var paths []string
			for _, ef := range cfg.EnvFiles {
				p, reason := exportablePath(ef)
				if reason != "" {
					fmt.Fprintln(os.Stderr, output.WarnStderr(fmt.Sprintf("bight: %s skipped: %s", ef.Path, reason)))
					continue
				}
				paths = append(paths, p)
			}

			for _, p := range paths {
				ignored, err := worktreeinclude.IsIgnored(repo.MainRoot(), p)
				if err != nil {
					return err
				}
				if !ignored {
					fmt.Fprintln(os.Stderr, output.WarnStderr(fmt.Sprintf("bight: warning: %s is not ignored by git; tools that read %s copy only ignored files", p, worktreeinclude.FileName)))
				}
			}

			if toStdout {
				for _, p := range paths {
					fmt.Println(worktreeinclude.Pattern(p))
				}
				return nil
			}
			return appendWorktreeinclude(paths)
		},
	}

	addFormatFlag(cmd, &format)
	cmd.Flags().BoolVar(&toStdout, "stdout", false, "Print the output for every exportable entry instead of writing the file")
	return cmd
}

// exportablePath returns ef.Path as a slash-separated path when ef is
// seeded from the same path in the main worktree. Otherwise reason says why
// ef has no .worktreeinclude form.
func exportablePath(ef config.EnvFile) (p, reason string) {
	if ef.Copy == nil {
		return "", "no copy source"
	}
	src := ef.Copy.Source
	if filepath.IsAbs(src) || strings.HasPrefix(src, "~") || filepath.IsAbs(ef.Path) {
		return "", fmt.Sprintf("copy source %s is not the same path in the main worktree", src)
	}
	p = path.Clean(filepath.ToSlash(ef.Path))
	if path.Clean(filepath.ToSlash(src)) != p {
		return "", fmt.Sprintf("copy source %s is not the same path in the main worktree", src)
	}
	if p == ".." || strings.HasPrefix(p, "../") {
		return "", "path is outside the worktree"
	}
	return p, ""
}

// appendWorktreeinclude appends a line for each path missing from
// .worktreeinclude in the working directory, creating the file if needed.
func appendWorktreeinclude(paths []string) error {
	data, err := os.ReadFile(worktreeinclude.FileName)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	created := errors.Is(err, os.ErrNotExist)

	var added []string
	for _, p := range paths {
		if worktreeinclude.Contains(data, p) {
			fmt.Println(output.Dim(fmt.Sprintf("bight: %s already in %s, skipped", p, worktreeinclude.FileName)))
			continue
		}
		added = append(added, p)
	}
	if len(added) == 0 {
		return nil
	}

	if err := writeFilePreservingMode(worktreeinclude.FileName, worktreeinclude.Append(data, added)); err != nil {
		return err
	}
	if created {
		fmt.Println(output.Green("bight: created " + worktreeinclude.FileName))
	}
	for _, p := range added {
		fmt.Printf("bight: %s %s added %s\n", worktreeinclude.FileName, output.Dim("→"), output.Cyan(worktreeinclude.Pattern(p)))
	}
	return nil
}

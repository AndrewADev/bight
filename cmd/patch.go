package cmd

import (
	"errors"
	"fmt"
	"os"

	"github.com/AndrewADev/bight/internal/config"
	bcopy "github.com/AndrewADev/bight/internal/copy"
	"github.com/AndrewADev/bight/internal/env"
	"github.com/AndrewADev/bight/internal/output"
	"github.com/AndrewADev/bight/internal/strategy"
)

// triggerCheckout is the only var-level event bight currently dispatches on.
// Vars with `on:` set to any other value are skipped.
const triggerCheckout = "checkout"

type dryRunResult struct {
	path      string
	varName   string
	value     string
	sensitive bool
	err       error
}

// shouldCopy reports whether ef should be (re)seeded from ef.Copy this run,
// given whether the destination existed before bight started.
func shouldCopy(ef config.EnvFile, existedBefore bool) bool {
	if ef.Copy == nil {
		return false
	}
	return !existedBefore || ef.Copy.Overwrite
}

// unseededEnvFile is an env file with a copy source that does not exist on
// disk. sourceErr is non-nil when the copy source cannot be resolved or read.
type unseededEnvFile struct {
	path      string
	sourceErr error
}

// unseededEnvFiles returns the env files in cfg that have a copy source and
// do not exist on disk, with any error resolving or reading each copy source. mainRoot is the
// base for relative copy sources. It returns an error when an env file cannot
// be checked for a reason other than not existing.
func unseededEnvFiles(cfg *config.Config, mainRoot string) ([]unseededEnvFile, error) {
	homeDir, _ := os.UserHomeDir()
	var files []unseededEnvFile
	for _, ef := range cfg.EnvFiles {
		if ef.Copy == nil {
			continue
		}
		_, err := os.Stat(ef.Path)
		if err == nil {
			continue
		}
		if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		src, err := bcopy.ResolveSource(ef.Copy.Source, mainRoot, homeDir)
		if err == nil {
			err = bcopy.CheckSource(src)
		}
		files = append(files, unseededEnvFile{path: ef.Path, sourceErr: err})
	}
	return files, nil
}

func dryRunEnvFiles(cfg *config.Config, branch string) []dryRunResult {
	ctx := strategy.Context{Branch: branch, Project: cfg.Project}
	var results []dryRunResult

	for _, ef := range cfg.EnvFiles {
		for _, v := range ef.Vars {
			if v.On != triggerCheckout {
				continue
			}
			val, err := strategy.Apply(v.Strategy, ctx, cfg)
			results = append(results, dryRunResult{
				path:      ef.Path,
				varName:   v.Name,
				value:     val,
				sensitive: v.Sensitive,
				err:       err,
			})
		}
	}
	return results
}

// patchEnvFiles applies checkout patches and copies to every env file in cfg.
// mainRoot is the base for relative copy sources; empty when unknown.
func patchEnvFiles(cfg *config.Config, branch, mainRoot string) error {
	ctx := strategy.Context{
		Branch:  branch,
		Project: cfg.Project,
	}

	for _, ef := range cfg.EnvFiles {
		_, statErr := os.Stat(ef.Path)
		existedBefore := statErr == nil
		if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
			return statErr
		}

		willCopy := shouldCopy(ef, existedBefore)

		// Gather patches first so the "nothing to do" check below is honest:
		// if no var matches the checkout event AND no copy is queued, this
		// env_file gets skipped entirely (no backup, no PatchAll write).
		patches := make(map[string]string)
		sensitiveVars := make(map[string]bool)
		for _, v := range ef.Vars {
			if v.On != triggerCheckout {
				continue
			}
			val, err := strategy.Apply(v.Strategy, ctx, cfg)
			if err != nil {
				return fmt.Errorf("var %s: %w", v.Name, err)
			}
			patches[v.Name] = val
			sensitiveVars[v.Name] = v.Sensitive
		}

		if !willCopy && len(patches) == 0 {
			// Nothing will modify this file. The `len(patches) == 0` half of
			// this guard also protects against the v0.1.0 bug where an empty
			// patches map collapsed the file to "\n" via PatchAll.
			continue
		}

		// Single backup point per file, before any mutation. BackupFile is
		// itself a no-op when the source file doesn't exist, so no extra
		// gating needed for the worktree-init / fresh-file case.
		if ef.Backup {
			if err := env.BackupFile(ef.Path); err != nil {
				return fmt.Errorf("backup %s: %w", ef.Path, err)
			}
		}

		if willCopy {
			// ResolveSource errors on a relative source when mainRoot is empty.
			homeDir, _ := os.UserHomeDir()
			src, err := bcopy.ResolveSource(ef.Copy.Source, mainRoot, homeDir)
			if err != nil {
				return fmt.Errorf("copy %s: %w", ef.Path, err)
			}
			if err := bcopy.File(src, ef.Path); err != nil {
				return fmt.Errorf("copy %s ← %s: %w", ef.Path, src, err)
			}
			fmt.Printf("bight: %s %s %s\n", ef.Path, output.Dim("←"), output.Cyan(src))
		}

		if len(patches) > 0 {
			comments, err := env.ScanComments(ef.Path, cfg.Defaults.CollectComments)
			if err != nil {
				return fmt.Errorf("scanning %s: %w", ef.Path, err)
			}
			if err := env.PatchAll(ef.Path, patches, comments); err != nil {
				return fmt.Errorf("patching %s: %w", ef.Path, err)
			}
			for name, val := range patches {
				display := val
				if sensitiveVars[name] {
					display = "***"
				}
				fmt.Printf("bight: %s %s %s=%s\n", ef.Path, output.Dim("→"), output.Cyan(name), output.Bold(display))
			}
		}
	}
	return nil
}

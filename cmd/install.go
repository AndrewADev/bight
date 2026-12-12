package cmd

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/AndrewADev/bight/internal/config"
	"github.com/AndrewADev/bight/internal/git"
	"github.com/AndrewADev/bight/internal/hook"
	"github.com/AndrewADev/bight/internal/output"
	"github.com/AndrewADev/bight/internal/worktreeinclude"
	"github.com/spf13/cobra"
)

func installCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "install",
		Short: "Write post-checkout hook into .git/hooks/",
		RunE: func(cmd *cobra.Command, args []string) error {
			repo, err := enterRepo()
			if err != nil {
				return err
			}
			if err := hook.Install(repo); err != nil {
				return err
			}
			fmt.Println(output.Green("bight: hook installed"))
			return promptInitConfig(repo)
		},
	}
}

func promptInitConfig(repo *git.Repo) error {
	if _, _, err := config.Load(); err == nil {
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	if !isPromptTTY() {
		fmt.Fprintln(os.Stderr, output.WarnStderr("bight: no config file found and stdin is not a TTY; skipping interactive setup. Create .bight.yml manually or re-run from a terminal."))
		return nil
	}

	if repo != nil {
		if done, err := offerWorktreeincludeImport(repo); done || err != nil {
			return err
		}
	}

	if !confirm("bight: no config file found. Create .bight.yml?", true) {
		return nil
	}

	project, err := promptProject()
	if err != nil {
		return err
	}

	fmt.Print("  Env file path [.env]: ")
	envFile, _ := promptReader.ReadString('\n')
	envFile = strings.TrimSpace(envFile)
	if envFile == "" {
		envFile = ".env"
	}

	var copySource string
	if confirm("  Seed this file from another path on first worktree init?", false) {
		defaultSource := envFile
		fmt.Printf("  Source path [%s]: ", defaultSource)
		src, _ := promptReader.ReadString('\n')
		copySource = strings.TrimSpace(src)
		if copySource == "" {
			copySource = defaultSource
		}
	}

	var vars []config.Var
	if confirm("  Add env vars to track?", true) {
		fmt.Println("  (blank name to finish)")
		for {
			fmt.Print("    Var name: ")
			name, _ := promptReader.ReadString('\n')
			name = strings.TrimSpace(name)
			if name == "" {
				break
			}
			fmt.Println("    Strategy:")
			fmt.Println("      1) template  - interpolate branch/project name (default)")
			fmt.Println("      2) random    - fresh random value on each checkout")
			fmt.Print("    Choice [1]: ")
			choice, _ := promptReader.ReadString('\n')
			strategy := "template"
			if strings.TrimSpace(choice) == "2" {
				strategy = "random"
			}
			vars = append(vars, config.Var{Name: name, Strategy: strategy})
		}
	}

	if err := os.WriteFile(".bight.yml", []byte(config.Generate(project, envFile, copySource, vars)), 0o644); err != nil {
		return err
	}
	fmt.Println(output.Green("bight: created .bight.yml"))
	return nil
}

// promptProject asks for the project name, defaulting to the name of the
// working directory.
func promptProject() (string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	defaultProject := filepath.Base(cwd)

	fmt.Printf("  Project name [%s]: ", defaultProject)
	project, _ := promptReader.ReadString('\n')
	project = strings.TrimSpace(project)
	if project == "" {
		project = defaultProject
	}
	return project, nil
}

// offerWorktreeincludeImport offers to create .bight.yml from the files the
// .worktreeinclude at repo.Root selects. done is true when the config was
// created. A .worktreeinclude that cannot be read or matched is reported as
// a warning and leaves done false.
func offerWorktreeincludeImport(repo *git.Repo) (done bool, err error) {
	matched, err := matchWorktreeinclude(repo)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, output.WarnStderr(fmt.Sprintf("bight: warning: reading %s: %v", worktreeinclude.FileName, err)))
		return false, nil
	}
	if len(matched) == 0 {
		return false, nil
	}

	noun := "files"
	if len(matched) == 1 {
		noun = "file"
	}
	fmt.Printf("bight: found %s (%d ignored %s: %s)\n", worktreeinclude.FileName, len(matched), noun, strings.Join(matched, ", "))
	if !confirm("bight: import them as env files with copy sources?", true) {
		return false, nil
	}

	project, err := promptProject()
	if err != nil {
		return false, err
	}
	content, err := config.GenerateCopies(project, matched)
	if err != nil {
		return false, err
	}
	if err := os.WriteFile(".bight.yml", []byte(content), 0o644); err != nil {
		return false, err
	}
	fmt.Println(output.Green("bight: created .bight.yml"))
	fmt.Println(output.Dim("bight: add vars to an env file in .bight.yml to patch values on checkout"))
	return true, nil
}

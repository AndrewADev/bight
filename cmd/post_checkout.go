package cmd

import (
	"errors"
	"fmt"
	"os"

	"github.com/AndrewADev/bight/internal/output"
	"github.com/spf13/cobra"
)

func postCheckoutCmd() *cobra.Command {
	return &cobra.Command{
		Use:          "post-checkout <prev> <new> <flag>",
		Short:        "Called by git post-checkout hook",
		Args:         cobra.ExactArgs(3),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			// flag == "0" means file checkout, not branch checkout
			if args[2] == "0" {
				return nil
			}

			repo, err := enterRepo()
			if err != nil {
				return err
			}

			cfg, _, _, err := loadConfig(repo.MainRoot())
			if errors.Is(err, os.ErrNotExist) {
				return nil
			}
			if err != nil {
				return err
			}

			if repo.Detached {
				files, err := unseededEnvFiles(cfg, repo.MainRoot())
				if err != nil {
					return err
				}
				for _, f := range files {
					if f.sourceErr != nil {
						fmt.Fprintln(os.Stderr, output.WarnStderr(fmt.Sprintf("bight: detached HEAD; %s not seeded, and its copy source is unavailable: %v", f.path, f.sourceErr)))
						continue
					}
					fmt.Println(output.Dim(fmt.Sprintf("bight: detached HEAD; %s not seeded until a branch is checked out", f.path)))
				}
				return nil
			}
			return patchEnvFiles(cfg, repo.Branch, repo.MainRoot())
		},
	}
}

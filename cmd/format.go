package cmd

import (
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/cobra"
)

// formatWorktreeinclude selects .worktreeinclude files for import and export.
const formatWorktreeinclude = "worktreeinclude"

// formats lists the values --format accepts.
var formats = []string{formatWorktreeinclude}

// addFormatFlag registers the --format flag on cmd, bound to p, defaulting
// to worktreeinclude.
func addFormatFlag(cmd *cobra.Command, p *string) {
	cmd.Flags().StringVar(p, "format", formatWorktreeinclude, "File format: "+strings.Join(formats, ", "))
	_ = cmd.RegisterFlagCompletionFunc("format", cobra.FixedCompletions(formats, cobra.ShellCompDirectiveNoFileComp))
}

// checkFormat returns an error naming the accepted values when f is not one
// of them.
func checkFormat(f string) error {
	if slices.Contains(formats, f) {
		return nil
	}
	return fmt.Errorf("unknown format %q; supported formats: %s", f, strings.Join(formats, ", "))
}

package commands

import (
	"github.com/spf13/cobra"

	"github.com/NguyenTrongPhuc552003/elmos/core/ui/tui"
)

// BuildTUI creates the tui command for launching interactive mode.
func BuildTUI(ctx *Context) *cobra.Command {
	return &cobra.Command{
		Use:   "tui",
		Short: "Launch interactive Text User Interface",
		RunE: func(cmd *cobra.Command, args []string) error {
			return tui.Run(tuiGlobalArgs(cmd)...)
		},
	}
}

// tuiGlobalArgs is the -c and -e the TUI was started with, for every
// command it runs (A3-E8, docs/developer/a3-minors-b-20261225.md).
func tuiGlobalArgs(cmd *cobra.Command) []string {
	var out []string
	if f := cmd.Flags().Lookup("config"); f != nil && f.Changed {
		out = append(out, "--config", f.Value.String())
	}
	if f := cmd.Flags().Lookup("verbose"); f != nil && f.Changed && f.Value.String() == "true" {
		out = append(out, "--verbose")
	}
	return out
}

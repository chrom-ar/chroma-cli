package core

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/chrom-ar/chroma-cli/internal/exit"
)

// Execute runs root with args, reports what failed and returns the exit
// code. A usage mistake points to the help of the command that was run.
func Execute(ctx context.Context, root *cobra.Command, args []string, rt *Runtime) int {
	root.SetArgs(args)
	cmd, err := root.ExecuteContextC(ctx)
	help := root.Name() + " --help"
	if cmd != nil {
		help = cmd.CommandPath() + " --help"
	}
	exit.Report(rt.Env.Stderr, rt.Flags.JSON, err, help)
	code, _ := exit.Classify(err)
	return code
}

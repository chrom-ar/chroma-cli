package hkr

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/chrom-ar/chroma-cli/internal/core"
	"github.com/chrom-ar/chroma-cli/internal/exit"
)

type (
	Env   = core.Env
	Build = core.Build
)

// Run runs chroma hkr with args, under a root that has only the
// global flags, as the tests here need it.
func Run(ctx context.Context, args []string, env Env) int {
	rt := core.NewRuntime(env)
	root := &cobra.Command{Use: "chroma", SilenceErrors: true, SilenceUsage: true}
	root.SetOut(rt.Env.Stdout)
	root.SetErr(rt.Env.Stderr)
	root.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return exit.UsageErr(err) })
	rt.AddFlags(root.PersistentFlags())
	root.AddCommand(New(rt))
	return core.Execute(ctx, root, append([]string{"hkr"}, args...), rt)
}

// testRoot is chroma's root as Run builds it, for finding commands.
func testRoot(env Env) *cobra.Command {
	rt := core.NewRuntime(env)
	root := &cobra.Command{Use: "chroma"}
	rt.AddFlags(root.PersistentFlags())
	root.AddCommand(New(rt))
	return root
}

// newTestApp is an app in env, outside any command.
func newTestApp(env Env) *app {
	rt := core.NewRuntime(env)
	return &app{rt: rt, env: rt.Env}
}

// Package cli is chroma's root command: the global flags, signing in,
// the version, and each product's command under it.
package cli

import (
	"cmp"
	"context"
	"fmt"
	"path/filepath"
	"runtime"

	"github.com/spf13/cobra"

	"github.com/chrom-ar/chroma-cli/internal/core"
	"github.com/chrom-ar/chroma-cli/internal/exit"
	"github.com/chrom-ar/chroma-cli/internal/update"
)

// Env is everything a command may touch outside itself.
type Env = core.Env

// Build describes the binary, as stamped in at build time.
type Build = core.Build

// Run executes the command line args (without the program name) and
// returns the process exit code.
func Run(ctx context.Context, args []string, env Env) int {
	return runWith(ctx, args, env, products())
}

func runWith(ctx context.Context, args []string, env Env, products []core.Product) int {
	rt := core.NewRuntime(env)
	r := &root{rt: rt, products: products}
	code := core.Execute(ctx, r.command(), args, rt)
	r.updateNotice(ctx)
	return code
}

const long = `chroma is Chroma from the terminal. Sign in once with chroma login,
then use each product under its own command. For people, their coding
agents and CI.

Output is for people by default; --json prints the product's JSON as is.

Exit codes: 0 done, 1 refused or failed, 2 wrong usage, 3 not signed
in, a revoked token, or a read-only token asked to change something;
chroma hkr scans follow adds 4.`

type root struct {
	rt       *core.Runtime
	products []core.Product // In the order chroma signs in.
	// noNotice: the command said whether there's a newer chroma already.
	noNotice bool
}

func (r *root) command() *cobra.Command {
	rt := r.rt
	c := &cobra.Command{
		Use:   "chroma <command>",
		Short: "Chroma from the terminal",
		Long:  long,
		Example: "  chroma login\n" +
			"  chroma collector issues list --env prod\n" +
			"  chroma collector logs --request F3xAbCdEfGh --markdown\n" +
			"  chroma hkr findings list --severity high\n" +
			"  chroma abu requests list",
		Version: fmt.Sprintf("%s (commit %s, built %s)",
			rt.Env.Build.Version, rt.Env.Build.Commit, rt.Env.Build.Date),
		SilenceErrors: true,
		SilenceUsage:  true,
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) > 0 {
				return exit.UsageErr(fmt.Errorf("unknown command %q", args[0]))
			}
			return nil
		},
		// No command: the usage, on stderr, as a usage mistake.
		RunE: func(cmd *cobra.Command, _ []string) error {
			cmd.SetOut(rt.Env.Stderr)
			if err := cmd.Usage(); err != nil {
				return err
			}
			return exit.Silent(exit.Usage)
		},
		PersistentPreRunE: func(*cobra.Command, []string) error {
			rt.Setup()
			return nil
		},
	}
	c.SetVersionTemplate("chroma {{.Version}}\n")
	c.SetOut(rt.Env.Stdout)
	c.SetErr(rt.Env.Stderr)
	c.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return exit.UsageErr(err) })

	rt.AddFlags(c.PersistentFlags())

	c.AddGroup(
		&cobra.Group{ID: "start", Title: "Signing in:"},
		&cobra.Group{ID: "products", Title: "Products:"},
		&cobra.Group{ID: "more", Title: "More:"},
	)
	add := func(group string, cmds ...*cobra.Command) {
		for _, cmd := range cmds {
			cmd.GroupID = group
			c.AddCommand(cmd)
		}
	}
	add("start", r.loginCmd(), r.logoutCmd(), r.whoamiCmd())
	for _, p := range r.products {
		add("products", p.Command(rt))
	}
	add("more", r.updateCmd(), r.versionCmd())
	c.SetHelpCommandGroupID("more")
	c.SetCompletionCommandGroupID("more")
	return c
}

// updateNotice says, at most once a day, when a newer chroma exists:
// only to a person at a terminal, never under --json or in a pipe.
func (r *root) updateNotice(ctx context.Context) {
	env := r.rt.Env
	if r.noNotice || r.rt.Flags.JSON || !env.StdoutIsTerminal || !env.StderrIsTerminal ||
		env.CacheDir == "" || env.Getenv("CHROMA_NO_UPDATE_NOTIFIER") != "" {
		return
	}
	if n := r.updateChecker().Notice(ctx); n != "" {
		fmt.Fprintf(env.Stderr, "\n%s\nUpdate with: %s\n", n, r.updateWith())
	}
}

func (r *root) updateChecker() *update.Checker {
	env := r.rt.Env
	state := ""
	if env.CacheDir != "" {
		state = filepath.Join(env.CacheDir, "chroma", "update.json")
	}
	return &update.Checker{
		Current:   env.Build.Version,
		StatePath: state,
		URL:       cmp.Or(env.UpdateURL, update.LatestURL),
		HTTP:      env.HTTPClient,
		Now:       env.Now,
	}
}

// upgradePlan is how to upgrade chroma, by how it was installed.
func (r *root) upgradePlan() update.Upgrade {
	env := r.rt.Env
	return update.Plan(update.Install{
		Exe:    env.Executable,
		GOOS:   cmp.Or(env.GOOS, runtime.GOOS),
		Home:   env.Getenv("HOME"),
		GOPATH: env.Getenv("GOPATH"),
		GOBIN:  env.Getenv("GOBIN"),
		Has:    env.HasFile,
	})
}

// updateWith is what the notice and chroma version say to update with:
// chroma update when it can, so an agent runs it as is, and the
// command it runs for those who'd rather.
func (r *root) updateWith() string {
	p := r.upgradePlan()
	if p.Argv == nil {
		return p.Hint
	}
	return "chroma update (or: " + p.Hint + ")"
}

// upgradeHint is the command that upgrades chroma, by how it was
// installed.
func (r *root) upgradeHint() string { return r.upgradePlan().Hint }

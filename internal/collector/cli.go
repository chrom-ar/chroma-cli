// Package collector is chroma's collector command: Collector's
// projects and their secrets, issues and logs, source maps, members, roles and
// the rest. It stays thin: the work is done by the packages it wires
// together.
package collector

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/chrom-ar/chroma-cli/internal/core"
	"github.com/chrom-ar/chroma-cli/internal/exit"
)

const long = `chroma collector manages Collector from the terminal: projects and
their secrets, issues and logs, and source map uploads. For people,
their coding agents and CI.

Setting a project up with an AI coding agent? chroma collector guide
prints the guide for it, as Markdown.

Output is for people by default; --json prints Collector's JSON as is,
and --markdown Collector's text for an AI, where offered.

Which project: --org and --project (or COLLECTOR_ORG, COLLECTOR_PROJECT),
implied when there's only one. Credentials: COLLECTOR_TOKEN, else the
token chroma login got for Collector.

Exit codes: 0 done, 1 Collector refused or failed, 2 wrong usage,
3 not signed in, a revoked token, or a read-only token asked to change
something.`

// New is the collector command, with everything under it.
func New(rt *core.Runtime) *cobra.Command {
	return newRootCmd(&app{rt: rt, env: rt.Env})
}

func newRootCmd(a *app) *cobra.Command {
	root := &cobra.Command{
		Use:   "collector <command>",
		Short: "Collector: issues, logs, projects and source maps",
		Long:  long,
		Example: "  chroma collector issues list --env prod\n" +
			"  chroma collector issues show 2C7ZffP787kc --markdown > issue.md\n" +
			"  chroma collector logs --request F3xAbCdEfGh --markdown",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) > 0 {
				return usageError{fmt.Errorf("unknown command %q for chroma collector", args[0])}
			}
			return nil
		},
		// No command: the usage, on stderr, as a usage mistake.
		RunE: func(cmd *cobra.Command, _ []string) error {
			cmd.SetOut(a.env.Stderr)
			if err := cmd.Usage(); err != nil {
				return err
			}
			return exit.Silent(exit.Usage)
		},
		PersistentPreRunE: func(*cobra.Command, []string) error {
			a.rt.Setup()
			return nil
		},
	}

	f := root.PersistentFlags()
	f.StringVar(&a.flags.url, "url", "", "the Collector to use (or $COLLECTOR_URL; default: the last login)")
	f.StringVar(&a.flags.org, "org", "", "the organization (or $COLLECTOR_ORG; implied when you have one)")
	f.StringVar(&a.flags.project, "project", "", "the project (or $COLLECTOR_PROJECT; implied when it's the only one)")

	root.AddGroup(
		&cobra.Group{ID: "start", Title: "Choosing a project:"},
		&cobra.Group{ID: "setup", Title: "Setting a project up:"},
		&cobra.Group{ID: "work", Title: "What broke:"},
		&cobra.Group{ID: "ci", Title: "Source maps and setup checks:"},
		&cobra.Group{ID: "more", Title: "More:"},
	)
	add := func(group string, cmds ...*cobra.Command) {
		for _, c := range cmds {
			c.GroupID = group
			root.AddCommand(c)
		}
	}
	add("start", newUseCmd(a))
	root.AddCommand(movedCmd("login"), movedCmd("logout"), movedCmd("whoami"))
	add("setup", newProjectsCmd(a), newDSNCmd(a), newSecretsCmd(a, uploadTokens), newSecretsCmd(a, serverKeys), newSourcesCmd(a), newDestinationsCmd(a), newOriginsCmd(a), newNeverBlockCmd(a))
	add("work", newIssuesCmd(a), newLogsCmd(a), newIncidentsCmd(a), newThreatsCmd(a), newThreatRulesCmd(a), newPentestsCmd(a), newActionsCmd(a))
	add("ci", newUploadCmd(a), newTestCmd(a))
	add("more", newOrgsCmd(a), newMembersCmd(a), newRolesCmd(a), newInvitationsCmd(a), newAuditCmd(a), newSpeedCmd(a), newSignalsCmd(a), newOpenCmd(a), newAPICmd(a), newGuideCmd(a))
	root.SetHelpCommandGroupID("more")
	wrapErrors(root, a)

	return root
}

// group is a command that only holds others: run alone, it shows its
// help on stderr as a usage mistake.
func group(a *app, use, short, example string, subs ...*cobra.Command) *cobra.Command {
	c := &cobra.Command{
		Use:     use,
		Short:   short,
		Example: example,
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				return usageError{fmt.Errorf("unknown action %q for %s (use %s)", args[0], cmd.Name(), actions(cmd))}
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			return usageError{fmt.Errorf("%s needs an action: %s", cmd.Name(), actions(cmd))}
		},
	}
	c.AddCommand(subs...)
	_ = a
	return c
}

func actions(cmd *cobra.Command) string {
	var names []string
	for _, s := range cmd.Commands() {
		if s.IsAvailableCommand() {
			names = append(names, s.Name())
		}
	}
	return strings.Join(names, ", ")
}

// noArgs is cobra.NoArgs as a usage error.
func noArgs(cmd *cobra.Command, args []string) error {
	if len(args) > 0 {
		return usageError{fmt.Errorf("unexpected arguments: %s", strings.Join(args, " "))}
	}
	return nil
}

// argsBetween wants min to max arguments, named in usage.
func argsBetween(minN, maxN int) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		if len(args) < minN {
			return usageError{fmt.Errorf("missing arguments: chroma %s %s", parentPath(cmd), strings.TrimPrefix(cmd.Use, cmd.Name()+" "))}
		}
		if len(args) > maxN {
			return usageError{fmt.Errorf("unexpected arguments: %s", strings.Join(args[maxN:], " "))}
		}
		return nil
	}
}

// parentPath is the command's path without "collector".
func parentPath(cmd *cobra.Command) string {
	return strings.TrimPrefix(cmd.CommandPath(), cmd.Root().Name()+" ")
}

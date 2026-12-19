// Package hkr is chroma's hkr command: what HKr found in your domains
// and code, the evidence and fixes, and the scans that test them. It
// stays thin: the work is done by the packages it wires together.
package hkr

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/chrom-ar/chroma-cli/internal/core"
	"github.com/chrom-ar/chroma-cli/internal/exit"
)

const long = `chroma hkr uses HKr from the terminal: what it found in your domains
and code, the evidence and fixes, and the scans that test them. For
people, their coding agents and CI.

Output is for people by default; --json prints HKr's JSON as is, and
--markdown HKr's text for an AI, where offered.

Which organization: --org (or HKR_ORG), implied when you have one.
Credentials: HKR_TOKEN, else the token chroma login got for HKr.

Exit codes: 0 done, 1 HKr refused or failed, 2 wrong usage, 3 not
signed in, a revoked token, or a read-only token asked to change
something; scans follow adds 4, the scan failed or --fail-on matched.`

// New is the chroma hkr command, with everything under it.
func New(rt *core.Runtime) *cobra.Command {
	return newRootCmd(&app{rt: rt, env: rt.Env})
}

func newRootCmd(a *app) *cobra.Command {
	root := &cobra.Command{
		Use:   "hkr <command>",
		Short: "HKr: findings, scans, domains and fixes",
		Long:  long,
		Example: "  chroma hkr findings list --severity high\n" +
			"  chroma hkr findings show Fx7Kq2XpAb2m --markdown > finding.md\n" +
			"  chroma hkr scans start shop.example.com --preset first_look --follow",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) > 0 {
				return usageError{fmt.Errorf("unknown command %q for chroma hkr", args[0])}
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
	f.StringVar(&a.flags.url, "url", "", "the HKr to use (or $HKR_URL; default: the last login)")
	f.StringVar(&a.flags.org, "org", "", "the organization (or $HKR_ORG; implied when you have one)")
	f.BoolVarP(&a.flags.yes, "yes", "y", false, "don't ask before spending or stopping")

	root.AddGroup(
		&cobra.Group{ID: "start", Title: "Choosing an organization:"},
		&cobra.Group{ID: "work", Title: "What HKr found:"},
		&cobra.Group{ID: "code", Title: "Code (organization admins):"},
		&cobra.Group{ID: "more", Title: "More:"},
	)
	add := func(group string, cmds ...*cobra.Command) {
		for _, c := range cmds {
			c.GroupID = group
			root.AddCommand(c)
		}
	}
	add("start", newUseCmd(a), newOrgsCmd(a), newStatusCmd(a), newGuideCmd(a))
	root.AddCommand(movedCmd("login"), movedCmd("logout"), movedCmd("whoami"))
	add("work", newOverviewCmd(a), newFindingsCmd(a), newFixesCmd(a), newDomainsCmd(a), newNetworksCmd(a), newConnectorCmd(a), newScansCmd(a), newSchedulesCmd(a))
	add("code", newReposCmd(a), newLinksCmd(a), newReviewsCmd(a), newDepsCmd(a), newActivityCmd(a, false))
	add("more", newAlertsCmd(a), newOpenCmd(a), newAPICmd(a))
	root.SetHelpCommandGroupID("more")
	wrapErrors(root, a)

	return root
}

// group is a command that only holds others: run alone, it shows its
// help on stderr as a usage mistake.
func group(use, short, example string, subs ...*cobra.Command) *cobra.Command {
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

// parentPath is the command's path without "chroma".
func parentPath(cmd *cobra.Command) string {
	return strings.TrimPrefix(cmd.CommandPath(), cmd.Root().Name()+" ")
}

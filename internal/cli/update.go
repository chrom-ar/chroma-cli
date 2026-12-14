package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/chrom-ar/chroma-cli/internal/exit"
	"github.com/chrom-ar/chroma-cli/internal/update"
)

// updateTimeout bounds a package manager that hangs; a slow brew or apt
// update takes minutes, not this.
const updateTimeout = 15 * time.Minute

func (r *root) updateCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "update",
		Short: "Update chroma the way it was installed",
		Long: "Updates chroma to the latest release with the command its install uses:\n" +
			"Homebrew, apt, dnf, zypper, go install or the install script. apt, dnf\n" +
			"and zypper need sudo without a password; otherwise it prints the\n" +
			"command to run. Does nothing when this is already the latest.",
		Example: "  chroma update",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			r.noNotice = true
			ctx, cancel := context.WithTimeout(cmd.Context(), updateTimeout)
			defer cancel()
			return r.update(ctx)
		},
	}
}

func (r *root) update(ctx context.Context) error {
	env := r.rt.Env
	current := env.Build.Version
	plan := r.upgradePlan()
	if !update.IsRelease(current) {
		return fmt.Errorf("this is a development build of chroma; to update, %s",
			update.UpgradeHint(update.Install{}))
	}
	latest, err := r.updateChecker().Latest(ctx)
	if err != nil {
		return fmt.Errorf("couldn't check for a newer version: %w", err)
	}
	if !update.Newer(latest, current) {
		r.rt.Out("chroma %s is the latest.", current)
		return nil
	}
	if plan.Argv == nil {
		return &exit.Err{Code: exit.Error, Kind: "error", Err: errors.New("chroma can't update this install itself"),
			Fixes: []exit.Fix{{Do: plan.Hint, By: exit.ByPerson}}}
	}
	if plan.Sudo {
		if err := env.Run(ctx, []string{"sudo", "-n", "true"}, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
			return &exit.Err{Code: exit.Error, Kind: "error", Err: errors.New("updating needs sudo, which asks for a password"),
				Fixes: []exit.Fix{{Do: "run: " + plan.Hint, Run: plan.Hint, By: exit.ByPerson}}}
		}
	}
	r.rt.Progress("Updating chroma %s → %s with: %s", current, latest, plan.Hint)
	if err := env.Run(ctx, plan.Argv, env.Stderr, env.Stderr); err != nil {
		return fmt.Errorf("the update failed: %w", err)
	}
	// Homebrew deletes the old version's directory, so the new chroma is
	// the one on PATH, which is also the one run next.
	var out bytes.Buffer
	if err := env.Run(ctx, []string{"chroma", "--version"}, &out, &bytes.Buffer{}); err != nil {
		return fmt.Errorf("updated, but couldn't run chroma --version: %w", err)
	}
	found := versionIn(out.String())
	if found != latest {
		return fmt.Errorf("chroma on PATH is still %s, not %s", found, latest)
	}
	r.rt.Out("chroma is now %s.", latest)
	return nil
}

// versionIn reads the version from chroma --version's "chroma 1.2.3 (commit …)".
func versionIn(s string) string {
	f := strings.Fields(s)
	if len(f) < 2 {
		return strings.TrimSpace(s)
	}
	return f[1]
}

package cli

import (
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/chrom-ar/chroma-cli/internal/core"
)

// Help says chroma everywhere: every example is a command to copy, and
// none names the old CLI or an environment Collector doesn't have.
func TestEveryCommandHasChromaExample(t *testing.T) {
	root := (&root{rt: core.NewRuntime(Env{}), products: products()}).command()
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		if c.Hidden || c.Name() == "help" || c.Name() == "completion" {
			return
		}
		if c.Runnable() && strings.TrimSpace(c.Example) == "" {
			t.Errorf("%s has no example", c.CommandPath())
		}
		for _, line := range strings.Split(c.Example, "\n") {
			if strings.TrimSpace(line) != "" && !strings.Contains(line, "chroma ") {
				t.Errorf("%s: example %q doesn't run chroma", c.CommandPath(), line)
			}
		}
		for _, text := range []string{c.Short, c.Long, c.Example} {
			for _, old := range []string{"collector login", "--env production"} {
				if strings.Contains(text, old) {
					t.Errorf("%s says %q", c.CommandPath(), old)
				}
			}
			for _, line := range strings.Split(text, "\n") {
				if strings.HasPrefix(strings.TrimSpace(line), "collector ") {
					t.Errorf("%s: %q names the old CLI", c.CommandPath(), line)
				}
			}
		}
		c.Flags().VisitAll(func(f *pflag.Flag) {
			if strings.Contains(f.Usage, "collector login") {
				t.Errorf("%s --%s says collector login", c.CommandPath(), f.Name)
			}
		})
		for _, sub := range c.Commands() {
			walk(sub)
		}
	}
	walk(root)
}

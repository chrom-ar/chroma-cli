package abu

import (
	"crypto/rand"
	"errors"
	"strings"

	"github.com/spf13/cobra"
)

// createKey is the Idempotency-Key of a command that makes something:
// --key, else a random one.
type createKey struct{ value string }

func (k *createKey) add(c *cobra.Command) {
	c.Flags().StringVar(&k.value, "key", "", "a key of your own: run again with the same one, it makes nothing new")
}

// get returns the same key each time, also when a renewed token runs the
// command again: a first try whose answer was lost may have gone through.
func (k *createKey) get(cmd *cobra.Command) (string, error) {
	if !cmd.Flags().Changed("key") && k.value == "" {
		k.value = rand.Text()
	}
	invisible := func(r rune) bool { return r < '!' || r > '~' }
	if k.value == "" || len(k.value) > 255 || strings.ContainsFunc(k.value, invisible) {
		return "", usageError{errors.New("--key takes 1 to 255 visible ASCII characters, without spaces")}
	}
	return k.value, nil
}

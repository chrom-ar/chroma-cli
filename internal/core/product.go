package core

import (
	"context"
	"encoding/json"
	"io"

	"github.com/spf13/cobra"

	"github.com/chrom-ar/chroma-cli/internal/secret"
)

// Product is one of Chroma's products as chroma knows it: its command,
// where to reach it, and how its own token is got from the sign-in.
type Product interface {
	Name() string  // "collector": the command, auth's resource, the token's key.
	Title() string // "Collector", in messages.
	Command(rt *Runtime) *cobra.Command
	// DefaultURL is where the product is when nothing says otherwise.
	DefaultURL() string
	// URL is where to reach the product: flag when set, else its
	// environment, where it was last signed in to, its default.
	URL(rt *Runtime, flag string) (string, error)
	// TokenEnv is the variable whose token beats the stored one.
	TokenEnv() string
	// Exchange trades auth's access token for the product's own token.
	Exchange(ctx context.Context, rt *Runtime, url string, access secret.Token) (secret.Token, error)
	Me(ctx context.Context, rt *Runtime, url string, tok secret.Token) (Account, error)
	Revoke(ctx context.Context, rt *Runtime, url string, tok secret.Token) error
}

// Account is who a product token belongs to, as the product says.
type Account struct {
	Email     string
	TokenName string
	Access    string          // "write access", "read-only access".
	Raw       json.RawMessage // The product's answer as is, for --json.
	// Show writes the product's own whoami text.
	Show func(w io.Writer) error
	// Next is what to do now, printed after signing in.
	Next []string
}

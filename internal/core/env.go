// Package core is what chroma's products share: the environment, the
// global flags, settings, and signing in to get each product's token.
package core

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/chrom-ar/chroma-cli/internal/auth"
)

// Build describes the binary, as stamped in at build time.
type Build struct {
	Version string
	Commit  string
	Date    string
}

// Env is everything a command may touch outside itself. main fills it
// with the real thing; tests with fakes.
type Env struct {
	Stdout io.Writer
	Stderr io.Writer
	Stdin  io.Reader
	Getenv func(string) string
	Build  Build

	ConfigDir   string       // The platform's user config directory; chroma uses ConfigDir/chroma.
	Keyring     auth.Keyring // nil: tokens go to a file.
	HTTPClient  *http.Client
	OpenBrowser func(url string) error
	Hostname    func() (string, error)
	Now         func() time.Time
	Location    *time.Location // Where times are shown for people.
	// Sleep waits between retries and polls; tests make it instant.
	Sleep func(context.Context, time.Duration) error

	// ReadHidden reads a line typed at the terminal without echoing it,
	// for credentials; nil where there's no terminal to read from.
	ReadHidden func() (string, error)

	StdinIsTerminal  bool
	StdoutIsTerminal bool
	StderrIsTerminal bool

	CacheDir  string // The platform's user cache directory; "" disables the update notice.
	UpdateURL string // Where to ask for the latest release; "" is update.LatestURL.
	// Executable is chroma's own path, symlinks resolved ("" if unknown):
	// the update notice tells how to upgrade from how it was installed.
	Executable string
	GOOS       string // The operating system; "" is runtime.GOOS.
	// HasFile reports whether a file exists; it tells package managers apart.
	HasFile func(string) bool
	// Run runs argv from PATH with no stdin, for chroma update.
	Run func(ctx context.Context, argv []string, stdout, stderr io.Writer) error
	// Dir is the working directory, where the project file is looked for
	// upwards from; "" looks nowhere.
	Dir string
}

// WithDefaults fills what env leaves out with harmless stand-ins.
func WithDefaults(env Env) Env {
	if env.Stdout == nil {
		env.Stdout = io.Discard
	}
	if env.Stderr == nil {
		env.Stderr = io.Discard
	}
	if env.Stdin == nil {
		env.Stdin = strings.NewReader("")
	}
	if env.Getenv == nil {
		env.Getenv = func(string) string { return "" }
	}
	if env.HTTPClient == nil {
		env.HTTPClient = &http.Client{}
	}
	if env.OpenBrowser == nil {
		env.OpenBrowser = func(string) error { return nil }
	}
	if env.Hostname == nil {
		env.Hostname = func() (string, error) { return "unknown", nil }
	}
	if env.Now == nil {
		env.Now = time.Now
	}
	if env.Location == nil {
		env.Location = time.Local
	}
	if env.Sleep == nil {
		env.Sleep = sleep
	}
	if env.HasFile == nil {
		env.HasFile = func(p string) bool {
			_, err := os.Stat(p)
			return err == nil
		}
	}
	if env.Run == nil {
		env.Run = func(context.Context, []string, io.Writer, io.Writer) error {
			return errors.New("running commands isn't available")
		}
	}
	return env
}

// sleep waits for d, or until ctx is done.
func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

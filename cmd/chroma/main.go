// Command chroma is the command-line client for Chroma's products. It only
// wires the real environment into internal/cli and exits with the code it
// returns.
package main

import (
	"context"
	"io"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strings"
	"time"

	"github.com/chrom-ar/chroma-cli/internal/auth"
	"github.com/chrom-ar/chroma-cli/internal/cli"
	"github.com/chrom-ar/chroma-cli/internal/update"
	"golang.org/x/term"
)

// Stamped at build time with -ldflags "-X main.version=...".
var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

// deps are the parts of the machine that tests replace.
type deps struct {
	keyring     auth.Keyring
	openBrowser func(url string) error
	hostname    func() (string, error)
	configDir   func() (string, error)
	cacheDir    func() (string, error)
	now         func() time.Time
	location    *time.Location
	sleep       func(context.Context, time.Duration) error
}

func main() {
	os.Exit(run(os.Args[1:], deps{
		keyring:     auth.SystemKeyring{},
		openBrowser: cli.OpenBrowser,
		hostname:    os.Hostname,
		configDir:   os.UserConfigDir,
		cacheDir:    os.UserCacheDir,
		now:         time.Now,
		location:    time.Local,
	}))
}

func run(args []string, d deps) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	configDir, err := d.configDir()
	if err != nil {
		configDir = "" // Commands that need it say so.
	}
	cacheDir, err := d.cacheDir()
	if err != nil {
		cacheDir = "" // No update notice.
	}
	dir, err := os.Getwd()
	if err != nil {
		dir = "" // No project file.
	}
	return cli.Run(ctx, args, cli.Env{
		Stdout:           os.Stdout,
		Stderr:           os.Stderr,
		Stdin:            os.Stdin,
		Getenv:           os.Getenv,
		Build:            cli.Build{Version: releaseVersion(version, debug.ReadBuildInfo), Commit: commit, Date: date},
		ConfigDir:        configDir,
		Keyring:          d.keyring,
		HTTPClient:       &http.Client{},
		OpenBrowser:      d.openBrowser,
		Hostname:         d.hostname,
		Now:              d.now,
		Location:         d.location,
		Sleep:            d.sleep,
		ReadHidden:       readHidden,
		StdinIsTerminal:  term.IsTerminal(int(os.Stdin.Fd())),  //nolint:gosec // Fd fits in an int.
		StdoutIsTerminal: term.IsTerminal(int(os.Stdout.Fd())), //nolint:gosec // Fd fits in an int.
		StderrIsTerminal: term.IsTerminal(int(os.Stderr.Fd())), //nolint:gosec // Fd fits in an int.
		CacheDir:         cacheDir,
		Executable:       executable(),
		Run:              runCommand,
		Dir:              dir,
	})
}

func readHidden() (string, error) {
	b, err := term.ReadPassword(int(os.Stdin.Fd())) //nolint:gosec // Fd fits in an int.
	return string(b), err
}

// releaseVersion is the version stamped at build time or, for go install,
// which stamps nothing, the module's release; else "dev".
func releaseVersion(stamped string, info func() (*debug.BuildInfo, bool)) string {
	if stamped != "dev" {
		return stamped
	}
	if bi, ok := info(); ok {
		if v := strings.TrimPrefix(bi.Main.Version, "v"); update.IsRelease(v) {
			return v
		}
	}
	return stamped
}

// runCommand runs argv from PATH with no stdin: chroma update runs
// unattended, so a prompt fails instead of waiting.
func runCommand(ctx context.Context, argv []string, stdout, stderr io.Writer) error {
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...) //nolint:gosec // argv comes from update.Plan, never from input.
	cmd.Stdout, cmd.Stderr = stdout, stderr
	// Interrupt rather than kill: sudo and sh pass it on, so apt-get or
	// dpkg stop and release their lock instead of running on orphaned.
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	cmd.WaitDelay = 10 * time.Second
	return cmd.Run()
}

// executable is chroma's own path with symlinks resolved, or "".
func executable() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		return resolved
	}
	return exe
}

package core

import (
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/spf13/pflag"

	"github.com/chrom-ar/chroma-cli/internal/auth"
	"github.com/chrom-ar/chroma-cli/internal/exit"
)

// Flags are the global flags, under every command.
type Flags struct {
	JSON, Quiet, Verbose, NoColor bool
	Lang, AuthURL                 string
}

// Runtime is one run of chroma: its environment, the global flags, and
// the settings and tokens it loaded along the way.
type Runtime struct {
	Env    Env
	Flags  Flags
	Logger *slog.Logger

	cfg   *auth.Config
	store auth.TokenStore
}

// AddFlags defines the global flags on f.
func (rt *Runtime) AddFlags(f *pflag.FlagSet) {
	f.BoolVar(&rt.Flags.JSON, "json", false, "print the product's JSON as is")
	f.StringVar(&rt.Flags.Lang, "lang", "", "language of the server's messages: en or es (or $CHROMA_LANG)")
	f.BoolVarP(&rt.Flags.Quiet, "quiet", "q", false, "only errors and the essential result")
	f.BoolVarP(&rt.Flags.Verbose, "verbose", "v", false, "requests and timings on stderr (or $CHROMA_DEBUG=1)")
	f.BoolVar(&rt.Flags.NoColor, "no-color", false, "no colours (or $NO_COLOR)")
}

// NewRuntime starts a run in env.
func NewRuntime(env Env) *Runtime {
	return &Runtime{Env: WithDefaults(env), Logger: slog.New(slog.DiscardHandler)}
}

// Setup applies the global flags once they are parsed. Every product's
// own setup calls it too, since cobra runs only the nearest one.
func (rt *Runtime) Setup() {
	if rt.Env.Getenv("CHROMA_DEBUG") == "1" {
		rt.Flags.Verbose = true
	}
	if rt.Env.Getenv("NO_COLOR") != "" {
		rt.Flags.NoColor = true
	}
	level := slog.Level(100) // Off.
	if rt.Flags.Verbose {
		level = slog.LevelDebug
	}
	rt.Logger = slog.New(slog.NewTextHandler(rt.Env.Stderr, &slog.HandlerOptions{Level: level}))
}

// Dir is chroma's own config directory.
func (rt *Runtime) Dir() string { return filepath.Join(rt.Env.ConfigDir, "chroma") }

func (rt *Runtime) configPath() string { return filepath.Join(rt.Dir(), "config.json") }

// Config is chroma's settings and where tokens are kept.
func (rt *Runtime) Config() (*auth.Config, auth.TokenStore, error) {
	if rt.cfg != nil {
		return rt.cfg, rt.store, nil
	}
	if rt.Env.ConfigDir == "" {
		return nil, nil, errors.New("can't find your config directory to keep the token in")
	}
	cfg, err := auth.LoadConfig(rt.configPath())
	if err != nil {
		return nil, nil, err
	}
	file := &auth.FileStore{Path: filepath.Join(rt.Dir(), "tokens.json"), Warn: func(s string) { rt.Warn("%s", s) }}
	rt.store = &auth.Store{
		Keyring: rt.Env.Keyring,
		File:    file,
		Notice: func(path string) {
			fmt.Fprintf(rt.Env.Stderr, "No keychain found: tokens are kept in %s, readable only by you.\n", path)
		},
	}
	rt.cfg = &cfg
	return rt.cfg, rt.store, nil
}

// SaveConfig writes the settings back.
func (rt *Runtime) SaveConfig() error {
	cfg, _, err := rt.Config()
	if err != nil {
		return err
	}
	return cfg.Save(rt.configPath())
}

// Lang is the language asked for server messages: --lang, then
// CHROMA_LANG; "" lets the server choose.
func (rt *Runtime) Lang() (string, error) {
	lang := strings.TrimSpace(rt.Flags.Lang)
	if lang == "" {
		lang = strings.TrimSpace(rt.Env.Getenv("CHROMA_LANG"))
	}
	if lang != "" && lang != "en" && lang != "es" {
		return "", exit.UsageErr(fmt.Errorf("unknown language %q: use en or es", lang))
	}
	return lang, nil
}

// UserAgent names chroma in requests.
func (rt *Runtime) UserAgent() string {
	return fmt.Sprintf("chroma/%s (%s; %s)", rt.Env.Build.Version, runtime.GOOS, runtime.GOARCH)
}

// Out prints a result line on stdout.
func (rt *Runtime) Out(format string, args ...any) {
	fmt.Fprintf(rt.Env.Stdout, format+"\n", args...)
}

// Progress prints a line for the person on stderr, unless --quiet.
func (rt *Runtime) Progress(format string, args ...any) {
	if !rt.Flags.Quiet {
		fmt.Fprintf(rt.Env.Stderr, format+"\n", args...)
	}
}

// Warn prints a warning on stderr.
func (rt *Runtime) Warn(format string, args ...any) {
	fmt.Fprintf(rt.Env.Stderr, "warning: "+format+"\n", args...)
}

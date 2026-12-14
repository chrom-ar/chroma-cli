package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/chrom-ar/chroma-cli/internal/exit"
)

// fakeRun records what chroma update runs and answers per command: the
// output it writes, then its error.
type fakeRun struct {
	calls   []string
	output  map[string]string
	failing map[string]bool
}

func (f *fakeRun) run(_ context.Context, argv []string, stdout, _ io.Writer) error {
	cmd := strings.Join(argv, " ")
	f.calls = append(f.calls, cmd)
	_, _ = io.WriteString(stdout, f.output[cmd])
	if f.failing[cmd] {
		return fmt.Errorf("exit status 1")
	}
	return nil
}

// updateEnv is versionEnv with 0.2.0 out, run by f.
func updateEnv(t *testing.T, version, exe, goos string, f *fakeRun) (Env, func() string, func() string) {
	t.Helper()
	env, stdout, stderr := versionEnv(t, version, http.StatusOK, "v0.2.0", false)
	env.Executable, env.GOOS, env.Run = exe, goos, f.run
	return env, stdout.String, stderr.String
}

const caskExe = "/opt/homebrew/Caskroom/chroma/0.1.0/chroma"

func TestUpdateUpToDate(t *testing.T) {
	f := &fakeRun{}
	env, stdout, stderr := updateEnv(t, "0.2.0", caskExe, "darwin", f)
	if code := Run(context.Background(), []string{"update"}, env); code != exit.OK {
		t.Fatalf("exit = %d; stderr: %s", code, stderr())
	}
	if want := "chroma 0.2.0 is the latest.\n"; stdout() != want {
		t.Errorf("stdout = %q, want %q", stdout(), want)
	}
	if len(f.calls) != 0 {
		t.Errorf("ran %q", f.calls)
	}
}

func TestUpdateRunsBrew(t *testing.T) {
	f := &fakeRun{output: map[string]string{"chroma --version": "chroma 0.2.0 (commit x, built y)\n"}}
	env, stdout, stderr := updateEnv(t, "0.1.0", caskExe, "darwin", f)
	if code := Run(context.Background(), []string{"update"}, env); code != exit.OK {
		t.Fatalf("exit = %d; stderr: %s", code, stderr())
	}
	if want := []string{"brew upgrade --cask chrom-ar/tap/chroma", "chroma --version"}; !slices.Equal(f.calls, want) {
		t.Errorf("ran %q, want %q", f.calls, want)
	}
	if want := "Updating chroma 0.1.0 → 0.2.0 with: brew upgrade --cask chrom-ar/tap/chroma\n"; !strings.Contains(stderr(), want) {
		t.Errorf("stderr = %q, want %q", stderr(), want)
	}
	if want := "chroma is now 0.2.0.\n"; stdout() != want {
		t.Errorf("stdout = %q, want %q", stdout(), want)
	}
}

// Nobody is there to type sudo's password: it refuses before running
// the package manager, and the person runs it.
func TestUpdateNeedsSudoPassword(t *testing.T) {
	f := &fakeRun{failing: map[string]bool{"sudo -n true": true}}
	env, _, stderr := updateEnv(t, "0.1.0", "/usr/bin/chroma", "linux", f)
	env.HasFile = func(p string) bool { return p == "/usr/bin/apt-get" }
	if code := Run(context.Background(), []string{"update"}, env); code != exit.Error {
		t.Fatalf("exit = %d; stderr: %s", code, stderr())
	}
	if !strings.Contains(stderr(), "run: sudo apt update && sudo apt upgrade chroma-cli") {
		t.Errorf("stderr = %q", stderr())
	}
	if want := []string{"sudo -n true"}; !slices.Equal(f.calls, want) {
		t.Errorf("ran %q, want %q", f.calls, want)
	}
}

func TestUpdateSudoWithoutPassword(t *testing.T) {
	f := &fakeRun{output: map[string]string{"chroma --version": "chroma 0.2.0 (commit x, built y)\n"}}
	env, _, stderr := updateEnv(t, "0.1.0", "/usr/bin/chroma", "linux", f)
	env.HasFile = func(p string) bool { return p == "/usr/bin/apt-get" }
	if code := Run(context.Background(), []string{"update"}, env); code != exit.OK {
		t.Fatalf("exit = %d; stderr: %s", code, stderr())
	}
	want := []string{"sudo -n true", "sudo -n sh -c apt-get update && apt-get install -y --only-upgrade chroma-cli", "chroma --version"}
	if !slices.Equal(f.calls, want) {
		t.Errorf("ran %q, want %q", f.calls, want)
	}
}

// Another chroma earlier on PATH, or an upgrade that did nothing.
func TestUpdateStillOld(t *testing.T) {
	f := &fakeRun{output: map[string]string{"chroma --version": "chroma 0.1.0 (commit x, built y)\n"}}
	env, _, stderr := updateEnv(t, "0.1.0", caskExe, "darwin", f)
	if code := Run(context.Background(), []string{"update"}, env); code != exit.Error {
		t.Fatalf("exit = %d; stderr: %s", code, stderr())
	}
	if !strings.Contains(stderr(), "chroma on PATH is still 0.1.0, not 0.2.0") {
		t.Errorf("stderr = %q", stderr())
	}
}

func TestUpdateFails(t *testing.T) {
	f := &fakeRun{failing: map[string]bool{"brew upgrade --cask chrom-ar/tap/chroma": true}}
	env, _, stderr := updateEnv(t, "0.1.0", caskExe, "darwin", f)
	if code := Run(context.Background(), []string{"update"}, env); code != exit.Error {
		t.Fatalf("exit = %d; stderr: %s", code, stderr())
	}
	if !strings.Contains(stderr(), "the update failed") {
		t.Errorf("stderr = %q", stderr())
	}
	if want := []string{"brew upgrade --cask chrom-ar/tap/chroma"}; !slices.Equal(f.calls, want) {
		t.Errorf("ran %q, want %q", f.calls, want)
	}
}

func TestUpdateCantHere(t *testing.T) {
	f := &fakeRun{}
	env, _, stderr := updateEnv(t, "0.1.0", `C:\chroma\chroma.exe`, "windows", f)
	if code := Run(context.Background(), []string{"update"}, env); code != exit.Error {
		t.Fatalf("exit = %d; stderr: %s", code, stderr())
	}
	if !strings.Contains(stderr(), "https://github.com/chrom-ar/chroma-cli/releases") {
		t.Errorf("stderr = %q", stderr())
	}
	if len(f.calls) != 0 {
		t.Errorf("ran %q", f.calls)
	}
}

func TestUpdateDevBuild(t *testing.T) {
	f := &fakeRun{}
	env, _, stderr := updateEnv(t, "dev", caskExe, "darwin", f)
	asked := false
	env.UpdateURL = "http://127.0.0.1:1/never"
	env.HTTPClient = &http.Client{Transport: roundTrip(func(*http.Request) (*http.Response, error) {
		asked = true
		return nil, errors.New("no")
	})}
	if code := Run(context.Background(), []string{"update"}, env); code != exit.Error {
		t.Fatalf("exit = %d; stderr: %s", code, stderr())
	}
	if !strings.Contains(stderr(), "development build") || asked || len(f.calls) != 0 {
		t.Errorf("stderr = %q, asked %v, ran %q", stderr(), asked, f.calls)
	}
}

func TestUpdateCheckFails(t *testing.T) {
	f := &fakeRun{}
	env, _, stderr := versionEnv(t, "0.1.0", http.StatusInternalServerError, "", false)
	env.Run = f.run
	if code := Run(context.Background(), []string{"update"}, env); code != exit.Error {
		t.Fatalf("exit = %d; stderr: %s", code, stderr)
	}
	if !strings.Contains(stderr.String(), "couldn't check for a newer version") || len(f.calls) != 0 {
		t.Errorf("stderr = %q, ran %q", stderr, f.calls)
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

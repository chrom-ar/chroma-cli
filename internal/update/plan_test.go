package update

import (
	"slices"
	"testing"
)

func TestPlan(t *testing.T) {
	has := func(p string) func(string) bool { return func(q string) bool { return q == p } }
	none := func(string) bool { return false }
	const home = "/home/ana"
	tests := []struct {
		name, exe, goos string
		has             func(string) bool
		argv            []string
		sudo            bool
	}{
		{"homebrew", "/opt/homebrew/Caskroom/chroma/0.1.1/chroma", "darwin", none,
			[]string{"brew", "upgrade", "--cask", "chrom-ar/tap/chroma"}, false},
		{"apt", "/usr/bin/chroma", "linux", has("/usr/bin/apt-get"),
			[]string{"sudo", "-n", "sh", "-c", "apt-get update && apt-get install -y --only-upgrade chroma-cli"}, true},
		{"dnf", "/usr/bin/chroma", "linux", has("/usr/bin/dnf"),
			[]string{"sudo", "-n", "dnf", "upgrade", "-y", "chroma-cli"}, true},
		{"zypper", "/usr/bin/chroma", "linux", has("/usr/bin/zypper"),
			[]string{"sudo", "-n", "zypper", "--non-interactive", "update", "chroma-cli"}, true},
		{"go install", home + "/go/bin/chroma", "linux", none,
			[]string{"go", "install", "github.com/chrom-ar/chroma-cli/cmd/chroma@latest"}, false},
		{"install script", "/usr/local/bin/chroma", "linux", none,
			[]string{"sh", "-c", "curl -fsSL https://packages.chrom.ar/chroma/install.sh | CHROMA_INSTALL_DIR='/usr/local/bin' sh"}, false},
		{"install script elsewhere", "/opt/it's/chroma", "linux", none,
			[]string{"sh", "-c", "curl -fsSL https://packages.chrom.ar/chroma/install.sh | CHROMA_INSTALL_DIR='/opt/it'\\''s' sh"}, false},
		{"windows", `C:\chroma\chroma.exe`, "windows", none, nil, false},
		{"unknown", "", "linux", none, nil, false},
		{"/usr/bin without a manager", "/usr/bin/chroma", "linux", none, nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := Install{Exe: tt.exe, GOOS: tt.goos, Home: home, Has: tt.has}
			p := Plan(in)
			if !slices.Equal(p.Argv, tt.argv) || p.Sudo != tt.sudo {
				t.Errorf("Plan = %q (sudo %v), want %q (sudo %v)", p.Argv, p.Sudo, tt.argv, tt.sudo)
			}
			if p.Hint != UpgradeHint(in) {
				t.Errorf("Hint = %q, UpgradeHint = %q", p.Hint, UpgradeHint(in))
			}
			if p.Argv == nil && p.Hint != releases {
				t.Errorf("Hint = %q, want the releases page", p.Hint)
			}
		})
	}
}

func TestIsRelease(t *testing.T) {
	for v, want := range map[string]bool{"1.2.3": true, "v0.8.10": true, "dev": false, "": false} {
		if got := IsRelease(v); got != want {
			t.Errorf("IsRelease(%q) = %v, want %v", v, got, want)
		}
	}
}

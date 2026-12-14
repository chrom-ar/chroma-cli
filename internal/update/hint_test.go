package update

import "testing"

func TestUpgradeHint(t *testing.T) {
	has := func(paths ...string) func(string) bool {
		return func(p string) bool {
			for _, q := range paths {
				if p == q {
					return true
				}
			}
			return false
		}
	}
	none := has()
	const home = "/home/ana"
	installer := func(dir string) string {
		return "curl -fsSL https://packages.chrom.ar/chroma/install.sh | CHROMA_INSTALL_DIR='" + dir + "' sh"
	}
	tests := []struct {
		name, exe, goos, gopath string
		has                     func(string) bool
		want                    string
	}{
		{"homebrew cask", "/opt/homebrew/Caskroom/chroma/0.1.1/chroma", "darwin", "", none, "brew upgrade --cask chrom-ar/tap/chroma"},
		{"homebrew on intel", "/usr/local/Caskroom/chroma/0.1.1/chroma", "darwin", "", none, "brew upgrade --cask chrom-ar/tap/chroma"},
		{"linuxbrew", "/home/linuxbrew/.linuxbrew/Caskroom/chroma/0.1.1/chroma", "linux", "", none, "brew upgrade --cask chrom-ar/tap/chroma"},
		{"apt", "/usr/bin/chroma", "linux", "", has("/usr/bin/apt-get"), "sudo apt update && sudo apt upgrade chroma-cli"},
		{"dnf", "/usr/bin/chroma", "linux", "", has("/usr/bin/dnf"), "sudo dnf upgrade chroma-cli"},
		{"zypper", "/usr/bin/chroma", "linux", "", has("/usr/bin/zypper"), "sudo zypper update chroma-cli"},
		{"apk or unknown", "/usr/bin/chroma", "linux", "", none, "download it from https://github.com/chrom-ar/chroma-cli/releases"},
		{"go install default", home + "/go/bin/chroma", "linux", "", none, "go install github.com/chrom-ar/chroma-cli/cmd/chroma@latest"},
		{"go install GOPATH", "/opt/go/bin/chroma", "linux", "/opt/go", none, "go install github.com/chrom-ar/chroma-cli/cmd/chroma@latest"},
		{"installer, system", "/usr/local/bin/chroma", "darwin", "", none, installer("/usr/local/bin")},
		{"installer, user", home + "/.local/bin/chroma", "linux", "", none, installer(home + "/.local/bin")},
		{"installer, elsewhere", "/opt/tools/chroma", "linux", "", none, "curl -fsSL https://packages.chrom.ar/chroma/install.sh | CHROMA_INSTALL_DIR='/opt/tools' sh"},
		{"windows", `C:\tools\chroma.exe`, "windows", "", none, "download it from https://github.com/chrom-ar/chroma-cli/releases"},
		{"unknown path", "", "linux", "", none, "download it from https://github.com/chrom-ar/chroma-cli/releases"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := UpgradeHint(Install{Exe: tt.exe, GOOS: tt.goos, Home: home, GOPATH: tt.gopath, Has: tt.has})
			if got != tt.want {
				t.Errorf("UpgradeHint(%q) = %q, want %q", tt.exe, got, tt.want)
			}
		})
	}
}

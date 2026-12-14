package update

import (
	"path"
	"strings"
)

// Install describes where the running chroma lives, to tell how it
// was installed.
type Install struct {
	Exe    string // The executable's path, symlinks resolved; "" if unknown.
	GOOS   string
	Home   string // The user's home directory.
	GOPATH string // $GOPATH, if set.
	GOBIN  string // $GOBIN, if set.
	// Has reports whether a file exists; it tells the package managers apart.
	Has func(string) bool
}

const releases = "download it from https://github.com/chrom-ar/chroma-cli/releases"

// Upgrade is how to upgrade chroma the way it was installed.
type Upgrade struct {
	Hint string   // The command for people, or where to download chroma.
	Argv []string // What chroma update runs; nil when it can't.
	// Sudo says Argv starts with sudo -n, which fails rather than ask for
	// a password nobody is there to type.
	Sudo bool
}

// UpgradeHint is the command that upgrades chroma the way it was
// installed: Homebrew, a Linux package, go install or the install script.
func UpgradeHint(in Install) string { return Plan(in).Hint }

// Plan is how to upgrade chroma the way it was installed.
func Plan(in Install) Upgrade {
	if in.Exe == "" || in.GOOS == "windows" {
		return Upgrade{Hint: releases}
	}
	dir := path.Dir(in.Exe)
	switch {
	case strings.Contains(in.Exe, "/Caskroom/") || strings.Contains(in.Exe, "/Cellar/") ||
		strings.Contains(in.Exe, "/.linuxbrew/"):
		return Upgrade{Hint: "brew upgrade --cask chrom-ar/tap/chroma",
			Argv: []string{"brew", "upgrade", "--cask", "chrom-ar/tap/chroma"}}
	case dir == "/usr/bin":
		switch {
		case in.Has("/usr/bin/apt-get"):
			return Upgrade{Hint: "sudo apt update && sudo apt upgrade chroma-cli", Sudo: true,
				Argv: []string{"sudo", "-n", "sh", "-c", "apt-get update && apt-get install -y --only-upgrade chroma-cli"}}
		case in.Has("/usr/bin/dnf"):
			return Upgrade{Hint: "sudo dnf upgrade chroma-cli", Sudo: true,
				Argv: []string{"sudo", "-n", "dnf", "upgrade", "-y", "chroma-cli"}}
		case in.Has("/usr/bin/zypper"):
			return Upgrade{Hint: "sudo zypper update chroma-cli", Sudo: true,
				Argv: []string{"sudo", "-n", "zypper", "--non-interactive", "update", "chroma-cli"}}
		}
		return Upgrade{Hint: releases}
	case isGoBin(dir, in):
		const pkg = "github.com/chrom-ar/chroma-cli/cmd/chroma@latest"
		return Upgrade{Hint: "go install " + pkg, Argv: []string{"go", "install", pkg}}
	}
	// The directory, always: without it the installer switches to
	// Homebrew when brew is there, or picks ~/.local/bin when
	// /usr/local/bin isn't writable, leaving this copy behind.
	script := "curl -fsSL https://packages.chrom.ar/chroma/install.sh | CHROMA_INSTALL_DIR='" +
		strings.ReplaceAll(dir, "'", `'\''`) + "' sh"
	return Upgrade{Hint: script, Argv: []string{"sh", "-c", script}}
}

func isGoBin(dir string, in Install) bool {
	if in.GOBIN != "" {
		return dir == in.GOBIN
	}
	if in.GOPATH != "" {
		return dir == path.Join(in.GOPATH, "bin")
	}
	return in.Home != "" && dir == path.Join(in.Home, "go/bin")
}

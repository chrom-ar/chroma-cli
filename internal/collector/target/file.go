package target

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/chrom-ar/chroma-cli/internal/atomicfile"
)

// FileName is the project file: committed to a repository, it says which
// organization and project each product's commands run anywhere inside it
// use. Collector's are in its [collector] table.
const FileName = ".chroma.toml"

const table = "collector"

// FindFile looks for the project file in dir and each directory above
// it, and reads the nearest. With none, path is "".
func FindFile(dir string) (g Given, path string, err error) {
	if dir == "" {
		return Given{}, "", nil
	}
	for {
		p := filepath.Join(dir, FileName)
		b, err := os.ReadFile(p) //nolint:gosec // G304: the project file, looked for by name above the working directory.
		switch {
		case err == nil:
			g, err := parseFile(string(b))
			if err != nil {
				return Given{}, p, fmt.Errorf("%s: %w", p, err)
			}
			if g != (Given{}) {
				return g, p, nil
			}
			// Another product's file only: Collector's may be further up.
		case !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, fs.ErrPermission):
			return Given{}, p, fmt.Errorf("reading %s: %w", p, err)
		}
		up := filepath.Dir(dir)
		if up == dir {
			return Given{}, "", nil
		}
		dir = up
	}
}

// WriteFile writes Collector's table in dir's project file. The rest of
// the file stays byte for byte: other products' tables are theirs.
func WriteFile(dir string, g Given) error {
	path := filepath.Join(dir, FileName)
	lines, err := readLines(path)
	if err != nil {
		return err
	}
	eol := lineEnding(lines)
	ours := []string{"[" + table + "]" + eol, "org = " + strconv.Quote(g.Org) + eol}
	if g.Project != "" {
		ours = append(ours, "project = "+strconv.Quote(g.Project)+eol)
	}
	var out []string
	switch before, after, found := cutTable(lines); {
	case len(lines) == 0:
		out = append([]string{
			"# Which Chroma organizations and projects commands in this repository use." + eol,
			"# Written by chroma collector use --here; commit it." + eol,
		}, ours...)
	case found:
		out = append(append(before, ours...), after...)
	default:
		out = terminated(lines, eol)
		if !blank(out[len(out)-1]) {
			out = append(out, eol)
		}
		out = append(out, ours...)
	}
	return atomicfile.Write(path, []byte(strings.Join(out, "")), 0o644)
}

// RemoveFile removes Collector's table from dir's project file, and the
// file when nothing else is left; false if it had no such table.
func RemoveFile(dir string) (bool, error) {
	path := filepath.Join(dir, FileName)
	lines, err := readLines(path)
	if err != nil || lines == nil {
		return false, err
	}
	before, after, found := cutTable(lines)
	if !found {
		return false, nil
	}
	for len(after) > 0 && blank(after[0]) {
		after = after[1:]
	}
	if len(after) == 0 {
		for len(before) > 0 && blank(before[len(before)-1]) {
			before = before[:len(before)-1]
		}
	}
	rest := append(before, after...)
	for _, l := range rest {
		if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "#") {
			return true, atomicfile.Write(path, []byte(strings.Join(rest, "")), 0o644)
		}
	}
	return true, os.Remove(path)
}

// cutTable splits lines around Collector's table, from its header to its
// last setting: what's after (blank lines, the comment heading the next
// table) isn't Collector's.
func cutTable(lines []string) (before, after []string, found bool) {
	start := -1
	for i, l := range lines {
		if name, ok := tableName(l); ok && name == table {
			start = i
			break
		}
	}
	if start < 0 {
		return lines, nil, false
	}
	end := start + 1 // Past the last line of the table.
	for i := start + 1; i < len(lines); i++ {
		if _, ok := tableName(lines[i]); ok {
			break
		}
		if l := strings.TrimSpace(lines[i]); l != "" && !strings.HasPrefix(l, "#") {
			end = i + 1
		}
	}
	return slices.Clone(lines[:start]), slices.Clone(lines[end:]), true
}

func tableName(line string) (string, bool) {
	line = strings.TrimSpace(line)
	if !strings.HasPrefix(line, "[") || !strings.HasSuffix(line, "]") {
		return "", false
	}
	return strings.TrimSpace(line[1 : len(line)-1]), true
}

func blank(line string) bool { return strings.TrimSpace(line) == "" }

// lineEnding is the file's, so what's written matches it.
func lineEnding(lines []string) string {
	for _, l := range lines {
		if strings.HasSuffix(l, "\r\n") {
			return "\r\n"
		}
	}
	return "\n"
}

// terminated is lines with the last one ending in eol.
func terminated(lines []string, eol string) []string {
	out := slices.Clone(lines)
	if last := out[len(out)-1]; !strings.HasSuffix(last, "\n") {
		out[len(out)-1] = last + eol
	}
	return out
}

// readLines is the file's lines, each with its line ending; nil when
// there's no file.
func readLines(path string) ([]string, error) {
	b, err := os.ReadFile(path) //nolint:gosec // G304: the project file, by name.
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", path, err)
	}
	lines := strings.SplitAfter(string(b), "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1] // After the last line ending.
	}
	return lines, nil
}

// parseFile reads the little TOML the project file needs: comments,
// tables, and in Collector's table org and project as strings. Other
// tables belong to other products and are skipped. A file without
// Collector's table gives an empty Given.
func parseFile(text string) (Given, error) {
	var g Given
	seen := map[string]bool{}
	current, sawTable := "", false
	for i, line := range strings.Split(text, "\n") {
		n := i + 1
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") {
			name, ok := tableName(line)
			if !ok || name == "" {
				return Given{}, fmt.Errorf("line %d: expected a table name, like [%s]", n, table)
			}
			if name == table && sawTable {
				return Given{}, fmt.Errorf("line %d: [%s] is there twice", n, table)
			}
			current = name
			sawTable = sawTable || name == table
			continue
		}
		if current == "" {
			return Given{}, fmt.Errorf("line %d: settings go under a product's table:\n\n[%s]\norg = \"acme\"", n, table)
		}
		if current != table {
			continue
		}
		key, rest, ok := strings.Cut(line, "=")
		key = strings.TrimSpace(key)
		if !ok {
			return Given{}, fmt.Errorf("line %d: expected key = \"value\"", n)
		}
		if key != "org" && key != "project" {
			return Given{}, fmt.Errorf("line %d: unknown key %q (use org and project)", n, key)
		}
		if seen[key] {
			return Given{}, fmt.Errorf("line %d: %s is set twice", n, key)
		}
		seen[key] = true
		val, err := tomlString(strings.TrimSpace(rest))
		if err != nil {
			return Given{}, fmt.Errorf("line %d: %s: %w", n, key, err)
		}
		if strings.TrimSpace(val) == "" {
			return Given{}, fmt.Errorf("line %d: %s is empty", n, key)
		}
		if key == "org" {
			g.Org = val
		} else {
			g.Project = val
		}
	}
	if sawTable && g.Org == "" {
		return Given{}, fmt.Errorf("no org in [%s] (a project needs its org)", table)
	}
	return g, nil
}

// tomlString reads a quoted string, then allows only a comment after it.
func tomlString(s string) (string, error) {
	if s == "" || (s[0] != '"' && s[0] != '\'') {
		return "", errors.New("expected a quoted string")
	}
	q := s[0]
	end := -1
	for i := 1; i < len(s); i++ {
		if q == '"' && s[i] == '\\' {
			i++
			continue
		}
		if s[i] == q {
			end = i
			break
		}
	}
	if end < 0 {
		return "", errors.New("unterminated string")
	}
	if tail := strings.TrimSpace(s[end+1:]); tail != "" && !strings.HasPrefix(tail, "#") {
		return "", errors.New("unexpected text after the string")
	}
	if q == '\'' {
		return s[1:end], nil
	}
	return strconv.Unquote(s[:end+1])
}

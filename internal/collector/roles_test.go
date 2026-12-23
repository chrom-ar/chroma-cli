package collector

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/chrom-ar/chroma-cli/internal/collector/api"
	"github.com/chrom-ar/chroma-cli/internal/exit"
)

// runRoles runs chroma collector against a server that answers every GET
// with get and every write with a role, and returns what was sent.
func runRoles(t *testing.T, get string, args ...string) (stdout string, sent []string) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		sent = append(sent, strings.TrimSpace(r.Method+" "+r.URL.EscapedPath()+" "+string(b)))
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodGet {
			_, _ = io.WriteString(w, get)
			return
		}
		_, _ = io.WriteString(w, `{"id":"R2","name":"Support","permissions":{}}`)
	}))
	t.Cleanup(srv.Close)
	vars := map[string]string{ //nolint:gosec // A fake token.
		"COLLECTOR_URL": srv.URL, "COLLECTOR_TOKEN": "cltp_test_token_laptop", "COLLECTOR_ORG": "acme",
	}
	var out, stderr bytes.Buffer
	env := Env{
		Stdout: &out, Stderr: &stderr, Stdin: strings.NewReader(""),
		Getenv: func(k string) string { return vars[k] }, ConfigDir: t.TempDir(),
	}
	if code := Run(context.Background(), args, env); code != exit.OK {
		t.Fatalf("exit code = %d; stderr: %s", code, stderr.String())
	}
	return out.String(), sent
}

// --from copies a role's levels, not its name or description, and
// --allow goes on top.
func TestRolesCreateFrom(t *testing.T) {
	from := `{"id":"R1","name":"Front desk","description":"Answers","permissions":{"issues":"change","logs":"read"}}`
	_, sent := runRoles(t, from, "roles", "create", "Support", "--from", "Front desk", "--allow", "logs=none,threats=read")
	if len(sent) != 2 || sent[0] != "GET /api/v1/orgs/acme/roles/Front%20desk" {
		t.Fatalf("sent = %q", sent)
	}
	body, ok := strings.CutPrefix(sent[1], "POST /api/v1/orgs/acme/roles ")
	if !ok {
		t.Fatalf("sent = %q", sent)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"name": "Support", "permissions": map[string]any{"issues": "change", "logs": "none", "threats": "read"}}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Error(diff)
	}
}

// An empty --description takes it away; it isn't the same as none given.
func TestRolesUpdateSendsOnlyWhatsGiven(t *testing.T) {
	_, sent := runRoles(t, "", "roles", "update", "Support", "--description", "")
	want := []string{`PATCH /api/v1/orgs/acme/roles/Support {"description":""}`}
	if diff := cmp.Diff(want, sent); diff != "" {
		t.Error(diff)
	}
}

// orgs show says what one may do, leaving out the areas one can't see.
func TestOrgsShowPermissions(t *testing.T) {
	out, _ := runRoles(t, `{"slug":"acme","name":"Acme","role":"Support","url":"https://c/o/acme",
		"permissions":{"organization":"read","projects":"read","logs":"none","issues":"change"}}`, "orgs", "show")
	want := "Acme (acme)\nYour role: Support\nYou may: issues change, projects read, organization read\nhttps://c/o/acme\n"
	if out != want {
		t.Errorf("stdout = %q, want %q", out, want)
	}
}

// Without issues: read Collector gives no count: not the same as none.
func TestProjectsListWithoutIssues(t *testing.T) {
	out, _ := runRoles(t, `{"data":[
		{"slug":"shop","name":"Shop","platforms":["node"],"unresolved_count":null,"created_at":"2026-11-13T12:00:00Z"},
		{"slug":"web","name":"Web","platforms":["node"],"unresolved_count":0,"created_at":"2026-11-13T12:00:00Z"}],"next_cursor":null}`,
		"projects", "list")
	lines := strings.Split(out, "\n")
	if f := strings.Fields(lines[1]); f[3] == "0" {
		t.Errorf("shop = %q, want no count", lines[1])
	}
	if f := strings.Fields(lines[2]); f[3] != "0" {
		t.Errorf("web = %q, want 0", lines[2])
	}
}

// Areas print in the web app's order; one chroma doesn't know goes last.
func TestAreasInOrder(t *testing.T) {
	got := areasOf(api.Permissions{"zeta": "read", "alpha": "read", "organization": "read", "logs": "read", "issues": "read"})
	if diff := cmp.Diff([]string{"issues", "logs", "organization", "alpha", "zeta"}, got); diff != "" {
		t.Error(diff)
	}
}

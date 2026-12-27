package collector

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/chrom-ar/chroma-cli/internal/collector/api"
	"github.com/chrom-ar/chroma-cli/internal/exit"
)

// Who got in: a Collector that doesn't send got_in_state yet still says
// so with got_in, and an unavailable still_going casts doubt on nobody.
func TestGotInText(t *testing.T) {
	now := time.Date(2026, 11, 13, 12, 5, 0, 0, time.UTC)
	s := func(v string) *string { return &v }
	ana := &api.GotIn{At: "2026-11-13T12:00:00Z", IP: s("203.0.113.7"), Account: s("ana@acme.com"), Failures: 14}
	const nobody, unread = "Nobody known.", "Can't tell now: sign-ins may not have been read."
	for name, tt := range map[string]struct {
		in         api.Incident
		text, cell string
	}{
		"in":             {api.Incident{GotIn: ana, GotInState: "in"}, "ana@acme.com signed in from 203.0.113.7 5m ago, after 14 failures.", "ana@acme.com"},
		"no account":     {api.Incident{GotIn: &api.GotIn{At: ana.At, IP: ana.IP, Failures: 1}, GotInState: "in"}, "Somebody signed in from 203.0.113.7 5m ago, after 1 failure.", "203.0.113.7"},
		"nothing on who": {api.Incident{GotIn: &api.GotIn{At: ana.At}, GotInState: "in"}, "Somebody signed in 5m ago.", "somebody"},
		"none":           {api.Incident{GotInState: "none"}, nobody, ""},
		"shared":         {api.Incident{GotInState: "shared_address"}, "Somebody signed in from an internal address, probably your app's own proxy, so it can't tell who.", "somebody (internal address)"},
		"unavailable":    {api.Incident{GotInState: "unavailable"}, unread, "can't tell"},
		"a newer state":  {api.Incident{GotInState: "maybe"}, "maybe", "maybe"},
		"old, in":        {api.Incident{GotIn: ana}, "ana@acme.com signed in from 203.0.113.7 5m ago, after 14 failures.", "ana@acme.com"},
		"old, none":      {api.Incident{}, nobody, ""},
		"old, unread":    {api.Incident{StillGoing: &api.StillGoing{State: "unavailable"}}, unread, "can't tell"},
	} {
		if got := gotInText(&tt.in, now); got != tt.text {
			t.Errorf("%s: text = %q, want %q", name, got, tt.text)
		}
		if got := gotInCell(&tt.in); got != tt.cell {
			t.Errorf("%s: cell = %q, want %q", name, got, tt.cell)
		}
	}
}

func TestStillGoingText(t *testing.T) {
	now := time.Date(2026, 11, 13, 12, 5, 0, 0, time.UTC)
	at := "2026-11-13T12:00:00Z"
	for state, want := range map[string]string{
		"going":       "Yes, last seen 5m ago.",
		"blocked":     "Still trying, and your app refuses it for a block; last seen 5m ago.",
		"stopped":     "Still trying, stopped by the firewall; last seen 5m ago.",
		"quiet":       "Quiet for the last 10 minutes.",
		"unavailable": "Can't tell now.",
		"new":         "new",
	} {
		if got := stillGoingText(&api.StillGoing{State: state, At: &at}, now); got != want {
			t.Errorf("%s = %q, want %q", state, got, want)
		}
	}
}

func runIncidents(t *testing.T, h http.HandlerFunc, stdin string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	vars := map[string]string{"COLLECTOR_URL": srv.URL, "COLLECTOR_TOKEN": "cltp_test", "COLLECTOR_ORG": "acme", "COLLECTOR_PROJECT": "shop"}
	var out, errs bytes.Buffer
	code = Run(t.Context(), append([]string{"incidents"}, args...), Env{
		Stdout: &out, Stderr: &errs, Stdin: strings.NewReader(stdin), StdinIsTerminal: true,
		Getenv: func(k string) string { return vars[k] }, ConfigDir: t.TempDir(), Location: time.UTC,
		Now: func() time.Time { return time.Date(2026, 11, 13, 12, 5, 0, 0, time.UTC) },
	})
	return code, out.String(), errs.String()
}

// Nothing is sent until the person says yes; then each incident named.
func TestIncidentsSettleAsks(t *testing.T) {
	var sent []string
	h := func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		sent = append(sent, r.Method+" "+r.URL.Path+" "+string(b))
		_, _ = io.WriteString(w, `{"number":12,"status":"dismissed"}`)
	}
	code, _, stderr := runIncidents(t, h, "n\n", "dismiss", "#12", "13")
	if code != exit.Error || len(sent) != 0 || !strings.Contains(stderr, "Dismiss incidents 12, 13? The same detections aren't suggested together again. [y/N] ") {
		t.Errorf("no: exit %d, sent %v, %q", code, sent, stderr)
	}
	code, _, stderr = runIncidents(t, h, "y\n", "confirm", "#12")
	const want = `PATCH /api/v1/orgs/acme/projects/shop/incidents/12 {"status":"open"}`
	if code != exit.OK || len(sent) != 1 || sent[0] != want || !strings.Contains(stderr, "Confirm incident 12? It opens, for someone to work on. [y/N] ") {
		t.Errorf("yes: exit %d, sent %v, %q", code, sent, stderr)
	}
}

// bigIncident has a second page of each of its lists.
func bigIncident(w http.ResponseWriter, r *http.Request) {
	const det = `{"id":"%","severity":"low","rule_name":"Probing","subject":{"ip":"203.0.113.9"}}`
	const story = `{"subject":{"ip":"%"},"rules":["Probing"],"first_seen_at":"2026-11-13T12:00:00Z"}`
	const note = `{"id":"%","body":"note %","author":null,"at":"2026-11-13T12:00:00Z"}`
	fill := func(s, v string) string { return strings.ReplaceAll(s, "%", v) }
	base, sub, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/api/v1/orgs/acme/projects/shop/incidents/"), "/")
	switch cursor := r.URL.Query().Get("cursor"); {
	case sub == "" && base == "7":
		_, _ = io.WriteString(w, `{"id":"Ncd1","number":7,"status":"open","severity":"low","zeta":1,"got_in":null,
			"story":{"data":[`+fill(story, "s1")+`],"next_cursor":"cs"},
			"detections":{"data":[`+fill(det, "d1")+`],"next_cursor":"cd"},
			"notes":{"data":[`+fill(note, "n1")+`],"next_cursor":"cn"}}`)
	case sub == "story" && cursor == "cs":
		_, _ = io.WriteString(w, `{"data":[`+fill(story, "s2")+`],"next_cursor":null}`)
	case sub == "detections" && cursor == "cd":
		_, _ = io.WriteString(w, `{"data":[`+fill(det, "d2")+`],"next_cursor":"cd2"}`)
	case sub == "detections" && cursor == "cd2":
		_, _ = io.WriteString(w, `{"data":[`+fill(det, "d3")+`],"next_cursor":null}`)
	case sub == "notes" && cursor == "cn":
		_, _ = io.WriteString(w, `{"data":[`+fill(note, "n2")+`],"next_cursor":null}`)
	default:
		w.WriteHeader(http.StatusTeapot)
	}
}

func TestIncidentShowAll(t *testing.T) {
	code, stdout, stderr := runIncidents(t, bigIncident, "", "show", "7")
	if code != exit.OK || strings.Contains(stdout, "d2") || !strings.Contains(stderr, "There's more than these: chroma collector incidents show 7 --all\n") {
		t.Errorf("exit %d, %q, %q", code, stdout, stderr)
	}
	code, stdout, stderr = runIncidents(t, bigIncident, "", "show", "7", "--all")
	if code != exit.OK || strings.Contains(stderr, "There's more") {
		t.Errorf("--all: exit %d, %q", code, stderr)
	}
	for _, s := range []string{"s1", "s2", "d1", "d2", "d3", "note n1", "note n2"} {
		if !strings.Contains(stdout, s) {
			t.Errorf("--all: no %s in %q", s, stdout)
		}
	}
	code, stdout, _ = runIncidents(t, bigIncident, "", "show", "7", "--all", "--json")
	type list struct {
		Data       []json.RawMessage `json:"data"`
		NextCursor *string           `json:"next_cursor"`
	}
	var got struct {
		Zeta                     int
		Story, Detections, Notes list
	}
	if err := json.Unmarshal([]byte(stdout), &got); err != nil || code != exit.OK {
		t.Fatalf("--all --json: exit %d, %v", code, err)
	}
	if got.Zeta != 1 || len(got.Story.Data) != 2 || len(got.Detections.Data) != 3 || len(got.Notes.Data) != 2 ||
		got.Story.NextCursor != nil || got.Detections.NextCursor != nil || got.Notes.NextCursor != nil {
		t.Errorf("--all --json = %s", stdout)
	}
}

// What an attacker chose (accounts, addresses) and what people noted is
// neutralized, and a note's lines can't pass for ours.
func TestIncidentShowUntrusted(t *testing.T) {
	h := func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"id":"Ncd1","number":7,"status":"open","severity":"low","closed_at":null,
			"got_in":{"at":"2026-11-13T12:00:00Z","ip":"203.0.113.9","account":"x\u001b[2J\nGot in? Nobody known."},
			"story":{"data":[{"subject":{"account":"y\u001b]0;z\u0007"},"rules":["r"],"first_seen_at":"2026-11-13T12:00:00Z"}]},
			"notes":{"data":[{"body":"a\nDetections:\u001b[1m","author":null,"at":"2026-11-13T12:00:00Z"}]}}`)
	}
	code, stdout, _ := runIncidents(t, h, "", "show", "7")
	if code != exit.OK || strings.ContainsAny(stdout, "\x1b\x07") || strings.Contains(stdout, "\nDetections:") || strings.Count(stdout, "\nGot in?") != 1 {
		t.Errorf("exit %d, %q", code, stdout)
	}
}

func TestIncidentShowOver(t *testing.T) {
	h := func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"id":"Ncd1","number":7,"status":"closed","severity":"low","last_seen_at":"2026-11-13T12:00:00Z",
			"assignee":{"email":"ana@acme.com"},"closed_at":"2026-11-13T12:00:00Z","closed_by":{"name":"Ana","last_name":"Paz"},
			"dismissed_before":{"at":"2026-11-13T12:00:00Z","count":2},"got_in_state":"none"}`)
	}
	_, stdout, _ := runIncidents(t, h, "", "show", "7")
	for _, s := range []string{"assigned to ana@acme.com", "Closed 5m ago by Ana Paz\n", "2 of its detections were dismissed together 5m ago\n"} {
		if !strings.Contains(stdout, s) {
			t.Errorf("no %q in %q", s, stdout)
		}
	}
}

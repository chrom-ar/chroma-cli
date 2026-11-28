package exit

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestClassify(t *testing.T) {
	tests := []struct {
		name string
		err  error
		code int
		kind string
	}{
		{"nil", nil, OK, ""},
		{"silent", Silent(Auth), Auth, ""},
		{"coded", &Err{Code: Auth, Kind: "read_only", Err: errors.New("read-only")}, Auth, "read_only"},
		{"wrapped usage", fmt.Errorf("parsing: %w", UsageErr(errors.New("bad flag"))), Usage, "usage"},
		{"interrupted", fmt.Errorf("polling: %w", context.Canceled), Error, "interrupted"},
		{"plain", errors.New("boom"), Error, "error"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, kind := Classify(tt.err)
			if code != tt.code || kind != tt.kind {
				t.Errorf("Classify = (%d, %q), want (%d, %q)", code, kind, tt.code, tt.kind)
			}
		})
	}
}

func validation() error {
	return &Err{
		Code: Error, Kind: "validation", Err: errors.New("the project wasn't saved"),
		Fields: map[string][]string{"name": {"is taken"}, "slug": {"is too short", "is reserved"}},
		Hint:   "run: x",
	}
}

func TestReportText(t *testing.T) {
	var b bytes.Buffer
	Report(&b, false, validation(), "chroma --help")
	want := "error: the project wasn't saved\n  name: is taken\n  slug: is too short, is reserved\nrun: x\n"
	if b.String() != want {
		t.Errorf("Report wrote\n%q\nwant\n%q", b.String(), want)
	}
}

func TestReportJSON(t *testing.T) {
	var b bytes.Buffer
	Report(&b, true, validation(), "chroma --help")
	want := `{"error":{"code":"validation","fields":{"name":["is taken"],"slug":["is too short","is reserved"]},"hint":"run: x","message":"the project wasn't saved"}}` + "\n"
	if b.String() != want {
		t.Errorf("Report wrote\n%s\nwant\n%s", b.String(), want)
	}
}

func TestReportUsagePointsToHelp(t *testing.T) {
	var b bytes.Buffer
	Report(&b, false, UsageErr(errors.New(`unknown flag "--bogus"`)), "chroma collector --help")
	want := "error: unknown flag \"--bogus\"\nRun chroma collector --help for usage.\n"
	if b.String() != want {
		t.Errorf("Report wrote %q, want %q", b.String(), want)
	}
}

func TestReportNeutralizesControlCharacters(t *testing.T) {
	var b bytes.Buffer
	Report(&b, false, errors.New("bad \x1b[31mred"), "chroma --help")
	if bytes.Contains(b.Bytes(), []byte("\x1b")) {
		t.Errorf("Report wrote an escape: %q", b.String())
	}
}

func TestReportSaysNothingWhenInterruptedOrSilent(t *testing.T) {
	for _, err := range []error{context.Canceled, Silent(Usage), nil} {
		var b bytes.Buffer
		Report(&b, false, err, "chroma --help")
		if b.Len() != 0 {
			t.Errorf("Report(%v) wrote %q", err, b.String())
		}
	}
}

// A URL the server gave (where to accept terms, say) is in the JSON
// error, so an agent can show it without parsing the message.
func TestReportJSONCarriesURL(t *testing.T) {
	var b strings.Builder
	Report(&b, true, &Err{Code: Auth, Kind: "terms_not_accepted", URL: "https://hkr.test/terms", Err: errors.New("terms")}, "chroma --help")
	if !strings.Contains(b.String(), `"url":"https://hkr.test/terms"`) {
		t.Errorf("JSON error = %s, want the url", b.String())
	}
}

// Fixes are listed after the error, every one of them, so a person or an
// agent can pick; one fix alone is just a line.
func TestReportTextListsFixes(t *testing.T) {
	var b bytes.Buffer
	Report(&b, false, &Err{Code: Auth, Kind: "read_only", Err: errors.New("This token is read-only."), Fixes: []Fix{
		{Do: "unset HKR_TOKEN: the token chroma login keeps can do this", By: ByAgent},
		{Do: "set HKR_TOKEN to a token with write access, made at http://hkr.test/users/settings", URL: "http://hkr.test/users/settings", By: ByPerson},
	}}, "chroma --help")
	want := "error: This token is read-only.\n" +
		"To fix it, any of:\n" +
		"  - unset HKR_TOKEN: the token chroma login keeps can do this\n" +
		"  - set HKR_TOKEN to a token with write access, made at http://hkr.test/users/settings\n"
	if b.String() != want {
		t.Errorf("got %q, want %q", b.String(), want)
	}

	b.Reset()
	Report(&b, false, &Err{Code: Error, Kind: "forbidden", Err: errors.New("Only admins can."), Fixes: []Fix{{Do: "ask an admin of acme", By: ByPerson}}}, "chroma --help")
	if want := "error: Only admins can.\nask an admin of acme\n"; b.String() != want {
		t.Errorf("got %q, want %q", b.String(), want)
	}
}

// Under --json the hint and the fixes are there too, with who can do
// each, so an agent can act on its own ones and ask for the rest.
func TestReportJSONCarriesHintAndFixes(t *testing.T) {
	var b bytes.Buffer
	Report(&b, true, &Err{Code: Auth, Kind: "read_only", Hint: "HKR_TOKEN only sees acme.", Err: errors.New("read-only"), Fixes: []Fix{
		{Do: "unset HKR_TOKEN", By: ByAgent},
		{Do: "run chroma login", Run: "chroma login", By: ByPerson},
	}}, "chroma --help")
	want := `{"error":{"code":"read_only","fixes":[{"do":"unset HKR_TOKEN","by":"agent"},{"do":"run chroma login","run":"chroma login","by":"person"}],"hint":"HKR_TOKEN only sees acme.","message":"read-only"}}` + "\n"
	if b.String() != want {
		t.Errorf("got %s, want %s", b.String(), want)
	}
}

// An agent's token says so under --json, so an agent reading the error
// knows the person-only fixes are for it to ask about.
func TestReportJSONCarriesAgent(t *testing.T) {
	for _, agent := range []bool{true, false} {
		var b bytes.Buffer
		Report(&b, true, &Err{Code: Auth, Kind: "read_only", Agent: agent, Err: errors.New("read-only")}, "chroma --help")
		if got := strings.Contains(b.String(), `"agent":true`); got != agent {
			t.Errorf("agent %v: %s", agent, b.String())
		}
	}
}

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
	want := `{"error":{"code":"validation","fields":{"name":["is taken"],"slug":["is too short","is reserved"]},"message":"the project wasn't saved"}}` + "\n"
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

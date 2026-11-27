package secret

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestTokenRedacts(t *testing.T) {
	tok := Token("cltp_secret")
	for _, s := range []string{
		fmt.Sprint(tok), fmt.Sprintf("%v %s %q %x %#v %+v", tok, tok, tok, tok, tok, tok),
	} {
		if strings.Contains(s, "secret") {
			t.Errorf("leaked: %s", s)
		}
	}
	b, _ := json.Marshal(struct{ T Token }{tok})
	if strings.Contains(string(b), "secret") {
		t.Errorf("leaked in JSON: %s", b)
	}
	if tok.Reveal() != "cltp_secret" {
		t.Error("Reveal")
	}
}

func TestScrub(t *testing.T) {
	if got := Token("cltp_x").Scrub("bad cltp_x here"); got != "bad [redacted] here" {
		t.Errorf("Scrub = %q", got)
	}
	if got := Token("").Scrub("as is"); got != "as is" {
		t.Errorf("empty Scrub = %q", got)
	}
}

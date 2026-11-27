package auth

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/chrom-ar/chroma-cli/internal/auth/authtest"
	"github.com/chrom-ar/chroma-cli/internal/secret"
)

func TestRefreshRotates(t *testing.T) {
	is := authtest.NewIssuer(t, authtest.Options{Resources: []string{"collector"}})
	first := secret.Token(is.Approve())
	got, err := Refresh(t.Context(), http.DefaultClient, endpoints(t, is), first, "collector")
	if err != nil {
		t.Fatal(err)
	}
	if got.Access.Reveal() != "at_test_collector_1" || got.Refresh.Reveal() != "rt_test_2" {
		t.Errorf("Refresh = access %q, refresh %q", got.Access.Reveal(), got.Refresh.Reveal())
	}
	r := is.Requests()[len(is.Requests())-1]
	if r.Form["grant_type"] != "refresh_token" || r.Form["client_id"] != "chroma" ||
		r.Form["refresh_token"] != "rt_test_1" || r.Form["resource"] != "collector" {
		t.Errorf("refresh request = %+v", r)
	}
}

func TestRefreshReusedEndsTheSignIn(t *testing.T) {
	is := authtest.NewIssuer(t, authtest.Options{Resources: []string{"collector"}})
	first := secret.Token(is.Approve())
	e := endpoints(t, is)
	if _, err := Refresh(t.Context(), http.DefaultClient, e, first, "collector"); err != nil {
		t.Fatal(err)
	}
	_, err := Refresh(t.Context(), http.DefaultClient, e, first, "collector")
	if !errors.Is(err, ErrSignInEnded) {
		t.Errorf("err = %v, want ErrSignInEnded", err)
	}
	if is.Reused() != 1 {
		t.Errorf("Reused = %d", is.Reused())
	}
}

func TestRefreshForAProductThatIsOff(t *testing.T) {
	is := authtest.NewIssuer(t, authtest.Options{Resources: []string{"collector"}})
	_, err := Refresh(t.Context(), http.DefaultClient, endpoints(t, is), secret.Token(is.Approve()), "hkr")
	if !errors.Is(err, ErrNotForProduct) {
		t.Errorf("err = %v, want ErrNotForProduct", err)
	}
}

func TestRevoke(t *testing.T) {
	is := authtest.NewIssuer(t, authtest.Options{})
	tok := is.Approve()
	if err := Revoke(t.Context(), http.DefaultClient, endpoints(t, is), secret.Token(tok)); err != nil {
		t.Fatal(err)
	}
	r := is.Requests()[len(is.Requests())-1]
	if r.Path != "/oauth/revoke" || r.Form["client_id"] != "chroma" || r.Form["token"] != tok {
		t.Errorf("revoke request = %+v", r)
	}
	if is.Current() != "" {
		t.Error("the sign-in still works")
	}
}

func TestNoSecretInErrors(t *testing.T) {
	is := authtest.NewIssuer(t, authtest.Options{})
	e := endpoints(t, is)
	_, err := Refresh(t.Context(), http.DefaultClient, e, "rt_unknown_secret", "collector")
	tokens, _ := Refresh(t.Context(), http.DefaultClient, e, secret.Token(is.Approve()), "")
	for _, s := range []string{fmt.Sprint(err), fmt.Sprintf("%v %+v", tokens, tokens)} {
		for _, leak := range []string{"rt_unknown_secret", "rt_test", "at_test"} {
			if strings.Contains(s, leak) {
				t.Errorf("leaked %s in %q", leak, s)
			}
		}
	}
}

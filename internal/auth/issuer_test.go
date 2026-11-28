package auth

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func serve(t *testing.T, status int, body string) *httptest.Server {
	t.Helper()
	var answer []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write(answer)
	}))
	t.Cleanup(srv.Close)
	answer = []byte(strings.ReplaceAll(body, "$URL", srv.URL))
	return srv
}

func TestMetadata(t *testing.T) {
	srv := serve(t, 200, `{"issuer":"$URL","device_authorization_endpoint":"$URL/oauth/device_authorization",`+
		`"token_endpoint":"$URL/oauth/token","revocation_endpoint":"$URL/oauth/revoke"}`)
	e, err := Metadata(t.Context(), srv.Client(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	want := Endpoints{Issuer: srv.URL, DeviceAuthorization: srv.URL + "/oauth/device_authorization",
		Token: srv.URL + "/oauth/token", Revocation: srv.URL + "/oauth/revoke"}
	if e != want {
		t.Errorf("Metadata = %+v, want %+v", e, want)
	}
}

func TestMetadataRefusesAnotherIssuer(t *testing.T) {
	srv := serve(t, 200, `{"issuer":"https://elsewhere.example","device_authorization_endpoint":"$URL/d",`+
		`"token_endpoint":"$URL/t","revocation_endpoint":"$URL/r"}`)
	_, err := Metadata(t.Context(), srv.Client(), srv.URL)
	if err == nil || !strings.Contains(err.Error(), "https://elsewhere.example") {
		t.Errorf("err = %v, want a refusal naming the other issuer", err)
	}
}

func TestMetadataRefusesMissingEndpoints(t *testing.T) {
	srv := serve(t, 200, `{"issuer":"$URL"}`)
	_, err := Metadata(t.Context(), srv.Client(), srv.URL)
	if err == nil || !strings.Contains(err.Error(), "missing fields; is this a Chroma server?") {
		t.Errorf("err = %v", err)
	}
}

func TestMetadataRejectsPlainHTTP(t *testing.T) {
	for _, issuer := range []string{"http://auth.example", "http://10.0.0.1:4000", "ftp://auth.example"} {
		if _, err := Metadata(t.Context(), http.DefaultClient, issuer); err == nil || !strings.Contains(err.Error(), "https") {
			t.Errorf("Metadata(%s) err = %v, want a refusal asking for https", issuer, err)
		}
	}
	for _, issuer := range []string{"http://localhost:4000", "http://127.0.0.1:4000", "http://[::1]:4000"} {
		if err := CheckHTTPS(issuer); err != nil {
			t.Errorf("CheckHTTPS(%s) = %v, want loopback allowed", issuer, err)
		}
	}
	if err := CheckHTTPS("https://auth.chrom.ar"); err != nil {
		t.Errorf("CheckHTTPS(https) = %v", err)
	}
}

func TestDiscover(t *testing.T) {
	srv := serve(t, 200, `{"issuer":"https://auth.chrom.ar","client_id":"collector-cli"}`)
	issuer, err := Discover(t.Context(), srv.Client(), srv.URL)
	if err != nil || issuer != "https://auth.chrom.ar" {
		t.Errorf("Discover = %q, %v", issuer, err)
	}
}

func TestDiscoverOldServer(t *testing.T) {
	srv := serve(t, 404, `{"error":"not_found"}`)
	_, err := Discover(t.Context(), srv.Client(), srv.URL)
	if !errors.Is(err, ErrNoAuth) || !strings.Contains(err.Error(), srv.URL+": it doesn't sign in through auth yet") {
		t.Errorf("err = %v, want ErrNoAuth naming the server", err)
	}
}

func TestDiscoverNotAChromaServer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("<html>hello</html>"))
	}))
	t.Cleanup(srv.Close)
	_, err := Discover(t.Context(), srv.Client(), srv.URL)
	if err == nil || !strings.Contains(err.Error(), "missing fields; is this a Chroma server?") {
		t.Errorf("err = %v", err)
	}
}

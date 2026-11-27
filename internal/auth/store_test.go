package auth

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/chrom-ar/chroma-cli/internal/secret"
)

// fakeKeyring is a keychain in memory; broken makes every call fail, as
// on a machine without one.
type fakeKeyring struct {
	items  map[string]string
	broken bool
	// noSet and noDelete fail only writes or deletes, as a locked
	// keychain whose prompt was dismissed does.
	noSet, noDelete bool
}

func newKeyring() *fakeKeyring { return &fakeKeyring{items: map[string]string{}} }

var errNoKeychain = errors.New("no keychain")

func (k *fakeKeyring) Get(service, user string) (string, error) {
	if k.broken {
		return "", errNoKeychain
	}
	v, ok := k.items[service+"/"+user]
	if !ok {
		return "", ErrKeyringNotFound
	}
	return v, nil
}

func (k *fakeKeyring) Set(service, user, secret string) error {
	if k.broken || k.noSet {
		return errNoKeychain
	}
	k.items[service+"/"+user] = secret
	return nil
}

func (k *fakeKeyring) Delete(service, user string) error {
	if k.broken || k.noDelete {
		return errNoKeychain
	}
	delete(k.items, service+"/"+user)
	return nil
}

var (
	u1 = Key{Product: "collector", URL: "https://clt.test"}
	u2 = Key{Product: "collector", URL: "http://localhost:4001"}
)

func TestFileStoreRoundTrip(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "collector")
	f := &FileStore{Path: filepath.Join(dir, "tokens.json")}
	if _, err := f.Get(u1); !errors.Is(err, ErrNoToken) {
		t.Fatalf("empty Get = %v, want ErrNoToken", err)
	}
	if err := f.Set(u1, "cltp_one"); err != nil {
		t.Fatal(err)
	}
	if err := f.Set(u2, "cltp_two"); err != nil {
		t.Fatal(err)
	}
	for u, want := range map[Key]secret.Token{u1: "cltp_one", u2: "cltp_two"} {
		if got, err := f.Get(u); err != nil || got != want {
			t.Errorf("Get(%s): %v", u, err)
		}
	}
	if runtime.GOOS != "windows" {
		if st, _ := os.Stat(f.Path); st.Mode().Perm() != 0o600 {
			t.Errorf("file mode = %v", st.Mode().Perm())
		}
		if st, _ := os.Stat(dir); st.Mode().Perm() != 0o700 {
			t.Errorf("dir mode = %v", st.Mode().Perm())
		}
	}
	if err := f.Delete(u2); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Get(u2); !errors.Is(err, ErrNoToken) {
		t.Errorf("after Delete: %v", err)
	}
	if tok, err := f.Get(u1); err != nil || tok != "cltp_one" {
		t.Errorf("other login lost: %v", err)
	}
}

// The TypeScript CLI's extra fields survive a write.
func TestFileStoreDamagedFileNeverQuotesIt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tokens.json")
	if err := os.WriteFile(path, []byte(`{"tokens": cltp_secret`), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := (&FileStore{Path: path}).Get(u1)
	if err == nil || strings.Contains(err.Error(), "cltp_secret") || !strings.Contains(err.Error(), "damaged") {
		t.Errorf("err = %v", err)
	}
}

func TestFileStoreWarnsWhenOthersCanRead(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no POSIX modes")
	}
	path := filepath.Join(t.TempDir(), "tokens.json")
	if err := os.WriteFile(path, []byte(`{"tokens":{}}`), 0o644); err != nil { //nolint:gosec // The point of the test.
		t.Fatal(err)
	}
	var warned []string
	f := &FileStore{Path: path, Warn: func(s string) { warned = append(warned, s) }}
	if _, err := f.Get(u1); !errors.Is(err, ErrNoToken) {
		t.Fatal(err)
	}
	if len(warned) == 0 || !strings.Contains(warned[0], "chmod 600 "+path) {
		t.Errorf("warned = %q", warned)
	}
}

func TestStorePrefersTheKeychain(t *testing.T) {
	k := newKeyring()
	file := &FileStore{Path: filepath.Join(t.TempDir(), "tokens.json")}
	if err := file.Set(u1, "cltp_stale"); err != nil {
		t.Fatal(err)
	}
	s := &Store{Keyring: k, File: file, Notice: func(string) { t.Error("notice with a keychain") }}
	if err := s.Set(u1, "cltp_new"); err != nil {
		t.Fatal(err)
	}
	if k.items["chroma/"+u1.account()] != "cltp_new" {
		t.Error("not in the keychain")
	}
	if _, err := file.Get(u1); !errors.Is(err, ErrNoToken) {
		t.Error("the stale file copy lingers")
	}
	if tok, _ := s.Get(u1); tok != "cltp_new" {
		t.Error("Get")
	}
	if err := s.Delete(u1); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(u1); !errors.Is(err, ErrNoToken) {
		t.Errorf("after Delete: %v", err)
	}
}

func TestStoreFallsBackToTheFile(t *testing.T) {
	k := newKeyring()
	k.broken = true
	path := filepath.Join(t.TempDir(), "tokens.json")
	var notices []string
	s := &Store{Keyring: k, File: &FileStore{Path: path}, Notice: func(p string) { notices = append(notices, p) }}
	for _, tok := range []secret.Token{"cltp_a", "cltp_b"} {
		if err := s.Set(u1, tok); err != nil {
			t.Fatal(err)
		}
	}
	if tok, err := s.Get(u1); err != nil || tok != "cltp_b" {
		t.Errorf("Get = %v", err)
	}
	if len(notices) != 1 || notices[0] != path {
		t.Errorf("notices = %q, want one, for the first write", notices)
	}
}

func TestStoreKeepsProductsApart(t *testing.T) {
	s := &Store{Keyring: newKeyring(), File: &FileStore{Path: filepath.Join(t.TempDir(), "tokens.json")}}
	collector := Key{Product: "collector", URL: "https://example.test"}
	hkr := Key{Product: "hkr", URL: "https://example.test"}
	if err := s.Set(collector, "cltp_c"); err != nil {
		t.Fatal(err)
	}
	if err := s.Set(hkr, "hkrp_h"); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(hkr); err != nil {
		t.Fatal(err)
	}
	if tok, err := s.Get(collector); err != nil || tok != "cltp_c" {
		t.Errorf("collector = %v", err)
	}
	if _, err := s.Get(hkr); !errors.Is(err, ErrNoToken) {
		t.Errorf("hkr after Delete = %v", err)
	}
}

func TestKeyringAccounts(t *testing.T) {
	k := newKeyring()
	s := &Store{Keyring: k, File: &FileStore{Path: filepath.Join(t.TempDir(), "tokens.json")}}
	if err := s.Set(Key{Product: "collector", URL: "https://app.clt.chrom.ar"}, "cltp_c"); err != nil {
		t.Fatal(err)
	}
	if err := s.Set(SignInKey("https://auth.chrom.ar"), "rt_r"); err != nil {
		t.Fatal(err)
	}
	for _, item := range []string{"chroma/collector https://app.clt.chrom.ar", "chroma/auth https://auth.chrom.ar"} {
		if _, ok := k.items[item]; !ok {
			t.Errorf("no keychain item %q in %v", item, k.items)
		}
	}
}

func TestConfigRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "chroma", "config.json")
	c, err := LoadConfig(path)
	if err != nil || c.Issuer != "" || c.Products != nil {
		t.Fatalf("missing config = %+v, %v", c, err)
	}
	want := Config{Issuer: "http://localhost:4000", Products: map[string]ProductConfig{"collector": {URL: "http://127.0.0.1:4020"}}}
	if err := want.Save(path); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	if !strings.Contains(string(b), `"products": {`) || !strings.Contains(string(b), `"collector": {`) {
		t.Errorf("config.json = %s", b)
	}
	if got, _ := LoadConfig(path); got.Issuer != want.Issuer || got.ProductURL("collector") != want.ProductURL("collector") {
		t.Errorf("got %+v", got)
	}
}

// A token the keychain can't replace must not stay there to be read
// instead of the new one in the file: with rotating tokens, reading the
// old one ends the sign-in.
func TestStoreFallbackClearsTheKeychain(t *testing.T) {
	k := newKeyring()
	s := &Store{Keyring: k, File: &FileStore{Path: filepath.Join(t.TempDir(), "tokens.json")}}
	if err := s.Set(u1, "rt_old"); err != nil {
		t.Fatal(err)
	}
	k.noSet = true
	if err := s.Set(u1, "rt_new"); err != nil {
		t.Fatal(err)
	}
	if tok, err := s.Get(u1); err != nil || tok != "rt_new" {
		t.Errorf("Get = %q, %v; want the new token", tok.Reveal(), err)
	}
}

func TestStoreRefusesWhenTheKeychainKeepsAnOldToken(t *testing.T) {
	k := newKeyring()
	s := &Store{Keyring: k, File: &FileStore{Path: filepath.Join(t.TempDir(), "tokens.json")}}
	if err := s.Set(u1, "rt_old"); err != nil {
		t.Fatal(err)
	}
	k.noSet, k.noDelete = true, true
	if err := s.Set(u1, "rt_new"); err == nil {
		t.Error("Set = nil, but Get would still read the old token")
	}
}

func TestConfigKnowsEveryProductURL(t *testing.T) {
	var c Config
	c.AddProductURL("collector", "https://a.test")
	c.AddProductURL("collector", "https://b.test")
	c.AddProductURL("collector", "https://a.test")
	if got := c.ProductURL("collector"); got != "https://a.test" {
		t.Errorf("last = %q", got)
	}
	if !c.KnowsProductURL("collector", "https://b.test") || c.KnowsProductURL("collector", "https://c.test") {
		t.Errorf("known = %v", c.Products["collector"].URLs)
	}
}

func TestFileStoreWarnsOnce(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no Unix permissions")
	}
	path := filepath.Join(t.TempDir(), "tokens.json")
	if err := os.WriteFile(path, []byte(`{"tokens":{}}`), 0o644); err != nil { //nolint:gosec // Loose on purpose.
		t.Fatal(err)
	}
	warned := 0
	f := &FileStore{Path: path, Warn: func(string) { warned++ }}
	for range 3 {
		_, _ = f.Get(u1)
	}
	if warned != 1 {
		t.Errorf("warned %d times, want 1", warned)
	}
}

package auth

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"runtime"
	"slices"
	"sync"

	"github.com/zalando/go-keyring"

	"github.com/chrom-ar/chroma-cli/internal/atomicfile"
	"github.com/chrom-ar/chroma-cli/internal/secret"
)

// ErrNoToken means no token is stored under the key asked for.
var ErrNoToken = errors.New("not signed in")

// ErrKeyringNotFound is what a Keyring returns for a missing item.
var ErrKeyringNotFound = keyring.ErrNotFound

const keyringService = "chroma"

// Key names a stored token: a product's at one of its URLs, or the
// sign-in at an issuer (SignInKey). Org is set only for a token that is
// for one organization among several the sign-in covers.
type Key struct{ Product, URL, Org string }

// account is the key as the keychain and the token file name it.
func (k Key) account() string {
	if k.Org != "" {
		return k.Product + " " + k.URL + " " + k.Org
	}
	return k.Product + " " + k.URL
}

// SignInKey is where the sign-in's refresh token for issuer is kept.
func SignInKey(issuer string) Key { return Key{Product: "auth", URL: issuer} }

// TokenStore keeps one token per Key.
type TokenStore interface {
	Get(k Key) (secret.Token, error)
	Set(k Key, token secret.Token) error
	Delete(k Key) error
}

// Keyring is the operating system's keychain.
type Keyring interface {
	Get(service, user string) (string, error)
	Set(service, user, secret string) error
	Delete(service, user string) error
}

// SystemKeyring is the real keychain: macOS Keychain, Windows Credential
// Manager or the Secret Service on Linux.
type SystemKeyring struct{}

// Get implements Keyring.
func (SystemKeyring) Get(service, user string) (string, error) { return keyring.Get(service, user) }

// Set implements Keyring.
func (SystemKeyring) Set(service, user, secret string) error {
	return keyring.Set(service, user, secret)
}

// Delete implements Keyring.
func (SystemKeyring) Delete(service, user string) error { return keyring.Delete(service, user) }

// Store keeps tokens in the keychain and, where there is none (a
// container, CI), in File. Notice is called with the file's path the
// first time a token is written there.
type Store struct {
	Keyring Keyring
	File    *FileStore
	Notice  func(path string)
}

// Get implements TokenStore.
func (s *Store) Get(k Key) (secret.Token, error) {
	if s.Keyring != nil {
		if v, err := s.Keyring.Get(keyringService, k.account()); err == nil && v != "" {
			return secret.Token(v), nil
		}
	}
	return s.File.Get(k)
}

// Set implements TokenStore.
func (s *Store) Set(k Key, token secret.Token) error {
	if s.Keyring != nil {
		if err := s.Keyring.Set(keyringService, k.account(), token.Reveal()); err == nil {
			return s.File.Delete(k) // An older file copy must not linger.
		}
		// Get reads the keychain first, so a token it still holds would
		// win over the file's. With rotating tokens, reading the old one
		// ends the sign-in.
		if old, err := s.Keyring.Get(keyringService, k.account()); err == nil && old != "" {
			if err := s.Keyring.Delete(keyringService, k.account()); err != nil {
				return fmt.Errorf("the keychain holds an older token and won't replace or remove it: %w", err)
			}
		}
	}
	_, statErr := os.Stat(s.File.Path)
	if err := s.File.Set(k, token); err != nil {
		return err
	}
	if errors.Is(statErr, fs.ErrNotExist) && s.Notice != nil {
		s.Notice(s.File.Path)
	}
	return nil
}

// Delete implements TokenStore.
func (s *Store) Delete(k Key) error {
	if s.Keyring != nil {
		_ = s.Keyring.Delete(keyringService, k.account()) // Missing, or no keychain: the file is what's left.
	}
	return s.File.Delete(k)
}

// FileStore keeps tokens in a JSON file only its owner can read.
type FileStore struct {
	Path string
	// Warn is called, once, when the file is readable by others.
	Warn   func(string)
	mu     sync.Mutex
	warned bool
}

type credentials struct {
	Tokens map[string]string `json:"tokens"`
}

func (f *FileStore) read() (credentials, error) {
	c := credentials{Tokens: map[string]string{}}
	b, err := os.ReadFile(f.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, fmt.Errorf("reading %s: %w", f.Path, err)
	}
	if json.Unmarshal(b, &c) != nil {
		// The decoder's message can quote the file; never show it.
		return c, fmt.Errorf("reading %s: the file is damaged; delete it and run chroma login", f.Path)
	}
	if c.Tokens == nil {
		c.Tokens = map[string]string{}
	}
	if f.Warn != nil && !f.warned && runtime.GOOS != "windows" {
		if st, err := os.Stat(f.Path); err == nil && st.Mode().Perm()&0o077 != 0 {
			f.warned = true
			f.Warn(fmt.Sprintf("%s is readable by others; run: chmod 600 %s", f.Path, f.Path))
		}
	}
	return c, nil
}

// Get implements TokenStore.
func (f *FileStore) Get(k Key) (secret.Token, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	c, err := f.read()
	if err != nil {
		return "", err
	}
	t, ok := c.Tokens[k.account()]
	if !ok || t == "" {
		return "", ErrNoToken
	}
	return secret.Token(t), nil
}

// Set implements TokenStore.
func (f *FileStore) Set(k Key, token secret.Token) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	c, err := f.read()
	if err != nil {
		return err
	}
	c.Tokens[k.account()] = token.Reveal()
	return f.write(c)
}

// Delete implements TokenStore. Deleting nothing is not an error.
func (f *FileStore) Delete(k Key) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	c, err := f.read()
	if err != nil {
		return err
	}
	if _, ok := c.Tokens[k.account()]; !ok {
		return nil
	}
	delete(c.Tokens, k.account())
	return f.write(c)
}

func (f *FileStore) write(c credentials) error {
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return atomicfile.Write(f.Path, append(b, '\n'), 0o600)
}

// MemoryStore is a TokenStore for tests.
type MemoryStore struct {
	mu     sync.Mutex
	tokens map[Key]secret.Token
}

// NewMemoryStore returns an empty MemoryStore.
func NewMemoryStore() *MemoryStore { return &MemoryStore{tokens: map[Key]secret.Token{}} }

// Get implements TokenStore.
func (m *MemoryStore) Get(k Key) (secret.Token, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.tokens[k]
	if !ok {
		return "", ErrNoToken
	}
	return t, nil
}

// Set implements TokenStore.
func (m *MemoryStore) Set(k Key, token secret.Token) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.tokens[k] = token
	return nil
}

// Delete implements TokenStore.
func (m *MemoryStore) Delete(k Key) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.tokens, k)
	return nil
}

// Config is chroma's non-secret settings, kept as JSON in
// <config dir>/chroma/config.json.
type Config struct {
	Issuer   string                   `json:"issuer,omitempty"` // Only when it isn't DefaultIssuer.
	Products map[string]ProductConfig `json:"products,omitempty"`
}

// ProductConfig is one product's settings.
type ProductConfig struct {
	URL  string   `json:"url,omitempty"`  // Where it was last signed in to.
	URLs []string `json:"urls,omitempty"` // Everywhere it was signed in to.
	// Orgs are, by URL, the organizations with a token of their own
	// (Key.Org): the keychain can't list them.
	Orgs map[string][]string `json:"orgs,omitempty"`
}

// ProductURL is where product was last signed in to; "" if never.
func (c Config) ProductURL(product string) string { return c.Products[product].URL }

// AddProductURL records that product was signed in to at url, last.
func (c *Config) AddProductURL(product, url string) {
	if c.Products == nil {
		c.Products = map[string]ProductConfig{}
	}
	p := c.Products[product]
	p.URL = url
	if !slices.Contains(p.URLs, url) {
		p.URLs = append(p.URLs, url)
	}
	c.Products[product] = p
}

// ProductOrgs are the organizations product has a token of their own for
// at url.
func (c Config) ProductOrgs(product, url string) []string {
	return slices.Clone(c.Products[product].Orgs[url])
}

// SetProductOrgs replaces what ProductOrgs answers.
func (c *Config) SetProductOrgs(product, url string, orgs []string) {
	p := c.Products[product]
	if len(orgs) == 0 {
		delete(p.Orgs, url)
		return
	}
	if p.Orgs == nil {
		p.Orgs = map[string][]string{}
	}
	p.Orgs[url] = orgs
	if c.Products == nil {
		c.Products = map[string]ProductConfig{}
	}
	c.Products[product] = p
}

// KnowsProductURL says whether product was ever signed in to at url.
func (c Config) KnowsProductURL(product, url string) bool {
	return slices.Contains(c.Products[product].URLs, url)
}

// LoadConfig reads the config at path; a missing file is an empty config.
func LoadConfig(path string) (Config, error) {
	var c Config
	b, err := os.ReadFile(path) //nolint:gosec // chroma's own config file.
	if errors.Is(err, fs.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, fmt.Errorf("reading %s: %w", path, err)
	}
	if err := json.Unmarshal(b, &c); err != nil {
		return c, fmt.Errorf("reading %s: %w", path, err)
	}
	return c, nil
}

// Save writes the config to path.
func (c Config) Save(path string) error {
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return atomicfile.Write(path, append(b, '\n'), 0o600)
}

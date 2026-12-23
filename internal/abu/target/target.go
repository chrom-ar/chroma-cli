// Package target chooses the organization a command works on: --org,
// ABU_ORG, the default from abu use, or the only one there is. When it's
// ambiguous, the error lists the choices. It also reads the request ids
// and web URLs people paste.
package target

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/chrom-ar/chroma-cli/internal/abu/api"
)

// Errors that are usage mistakes: the person must say which, or gave
// something that isn't what the command takes.
var (
	ErrAmbiguous = errors.New("say which")
	ErrBadRef    = errors.New("not a reference")
)

// API is what choosing needs from Abu.
type API interface {
	Me(ctx context.Context) (*api.Me, []byte, error)
}

// Org is named when it's set, else the only organization c's token sees.
func Org(ctx context.Context, c API, named string) (string, error) {
	if named != "" {
		return named, nil
	}
	me, _, err := c.Me(ctx)
	if err != nil {
		return "", err
	}
	slugs := make([]string, 0, len(me.Organizations))
	for _, o := range me.Organizations {
		slugs = append(slugs, o.Slug)
	}
	switch len(slugs) {
	case 0:
		return "", &choiceError{"you're in no organization with Abu"}
	case 1:
		return slugs[0], nil
	}
	return "", &choiceError{fmt.Sprintf("you're in %d organizations; pass --org %s (or %s)", len(slugs), slugs[0], strings.Join(slugs[1:], ", "))}
}

type choiceError struct{ msg string }

func (e *choiceError) Error() string        { return e.msg }
func (e *choiceError) Is(target error) bool { return target == ErrAmbiguous }

type refError struct{ msg string }

func (e *refError) Error() string        { return e.msg }
func (e *refError) Is(target error) bool { return target == ErrBadRef }

var (
	idRe          = regexp.MustCompile(`^[0-9A-Za-z]{12}$`)
	requestPathRe = regexp.MustCompile(`^/requests/([0-9A-Za-z]{12})/?$`)
)

// ParseRequest reads a request's id, or its web URL (/requests/:id) on
// the Abu at origin.
func ParseRequest(ref, origin string) (string, error) {
	if idRe.MatchString(ref) {
		return ref, nil
	}
	u, err := url.Parse(ref)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return "", &refError{fmt.Sprintf("%q isn't a request's id or URL", ref)}
	}
	if o := strings.ToLower(u.Scheme + "://" + u.Host); o != origin {
		return "", &refError{fmt.Sprintf("that request is on %s, but the Abu in use is %s; pass --url %s", o, origin, o)}
	}
	m := requestPathRe.FindStringSubmatch(u.EscapedPath())
	if m == nil {
		return "", &refError{fmt.Sprintf("%q isn't a request's URL (expected …/requests/<id>)", ref)}
	}
	return m[1], nil
}

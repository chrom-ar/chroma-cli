package core

import (
	"cmp"
	"net/http"
	"sync/atomic"
)

// Writes notes whether a request that could change something (anything
// but GET and HEAD) went through, so a command isn't run again once one
// did: a renewed token mustn't start a second scan.
type Writes struct{ done atomic.Bool }

// Client is c, noting each write that went through.
func (w *Writes) Client(c *http.Client) *http.Client {
	noted := *c
	noted.Transport = writesTransport{next: cmp.Or[http.RoundTripper](c.Transport, http.DefaultTransport), w: w}
	return &noted
}

// Done tells whether a write went through.
func (w *Writes) Done() bool { return w.done.Load() }

type writesTransport struct {
	next http.RoundTripper
	w    *Writes
}

func (t writesTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := t.next.RoundTrip(req)
	if err == nil && req.Method != http.MethodGet && req.Method != http.MethodHead && resp.StatusCode < http.StatusBadRequest {
		t.w.done.Store(true)
	}
	return resp, err
}

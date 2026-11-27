package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const requestTimeout = 30 * time.Second

// oauthError is an RFC 6749 error answer, or a failure that isn't one
// (Code "http_error", "network").
type oauthError struct {
	Status     int
	Code       string
	RetryAfter time.Duration
	url        string
	err        error
}

func (e *oauthError) Error() string {
	switch e.Code {
	case "network":
		return fmt.Sprintf("couldn't reach %s: %v", e.url, e.err)
	case "http_error":
		return fmt.Sprintf("%s answered HTTP %d", e.url, e.Status)
	}
	return fmt.Sprintf("%s refused: %s", e.url, e.Code)
}

func (e *oauthError) Unwrap() error { return e.err }

// errMissingFields is for an answer that doesn't look like a Chroma
// server's: an HTML page, a proxy, the wrong URL.
func errMissingFields(u string) error {
	return fmt.Errorf("%s's answer is missing fields; is this a Chroma server?", u)
}

func postForm(ctx context.Context, h *http.Client, u string, form url.Values, out any) error {
	return do(ctx, h, http.MethodPost, u, strings.NewReader(form.Encode()), out)
}

func getJSON(ctx context.Context, h *http.Client, u string, out any) error {
	return do(ctx, h, http.MethodGet, u, nil, out)
}

func do(ctx context.Context, h *http.Client, method, u string, body io.Reader, out any) error {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, u, body)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	resp, err := h.Do(req)
	if err != nil {
		if parent := context.Cause(ctx); errors.Is(parent, context.Canceled) {
			return parent
		}
		return &oauthError{Code: "network", url: u, err: err}
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return &oauthError{Code: "network", url: u, err: err}
	}
	if resp.StatusCode >= 300 {
		e := &oauthError{Status: resp.StatusCode, Code: "http_error", url: u, RetryAfter: retryAfter(resp.Header.Get("Retry-After"))}
		var answer struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(b, &answer) == nil && answer.Error != "" {
			e.Code = answer.Error
		}
		return e
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(b, out); err != nil {
		return errMissingFields(u)
	}
	return nil
}

func retryAfter(h string) time.Duration {
	n, err := strconv.Atoi(strings.TrimSpace(h))
	if err != nil || n <= 0 {
		return 0
	}
	return time.Duration(n) * time.Second
}

package testkit

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"

	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/api"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/domain"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/store"
)

// OwnerClient is an HTTP client logged in as the owner (session cookie + CSRF).
type OwnerClient struct {
	app    *App
	Cookie *http.Cookie
	CSRF   string
}

// LoginOwner inserts a live session row and returns a client holding its
// cookie and CSRF token. It does not exercise the OAuth flow.
func (a *App) LoginOwner() *OwnerClient {
	a.T.Helper()
	cookie, csrf := randomToken(), randomToken()
	now := a.Clock.Now()
	_, err := a.Store.DB.Exec(`INSERT INTO sessions (id_hash, csrf_token, created_at, last_seen_at, expires_at)
		VALUES (?,?,?,?,?)`, domain.HashSecret(cookie), csrf, store.Ms(now), store.Ms(now),
		store.Ms(domain.SessionExpiry(now)))
	if err != nil {
		a.T.Fatalf("testkit: login owner: %v", err)
	}
	return &OwnerClient{app: a, Cookie: &http.Cookie{Name: api.SessionCookieName, Value: cookie}, CSRF: csrf}
}

// Response is a fully read HTTP response.
type Response struct {
	Status int
	Header http.Header
	Body   []byte
	t      interface {
		Helper()
		Fatalf(string, ...any)
	}
}

// JSON decodes the body into out and fails the test on malformed JSON.
func (r *Response) JSON(out any) {
	r.t.Helper()
	if err := json.Unmarshal(r.Body, out); err != nil {
		r.t.Fatalf("decode %d response %q: %v", r.Status, r.Body, err)
	}
}

// ErrorMessage returns the {"error": "..."} text, or "".
func (r *Response) ErrorMessage() string {
	var e api.ErrorResponse
	_ = json.Unmarshal(r.Body, &e)
	return e.Error
}

// ReqOpt tweaks one request.
type ReqOpt func(*http.Request)

// NoCSRF omits the CSRF header.
func NoCSRF() ReqOpt { return func(r *http.Request) { r.Header.Del(api.CSRFHeader) } }

// NoCookie omits the session cookie.
func NoCookie() ReqOpt { return func(r *http.Request) { r.Header.Del("Cookie") } }

// WithHeader sets a header.
func WithHeader(k, v string) ReqOpt { return func(r *http.Request) { r.Header.Set(k, v) } }

// Do sends method path with an optional JSON body. Non-GET requests carry the
// CSRF header.
func (o *OwnerClient) Do(method, path string, body any, opts ...ReqOpt) *Response {
	o.app.T.Helper()
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			o.app.T.Fatalf("testkit: marshal body: %v", err)
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, o.app.URL+path, rd)
	if err != nil {
		o.app.T.Fatalf("testkit: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.AddCookie(o.Cookie)
	if method != http.MethodGet && method != http.MethodHead {
		req.Header.Set(api.CSRFHeader, o.CSRF)
	}
	for _, opt := range opts {
		opt(req)
	}
	return o.app.send(req)
}

func (o *OwnerClient) Get(path string, opts ...ReqOpt) *Response {
	o.app.T.Helper()
	return o.Do(http.MethodGet, path, nil, opts...)
}

func (o *OwnerClient) Post(path string, body any, opts ...ReqOpt) *Response {
	o.app.T.Helper()
	return o.Do(http.MethodPost, path, body, opts...)
}

// Get sends an unauthenticated GET.
func (a *App) Get(path string) *Response {
	a.T.Helper()
	req, err := http.NewRequest(http.MethodGet, a.URL+path, nil)
	if err != nil {
		a.T.Fatalf("testkit: %v", err)
	}
	return a.send(req)
}

// send never follows redirects, so OAuth redirects can be asserted.
func (a *App) send(req *http.Request) *Response {
	a.T.Helper()
	c := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := c.Do(req)
	if err != nil {
		a.T.Fatalf("testkit: %s %s: %v", req.Method, req.URL.Path, err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	return &Response{Status: res.StatusCode, Header: res.Header, Body: body, t: a.T}
}

package httpapi_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/api"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/config"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/domain"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/testkit"
)

// fakeOAuth stands in for Discord's OAuth endpoints. Code "good" exchanges
// for a token; the token resolves to userID.
func fakeOAuth(t *testing.T, userID string) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /oauth2/token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if r.PostForm.Get("code") != "good" || r.PostForm.Get("client_secret") != "secret" {
			http.Error(w, `{"error":"invalid_grant"}`, http.StatusBadRequest)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"access_token": "tok", "token_type": "Bearer"})
	})
	mux.HandleFunc("GET /users/@me", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"id": userID, "username": "someone"})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

// oauthApp boots an App whose OAuth calls go to a fake Discord that
// authenticates as userID.
func oauthApp(t *testing.T, userID string, opts ...testkit.Option) *testkit.App {
	t.Helper()
	fake := fakeOAuth(t, userID)
	opts = append([]testkit.Option{testkit.WithConfig(func(c *config.Config) {
		c.DiscordAppID = "app-id"
		c.DiscordClientSecret = "secret"
		c.DiscordAPIBase = fake.URL
	})}, opts...)
	return testkit.New(t, opts...)
}

// request sends a request without following redirects.
func request(t *testing.T, app *testkit.App, method, path string, cookies []*http.Cookie, hdr map[string]string) *testkit.Response {
	t.Helper()
	req, err := http.NewRequest(method, app.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	c := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	return &testkit.Response{Status: res.StatusCode, Header: res.Header, Body: body}
}

// setCookie returns the Set-Cookie named name from a response, or nil.
func setCookie(res *testkit.Response, name string) *http.Cookie {
	r := http.Response{Header: res.Header}
	for _, c := range r.Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}

// oauthLogin runs login then callback with code and returns the callback
// response. stateOverride replaces the state query value when non-empty.
func oauthLogin(t *testing.T, app *testkit.App, code, stateOverride string) *testkit.Response {
	t.Helper()
	login := request(t, app, http.MethodGet, "/api/auth/login", nil, nil)
	if login.Status != http.StatusFound {
		t.Fatalf("login = %d %s, want 302", login.Status, login.Body)
	}
	loc, err := url.Parse(login.Header.Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	state := loc.Query().Get("state")
	stateCookie := setCookie(login, api.OAuthStateCookieName)
	if stateCookie == nil || stateCookie.Value != state {
		t.Fatalf("state cookie %v does not match state %q", stateCookie, state)
	}
	if stateOverride != "" {
		state = stateOverride
	}
	q := url.Values{"code": {code}, "state": {state}}
	return request(t, app, http.MethodGet, "/api/auth/callback?"+q.Encode(),
		[]*http.Cookie{{Name: api.OAuthStateCookieName, Value: stateCookie.Value}}, nil)
}

// auditActions lists the audit actions newest first.
func auditActions(t *testing.T, owner *testkit.OwnerClient) []domain.AuditAction {
	t.Helper()
	res := owner.Get("/api/audit?limit=200")
	if res.Status != http.StatusOK {
		t.Fatalf("audit = %d %s", res.Status, res.Body)
	}
	var out api.AuditListResponse
	res.JSON(&out)
	actions := make([]domain.AuditAction, len(out.Entries))
	for i, e := range out.Entries {
		actions[i] = e.Action
	}
	return actions
}

func hasAction(actions []domain.AuditAction, want domain.AuditAction) bool {
	for _, a := range actions {
		if a == want {
			return true
		}
	}
	return false
}

// decode parses a JSON body; use it for responses from request(), which have
// no testkit reporter attached.
func decode(t *testing.T, res *testkit.Response, out any) {
	t.Helper()
	if err := json.Unmarshal(res.Body, out); err != nil {
		t.Fatalf("decode %d response %q: %v", res.Status, res.Body, err)
	}
}

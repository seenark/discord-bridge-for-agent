package httpapi_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/api"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/config"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/domain"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/testkit"
)

func TestLogin_RedirectsToDiscordAuthorize(t *testing.T) {
	app := oauthApp(t, testkit.DefaultOwnerID)
	res := request(t, app, http.MethodGet, "/api/auth/login", nil, nil)
	if res.Status != http.StatusFound {
		t.Fatalf("status = %d, want 302", res.Status)
	}
	loc, _ := url.Parse(res.Header.Get("Location"))
	q := loc.Query()
	if q.Get("client_id") != "app-id" || q.Get("scope") != "identify" || q.Get("state") == "" {
		t.Errorf("authorize query = %v", q)
	}
	if want := app.Config.PublicURL + "/api/auth/callback"; q.Get("redirect_uri") != want {
		t.Errorf("redirect_uri = %q, want %q", q.Get("redirect_uri"), want)
	}
}

func TestCallback_OwnerGetsSession(t *testing.T) {
	app := oauthApp(t, testkit.DefaultOwnerID)
	res := oauthLogin(t, app, "good", "")
	if res.Status != http.StatusFound || res.Header.Get("Location") != "/" {
		t.Fatalf("callback = %d -> %q, want 302 -> /", res.Status, res.Header.Get("Location"))
	}
	cookie := setCookie(res, api.SessionCookieName)
	if cookie == nil || !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("session cookie = %+v", cookie)
	}

	me := request(t, app, http.MethodGet, "/api/auth/me", []*http.Cookie{cookie}, nil)
	if me.Status != http.StatusOK {
		t.Fatalf("me = %d %s", me.Status, me.Body)
	}
	var body api.MeResponse
	decode(t, me, &body)
	if body.Owner.ID != testkit.DefaultOwnerID || body.CSRFToken == "" {
		t.Errorf("me = %+v", body)
	}
}

func TestCallback_SessionCookieSecureOutsideDev(t *testing.T) {
	app := oauthApp(t, testkit.DefaultOwnerID, testkit.WithConfig(func(c *config.Config) { c.Dev = false }))
	cookie := setCookie(oauthLogin(t, app, "good", ""), api.SessionCookieName)
	if cookie == nil || !cookie.Secure {
		t.Fatalf("session cookie outside dev = %+v, want Secure", cookie)
	}

	dev := oauthApp(t, testkit.DefaultOwnerID)
	cookie = setCookie(oauthLogin(t, dev, "good", ""), api.SessionCookieName)
	if cookie == nil || cookie.Secure {
		t.Fatalf("session cookie in dev = %+v, want not Secure", cookie)
	}
}

func TestCallback_NonOwnerRejectedAndAudited(t *testing.T) {
	app := oauthApp(t, "someone-else")
	res := oauthLogin(t, app, "good", "")
	if res.Status != http.StatusFound || !strings.Contains(res.Header.Get("Location"), "error=not_owner") {
		t.Fatalf("callback = %d -> %q, want redirect with error=not_owner", res.Status, res.Header.Get("Location"))
	}
	if c := setCookie(res, api.SessionCookieName); c != nil && c.Value != "" {
		t.Fatalf("non-owner received a session cookie")
	}
	if !hasAction(auditActions(t, app.LoginOwner()), domain.AuditActionLoginRejected) {
		t.Error("rejected login not audited")
	}
}

func TestCallback_StateMismatchRejected(t *testing.T) {
	app := oauthApp(t, testkit.DefaultOwnerID)
	res := oauthLogin(t, app, "good", "forged-state")
	if res.Status != http.StatusFound || !strings.Contains(res.Header.Get("Location"), "error=invalid_state") {
		t.Fatalf("callback = %d -> %q, want error=invalid_state", res.Status, res.Header.Get("Location"))
	}
	if c := setCookie(res, api.SessionCookieName); c != nil && c.Value != "" {
		t.Fatal("state mismatch produced a session")
	}

	// No state cookie at all is rejected too.
	res = request(t, app, http.MethodGet, "/api/auth/callback?code=good&state=x", nil, nil)
	if !strings.Contains(res.Header.Get("Location"), "error=invalid_state") {
		t.Fatalf("missing state cookie -> %q", res.Header.Get("Location"))
	}
}

func TestCallback_BadCodeRejected(t *testing.T) {
	app := oauthApp(t, testkit.DefaultOwnerID)
	res := oauthLogin(t, app, "bad", "")
	if !strings.Contains(res.Header.Get("Location"), "error=oauth_failed") {
		t.Fatalf("callback -> %q, want error=oauth_failed", res.Header.Get("Location"))
	}
}

func TestDevLogin_OnlyInDevMode(t *testing.T) {
	dev := testkit.New(t)
	res := request(t, dev, http.MethodPost, "/api/auth/dev-login", nil, nil)
	if res.Status != http.StatusOK {
		t.Fatalf("dev-login in dev = %d %s", res.Status, res.Body)
	}
	cookie := setCookie(res, api.SessionCookieName)
	var me api.MeResponse
	decode(t, res, &me)
	if cookie == nil || me.CSRFToken == "" || !me.Dev {
		t.Fatalf("dev-login = cookie %v me %+v", cookie, me)
	}
	if got := request(t, dev, http.MethodGet, "/api/auth/me", []*http.Cookie{cookie}, nil); got.Status != http.StatusOK {
		t.Fatalf("me after dev-login = %d", got.Status)
	}

	prod := testkit.New(t, testkit.WithConfig(func(c *config.Config) { c.Dev = false }))
	if res := request(t, prod, http.MethodPost, "/api/auth/dev-login", nil, nil); res.Status != http.StatusNotFound {
		t.Fatalf("dev-login outside dev = %d, want 404", res.Status)
	}
}

func TestSession_RequiredForEveryOwnerEndpoint(t *testing.T) {
	app := testkit.New(t)
	for _, p := range []string{"/api/auth/me", "/api/status", "/api/jobs", "/api/settings", "/api/mappings",
		"/api/categories", "/api/export", "/api/keys", "/api/audit"} {
		if res := request(t, app, http.MethodGet, p, nil, nil); res.Status != http.StatusUnauthorized {
			t.Errorf("GET %s without session = %d, want 401", p, res.Status)
		}
	}
}

func TestSession_ExpiresAfter30DaysIdle(t *testing.T) {
	app := testkit.New(t)
	owner := app.LoginOwner()
	app.Clock.Advance(29 * 24 * time.Hour)
	if res := owner.Get("/api/auth/me"); res.Status != http.StatusOK {
		t.Fatalf("me at day 29 = %d", res.Status)
	}
	// Idle for 31 days since the last use: gone.
	app.Clock.Advance(31 * 24 * time.Hour)
	if res := owner.Get("/api/auth/me"); res.Status != http.StatusUnauthorized {
		t.Fatalf("me after 31 idle days = %d, want 401", res.Status)
	}
}

func TestSession_SlidesWithUse(t *testing.T) {
	app := testkit.New(t)
	owner := app.LoginOwner()
	// 60 days of use, a request every 20 days: never idle for 30.
	for i := 0; i < 3; i++ {
		app.Clock.Advance(20 * 24 * time.Hour)
		if res := owner.Get("/api/auth/me"); res.Status != http.StatusOK {
			t.Fatalf("me at day %d = %d, want 200", 20*(i+1), res.Status)
		}
	}
}

func TestCSRF_RequiredOnNonGet(t *testing.T) {
	app := testkit.New(t)
	owner := app.LoginOwner()
	body := api.MappingRequest{ChannelID: "100", Repo: "acme/api"}

	if res := owner.Post("/api/mappings", body, testkit.NoCSRF()); res.Status != http.StatusForbidden {
		t.Errorf("missing CSRF = %d, want 403", res.Status)
	}
	if res := owner.Post("/api/mappings", body, testkit.WithHeader(api.CSRFHeader, "wrong")); res.Status != http.StatusForbidden {
		t.Errorf("wrong CSRF = %d, want 403", res.Status)
	}
	if res := owner.Get("/api/mappings", testkit.NoCSRF()); res.Status != http.StatusOK {
		t.Errorf("GET without CSRF = %d, want 200", res.Status)
	}
	if res := owner.Post("/api/mappings", body); res.Status != http.StatusOK {
		t.Errorf("valid CSRF = %d %s, want 200", res.Status, res.Body)
	}
	var list api.MappingListResponse
	owner.Get("/api/mappings").JSON(&list)
	if len(list.Mappings) != 1 {
		t.Errorf("mappings = %d, want exactly the one sent with a valid token", len(list.Mappings))
	}
}

func TestLogout_EndsOnlyThisSession(t *testing.T) {
	app := testkit.New(t)
	a, b := app.LoginOwner(), app.LoginOwner()
	if res := a.Post("/api/auth/logout", nil); res.Status != http.StatusOK {
		t.Fatalf("logout = %d %s", res.Status, res.Body)
	}
	if res := a.Get("/api/auth/me"); res.Status != http.StatusUnauthorized {
		t.Errorf("session after logout = %d, want 401", res.Status)
	}
	if res := b.Get("/api/auth/me"); res.Status != http.StatusOK {
		t.Errorf("other session after logout = %d, want 200", res.Status)
	}
}

func TestLogoutAll_EndsEverySessionAndIsAudited(t *testing.T) {
	app := testkit.New(t)
	a, b := app.LoginOwner(), app.LoginOwner()
	if res := a.Post("/api/auth/logout-all", nil); res.Status != http.StatusOK {
		t.Fatalf("logout-all = %d %s", res.Status, res.Body)
	}
	for name, c := range map[string]*testkit.OwnerClient{"caller": a, "other": b} {
		if res := c.Get("/api/auth/me"); res.Status != http.StatusUnauthorized {
			t.Errorf("%s session after logout-all = %d, want 401", name, res.Status)
		}
	}
	fresh := app.LoginOwner()
	if !hasAction(auditActions(t, fresh), domain.AuditActionLogoutAll) {
		t.Error("logout-all not audited")
	}
}

func TestLogin_IsAudited(t *testing.T) {
	app := oauthApp(t, testkit.DefaultOwnerID)
	cookie := setCookie(oauthLogin(t, app, "good", ""), api.SessionCookieName)
	res := request(t, app, http.MethodGet, "/api/audit", []*http.Cookie{cookie}, nil)
	var out api.AuditListResponse
	decode(t, res, &out)
	found := false
	for _, e := range out.Entries {
		found = found || e.Action == domain.AuditActionLogin
	}
	if !found {
		t.Errorf("login not in audit log: %+v", out.Entries)
	}
}

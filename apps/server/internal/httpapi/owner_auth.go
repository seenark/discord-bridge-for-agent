package httpapi

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/api"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/domain"
)

const (
	sessionKey    = "relay.session"
	sessionCookie = 30 * 24 * 3600 // seconds; refreshed on every request (sliding)
	oauthStateTTL = 10 * 60
	oauthTimeout  = 10 * time.Second
)

var oauthClient = &http.Client{Timeout: oauthTimeout}

// ---- cookies ----------------------------------------------------------

func (s *Server) setCookie(c *gin.Context, name, value, path string, maxAge int) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name: name, Value: value, Path: path, MaxAge: maxAge,
		HttpOnly: true, Secure: s.Svc.Config().CookieSecure(), SameSite: http.SameSiteLaxMode,
	})
}

func (s *Server) setSessionCookie(c *gin.Context, value string) {
	s.setCookie(c, api.SessionCookieName, value, "/", sessionCookie)
}

// ---- middleware -------------------------------------------------------

// requireSession resolves the relay_session cookie. LookupSession slides the
// expiry, so the browser cookie is re-issued to slide with it.
func (s *Server) requireSession(c *gin.Context) {
	value, err := c.Cookie(api.SessionCookieName)
	if err != nil {
		s.respondError(c, errUnauthorized)
		return
	}
	sess, err := s.Svc.LookupSession(c.Request.Context(), value)
	if err != nil {
		s.respondError(c, err)
		return
	}
	s.setSessionCookie(c, value)
	c.Set(sessionKey, sess)
	c.Next()
}

// requireCSRF rejects non-GET requests without the session's CSRF token.
func (s *Server) requireCSRF(c *gin.Context) {
	switch c.Request.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		c.Next()
		return
	}
	sess := c.MustGet(sessionKey).(domain.Session)
	got := c.GetHeader(api.CSRFHeader)
	if got == "" || subtle.ConstantTimeCompare([]byte(got), []byte(sess.CSRFToken)) != 1 {
		c.AbortWithStatusJSON(http.StatusForbidden, api.ErrorResponse{Error: "missing or invalid CSRF token"})
		return
	}
	c.Next()
}

// ---- OAuth ------------------------------------------------------------

func (s *Server) redirectURI() string {
	return s.Svc.Config().PublicURL + "/api/auth/callback"
}

func loginError(code string) string { return "/login?error=" + url.QueryEscape(code) }

// authorizeURL is Discord's consent page. Tests point DiscordAPIBase at a
// fake origin, which then serves its own /oauth2/authorize.
func (s *Server) authorizeURL() string {
	base := s.Svc.Config().DiscordAPIBase
	if strings.HasPrefix(base, "https://discord.com/") {
		return "https://discord.com/oauth2/authorize"
	}
	return base + "/oauth2/authorize"
}

func (s *Server) authLogin(c *gin.Context) {
	cfg := s.Svc.Config()
	if cfg.DiscordAppID == "" || cfg.DiscordClientSecret == "" {
		c.Redirect(http.StatusFound, loginError("oauth_not_configured"))
		return
	}
	var raw [24]byte
	if _, err := rand.Read(raw[:]); err != nil {
		s.respondError(c, err)
		return
	}
	state := base64.RawURLEncoding.EncodeToString(raw[:])
	s.setCookie(c, api.OAuthStateCookieName, state, "/api/auth", oauthStateTTL)
	q := url.Values{
		"client_id":     {cfg.DiscordAppID},
		"response_type": {"code"},
		"scope":         {"identify"},
		"redirect_uri":  {s.redirectURI()},
		"state":         {state},
		"prompt":        {"none"},
	}
	c.Redirect(http.StatusFound, s.authorizeURL()+"?"+q.Encode())
}

func (s *Server) authCallback(c *gin.Context) {
	ctx := c.Request.Context()
	want, cookieErr := c.Cookie(api.OAuthStateCookieName)
	// The state cookie is single use whatever happens next.
	s.setCookie(c, api.OAuthStateCookieName, "", "/api/auth", -1)
	got := c.Query("state")
	if cookieErr != nil || want == "" || subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 {
		c.Redirect(http.StatusFound, loginError("invalid_state"))
		return
	}
	code := c.Query("code")
	if code == "" {
		c.Redirect(http.StatusFound, loginError("oauth_failed"))
		return
	}
	user, err := s.exchangeCode(c, code)
	if err != nil {
		s.Log.Warn("discord oauth failed", "err", err)
		c.Redirect(http.StatusFound, loginError("oauth_failed"))
		return
	}
	if user.ID != s.Svc.Config().OwnerDiscordID {
		_ = s.Svc.Audit(ctx, domain.DiscordActor, domain.AuditActionLoginRejected, "user:"+user.ID, "not the owner")
		c.Redirect(http.StatusFound, loginError("not_owner"))
		return
	}
	cookie, _, err := s.Svc.CreateSession(ctx)
	if err != nil {
		s.respondError(c, err)
		return
	}
	s.setSessionCookie(c, cookie)
	c.Redirect(http.StatusFound, "/")
}

// exchangeCode trades the authorization code for a token and reads the
// user's identity. Both calls go to Config.DiscordAPIBase.
func (s *Server) exchangeCode(c *gin.Context, code string) (domain.User, error) {
	cfg := s.Svc.Config()
	ctx := c.Request.Context()
	form := url.Values{
		"client_id":     {cfg.DiscordAppID},
		"client_secret": {cfg.DiscordClientSecret},
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {s.redirectURI()},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.DiscordAPIBase+"/oauth2/token", strings.NewReader(form.Encode()))
	if err != nil {
		return domain.User{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var tok struct {
		AccessToken string `json:"access_token"`
	}
	if err := doJSON(req, &tok); err != nil {
		return domain.User{}, fmt.Errorf("token exchange: %w", err)
	}
	if tok.AccessToken == "" {
		return domain.User{}, fmt.Errorf("token exchange: no access token")
	}
	req, err = http.NewRequestWithContext(ctx, http.MethodGet, cfg.DiscordAPIBase+"/users/@me", nil)
	if err != nil {
		return domain.User{}, err
	}
	req.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	var me struct {
		ID         string `json:"id"`
		Username   string `json:"username"`
		GlobalName string `json:"global_name"`
	}
	if err := doJSON(req, &me); err != nil {
		return domain.User{}, fmt.Errorf("fetch user: %w", err)
	}
	if me.ID == "" {
		return domain.User{}, fmt.Errorf("fetch user: no id")
	}
	name := me.GlobalName
	if name == "" {
		name = me.Username
	}
	return domain.User{ID: me.ID, Name: name}, nil
}

func doJSON(req *http.Request, out any) error {
	res, err := oauthClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("status %d", res.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(out)
}

// ---- session endpoints ------------------------------------------------

func (s *Server) me(sess domain.Session) api.MeResponse {
	cfg := s.Svc.Config()
	return api.MeResponse{
		Owner:          domain.User{ID: cfg.OwnerDiscordID, Name: "Owner"},
		CSRFToken:      sess.CSRFToken,
		Dev:            cfg.Dev,
		DiscordEnabled: cfg.DiscordEnabled(),
	}
}

func (s *Server) authDevLogin(c *gin.Context) {
	cookie, sess, err := s.Svc.CreateSession(c.Request.Context())
	if err != nil {
		s.respondError(c, err)
		return
	}
	s.setSessionCookie(c, cookie)
	c.JSON(http.StatusOK, s.me(sess))
}

func (s *Server) authMe(c *gin.Context) {
	c.JSON(http.StatusOK, s.me(c.MustGet(sessionKey).(domain.Session)))
}

func (s *Server) authLogout(c *gin.Context) {
	if value, err := c.Cookie(api.SessionCookieName); err == nil {
		if err := s.Svc.DeleteSession(c.Request.Context(), value); err != nil {
			s.respondError(c, err)
			return
		}
	}
	s.setCookie(c, api.SessionCookieName, "", "/", -1)
	c.JSON(http.StatusOK, api.OKResponse{OK: true})
}

func (s *Server) authLogoutAll(c *gin.Context) {
	if err := s.Svc.DeleteAllSessions(c.Request.Context()); err != nil {
		s.respondError(c, err)
		return
	}
	s.setCookie(c, api.SessionCookieName, "", "/", -1)
	c.JSON(http.StatusOK, api.OKResponse{OK: true})
}

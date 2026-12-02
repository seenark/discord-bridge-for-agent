// Package testkit provides the two test seams from docs/specs/relay.md
// ("Testing Decisions"): the real Gin router over a temp-file SQLite, a fake
// Discord port and a fake clock (seam 1, HTTP), and an entry point that feeds
// gateway events to the Discord side (seam 2). Tests assert on HTTP
// responses, MCP results and calls recorded by FakeDiscord, never on tables.
//
// Fixture helpers (SeedJob, SeedAttachment, MapChannel, CreateKey, LoginOwner)
// write rows directly so each feature's tests do not depend on another
// feature's implementation. Feature agents add helpers in new files named
// testkit/<area>.go.
package testkit

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/clock"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/config"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/core"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/discordside"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/httpapi"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/store"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/webui"
)

// StartTime is the fake clock's initial time.
var StartTime = time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)

// App is a running Relay over fakes.
type App struct {
	T       testing.TB
	URL     string // base URL of the httptest server
	Config  config.Config
	Store   *store.Store // fixtures only; assertions go through HTTP/MCP
	Svc     *core.Service
	Clock   *clock.Fake
	Discord *FakeDiscord
	Side    *discordside.Side
}

// Option customizes the App before it starts.
type Option func(*config.Config)

// WithConfig edits the boot config (the default is dev mode with a fixed owner).
func WithConfig(f func(*config.Config)) Option { return func(c *config.Config) { f(c) } }

// DefaultOwnerID is the owner Discord id in test apps.
const DefaultOwnerID = "owner-1"

var ginOnce sync.Once

// New boots an App and registers cleanup.
func New(t testing.TB, opts ...Option) *App {
	t.Helper()
	ginOnce.Do(func() { gin.SetMode(gin.TestMode) })

	// The server must be listening before Config.PublicURL is known, so the
	// handler is bound after the app is built.
	var handler http.Handler = http.NotFoundHandler()
	var mu sync.RWMutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.RLock()
		h := handler
		mu.RUnlock()
		h.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)

	cfg := config.Config{
		Dev:            true,
		OwnerDiscordID: DefaultOwnerID,
		PublicURL:      srv.URL,
		DataDir:        t.TempDir(),
		DiscordAPIBase: srv.URL + "/fake-discord",
	}
	for _, o := range opts {
		o(&cfg)
	}

	ctx := context.Background()
	st, err := store.Open(ctx, cfg.DataDir)
	if err != nil {
		t.Fatalf("testkit: open store: %v", err)
	}
	t.Cleanup(func() { st.Close() })

	clk := clock.NewFake(StartTime)
	fd := newFakeDiscord()
	log := slog.New(slog.NewTextHandler(testWriter{t}, &slog.HandlerOptions{Level: slog.LevelDebug}))

	svc := core.New(core.Deps{Store: st, Discord: fd, Clock: clk, Config: cfg, Log: log})
	if err := svc.SeedCategories(ctx); err != nil {
		t.Fatalf("testkit: seed categories: %v", err)
	}
	side := discordside.New(discordside.Deps{Svc: svc, Discord: fd, Clock: clk, Config: cfg, Log: log})

	router := httpapi.NewRouter(httpapi.Deps{Svc: svc, Log: log, Web: webui.FS()})
	mu.Lock()
	handler = router
	mu.Unlock()

	return &App{T: t, URL: srv.URL, Config: cfg, Store: st, Svc: svc, Clock: clk, Discord: fd, Side: side}
}

// Emit feeds a gateway event to the Discord side (seam 2) and fails the test
// on error.
func (a *App) Emit(ev discordside.Event) {
	a.T.Helper()
	if err := a.Side.HandleEvent(context.Background(), ev); err != nil {
		a.T.Fatalf("testkit: HandleEvent(%T): %v", ev, err)
	}
}

type testWriter struct{ t testing.TB }

func (w testWriter) Write(p []byte) (int, error) {
	w.t.Helper()
	w.t.Log(string(p))
	return len(p), nil
}

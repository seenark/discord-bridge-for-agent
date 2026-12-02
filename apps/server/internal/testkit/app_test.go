package testkit_test

import (
	"strings"
	"testing"

	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/testkit"
)

func TestSmoke_HealthzAndSPAFallback(t *testing.T) {
	app := testkit.New(t)

	if res := app.Get("/healthz"); res.Status != 200 || !strings.Contains(string(res.Body), `"ok":true`) {
		t.Fatalf("healthz = %d %s", res.Status, res.Body)
	}

	res := app.Get("/jobs/123") // client-side route
	if res.Status != 200 || !strings.Contains(string(res.Body), "<html") {
		t.Fatalf("SPA fallback = %d %s", res.Status, res.Body)
	}
	if got := res.Header.Get("Cache-Control"); got != "no-cache" {
		t.Errorf("index.html Cache-Control = %q, want no-cache", got)
	}

	if res := app.Get("/api/does-not-exist"); res.Status != 404 || res.ErrorMessage() == "" {
		t.Errorf("unknown /api path = %d %s, want JSON 404", res.Status, res.Body)
	}
	if res := app.Get("/assets/missing.js"); res.Status != 404 {
		t.Errorf("missing asset = %d, want 404", res.Status)
	}
}

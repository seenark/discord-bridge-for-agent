package httpapi_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/api"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/core"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/domain"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/testkit"
)

var bothScopes = []domain.Scope{domain.ScopeJobsRead, domain.ScopeJobsWork}

func createKey(t *testing.T, o *testkit.OwnerClient, req api.CreateKeyRequest) api.CreateKeyResponse {
	t.Helper()
	res := o.Post("/api/keys", req)
	if res.Status != http.StatusOK {
		t.Fatalf("create key = %d %s", res.Status, res.Body)
	}
	var out api.CreateKeyResponse
	res.JSON(&out)
	return out
}

func listKeys(t *testing.T, o *testkit.OwnerClient) []api.KeyView {
	t.Helper()
	res := o.Get("/api/keys")
	if res.Status != http.StatusOK {
		t.Fatalf("list keys = %d %s", res.Status, res.Body)
	}
	var out api.KeyListResponse
	res.JSON(&out)
	return out.Keys
}

func TestKeys_PlaintextShownOnceThenNeverAgain(t *testing.T) {
	app := testkit.New(t)
	o := app.LoginOwner()
	created := createKey(t, o, api.CreateKeyRequest{Name: "orca", Scopes: bothScopes})

	if !strings.HasPrefix(created.Key, "rly_") || len(created.Key) != 4+43 {
		t.Fatalf("key = %q, want rly_ + 43 base64url characters", created.Key)
	}
	if created.Info.Prefix != created.Key[:8] || created.Info.Name != "orca" {
		t.Errorf("info = %+v", created.Info)
	}
	if want := app.Clock.Now().AddDate(0, 0, 90); !created.Info.ExpiresAt.Equal(want) {
		t.Errorf("default expiry = %v, want %v", created.Info.ExpiresAt, want)
	}

	list := o.Get("/api/keys")
	if strings.Contains(string(list.Body), created.Key) {
		t.Fatal("listing the keys leaked the plaintext")
	}
	keys := listKeys(t, o)
	if len(keys) != 1 || keys[0].ID != created.Info.ID || keys[0].Prefix != created.Key[:8] {
		t.Fatalf("keys = %+v", keys)
	}

	key, err := app.Svc.AuthenticateAPIKey(context.Background(), created.Key, "1.1.1.1")
	if err != nil {
		t.Fatalf("authenticate created key: %v", err)
	}
	if !key.HasScope(domain.ScopeJobsRead) || !key.HasScope(domain.ScopeJobsWork) || key.Name != "orca" {
		t.Errorf("authenticated key = %+v", key)
	}
	if !hasAction(auditActions(t, o), domain.AuditActionKeyCreate) {
		t.Error("key creation not audited")
	}
}

func TestKeys_CreateValidation(t *testing.T) {
	app := testkit.New(t)
	o := app.LoginOwner()
	for name, req := range map[string]api.CreateKeyRequest{
		"no name":       {Scopes: bothScopes},
		"no scopes":     {Name: "x"},
		"unknown scope": {Name: "x", Scopes: []domain.Scope{"jobs:admin"}},
		"negative days": {Name: "x", Scopes: bothScopes, ExpiresInDays: -1},
		"absurd days":   {Name: "x", Scopes: bothScopes, ExpiresInDays: 100000},
	} {
		if res := o.Post("/api/keys", req); res.Status != http.StatusBadRequest {
			t.Errorf("%s: create = %d %s, want 400", name, res.Status, res.Body)
		}
	}
	if n := len(listKeys(t, o)); n != 0 {
		t.Errorf("rejected requests created %d keys", n)
	}
}

func TestKeys_ReadOnlyScopeIsReported(t *testing.T) {
	app := testkit.New(t)
	o := app.LoginOwner()
	created := createKey(t, o, api.CreateKeyRequest{Name: "viewer", Scopes: []domain.Scope{domain.ScopeJobsRead}})
	key, err := app.Svc.AuthenticateAPIKey(context.Background(), created.Key, "1.1.1.1")
	if err != nil {
		t.Fatal(err)
	}
	if !key.HasScope(domain.ScopeJobsRead) || key.HasScope(domain.ScopeJobsWork) {
		t.Errorf("scopes = %v, want only jobs:read", key.Scopes)
	}
}

func TestKeys_CustomExpiry(t *testing.T) {
	app := testkit.New(t)
	o := app.LoginOwner()
	created := createKey(t, o, api.CreateKeyRequest{Name: "short", Scopes: bothScopes, ExpiresInDays: 7})
	ctx := context.Background()

	app.Clock.Advance(6 * 24 * time.Hour)
	if _, err := app.Svc.AuthenticateAPIKey(ctx, created.Key, "1.1.1.1"); err != nil {
		t.Fatalf("day 6: %v", err)
	}
	app.Clock.Advance(2 * 24 * time.Hour)
	if _, err := app.Svc.AuthenticateAPIKey(ctx, created.Key, "1.1.1.1"); !errors.Is(err, core.ErrUnauthorized) {
		t.Fatalf("day 8 = %v, want ErrUnauthorized", err)
	}
}

func TestKeys_DefaultExpiryIs90Days(t *testing.T) {
	app := testkit.New(t)
	key := createKey(t, app.LoginOwner(), api.CreateKeyRequest{Name: "orca", Scopes: bothScopes}).Key
	ctx := context.Background()
	app.Clock.Advance(89 * 24 * time.Hour)
	if _, err := app.Svc.AuthenticateAPIKey(ctx, key, "1.1.1.1"); err != nil {
		t.Fatalf("day 89: %v", err)
	}
	app.Clock.Advance(2 * 24 * time.Hour)
	if _, err := app.Svc.AuthenticateAPIKey(ctx, key, "1.1.1.1"); !errors.Is(err, core.ErrUnauthorized) {
		t.Fatalf("day 91 = %v, want ErrUnauthorized", err)
	}
}

func TestKeys_RevokedKeyIsRejected(t *testing.T) {
	app := testkit.New(t)
	o := app.LoginOwner()
	created := createKey(t, o, api.CreateKeyRequest{Name: "orca", Scopes: bothScopes})
	ctx := context.Background()
	if _, err := app.Svc.AuthenticateAPIKey(ctx, created.Key, "1.1.1.1"); err != nil {
		t.Fatal(err)
	}

	path := "/api/keys/" + itoa(created.Info.ID) + "/revoke"
	if res := o.Post(path, nil); res.Status != http.StatusOK {
		t.Fatalf("revoke = %d %s", res.Status, res.Body)
	}
	if _, err := app.Svc.AuthenticateAPIKey(ctx, created.Key, "1.1.1.1"); !errors.Is(err, core.ErrUnauthorized) {
		t.Fatalf("revoked key = %v, want ErrUnauthorized", err)
	}
	if keys := listKeys(t, o); len(keys) != 1 || keys[0].RevokedAt == nil {
		t.Errorf("revoked key not marked in list: %+v", keys)
	}
	if res := o.Post(path, nil); res.Status != http.StatusOK {
		t.Errorf("revoking twice = %d, want 200", res.Status)
	}
	if res := o.Post("/api/keys/9999/revoke", nil); res.Status != http.StatusNotFound {
		t.Errorf("revoking unknown = %d, want 404", res.Status)
	}
	if !hasAction(auditActions(t, o), domain.AuditActionKeyRevoke) {
		t.Error("key revocation not audited")
	}
}

func TestKeys_WrongKeyIsUnauthorized(t *testing.T) {
	app := testkit.New(t)
	createKey(t, app.LoginOwner(), api.CreateKeyRequest{Name: "orca", Scopes: bothScopes})
	for _, bad := range []string{"", "rly_nope", "Bearer x", "rly_" + strings.Repeat("A", 43)} {
		if _, err := app.Svc.AuthenticateAPIKey(context.Background(), bad, "9.9.9.9"); !errors.Is(err, core.ErrUnauthorized) {
			t.Errorf("key %q = %v, want ErrUnauthorized", bad, err)
		}
	}
}

func TestKeys_ElevenFailuresInAMinuteAreRateLimited(t *testing.T) {
	app := testkit.New(t)
	good := createKey(t, app.LoginOwner(), api.CreateKeyRequest{Name: "orca", Scopes: bothScopes}).Key
	ctx := context.Background()

	for i := 1; i <= 10; i++ {
		if _, err := app.Svc.AuthenticateAPIKey(ctx, "rly_wrong", "5.5.5.5"); !errors.Is(err, core.ErrUnauthorized) {
			t.Fatalf("failure %d = %v, want ErrUnauthorized", i, err)
		}
	}
	if _, err := app.Svc.AuthenticateAPIKey(ctx, "rly_wrong", "5.5.5.5"); !errors.Is(err, core.ErrRateLimited) {
		t.Fatalf("11th attempt = %v, want ErrRateLimited", err)
	}
	// Even the right key is refused from the blocked address...
	if _, err := app.Svc.AuthenticateAPIKey(ctx, good, "5.5.5.5"); !errors.Is(err, core.ErrRateLimited) {
		t.Fatalf("valid key while blocked = %v, want ErrRateLimited", err)
	}
	// ...but other addresses are unaffected.
	if _, err := app.Svc.AuthenticateAPIKey(ctx, good, "6.6.6.6"); err != nil {
		t.Fatalf("other address: %v", err)
	}
	// The block ends with the minute.
	app.Clock.Advance(61 * time.Second)
	if _, err := app.Svc.AuthenticateAPIKey(ctx, good, "5.5.5.5"); err != nil {
		t.Fatalf("after the minute: %v", err)
	}
}

func TestKeys_FailuresOutsideTheWindowDoNotAccumulate(t *testing.T) {
	app := testkit.New(t)
	ctx := context.Background()
	for i := 0; i < 20; i++ {
		_, err := app.Svc.AuthenticateAPIKey(ctx, "rly_wrong", "5.5.5.5")
		if errors.Is(err, core.ErrRateLimited) {
			t.Fatalf("attempt %d rate limited although only 1 failure per 10 minutes", i+1)
		}
		app.Clock.Advance(10 * time.Minute)
	}
}

func TestKeys_NewIPNotifiesOwnerOnce(t *testing.T) {
	app := testkit.New(t)
	o := app.LoginOwner()
	created := createKey(t, o, api.CreateKeyRequest{Name: "orca", Scopes: bothScopes})
	ctx := context.Background()
	use := func(ip string) {
		t.Helper()
		if _, err := app.Svc.AuthenticateAPIKey(ctx, created.Key, ip); err != nil {
			t.Fatalf("use from %s: %v", ip, err)
		}
	}

	use("1.1.1.1")
	if dms := app.Discord.DMs(); len(dms) != 0 {
		t.Fatalf("first ever use sent DMs %v, want none", dms)
	}
	use("1.1.1.1")
	if dms := app.Discord.DMs(); len(dms) != 0 {
		t.Fatalf("repeat use from known IP sent DMs %v", dms)
	}
	use("2.2.2.2")
	dms := app.Discord.DMs()
	if len(dms) != 1 || !strings.Contains(dms[0], "2.2.2.2") || !strings.Contains(dms[0], "orca") {
		t.Fatalf("DMs after new IP = %v, want one naming the IP and key", dms)
	}
	use("2.2.2.2")
	use("1.1.1.1")
	if n := len(app.Discord.DMs()); n != 1 {
		t.Fatalf("DMs after repeats = %d, want still 1", n)
	}

	keys := listKeys(t, o)
	if len(keys) != 1 || keys[0].LastUsedIP != "1.1.1.1" || keys[0].LastUsedAt == nil ||
		len(keys[0].KnownIPs) != 2 {
		t.Errorf("key view = %+v, want last used 1.1.1.1 and two known IPs", keys[0])
	}
	if !hasAction(auditActions(t, o), domain.AuditActionKeyNewIP) {
		t.Error("new-IP use not audited")
	}
}

func TestKeys_DMFailureDoesNotFailAuthentication(t *testing.T) {
	app := testkit.New(t)
	created := createKey(t, app.LoginOwner(), api.CreateKeyRequest{Name: "orca", Scopes: bothScopes})
	ctx := context.Background()
	if _, err := app.Svc.AuthenticateAPIKey(ctx, created.Key, "1.1.1.1"); err != nil {
		t.Fatal(err)
	}
	app.Discord.FailDMs(errors.New("discord down"))
	if _, err := app.Svc.AuthenticateAPIKey(ctx, created.Key, "2.2.2.2"); err != nil {
		t.Fatalf("authenticate with DM failing: %v", err)
	}
}

func TestKeys_LastUsedAdvancesWithClock(t *testing.T) {
	app := testkit.New(t)
	o := app.LoginOwner()
	created := createKey(t, o, api.CreateKeyRequest{Name: "orca", Scopes: bothScopes})
	app.Clock.Advance(3 * time.Hour)
	want := app.Clock.Now()
	if _, err := app.Svc.AuthenticateAPIKey(context.Background(), created.Key, "1.1.1.1"); err != nil {
		t.Fatal(err)
	}
	keys := listKeys(t, o)
	if keys[0].LastUsedAt == nil || !keys[0].LastUsedAt.Equal(want) {
		t.Errorf("last_used_at = %v, want %v", keys[0].LastUsedAt, want)
	}
}

package httpapi_test

import (
	"context"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/api"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/domain"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/testkit"
)

func getSettings(t *testing.T, o *testkit.OwnerClient) domain.Settings {
	t.Helper()
	var s domain.Settings
	res := o.Get("/api/settings")
	if res.Status != http.StatusOK {
		t.Fatalf("GET settings = %d %s", res.Status, res.Body)
	}
	res.JSON(&s)
	return s
}

func TestSettings_UpdateAppliesImmediatelyAndIsAudited(t *testing.T) {
	app := testkit.New(t)
	o := app.LoginOwner()

	if got := getSettings(t, o); got != domain.DefaultSettings() {
		t.Fatalf("initial settings = %+v, want defaults", got)
	}
	next := domain.DefaultSettings()
	next.DebounceSeconds = 15
	next.LeaseSeconds = 3600
	next.Paused = true
	res := o.Do(http.MethodPut, "/api/settings", next)
	if res.Status != http.StatusOK {
		t.Fatalf("PUT settings = %d %s", res.Status, res.Body)
	}
	if got := getSettings(t, o); got != next {
		t.Errorf("settings after PUT = %+v, want %+v", got, next)
	}
	if !hasAction(auditActions(t, o), domain.AuditActionSettingsUpdate) {
		t.Error("settings change not audited")
	}
}

func TestSettings_RejectsBadValuesWithoutChangingAnything(t *testing.T) {
	app := testkit.New(t)
	o := app.LoginOwner()
	cases := map[string]func(*domain.Settings){
		"zero debounce":      func(s *domain.Settings) { s.DebounceSeconds = 0 },
		"negative typing":    func(s *domain.Settings) { s.TypingExtensionSeconds = -5 },
		"cap below debounce": func(s *domain.Settings) { s.DebounceSeconds = 120; s.DebounceHardCapSeconds = 60 },
		"tiny lease":         func(s *domain.Settings) { s.LeaseSeconds = 5 },
		"timeline too big":   func(s *domain.Settings) { s.TimelineSize = 5000 },
		"zero retention":     func(s *domain.Settings) { s.RetentionDays = 0 },
		"absurd lease":       func(s *domain.Settings) { s.LeaseSeconds = 100 * 24 * 3600 },
		"absurd retention":   func(s *domain.Settings) { s.RetentionDays = 100000 },
		"absurd hard cap":    func(s *domain.Settings) { s.DebounceHardCapSeconds = 100 * 24 * 3600 },
		"negative follow-up": func(s *domain.Settings) { s.FollowUpWindowSeconds = -1 },
	}
	for name, mutate := range cases {
		s := domain.DefaultSettings()
		mutate(&s)
		res := o.Do(http.MethodPut, "/api/settings", s)
		if res.Status != http.StatusBadRequest || res.ErrorMessage() == "" {
			t.Errorf("%s: PUT = %d %s, want 400 with message", name, res.Status, res.Body)
		}
	}
	if got := getSettings(t, o); got != domain.DefaultSettings() {
		t.Errorf("settings changed by rejected updates: %+v", got)
	}
	if res := o.Do(http.MethodPut, "/api/settings", map[string]any{"debounce_seconds": 5, "bogus": 1}); res.Status != http.StatusBadRequest {
		t.Errorf("unknown field = %d, want 400", res.Status)
	}
}

func TestMappings_CRUDAndRepoValidation(t *testing.T) {
	app := testkit.New(t)
	o := app.LoginOwner()

	for _, repo := range []string{"", "acme", "acme/", "/api", "acme/api/extra", "acme api/x", "https://github.com/acme/api"} {
		res := o.Post("/api/mappings", api.MappingRequest{ChannelID: "1", Repo: repo})
		if res.Status != http.StatusBadRequest {
			t.Errorf("repo %q: POST = %d, want 400", repo, res.Status)
		}
	}
	if res := o.Post("/api/mappings", api.MappingRequest{Repo: "acme/api"}); res.Status != http.StatusBadRequest {
		t.Errorf("missing channel id = %d, want 400", res.Status)
	}

	var created domain.ChannelMapping
	res := o.Post("/api/mappings", api.MappingRequest{GuildID: "g1", ChannelID: "100", ChannelName: "#backend", Repo: "acme/api"})
	if res.Status != http.StatusOK {
		t.Fatalf("create = %d %s", res.Status, res.Body)
	}
	res.JSON(&created)
	if created.ID == 0 || created.ChannelID != "100" || created.Repo != "acme/api" || created.ChannelName != "#backend" {
		t.Fatalf("created = %+v", created)
	}

	if res := o.Post("/api/mappings", api.MappingRequest{ChannelID: "100", Repo: "acme/web"}); res.Status != http.StatusConflict {
		t.Errorf("duplicate channel = %d, want 409", res.Status)
	}

	path := "/api/mappings/" + itoa(created.ID)
	res = o.Do(http.MethodPut, path, api.MappingRequest{GuildID: "g1", ChannelID: "100", ChannelName: "#api", Repo: "acme/api-v2"})
	if res.Status != http.StatusOK {
		t.Fatalf("update = %d %s", res.Status, res.Body)
	}
	if res := o.Do(http.MethodPut, path, api.MappingRequest{ChannelID: "100", Repo: "nope"}); res.Status != http.StatusBadRequest {
		t.Errorf("update with bad repo = %d, want 400", res.Status)
	}
	if res := o.Do(http.MethodPut, "/api/mappings/9999", api.MappingRequest{ChannelID: "5", Repo: "a/b"}); res.Status != http.StatusNotFound {
		t.Errorf("update missing = %d, want 404", res.Status)
	}

	var list api.MappingListResponse
	o.Get("/api/mappings").JSON(&list)
	if len(list.Mappings) != 1 || list.Mappings[0].Repo != "acme/api-v2" || list.Mappings[0].ChannelName != "#api" {
		t.Fatalf("list = %+v", list.Mappings)
	}

	if res := o.Do(http.MethodDelete, path, nil); res.Status != http.StatusOK {
		t.Fatalf("delete = %d %s", res.Status, res.Body)
	}
	if res := o.Do(http.MethodDelete, path, nil); res.Status != http.StatusNotFound {
		t.Errorf("second delete = %d, want 404", res.Status)
	}
	if !hasAction(auditActions(t, o), domain.AuditActionMappingChange) {
		t.Error("mapping change not audited")
	}
}

func TestMappings_AreVisibleToIntake(t *testing.T) {
	app := testkit.New(t)
	o := app.LoginOwner()
	o.Post("/api/mappings", api.MappingRequest{ChannelID: "777", Repo: "acme/api"})
	m, err := app.Svc.MappingForChannel(context.Background(), "777")
	if err != nil || m == nil || m.Repo != "acme/api" {
		t.Fatalf("MappingForChannel = %+v, %v", m, err)
	}
}

func listCategories(t *testing.T, o *testkit.OwnerClient) []domain.Category {
	t.Helper()
	var out api.CategoryListResponse
	res := o.Get("/api/categories")
	if res.Status != http.StatusOK {
		t.Fatalf("categories = %d %s", res.Status, res.Body)
	}
	res.JSON(&out)
	return out.Categories
}

func categoryNames(cs []domain.Category) []string {
	names := make([]string, len(cs))
	for i, c := range cs {
		names[i] = c.Name
	}
	return names
}

func TestCategories_SeededThenEditableAndSeedsStayDeleted(t *testing.T) {
	app := testkit.New(t)
	o := app.LoginOwner()

	if got := categoryNames(listCategories(t, o)); !reflect.DeepEqual(got, []string{"bug_fix", "project_question", "other"}) {
		t.Fatalf("seeded categories = %v", got)
	}

	res := o.Post("/api/categories", api.CategoryRequest{Name: "feature_request", Description: "A feature ask", Playbook: "Draft a plan."})
	if res.Status != http.StatusOK {
		t.Fatalf("create = %d %s", res.Status, res.Body)
	}
	if res := o.Post("/api/categories", api.CategoryRequest{Name: "feature_request", Description: "d", Playbook: "p"}); res.Status != http.StatusConflict {
		t.Errorf("duplicate = %d, want 409", res.Status)
	}
	for _, bad := range []api.CategoryRequest{
		{Name: "Bad Name", Description: "d", Playbook: "p"},
		{Name: "9lives", Description: "d", Playbook: "p"},
		{Name: "", Description: "d", Playbook: "p"},
		{Name: "ok_name", Description: "", Playbook: "p"},
		{Name: "ok_name", Description: "d", Playbook: ""},
	} {
		if res := o.Post("/api/categories", bad); res.Status != http.StatusBadRequest {
			t.Errorf("category %+v = %d, want 400", bad, res.Status)
		}
	}

	// Edit the playbook and rename.
	res = o.Do(http.MethodPut, "/api/categories/feature_request",
		api.CategoryRequest{Name: "feature", Description: "A feature ask", Playbook: "New playbook."})
	if res.Status != http.StatusOK {
		t.Fatalf("update = %d %s", res.Status, res.Body)
	}
	var found domain.Category
	for _, c := range listCategories(t, o) {
		if c.Name == "feature" {
			found = c
		}
		if c.Name == "feature_request" {
			t.Error("old name still listed after rename")
		}
	}
	if found.Playbook != "New playbook." {
		t.Errorf("renamed category = %+v", found)
	}
	if res := o.Do(http.MethodPut, "/api/categories/ghost", api.CategoryRequest{Name: "ghost", Description: "d", Playbook: "p"}); res.Status != http.StatusNotFound {
		t.Errorf("update missing = %d, want 404", res.Status)
	}

	// A deleted seed is not re-added by seeding again (as happens at boot).
	if res := o.Do(http.MethodDelete, "/api/categories/bug_fix", nil); res.Status != http.StatusOK {
		t.Fatalf("delete bug_fix = %d %s", res.Status, res.Body)
	}
	if err := app.Svc.SeedCategories(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, n := range categoryNames(listCategories(t, o)) {
		if n == "bug_fix" {
			t.Fatal("deleted seed category came back")
		}
	}
	if !hasAction(auditActions(t, o), domain.AuditActionCategoryChange) {
		t.Error("category change not audited")
	}
}

func TestCategories_LastOneCannotBeDeleted(t *testing.T) {
	app := testkit.New(t)
	o := app.LoginOwner()
	o.Do(http.MethodDelete, "/api/categories/bug_fix", nil)
	o.Do(http.MethodDelete, "/api/categories/project_question", nil)
	if res := o.Do(http.MethodDelete, "/api/categories/other", nil); res.Status != http.StatusConflict {
		t.Fatalf("delete last = %d, want 409", res.Status)
	}
	if got := categoryNames(listCategories(t, o)); !reflect.DeepEqual(got, []string{"other"}) {
		t.Fatalf("categories = %v", got)
	}
}

func TestExportImport_RoundTrip(t *testing.T) {
	app := testkit.New(t)
	o := app.LoginOwner()

	s := domain.DefaultSettings()
	s.DebounceSeconds, s.RetentionDays = 20, 7
	o.Do(http.MethodPut, "/api/settings", s)
	o.Post("/api/mappings", api.MappingRequest{GuildID: "g", ChannelID: "11", ChannelName: "#a", Repo: "acme/a"})
	o.Post("/api/mappings", api.MappingRequest{GuildID: "g", ChannelID: "22", ChannelName: "#b", Repo: "acme/b"})
	o.Post("/api/categories", api.CategoryRequest{Name: "docs", Description: "Docs ask", Playbook: "Write docs."})

	var doc api.ExportDocument
	res := o.Get("/api/export")
	if res.Status != http.StatusOK {
		t.Fatalf("export = %d %s", res.Status, res.Body)
	}
	res.JSON(&doc)
	if doc.Version != 1 || doc.Settings != s || len(doc.Mappings) != 2 || len(doc.Categories) != 4 {
		t.Fatalf("export = %+v", doc)
	}

	// Wreck the state, then import the backup.
	o.Do(http.MethodPut, "/api/settings", domain.DefaultSettings())
	var list api.MappingListResponse
	o.Get("/api/mappings").JSON(&list)
	for _, m := range list.Mappings {
		o.Do(http.MethodDelete, "/api/mappings/"+itoa(m.ID), nil)
	}
	o.Do(http.MethodDelete, "/api/categories/docs", nil)

	res = o.Post("/api/import", doc)
	if res.Status != http.StatusOK {
		t.Fatalf("import = %d %s", res.Status, res.Body)
	}
	var imp api.ImportResponse
	res.JSON(&imp)
	if imp.Mappings != 2 || imp.Categories != 4 {
		t.Errorf("import counts = %+v", imp)
	}

	var again api.ExportDocument
	o.Get("/api/export").JSON(&again)
	if !reflect.DeepEqual(doc, again) {
		t.Errorf("export after import differs:\n got %+v\nwant %+v", again, doc)
	}
	if got := getSettings(t, o); got != s {
		t.Errorf("live settings after import = %+v, want %+v", got, s)
	}
	if !hasAction(auditActions(t, o), domain.AuditActionImport) {
		t.Error("import not audited")
	}
}

func TestImport_InvalidDocumentChangesNothing(t *testing.T) {
	app := testkit.New(t)
	o := app.LoginOwner()
	o.Post("/api/mappings", api.MappingRequest{ChannelID: "11", Repo: "acme/a"})

	var good api.ExportDocument
	o.Get("/api/export").JSON(&good)

	bad := func(mutate func(*api.ExportDocument)) api.ExportDocument {
		d := good
		d.Mappings = append([]api.MappingRequest(nil), good.Mappings...)
		d.Categories = append([]api.CategoryRequest(nil), good.Categories...)
		mutate(&d)
		return d
	}
	docs := map[string]api.ExportDocument{
		"wrong version": bad(func(d *api.ExportDocument) { d.Version = 9 }),
		"bad settings":  bad(func(d *api.ExportDocument) { d.Settings.DebounceSeconds = 0 }),
		"bad mapping repo": bad(func(d *api.ExportDocument) {
			d.Mappings = append(d.Mappings, api.MappingRequest{ChannelID: "5", Repo: "x"})
		}),
		"duplicate channel":  bad(func(d *api.ExportDocument) { d.Mappings = append(d.Mappings, d.Mappings[0]) }),
		"duplicate category": bad(func(d *api.ExportDocument) { d.Categories = append(d.Categories, d.Categories[0]) }),
		"no categories":      bad(func(d *api.ExportDocument) { d.Categories = nil }),
	}
	for name, doc := range docs {
		if res := o.Post("/api/import", doc); res.Status != http.StatusBadRequest {
			t.Errorf("%s: import = %d %s, want 400", name, res.Status, res.Body)
		}
	}
	var after api.ExportDocument
	o.Get("/api/export").JSON(&after)
	if !reflect.DeepEqual(good, after) {
		t.Errorf("rejected imports changed state:\n got %+v\nwant %+v", after, good)
	}
}

func TestExport_NeverContainsSecretsOrKeys(t *testing.T) {
	app := testkit.New(t)
	o := app.LoginOwner()
	var created api.CreateKeyResponse
	o.Post("/api/keys", api.CreateKeyRequest{Name: "orca", Scopes: []domain.Scope{domain.ScopeJobsWork}}).JSON(&created)
	body := string(o.Get("/api/export").Body)
	for _, leak := range []string{created.Key, created.Info.Prefix, "rly_"} {
		if strings.Contains(strings.ToLower(body), strings.ToLower(leak)) {
			t.Errorf("export contains %q: %s", leak, body)
		}
	}
}

func TestAudit_PagesNewestFirst(t *testing.T) {
	app := testkit.New(t)
	o := app.LoginOwner()
	for i := 0; i < 5; i++ {
		s := domain.DefaultSettings()
		s.DebounceSeconds = 10 + i
		o.Do(http.MethodPut, "/api/settings", s)
	}
	var first api.AuditListResponse
	o.Get("/api/audit?limit=2").JSON(&first)
	if len(first.Entries) != 2 || first.NextBeforeID == nil {
		t.Fatalf("first page = %+v", first)
	}
	var second api.AuditListResponse
	o.Get("/api/audit?limit=2&before_id=" + itoa(*first.NextBeforeID)).JSON(&second)
	if len(second.Entries) == 0 || second.Entries[0].ID >= first.Entries[1].ID {
		t.Fatalf("second page overlaps or is not older: %+v vs %+v", second.Entries, first.Entries)
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

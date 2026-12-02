# Architecture

How the Go server in `apps/server` is laid out, who owns which files, and the contracts between the areas. Product behaviour lives in `docs/specs/relay.md`; vocabulary in `GLOSSARY.md`.

## Packages

```
apps/server
  cmd/relay                 wiring, graceful shutdown, `relay seed`
  internal/
    config                  boot config from env / *_FILE, RELAY_DEV
    clock                   Clock + Timer, Real and Fake (Advance fires due timers)
    clientip                CF-Connecting-IP, else socket address
    domain                  vocabulary: Job, JobState + transition table, Settings, APIKey, Discord shapes
    store                   SQLite open (WAL, FKs), embedded migrations, Tx helper
    core                    Service: jobs, leases, settings, approvals, notifications, retention
    api                     request/response DTOs for /api and the MCP tools (source of the TS types)
    httpapi                 Gin router: /healthz, /mcp, /api, SPA fallback
    mcpserver               Agent API (MCP Go SDK), mounted at /mcp
    discordside             gateway, mention/debounce/timeline, interactions, discordgo Adapter
    webui                   go:embed of the built SPA (placeholder when not built)
    testkit                 test seams: real router + temp SQLite + FakeDiscord + fake Clock
```

Dependency direction: `domain` imports nothing. `store`, `clock`, `config` import `domain` at most. `core` imports those plus `api`. `mcpserver`, `httpapi`, `discordside` import `core`. `testkit` imports everything. `core` never imports `httpapi`, `mcpserver` or `discordside`; it reaches Discord only through the `core.Discord` port.

## File ownership

Each next-phase agent owns disjoint files. Anything not listed for an agent is foundation code: change it only for a bug, and tell the orchestrator.

| Area                               | Owns                                                                                                                                                                                                                                                                                                                                                                                                                                      | Migrations    |
| ---------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------- |
| **Core agent** (jobs, leases, MCP) | `core/jobs.go`, `core/store_jobs.go`, further `core/jobs_*.go`; `mcpserver/**`; `api/mcp.go`; `cmd/relay` seed behaviour via `Service.SeedDemo`; tests `core/jobs_*_test.go`, `mcpserver/*_test.go`                                                                                                                                                                                                                                       | `0100`–`0199` |
| **Owner API agent**                | `core/owner.go`, `core/store_owner.go`, further `core/owner_*.go`; `httpapi/owner_*.go`; `api/owner.go`; tests `httpapi/owner_*_test.go`                                                                                                                                                                                                                                                                                                  | `0200`–`0299` |
| **Discord agent**                  | `discordside/**`; `core/intake.go`, `core/store_intake.go`, further `core/intake_*.go`; `testkit/discord_*.go`; tests `discordside/*_test.go`                                                                                                                                                                                                                                                                                             | `0300`–`0399` |
| **Web agent**                      | `apps/web/**` (except the generated file below)                                                                                                                                                                                                                                                                                                                                                                                           | none          |
| **Foundation** (frozen)            | `domain/**`, `config/**`, `clock/**`, `store/store*.go`, `store/migrate.go`, `store/migrations/0001_init.sql`, `core/service.go`, `core/errors.go`, `core/discord_port.go`, `core/settings.go`, `core/audit.go`, `core/seed.go`, `httpapi/router.go`, `httpapi/spa.go`, `httpapi/errors.go`, `webui/**`, `testkit/{app,fixtures,fake_discord,owner_client,mcp_client}.go`, `cmd/relay/main.go`, `mise.toml`, `Dockerfile`, `compose.yaml` | `0001`–`0099` |

Rules that keep the areas disjoint:

- Store queries live in the owning agent's `store_<area>.go`, in `package core`, using `s.store.DB` and `s.store.Tx`. Nobody writes queries for another area.
- A new migration is `internal/store/migrations/NNNN_name.sql` with `NNNN` inside your range. The runner applies every unapplied file in numeric order, so a lower number added later still runs. Never edit `0001`; add a migration instead.
- Tests are external packages (`package core_test`, `package httpapi_test`, ...) built on `testkit`, because `testkit` imports `core`. Put new test helpers in `testkit/<area>.go` (a new file).
- `go.mod`: add dependencies with `go get` and do not run `go mod tidy` while other agents work. The orchestrator tidies once.
- `api/owner.go` and `api/mcp.go` hold the wire contract. After editing either, run `mise run gen` so `apps/web/src/lib/api-types.gen.ts` follows. That generated file is never edited by hand.

## Migrations

Schema v1 is `0001_init.sql`: settings (single row), channel_mappings, categories, jobs (with lease fields `lease_id`, `lease_expires_at`, `lease_expiry_count`, plus `previous_job_id`, `post_error`, `posted_*`), job_updates, attachments, decision_requests, results, seen_messages, sessions, api_keys, api_key_ips, audit_log. All `*_at` columns are unix milliseconds (UTC); use `store.Ms`, `store.FromMs`, `store.FromMsNull`. Attachment bytes are files under `DATA_DIR`, with a path relative to it in `attachments.path`.

## Core service

`core.Service` is the only entry point. Construction: `core.New(core.Deps{Store, Discord, Clock, Config, Log})`. Foundation methods (done): `Settings`, `UpdateSettings`, `SetPaused`, `Audit`, `SeedCategories`, `Config`, `Clock`. All other methods are stubs that return `core.ErrNotImplemented`.

Errors are sentinels classified with `errors.Is`: `ErrNotFound`, `ErrInvalid`, `ErrConflict`, `ErrUnauthorized`, `ErrForbidden`, `ErrRateLimited`, `ErrLeaseInvalid`, `ErrDiscordUnavailable`. Build owner-visible messages with `core.Invalid`, `core.NotFound`, `core.Conflict`, `core.LeaseInvalid`. `httpapi` maps them to 400/404/409/401/403/429/409/502 and writes `{"error": "..."}`.

State changes go through `domain.Next(state, event)`; a missing arrow is `ErrConflict`. The transition table is the spec's state machine as data.

### Method set

`core/jobs.go` (Core agent):

```go
ClaimJob(ctx, actor domain.Actor) (*api.ClaimedJob, error)                 // nil, nil when no job
AgentGetJob(ctx, id domain.JobID) (api.AgentJob, error)
GetAttachment(ctx, jobID domain.JobID, id domain.AttachmentID) (AttachmentContent, error)
ReportProgress(ctx, actor, in api.ReportProgressInput) (time.Time, error)
RequestDecision(ctx, actor, in api.RequestDecisionInput) (domain.JobState, error)
SubmitResult(ctx, actor, in api.SubmitResultInput) (domain.JobState, error)
SkipJob(ctx, actor, in api.SkipJobInput) (domain.JobState, error)
ListJobs(ctx, req api.JobListRequest) (api.JobListResponse, error)
JobStatus(ctx) (api.StatusResponse, error)
GetJobDetail(ctx, id domain.JobID) (api.JobDetail, error)
ApproveJob(ctx, id, text string) (api.JobDetail, error)
RetryPost(ctx, id) (api.JobDetail, error)
DiscardJob(ctx, id) (api.JobDetail, error)
AnswerDecision(ctx, id, answer string) (api.JobDetail, error)
SetProject(ctx, id, repo string) (api.JobDetail, error)
RequeueJob(ctx, id) (api.JobDetail, error)
CloseJob(ctx, id) (api.JobDetail, error)
SweepLeases(ctx) (int, error)
PurgeRetention(ctx) (int, error)
StartBackground(ctx)                                                        // tickers via clock.Every
NotifyOwner(ctx, text string) error                                         // DM; used for new key IPs too
SeedDemo(ctx) error                                                         // `relay seed`
```

`core/intake.go` (Discord agent):

```go
CreateJob(ctx, b core.Bundle) (domain.Job, error)
AppendUpdate(ctx, jobID domain.JobID, f core.FollowUp) error
FindFollowUpTarget(ctx, channelID, mentionerID string) (core.FollowUpTarget, error)
MessageSeen(ctx, messageID string) (bool, error)
MappingForChannel(ctx, channelID string) (*domain.ChannelMapping, error)
```

`core/owner.go` (Owner API agent):

```go
CreateSession(ctx) (cookieValue string, domain.Session, error)
LookupSession(ctx, cookieValue string) (domain.Session, error)             // slides expiry; ErrUnauthorized if unknown/expired
DeleteSession(ctx, cookieValue string) error
DeleteAllSessions(ctx) error
ListAudit(ctx, api.AuditListRequest) (api.AuditListResponse, error)
ListMappings(ctx) ([]domain.ChannelMapping, error)
CreateMapping(ctx, api.MappingRequest) (domain.ChannelMapping, error)
UpdateMapping(ctx, id int64, api.MappingRequest) (domain.ChannelMapping, error)
DeleteMapping(ctx, id int64) error
ListCategories(ctx) ([]domain.Category, error)
CreateCategory(ctx, api.CategoryRequest) (domain.Category, error)
UpdateCategory(ctx, name string, api.CategoryRequest) (domain.Category, error)
DeleteCategory(ctx, name string) error
ExportConfig(ctx) (api.ExportDocument, error)
ImportConfig(ctx, api.ExportDocument) (api.ImportResponse, error)
CreateAPIKey(ctx, api.CreateKeyRequest) (api.CreateKeyResponse, error)
ListAPIKeys(ctx) ([]api.KeyView, error)
RevokeAPIKey(ctx, id int64) error
AuthenticateAPIKey(ctx, plaintext, ip string) (domain.APIKey, error)       // rate limit, expiry, last use, new-IP DM
```

### Discord port

`core.Discord` (in `core/discord_port.go`) is the only way Core touches Discord: `FetchChannel`, `FetchChannelMessages` (chronological, latest `limit`, optional `beforeID`), `FetchMessage`, `OwnerRoleIDs`, `DownloadAttachment`, `CanPostIn`, `PostReply`, `DMOwner`, `RespondEphemeral`. `discordside.Adapter` implements it with discordgo (all stubs). `core.DevDiscord` implements it for dev mode without a token: posts and DMs are logged and succeed, fetches report `ErrDiscordUnavailable`. `testkit.FakeDiscord` is the test implementation.

### Discord events

`discordside.Side.HandleEvent(ctx, ev)` is the single inbound entry. Events (`discordside/events.go`): `MessageCreate`, `TypingStart`, `InteractionCreate` (kinds `send_to_agent`, `pause`, `status`). The Discord agent may refine these types; keep `testkit` compiling.

## Owner HTTP API

All paths are under `/api`. JSON in and out. Errors are always `{"error": string}` (`api.ErrorResponse`) with a 4xx/5xx status. Timestamps are RFC 3339 strings. Types are in `internal/api/owner.go` and generated to `apps/web/src/lib/api-types.gen.ts`.

| Method | Path                                       | Request                  | Response                                                                            |
| ------ | ------------------------------------------ | ------------------------ | ----------------------------------------------------------------------------------- |
| GET    | `/api/auth/login`                          | none                     | 302 to Discord OAuth (`identify` scope, `state` cookie)                             |
| GET    | `/api/auth/callback`                       | query `code`, `state`    | 302 to `/`; sets the session cookie; only `OWNER_DISCORD_ID` is accepted            |
| POST   | `/api/auth/dev-login`                      | none                     | `MeResponse`; sets the session cookie. Registered only when `RELAY_DEV=1`           |
| GET    | `/api/auth/me`                             | none                     | `MeResponse` (401 when logged out)                                                  |
| POST   | `/api/auth/logout`                         | none                     | `OKResponse`                                                                        |
| POST   | `/api/auth/logout-all`                     | none                     | `OKResponse`; deletes every session                                                 |
| GET    | `/api/status`                              | none                     | `StatusResponse`                                                                    |
| GET    | `/api/jobs`                                | query `JobListRequest`   | `JobListResponse`                                                                   |
| GET    | `/api/jobs/:id`                            | none                     | `JobDetail`                                                                         |
| POST   | `/api/jobs/:id/approve`                    | `ApproveJobRequest`      | `JobDetail` (a failed post is 200 with `post_error` set)                            |
| POST   | `/api/jobs/:id/discard`                    | none                     | `JobDetail`                                                                         |
| POST   | `/api/jobs/:id/retry-post`                 | none                     | `JobDetail`                                                                         |
| POST   | `/api/jobs/:id/answer`                     | `AnswerDecisionRequest`  | `JobDetail`                                                                         |
| POST   | `/api/jobs/:id/project`                    | `SetProjectRequest`      | `JobDetail`                                                                         |
| POST   | `/api/jobs/:id/requeue`                    | none                     | `JobDetail`                                                                         |
| POST   | `/api/jobs/:id/close`                      | none                     | `JobDetail`                                                                         |
| GET    | `/api/jobs/:id/attachments/:attachment_id` | none                     | image bytes with the stored content type (`attachment_id` is the number in `att_N`) |
| GET    | `/api/settings`                            | none                     | `SettingsResponse`                                                                  |
| PUT    | `/api/settings`                            | `UpdateSettingsRequest`  | `SettingsResponse`                                                                  |
| GET    | `/api/mappings`                            | none                     | `MappingListResponse`                                                               |
| POST   | `/api/mappings`                            | `MappingRequest`         | `domain.ChannelMapping`                                                             |
| PUT    | `/api/mappings/:id`                        | `MappingRequest`         | `domain.ChannelMapping`                                                             |
| DELETE | `/api/mappings/:id`                        | none                     | `OKResponse`                                                                        |
| GET    | `/api/categories`                          | none                     | `CategoryListResponse`                                                              |
| POST   | `/api/categories`                          | `CategoryRequest`        | `domain.Category`                                                                   |
| PUT    | `/api/categories/:name`                    | `CategoryRequest`        | `domain.Category`                                                                   |
| DELETE | `/api/categories/:name`                    | none                     | `OKResponse`                                                                        |
| GET    | `/api/export`                              | none                     | `ExportDocument`                                                                    |
| POST   | `/api/import`                              | `ExportDocument`         | `ImportResponse`                                                                    |
| GET    | `/api/keys`                                | none                     | `KeyListResponse`                                                                   |
| POST   | `/api/keys`                                | `CreateKeyRequest`       | `CreateKeyResponse` (the only time the key is shown)                                |
| POST   | `/api/keys/:id/revoke`                     | none                     | `OKResponse`                                                                        |
| GET    | `/api/audit`                               | query `AuditListRequest` | `AuditListResponse`                                                                 |

Unknown `/api/*` paths return JSON 404, never the SPA.

### Session cookie and CSRF

- Cookie `relay_session` (`api.SessionCookieName`): random id, stored hashed (`domain.HashSecret`), `HttpOnly`, `SameSite=Lax`, `Secure` unless `RELAY_DEV=1`, 30-day sliding expiry (`domain.SessionExpiry`).
- `GET /api/auth/me` returns `csrf_token`. The client keeps it in memory and sends it as `X-CSRF-Token` (`api.CSRFHeader`) on every non-GET `/api` request. A missing or wrong token is 403.
- OAuth state lives in the short-lived cookie `relay_oauth_state`. The OAuth token exchange and `/users/@me` call go to `Config.DiscordAPIBase`, which tests point at a fake server.
- `/mcp` ignores cookies and accepts only `Authorization: Bearer rly_...`.

### Dev mode (`RELAY_DEV=1`)

- Discord is optional. With an empty `DISCORD_BOT_TOKEN` the Discord side is not started and `core.DevDiscord` stands in, so approving a draft succeeds without posting anywhere.
- Cookies are not `Secure` (plain http on localhost). `OWNER_DISCORD_ID` defaults to `100000000000000001` and `PUBLIC_URL` to `http://localhost:<PORT>`.
- `POST /api/auth/dev-login` exists only in dev mode and logs in as the owner.
- `mise run dev` starts the server (`:8080`, data in `./data`) and the web dev server (`:3001`, proxying `/api`, `/mcp`, `/healthz`). `mise run seed` inserts demo jobs.

## Serving the SPA

`webui` embeds `internal/webui/dist`, which `mise run build` fills from `apps/web/dist`. Without a web build the committed `.gitkeep` is the only content and `webui.FS()` serves a placeholder page. Non-`/api`, non-`/mcp` GET paths fall back to `index.html`. Files under `assets/` get `Cache-Control: public, max-age=31536000, immutable`; `index.html`, `sw.js`, `registerSW.js`, `manifest.webmanifest` and `workbox-*` get `no-cache`.

## Testing seams

`testkit.New(t)` returns an `App` with: `URL` (httptest server over the real router), temp-file SQLite, `Discord` (`FakeDiscord`: scriptable fetches, recorded `Posts()`, `DMs()`, `Ephemerals()`), `Clock` (`clock.Fake`: `Advance` fires due timers in order), `Side` (the Discord side wired to the fakes).

Helpers: `LoginOwner()` (session + CSRF, returns an `OwnerClient` with `Get`, `Post`, `Do`), `CreateKey(name, scopes...)`, `MCP(key)` / `TryMCP(key)` (MCP SDK client over streamable HTTP with Bearer; `Call`, `CallInto`, `CallError`), `Emit(event)` (seam 2), plus fixtures `SeedJob`, `SeedAttachment`, `MapChannel` that insert rows directly so one area's tests do not depend on another area's code.

# Relay

Relay turns Discord requests into jobs for a coding agent. A teammate mentions the owner in a mapped channel, or the owner runs **Send to Agent** on a message. Relay bundles the conversation into a job. The agent (an Orca bot) claims it over MCP, works on it, and submits a draft reply. The owner approves the draft in the web app, and only then does Relay post it to Discord.

One Go binary serves the API, the MCP endpoint, the Discord bot and the embedded web app. State lives in one SQLite file. Terms are defined in [GLOSSARY.md](GLOSSARY.md).

## Try it locally in 2 minutes

No Discord account is needed. Dev mode skips Discord and logs "posts" instead of sending them.

```sh
mise install        # Go and Bun at the pinned versions
bun install
mise run dev        # Go server on :8080 + web dev server on :3001
```

1. Open <http://localhost:3001>. If another project already holds `:3001`, Vite picks the next free port and prints it.
2. Click **Dev login**.
3. In a second terminal, run `mise run seed`. It inserts demo jobs, one per interesting state.
4. Reload the Jobs page. Open a job, read its timeline, then approve or discard a draft, answer a decision, or set a project.
5. Open **Keys**, **Settings** and **Audit** to see the rest.

Dev data lives in `./data`. Delete that directory to start over.

### Call the MCP endpoint locally

1. In the web app, open **Keys** and create an API key. Grant `jobs:read` and `jobs:work`. The key (`rly_...`) is shown once.
2. Point an MCP client at the streamable-HTTP endpoint with a Bearer header:

```json
{
  "mcpServers": {
    "relay": {
      "type": "http",
      "url": "http://localhost:8080/mcp",
      "headers": { "Authorization": "Bearer rly_..." }
    }
  }
}
```

Or check the key with curl:

```sh
curl -s http://localhost:8080/mcp \
  -H 'Authorization: Bearer rly_...' \
  -H 'Content-Type: application/json' \
  -H 'Accept: application/json, text/event-stream' \
  -d '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"curl","version":"0"}}}'
```

A missing, unknown, revoked or expired key gets 401. The tools are `claim_job`, `get_job`, `get_attachment`, `report_progress`, `request_decision`, `submit_result` and `skip_job`. Cookies are ignored on `/mcp`.

## Repo layout

```
apps/server   Go server: cmd/relay, internal/{core,httpapi,mcpserver,discordside,store,...}
apps/web      React + TanStack Router SPA (embedded into the Go binary on build)
packages/ui   shared shadcn/ui primitives
docs/         spec, architecture, ADRs, setup
Dockerfile    one image: web build, Go build, distroless runtime (linux/amd64)
compose.yaml  one container, one data volume, port on 127.0.0.1:8080
mise.toml     tool versions and tasks
```

## Commands

| Command          | What it does                                                                               |
| ---------------- | ------------------------------------------------------------------------------------------ |
| `mise run dev`   | Go server (`RELAY_DEV=1`, `:8080`, data in `./data`) and web dev server (`:3001`) together |
| `mise run seed`  | Insert demo jobs into the dev database                                                     |
| `mise run test`  | `go test ./...` in `apps/server`                                                           |
| `mise run check` | `go vet ./...` plus the web format, lint and type checks                                   |
| `mise run build` | Build the web app, embed it, and build `apps/server/bin/relay`                             |
| `mise run gen`   | Regenerate `apps/web/src/lib/api-types.gen.ts` from the Go `api` and `domain` packages     |

## Docs

- [Spec](docs/specs/relay.md): product behaviour, state machine, user stories, unverified risks.
- [Architecture](docs/architecture.md): packages, contracts, owner HTTP API, dev mode.
- [GLOSSARY.md](GLOSSARY.md): vocabulary.
- [ADRs](docs/adr): decisions and their reasons.
- [Production setup](docs/setup.md): Discord application, Docker, Cloudflare Tunnel, Orca bot.

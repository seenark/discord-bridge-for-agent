# Relay

Discord → agent bridge: mentions of the owner become jobs that an MCP agent works, and replies reach Discord only after the owner approves them. Vocabulary: `GLOSSARY.md`. Decisions: `docs/adr/`. Product behaviour: `docs/specs/relay.md`.

## Working with the owner

- Reply to the owner in Thai. Code, identifiers, commits, docs and tickets are English.
- Work passes four gates in order; the owner opens each one, and only the owner can waive one:
  1. **Grill** (`grill-with-docs`): settle decisions round by round, recording terms in `GLOSSARY.md` and decisions in `docs/adr/` as they resolve.
  2. **Spec** (`to-spec`): the owner reviews it.
  3. **Tickets** (`to-tickets`): tracer-bullet tickets in beads, from the approved spec.
  4. **Implement** (`implement`): ticket by ticket. Code starts here.

## Code

- Server changes: read `docs/architecture.md` first (package layout, Core service contract, owner HTTP endpoints, dev mode, `testkit` seams).
- `apps/web/src/lib/api-types.gen.ts` is generated from `apps/server/internal/api`; run `mise run gen` after changing those types.
- Done means `mise run test` and `mise run check` are green. CI only builds the image, so these local runs are the only gate. Other tasks: `mise tasks`.

## Agent skills

- **Issue tracker**: beads (`bd`, `.beads/`); specs are files in `docs/specs/` linked from an epic. See `docs/agents/issue-tracker.md`.
- **Triage labels**: default five roles (`needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`) as beads labels. See `docs/agents/triage-labels.md`.
- **Domain docs**: single-context, `GLOSSARY.md` and `docs/adr/` at the root. See `docs/agents/domain.md`.

## Deployment

- Deploy: `mise run deploy` (newest `main` commit with a green image build) or `mise run deploy <sha>` (pin or roll back).
- Deploy failure, rollback, backup restore, or anything about the host: read `docs/homelab.local.md`.
- Production runs on the homelab with the real bot token. Run locally with `mise run dev` only: a second instance on the same token creates every job twice.
- Host details live only in the git-ignored `.env.deploy.local` and `docs/homelab.local.md`; tracked files point to them by name.

# Relay

Discord → agent bridge. See `GLOSSARY.md` for vocabulary and `docs/adr/` for decisions.

## Working with the owner

- Reply to the owner in Thai. Code, identifiers, commits, docs and tickets stay in English.
- Every piece of work follows this flow, in order. Never skip or merge steps unless the owner explicitly says so:
  1. **Grill** (`grill-with-docs`): settle decisions round by round; update `GLOSSARY.md` and `docs/adr/` as terms and decisions resolve.
  2. **Spec** (`to-spec`): write the spec and let the owner review it.
  3. **Tickets** (`to-tickets`): split the approved spec into tracer-bullet tickets in beads.
  4. **Implement** (`implement`): build ticket by ticket.
- Do not write code before step 4, and do not start the next step until the owner says to.

## Agent skills

### Issue tracker

Issues live in beads (`bd` CLI, `.beads/`); specs are files in `docs/specs/` linked from an epic. See `docs/agents/issue-tracker.md`.

### Triage labels

Default five-role vocabulary (`needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`) applied as beads labels. See `docs/agents/triage-labels.md`.

### Domain docs

Single-context: `GLOSSARY.md` and `docs/adr/` at the repo root. See `docs/agents/domain.md`.

# Issue tracker: beads

Issues for this repo live in beads (`bd` CLI), stored in `.beads/` at the repo root. Always pass `--json` where supported.

## Conventions

- A spec is a markdown file at `docs/specs/<feature-slug>.md` plus one `epic` issue whose description summarises it and links the file with `--spec-id docs/specs/<feature-slug>.md`.
- Implementation tickets are child issues of the epic: `bd create --parent <epic-id> --type task|feature|bug`.
- Ordering between tickets uses dependencies: `--deps blocked-by:<id>`. `bd ready --json` lists the unblocked frontier.
- Triage state is a label (see `triage-labels.md`): `bd label add <id> <label>`.
- Discussion goes in notes: `bd update <id> --append-notes "..."`.
- Close finished work with `bd close <id> --reason "..."`.

## When a skill says "publish to the issue tracker"

Create the issue with `bd create` (spec file first for specs, then the epic, then child tickets).

## When a skill says "fetch the relevant ticket"

`bd show <id> --json`. The user normally passes the issue ID directly.

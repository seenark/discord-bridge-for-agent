# Agents have no path to post on Discord

No MCP tool lets an agent post to Discord. Agents submit draft replies; Core posts one only after the owner approves it in the web UI. Discord text reaches the agent as untrusted data and the agent can edit code and run commands, so a prompt-injected agent must not be able to speak in the company server on the owner's behalf.

There is deliberately no allowlist of mentioners: anyone who mentions the owner in a mapped channel creates a job. The approval gate, isolated worktrees with no push or merge, and Core-owned project mapping are what contain a malicious mention, not a list of trusted people.

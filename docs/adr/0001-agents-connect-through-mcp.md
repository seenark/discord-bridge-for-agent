# Agents connect to Core through MCP, not per-agent adapters

Core exposes jobs to agents as an MCP server (streamable HTTP, Bearer API key per agent) instead of writing a polling adapter per agent that passes JSON through GitHub comments or similar. Any MCP-capable agent (Orca now, Hermes later) can then work jobs with no Core changes; the only per-agent piece is the doorbell that prompts it to call `claim_job`.

## Consequences

- MCP cannot wake an agent, so agents are woken by a schedule or an optional content-free GitHub issue.
- Whether Orca can reach a remote HTTP MCP server with a Bearer key is unverified and must be proven before building on this.

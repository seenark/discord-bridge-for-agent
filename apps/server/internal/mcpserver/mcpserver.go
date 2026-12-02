// Package mcpserver is the Agent API: the MCP server at /mcp, built on the
// official MCP Go SDK over streamable HTTP.
//
// OWNER: Core agent. Replace the stub below. Requirements (docs/specs/relay.md,
// "Agent API (MCP)"): every request needs "Authorization: Bearer <key>" checked
// with Service.AuthenticateAPIKey (cookies ignored; clientip.From for the
// address; ErrRateLimited becomes HTTP 429); tool scopes jobs:read (get_job,
// get_attachment) and jobs:work (the rest); input/output types live in
// internal/api/mcp.go; there is no tool that posts to Discord (ADR 0002).
package mcpserver

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/core"
)

// Mount registers the MCP endpoint on r. Called once by httpapi.NewRouter.
func Mount(r gin.IRouter, svc *core.Service) {
	_ = svc
	r.Any("/mcp", func(c *gin.Context) {
		c.JSON(http.StatusNotImplemented, gin.H{"error": "mcp endpoint not implemented"})
	})
}

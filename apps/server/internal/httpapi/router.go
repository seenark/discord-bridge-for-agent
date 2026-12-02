// Package httpapi assembles the single HTTP listener: /healthz, /mcp (agents),
// /api (owner, session cookie + CSRF) and the embedded SPA for everything else.
//
// File ownership: router.go, spa.go, errors.go are foundation; owner_*.go
// belong to the Owner API agent.
package httpapi

import (
	"io/fs"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/core"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/mcpserver"
)

// Deps are the collaborators of the HTTP layer.
type Deps struct {
	Svc *core.Service
	Log *slog.Logger
	// Web is the SPA file tree (webui.FS()).
	Web fs.FS
}

// Server is what route registration functions receive.
type Server struct {
	Svc *core.Service
	Log *slog.Logger
}

// NewRouter builds the router. Gin mode is the caller's choice.
func NewRouter(d Deps) *gin.Engine {
	log := d.Log
	if log == nil {
		log = slog.Default()
	}
	srv := &Server{Svc: d.Svc, Log: log}

	r := gin.New()
	r.RedirectTrailingSlash = false
	r.RedirectFixedPath = false
	_ = r.SetTrustedProxies(nil) // client IP comes from CF-Connecting-IP, see clientip
	r.Use(gin.Recovery())

	r.GET("/healthz", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"ok": true}) })

	mcpserver.Mount(r, d.Svc)

	// Session + CSRF middleware and the /api/auth routes are the Owner API
	// agent's; registerOwnerRoutes receives the bare /api group.
	registerOwnerRoutes(srv, r.Group("/api"))

	r.NoRoute(spaHandler(d.Web))
	return r
}

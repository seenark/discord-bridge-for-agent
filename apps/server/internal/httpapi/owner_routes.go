// OWNER: Owner API agent. Implement the owner HTTP API here (and in further
// owner_*.go files in this package): Discord OAuth login/callback, session
// and CSRF middleware, every endpoint in docs/architecture.md, mapping each
// request to a core.Service method and each error through s.respondError.
// The dev-login route is registered only when s.Svc.Config().Dev.
package httpapi

import "github.com/gin-gonic/gin"

// registerOwnerRoutes receives the bare /api group.
func registerOwnerRoutes(s *Server, g *gin.RouterGroup) {
	_ = s
	_ = g
}

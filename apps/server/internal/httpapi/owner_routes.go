// Owner HTTP API: Discord OAuth login, session and CSRF middleware, and every
// endpoint in docs/architecture.md mapped to a core.Service method. Errors go
// through s.respondError.
package httpapi

import (
	"context"

	"github.com/gin-gonic/gin"

	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/api"
)

// registerOwnerRoutes receives the bare /api group.
func registerOwnerRoutes(s *Server, g *gin.RouterGroup) {
	// Public: nothing here trusts a session cookie.
	g.GET("/auth/login", s.authLogin)
	g.GET("/auth/callback", s.authCallback)
	if s.Svc.Config().Dev {
		g.POST("/auth/dev-login", s.authDevLogin)
	}

	// Everything else needs a live session, and non-GET also a CSRF token.
	p := g.Group("", s.requireSession, s.requireCSRF)

	p.GET("/auth/me", s.authMe)
	p.POST("/auth/logout", s.authLogout)
	p.POST("/auth/logout-all", s.authLogoutAll)

	p.GET("/status", s.getStatus)

	p.GET("/jobs", s.listJobs)
	p.GET("/jobs/:id", s.jobAction(s.Svc.GetJobDetail))
	p.POST("/jobs/:id/approve", jobBodyAction(s, func(ctx context.Context, id jobID, b api.ApproveJobRequest) (api.JobDetail, error) {
		return s.Svc.ApproveJob(ctx, id, b.Text)
	}))
	p.POST("/jobs/:id/discard", s.jobAction(s.Svc.DiscardJob))
	p.POST("/jobs/:id/retry-post", s.jobAction(s.Svc.RetryPost))
	p.POST("/jobs/:id/answer", jobBodyAction(s, func(ctx context.Context, id jobID, b api.AnswerDecisionRequest) (api.JobDetail, error) {
		return s.Svc.AnswerDecision(ctx, id, b.Answer)
	}))
	p.POST("/jobs/:id/project", jobBodyAction(s, func(ctx context.Context, id jobID, b api.SetProjectRequest) (api.JobDetail, error) {
		return s.Svc.SetProject(ctx, id, b.Repo)
	}))
	p.POST("/jobs/:id/requeue", s.jobAction(s.Svc.RequeueJob))
	p.POST("/jobs/:id/close", s.jobAction(s.Svc.CloseJob))
	p.GET("/jobs/:id/attachments/:attachment_id", s.getAttachment)

	p.GET("/settings", s.getSettings)
	p.PUT("/settings", s.putSettings)

	p.GET("/mappings", s.listMappings)
	p.POST("/mappings", s.createMapping)
	p.PUT("/mappings/:id", s.updateMapping)
	p.DELETE("/mappings/:id", s.deleteMapping)

	p.GET("/categories", s.listCategories)
	p.POST("/categories", s.createCategory)
	p.PUT("/categories/:name", s.updateCategory)
	p.DELETE("/categories/:name", s.deleteCategory)

	p.GET("/export", s.exportConfig)
	p.POST("/import", s.importConfig)

	p.GET("/keys", s.listKeys)
	p.POST("/keys", s.createKey)
	p.POST("/keys/:id/revoke", s.revokeKey)

	p.GET("/audit", s.listAudit)
}

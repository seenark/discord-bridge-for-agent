package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/api"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/core"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/domain"
)

type jobID = domain.JobID

var errUnauthorized = core.ErrUnauthorized

// maxBody caps request bodies (an export document is the largest).
const maxBody = 2 << 20

// bind decodes a strict JSON body: unknown fields and trailing data are
// rejected. An empty body decodes as the zero value.
func bind(c *gin.Context, out any) error {
	body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, maxBody))
	if err != nil {
		return core.Invalid("request body is too large or unreadable")
	}
	if len(bytes.TrimSpace(body)) == 0 {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(out); err != nil {
		return core.Invalid("malformed JSON body: %v", err)
	}
	if dec.More() {
		return core.Invalid("malformed JSON body: trailing data")
	}
	return nil
}

func pathInt(c *gin.Context, name string) (int64, error) {
	n, err := strconv.ParseInt(c.Param(name), 10, 64)
	if err != nil || n <= 0 {
		return 0, core.NotFound("%s not found", name)
	}
	return n, nil
}

func (s *Server) ok(c *gin.Context) { c.JSON(http.StatusOK, api.OKResponse{OK: true}) }

// ---- jobs -------------------------------------------------------------

func (s *Server) getStatus(c *gin.Context) {
	out, err := s.Svc.JobStatus(c.Request.Context())
	if err != nil {
		s.respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func (s *Server) listJobs(c *gin.Context) {
	var req api.JobListRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		s.respondError(c, core.Invalid("invalid query: %v", err))
		return
	}
	out, err := s.Svc.ListJobs(c.Request.Context(), req)
	if err != nil {
		s.respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

// jobAction adapts a bodyless Core job method to a handler.
func (s *Server) jobAction(fn func(ctx context.Context, id jobID) (api.JobDetail, error)) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := pathInt(c, "id")
		if err != nil {
			s.respondError(c, err)
			return
		}
		out, err := fn(c.Request.Context(), jobID(id))
		if err != nil {
			s.respondError(c, err)
			return
		}
		c.JSON(http.StatusOK, out)
	}
}

// jobBodyAction adapts a Core job method that takes one JSON body.
func jobBodyAction[B any](s *Server, fn func(ctx context.Context, id jobID, body B) (api.JobDetail, error)) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := pathInt(c, "id")
		if err != nil {
			s.respondError(c, err)
			return
		}
		var body B
		if err := bind(c, &body); err != nil {
			s.respondError(c, err)
			return
		}
		out, err := fn(c.Request.Context(), jobID(id), body)
		if err != nil {
			s.respondError(c, err)
			return
		}
		c.JSON(http.StatusOK, out)
	}
}

// ---- attachments ------------------------------------------------------

// inlineTypes are the stored content types served inline. Anything else is
// forced to download as opaque bytes so a hostile upload cannot run script on
// the owner's origin.
var inlineTypes = map[string]bool{
	"image/png": true, "image/jpeg": true, "image/gif": true, "image/webp": true, "image/avif": true,
}

func (s *Server) getAttachment(c *gin.Context) {
	jid, err := pathInt(c, "id")
	if err != nil {
		s.respondError(c, err)
		return
	}
	aid, err := pathInt(c, "attachment_id")
	if err != nil {
		s.respondError(c, err)
		return
	}
	att, err := s.Svc.GetAttachment(c.Request.Context(), domain.JobID(jid), domain.AttachmentID(aid))
	if err != nil {
		s.respondError(c, err)
		return
	}
	ct := strings.ToLower(strings.TrimSpace(strings.SplitN(att.ContentType, ";", 2)[0]))
	h := c.Writer.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	h.Set("Cache-Control", "private, max-age=3600")
	if !inlineTypes[ct] {
		ct = "application/octet-stream"
		h.Set("Content-Disposition", "attachment")
	}
	c.Data(http.StatusOK, ct, att.Data)
}

// ---- settings ---------------------------------------------------------

func (s *Server) getSettings(c *gin.Context) {
	out, err := s.Svc.Settings(c.Request.Context())
	if err != nil {
		s.respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, api.SettingsResponse(out))
}

func (s *Server) putSettings(c *gin.Context) {
	var req api.UpdateSettingsRequest
	if err := bind(c, &req); err != nil {
		s.respondError(c, err)
		return
	}
	out, err := s.Svc.SaveSettings(c.Request.Context(), req)
	if err != nil {
		s.respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, api.SettingsResponse(out))
}

// ---- mappings ---------------------------------------------------------

func (s *Server) listMappings(c *gin.Context) {
	out, err := s.Svc.ListMappings(c.Request.Context())
	if err != nil {
		s.respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, api.MappingListResponse{Mappings: out})
}

func (s *Server) createMapping(c *gin.Context) {
	var req api.MappingRequest
	if err := bind(c, &req); err != nil {
		s.respondError(c, err)
		return
	}
	out, err := s.Svc.CreateMapping(c.Request.Context(), req)
	if err != nil {
		s.respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func (s *Server) updateMapping(c *gin.Context) {
	id, err := pathInt(c, "id")
	if err != nil {
		s.respondError(c, err)
		return
	}
	var req api.MappingRequest
	if err := bind(c, &req); err != nil {
		s.respondError(c, err)
		return
	}
	out, err := s.Svc.UpdateMapping(c.Request.Context(), id, req)
	if err != nil {
		s.respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func (s *Server) deleteMapping(c *gin.Context) {
	id, err := pathInt(c, "id")
	if err != nil {
		s.respondError(c, err)
		return
	}
	if err := s.Svc.DeleteMapping(c.Request.Context(), id); err != nil {
		s.respondError(c, err)
		return
	}
	s.ok(c)
}

// ---- categories -------------------------------------------------------

func (s *Server) listCategories(c *gin.Context) {
	out, err := s.Svc.ListCategories(c.Request.Context())
	if err != nil {
		s.respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, api.CategoryListResponse{Categories: out})
}

func (s *Server) createCategory(c *gin.Context) {
	var req api.CategoryRequest
	if err := bind(c, &req); err != nil {
		s.respondError(c, err)
		return
	}
	out, err := s.Svc.CreateCategory(c.Request.Context(), req)
	if err != nil {
		s.respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func (s *Server) updateCategory(c *gin.Context) {
	var req api.CategoryRequest
	if err := bind(c, &req); err != nil {
		s.respondError(c, err)
		return
	}
	out, err := s.Svc.UpdateCategory(c.Request.Context(), c.Param("name"), req)
	if err != nil {
		s.respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func (s *Server) deleteCategory(c *gin.Context) {
	if err := s.Svc.DeleteCategory(c.Request.Context(), c.Param("name")); err != nil {
		s.respondError(c, err)
		return
	}
	s.ok(c)
}

// ---- export / import --------------------------------------------------

func (s *Server) exportConfig(c *gin.Context) {
	out, err := s.Svc.ExportConfig(c.Request.Context())
	if err != nil {
		s.respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func (s *Server) importConfig(c *gin.Context) {
	var doc api.ExportDocument
	if err := bind(c, &doc); err != nil {
		s.respondError(c, err)
		return
	}
	out, err := s.Svc.ImportConfig(c.Request.Context(), doc)
	if err != nil {
		s.respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

// ---- API keys ---------------------------------------------------------

func (s *Server) listKeys(c *gin.Context) {
	out, err := s.Svc.ListAPIKeys(c.Request.Context())
	if err != nil {
		s.respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, api.KeyListResponse{Keys: out})
}

func (s *Server) createKey(c *gin.Context) {
	var req api.CreateKeyRequest
	if err := bind(c, &req); err != nil {
		s.respondError(c, err)
		return
	}
	out, err := s.Svc.CreateAPIKey(c.Request.Context(), req)
	if err != nil {
		s.respondError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, out)
}

func (s *Server) revokeKey(c *gin.Context) {
	id, err := pathInt(c, "id")
	if err != nil {
		s.respondError(c, err)
		return
	}
	if err := s.Svc.RevokeAPIKey(c.Request.Context(), id); err != nil {
		s.respondError(c, err)
		return
	}
	s.ok(c)
}

// ---- audit ------------------------------------------------------------

func (s *Server) listAudit(c *gin.Context) {
	var req api.AuditListRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		s.respondError(c, core.Invalid("invalid query: %v", err))
		return
	}
	out, err := s.Svc.ListAudit(c.Request.Context(), req)
	if err != nil {
		s.respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

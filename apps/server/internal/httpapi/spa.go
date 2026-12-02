package httpapi

import (
	"bytes"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// spaHandler serves files from web and falls back to index.html for any
// other GET/HEAD path, except under /api and /mcp which stay 404 JSON.
func spaHandler(web fs.FS) gin.HandlerFunc {
	return func(c *gin.Context) {
		p := c.Request.URL.Path
		if p == "/api" || strings.HasPrefix(p, "/api/") || p == "/mcp" || strings.HasPrefix(p, "/mcp/") {
			c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
			return
		}
		if c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead {
			c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
			return
		}

		name := strings.TrimPrefix(path.Clean("/"+p), "/")
		if name == "" {
			name = "index.html"
		}
		data, err := fs.ReadFile(web, name)
		if err != nil {
			// Missing file: client-side route, unless it looks like an asset request.
			if path.Ext(name) != "" && strings.HasPrefix(name, "assets/") {
				c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
				return
			}
			name = "index.html"
			data, err = fs.ReadFile(web, name)
			if err != nil {
				c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
				return
			}
		}

		c.Header("Cache-Control", cacheControl(name))
		http.ServeContent(c.Writer, c.Request, name, time.Time{}, bytes.NewReader(data))
	}
}

// cacheControl: hashed build assets never change; the app shell, service
// worker and manifest must always revalidate so updates reach the phone.
func cacheControl(name string) string {
	switch {
	case strings.HasPrefix(name, "assets/"):
		return "public, max-age=31536000, immutable"
	case name == "index.html", name == "sw.js", name == "registerSW.js",
		name == "manifest.webmanifest", strings.HasPrefix(name, "workbox-"):
		return "no-cache"
	default:
		return "public, max-age=3600"
	}
}

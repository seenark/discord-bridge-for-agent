// Package webui embeds the built SPA (apps/web/dist, copied into ./dist by
// `mise run build`, ADR 0003). Without a web build, dist holds only .gitkeep
// and FS serves a one-page placeholder so the module still builds and runs.
package webui

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var dist embed.FS

//go:embed placeholder
var placeholder embed.FS

// FS returns the SPA files rooted at the site root.
func FS() fs.FS {
	if _, err := fs.Stat(dist, "dist/index.html"); err == nil {
		return mustSub(dist, "dist")
	}
	return mustSub(placeholder, "placeholder")
}

func mustSub(fsys fs.FS, dir string) fs.FS {
	sub, err := fs.Sub(fsys, dir)
	if err != nil {
		panic(err) // directories are embedded at compile time; cannot happen
	}
	return sub
}

// Package webui embeds the web UI assets for the single-binary distribution.
//
// via //go:embed so the binary is self-contained with no external assets,
// no CDN dependencies, and works fully offline on the LAN.
//
//go:generate is not used; the assets under web/ are embedded at build time
package webui

import (
	"embed"
	"io/fs"
	"log"
)

//go:embed all:web
var webDir embed.FS

// FS is the embedded web root: index.html, app.css, js/*.js at top level.
// Pass to server.New as WebFS.
var FS fs.FS

func init() {
	sub, err := fs.Sub(webDir, "web")
	if err != nil {
		log.Fatalf("webui: embed sub: %v", err)
	}
	FS = sub
}

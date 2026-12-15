// Package webui embeds the built Svelte frontend into the binary.
//
// `npm run build` in web/ writes to static/app/. That folder is not in git;
// static/placeholder.html is, so the Go code always compiles and tests run
// without a frontend build.
package webui

import (
	"embed"
	"io/fs"
)

//go:embed all:static
var files embed.FS

// FS returns the built frontend, or the placeholder page if the frontend
// has not been built. built reports which one it is.
func FS() (fsys fs.FS, built bool) {
	app, err := fs.Sub(files, "static/app")
	if err == nil {
		if _, err := fs.Stat(app, "index.html"); err == nil {
			return app, true
		}
	}
	placeholder, _ := fs.Sub(files, "static")
	return placeholder, false
}

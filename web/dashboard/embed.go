// Package dashboardweb embeds the built dashboard frontend (web/dashboard/dist)
// into the dashboard binary.
//
// dist/.gitkeep is committed so this compiles before the frontend has been
// built; the server then answers with a "frontend not built" message.
package dashboardweb

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var dist embed.FS

// FS returns the contents of dist rooted at its top level.
func FS() fs.FS {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err) // "dist" is a fixed, valid path
	}
	return sub
}

// Package web bundles the compiled React single-page control UI.
package web

import (
	"embed"
	"io/fs"
)

//go:embed dist
var embedded embed.FS

// FS returns the compiled UI files rooted at the dist directory.
func FS() fs.FS {
	sub, err := fs.Sub(embedded, "dist")
	if err != nil {
		panic(err)
	}
	return sub
}

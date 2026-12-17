// Package web bundles the static single-page editor UI.
package web

import "embed"

//go:embed index.html app.js styles.css
var FS embed.FS

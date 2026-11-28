// Package web embeds the built single-page app into the binary.
// Run `npm run build` in this folder (or `make build`) before `go build`;
// without a build the binary serves the API only.
package web

import "embed"

// Dist contains the Vite build output.
//
//go:embed all:dist
var Dist embed.FS

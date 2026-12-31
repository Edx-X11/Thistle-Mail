// Package web holds the app's page.
package web

import "embed"

//go:embed *.html *.css *.js *.svg thistle starters
var Files embed.FS

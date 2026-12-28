// Package ui embeds the static files of the room. What is listed here is
// served as is; there is no build step. fixtures/ is for development only and is
// not built in.
package ui

import "embed"

// Files holds the static UI.
//
//go:embed index.html style.css js
var Files embed.FS

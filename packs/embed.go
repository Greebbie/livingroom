// Package packs holds the residents that come with LivingRoom, once per language
// and under the same names.
package packs

import (
	"embed"
	"io/fs"

	"github.com/Greebbie/livingroom/internal/lang"
)

//go:embed en zh
var files embed.FS

// Names are the folders in Files, in the order they are offered.
var Names = []string{"scout", "penny"}

// Files are the packs in the language in use.
func Files() fs.FS {
	dir := "zh"
	if lang.En() {
		dir = "en"
	}
	sub, err := fs.Sub(files, dir)
	if err != nil {
		panic(err) // only for a path that is not valid
	}
	return sub
}

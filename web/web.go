// Package web holds the built Vue pages, so that they ship inside the program.
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var files embed.FS

// Pages returns the built files. Run "npm run build" in this folder before building the program.
func Pages() fs.FS {
	sub, err := fs.Sub(files, "dist")
	if err != nil {
		panic(err) // the folder is built in, so this cannot happen
	}
	return sub
}

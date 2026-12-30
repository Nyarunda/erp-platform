// Package db holds the SQL migrations, so that the program can run them itself.
package db

import (
	"embed"
	"io/fs"
)

//go:embed migrations/*.sql directory/*.sql
var files embed.FS

// Migrations returns the migrations of every client's database.
func Migrations() fs.FS { return folder("migrations") }

// Directory returns the migrations of the directory, which lists the clients' databases.
func Directory() fs.FS { return folder("directory") }

func folder(name string) fs.FS {
	sub, err := fs.Sub(files, name)
	if err != nil {
		panic(err) // the folder is built in, so this cannot happen
	}
	return sub
}

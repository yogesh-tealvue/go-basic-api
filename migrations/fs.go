// Package migrations holds the SQL files shipped inside the server binary.
//
// This Go file has to sit in the migrations folder. embed.FS can only
// include files in or below the directory of the source file that names
// them. With the SQL and the embed next to each other, `go build` copies
// the migrations into the binary, and the server can migrate a database
// without a migrations folder sitting next to the executable.
package migrations

import "embed"

// Files is every SQL migration in this directory.
//
//go:embed *.sql
var Files embed.FS

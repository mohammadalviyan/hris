// Package migrations embeds the goose SQL migrations so tests (and later
// binaries) can apply them without a path on disk. `make migrate` reads the
// same files from this directory.
package migrations

import "embed"

// FS holds every *.sql migration in this directory.
//
//go:embed *.sql
var FS embed.FS

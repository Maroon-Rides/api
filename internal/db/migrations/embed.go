// Package migrations has the files that `mise run db:diff` writes.
package migrations

import "embed"

//go:embed versions
var FS embed.FS

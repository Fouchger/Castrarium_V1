// Package migrations embeds Castrarium's SQL migration files so they ship inside the binary.
// Forward-only, one file per change — see this package's own README.md and AGENTS.md.
package migrations

import "embed"

// FS embeds everything in this directory; internal/db's runner filters it down to the
// "NNNN_description.sql" files that are actually migrations, skipping README.md and the like.
//
//go:embed *
var FS embed.FS

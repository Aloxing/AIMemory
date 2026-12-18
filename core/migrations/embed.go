// Package migrations embeds the SQL migration files for the AIMemory core
// service so the compiled Windows binary is self-contained.
package migrations

import "embed"

//go:embed *.sql
var Files embed.FS

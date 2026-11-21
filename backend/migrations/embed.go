package migrations

import "embed"

// FS holds the ordered SQL migrations applied by the control plane.
//
//go:embed *.sql
var FS embed.FS

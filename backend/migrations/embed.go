package migrations

import "embed"

// FS holds the ordered SQL migrations compiled into the server binary.
//
//go:embed *.sql
var FS embed.FS

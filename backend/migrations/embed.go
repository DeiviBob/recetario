// Package migrations embebe las migraciones SQL de goose para que los tests
// (y, si hace falta, el servidor) las apliquen sin depender del disco.
package migrations

import "embed"

// FS contiene todos los archivos *.sql de este directorio.
//
//go:embed *.sql
var FS embed.FS

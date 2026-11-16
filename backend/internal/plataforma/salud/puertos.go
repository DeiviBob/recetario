// Package salud responde el healthcheck: la API está viva y la base responde.
package salud

import "context"

// BaseDeDatos es lo que salud necesita de Postgres. Lo cumple postgres.Queries (sqlc).
type BaseDeDatos interface {
	Ping(ctx context.Context) (int32, error)
}

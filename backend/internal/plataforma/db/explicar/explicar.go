// Package explicar es un helper de tests: un ejecutor de sqlc que, antes de cada
// consulta, corre EXPLAIN (ANALYZE, BUFFERS) y guarda el plan. Sirve para medir
// las queries generadas sin repetir su SQL ni el orden de sus parámetros.
package explicar

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Base es lo que necesita: la transacción o el pool donde corren las consultas.
type Base interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Ejecutor implementa el DBTX de sqlc. Planes junta los planes en orden.
type Ejecutor struct {
	Base   Base
	Planes []string
}

// Exec implementa DBTX (sin EXPLAIN: las escrituras no se miden acá).
func (e *Ejecutor) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	return e.Base.Exec(ctx, sql, args...)
}

func (e *Ejecutor) explicar(ctx context.Context, sql string, args ...any) error {
	filas, err := e.Base.Query(ctx, "EXPLAIN (ANALYZE, BUFFERS) "+sql, args...)
	if err != nil {
		return fmt.Errorf("explain: %w", err)
	}
	lineas, err := pgx.CollectRows(filas, pgx.RowTo[string])
	if err != nil {
		return fmt.Errorf("explain: %w", err)
	}
	e.Planes = append(e.Planes, strings.Join(lineas, "\n"))
	return nil
}

// Query implementa DBTX: EXPLAIN ANALYZE y después la consulta real.
func (e *Ejecutor) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	if err := e.explicar(ctx, sql, args...); err != nil {
		return nil, err
	}
	return e.Base.Query(ctx, sql, args...)
}

// QueryRow implementa DBTX: EXPLAIN ANALYZE y después la consulta real.
func (e *Ejecutor) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	if err := e.explicar(ctx, sql, args...); err != nil {
		return filaConError{err}
	}
	return e.Base.QueryRow(ctx, sql, args...)
}

type filaConError struct{ err error }

func (f filaConError) Scan(...any) error { return f.err }

// Tiempo devuelve la línea "Execution Time" de un plan.
func Tiempo(plan string) string {
	for _, l := range strings.Split(plan, "\n") {
		if strings.Contains(l, "Execution Time") {
			return strings.TrimSpace(l)
		}
	}
	return "?"
}

// Milisegundos devuelve el Execution Time de un plan en ms (0 si no lo encuentra).
func Milisegundos(plan string) float64 {
	var ms float64
	if _, err := fmt.Sscanf(strings.TrimPrefix(Tiempo(plan), "Execution Time: "), "%f ms", &ms); err != nil {
		return 0
	}
	return ms
}

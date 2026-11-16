package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"recetario/internal/busqueda"
	"recetario/internal/plataforma/db"
	"recetario/internal/plataforma/db/testdb"
)

// Protección de la Fase 5: cada búsqueda corre con statement_timeout. Se fuerza
// con un plazo de 1 ms y una consulta que duerme.
func TestEnLectura_StatementTimeout(t *testing.T) {
	pool := testdb.Pool(t)
	ctx := t.Context()
	r := NuevoRepositorio(pool, time.Millisecond)
	err := r.EnLectura(ctx, func(ctx context.Context) error {
		_, err := db.Ejecutor(ctx, pool).Exec(ctx, "SELECT pg_sleep(0.2)")
		return err
	})
	if !errors.Is(err, busqueda.ErrTiempoAgotado) {
		t.Fatalf("err = %v, se esperaba ErrTiempoAgotado", err)
	}
	// SET LOCAL no queda pegado en la conexión: fuera de la transacción vuelve el valor normal.
	for range 5 {
		var v string
		if err := pool.QueryRow(ctx, "SHOW statement_timeout").Scan(&v); err != nil || v != "0" {
			t.Fatalf("statement_timeout fuera de la búsqueda = %q, %v", v, err)
		}
	}
	// Y es de solo lectura.
	err = NuevoRepositorio(pool, time.Second).EnLectura(ctx, func(ctx context.Context) error {
		_, err := db.Ejecutor(ctx, pool).Exec(ctx, "CREATE TEMP TABLE x (a int)")
		return err
	})
	if err == nil {
		t.Fatal("la transacción de búsqueda tiene que ser de solo lectura")
	}
}

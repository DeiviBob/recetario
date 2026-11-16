package db_test

import (
	"context"
	"errors"
	"testing"

	"recetario/internal/plataforma/db"
	"recetario/internal/plataforma/db/testdb"
)

func contar(ctx context.Context, t *testing.T, ex db.DBTX, nick string) int {
	t.Helper()
	var n int
	if err := ex.QueryRow(ctx, `SELECT count(*) FROM usuarios WHERE nick = $1`, nick).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestEnTx(t *testing.T) {
	pool := testdb.Pool(t)
	ctx := t.Context()
	insertar := func(ctx context.Context, id, nick string) error {
		_, err := db.Ejecutor(ctx, pool).Exec(ctx, `INSERT INTO usuarios (id, nick) VALUES ($1, $2)`, id, nick)
		return err
	}

	t.Run("commit si fn no falla", func(t *testing.T) {
		err := db.EnTx(ctx, pool, func(ctx context.Context) error {
			return insertar(ctx, "019a0000-0000-7000-8000-0000000000a1", "tx_commit")
		})
		if err != nil {
			t.Fatal(err)
		}
		if contar(ctx, t, pool, "tx_commit") != 1 {
			t.Error("no se guardó")
		}
	})

	t.Run("rollback si fn falla, incluida una tx anidada", func(t *testing.T) {
		errFalla := errors.New("falla")
		err := db.EnTx(ctx, pool, func(ctx context.Context) error {
			if err := insertar(ctx, "019a0000-0000-7000-8000-0000000000a2", "tx_rollback"); err != nil {
				return err
			}
			// Una EnTx anidada reutiliza la misma transacción.
			return db.EnTx(ctx, pool, func(ctx context.Context) error {
				if contar(ctx, t, db.Ejecutor(ctx, pool), "tx_rollback") != 1 {
					t.Error("la tx anidada no ve lo escrito por la externa")
				}
				return errFalla
			})
		})
		if !errors.Is(err, errFalla) {
			t.Fatalf("err = %v", err)
		}
		if contar(ctx, t, pool, "tx_rollback") != 0 {
			t.Error("no hubo rollback")
		}
	})
}

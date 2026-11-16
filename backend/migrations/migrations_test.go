package migrations_test

import (
	"testing"

	"recetario/internal/plataforma/db/testdb"
)

func TestMigracionInicial(t *testing.T) {
	pool := testdb.Pool(t)
	ctx := t.Context()

	t.Run("existe el usuario anonimo sin contraseña", func(t *testing.T) {
		var nick string
		var hashEsNulo bool
		err := pool.QueryRow(ctx,
			`SELECT nick, password_hash IS NULL FROM usuarios WHERE id = '00000000-0000-7000-8000-000000000000'`,
		).Scan(&nick, &hashEsNulo)
		if err != nil {
			t.Fatalf("leer anonimo: %v", err)
		}
		if nick != "anonimo" || !hashEsNulo {
			t.Errorf("nick=%q hashEsNulo=%v", nick, hashEsNulo)
		}
	})

	t.Run("normalizar saca tildes y mayúsculas", func(t *testing.T) {
		var got string
		if err := pool.QueryRow(ctx, `SELECT normalizar('Limón con ÑANDÚ')`).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != "limon con nandu" {
			t.Errorf("normalizar = %q", got)
		}
	})

	t.Run("normalizar es IMMUTABLE (indexable)", func(t *testing.T) {
		var volatilidad string
		if err := pool.QueryRow(ctx, `SELECT provolatile FROM pg_proc WHERE proname = 'normalizar'`).Scan(&volatilidad); err != nil {
			t.Fatal(err)
		}
		if volatilidad != "i" {
			t.Errorf("provolatile = %q, se esperaba 'i'", volatilidad)
		}
	})

	t.Run("el CHECK rechaza nicks con mayúsculas o inválidos", func(t *testing.T) {
		for _, nick := range []string{"Ana", "ab", "juan.perez", "@ana"} {
			_, err := pool.Exec(ctx,
				`INSERT INTO usuarios (id, nick) VALUES ('019a0000-0000-7000-8000-000000000001', $1)`, nick)
			if err == nil {
				t.Errorf("se aceptó el nick %q", nick)
			}
		}
	})

	t.Run("nick único", func(t *testing.T) {
		_, err := pool.Exec(ctx,
			`INSERT INTO usuarios (id, nick) VALUES ('019a0000-0000-7000-8000-000000000002', 'anonimo')`)
		if err == nil {
			t.Error("se aceptó un nick repetido")
		}
	})

	t.Run("existe el índice trigram de nick", func(t *testing.T) {
		var def string
		if err := pool.QueryRow(ctx, `SELECT indexdef FROM pg_indexes WHERE indexname = 'usuarios_nick_trgm'`).Scan(&def); err != nil {
			t.Fatal(err)
		}
		t.Log(def)
	})
}

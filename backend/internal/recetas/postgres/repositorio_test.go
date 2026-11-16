package postgres

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"recetario/internal/plataforma/db/testdb"
)

// TestPlanes_CaminosCalientes verifica que "mis recetas" y "mis tags" usen el
// índice por usuario con un volumen parecido al real (~20 recetas por usuario,
// algunos usuarios con muchas). Deja el EXPLAIN ANALYZE en el log (-v).
func TestPlanes_CaminosCalientes(t *testing.T) {
	pool := testdb.Pool(t)
	ctx := t.Context()

	// Datos propios del test: 2000 usuarios × 20 recetas + uno con 2000.
	_, err := pool.Exec(ctx, `
		WITH u AS (
		  INSERT INTO usuarios (id, nick)
		  SELECT gen_random_uuid(), 'plan_' || substr(md5(random()::text), 1, 12) FROM generate_series(1, 2001)
		  RETURNING id
		), numerados AS (
		  SELECT id, row_number() OVER () AS n FROM u
		)
		INSERT INTO recetas (id, usuario_id, nombre, porciones_base, ingredientes, pasos, observaciones, fotos,
		                     tags, tags_busqueda, nombre_busqueda, ingredientes_busqueda, creada_en, actualizada_en)
		SELECT gen_random_uuid(), numerados.id, 'Receta ' || g, 4, '[]', '[]', '[]', '[]',
		       ARRAY['salsa', 'tag' || (g % 30)], ARRAY['salsa', 'tag' || (g % 30)], 'receta ' || g, '',
		       now() - g * interval '1 minute', now() - g * interval '1 minute'
		FROM numerados, generate_series(1, CASE WHEN numerados.n = 1 THEN 2000 ELSE 20 END) AS g`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "ANALYZE recetas"); err != nil {
		t.Fatal(err)
	}
	var grande uuid.UUID
	if err := pool.QueryRow(ctx, `
		SELECT usuario_id FROM recetas GROUP BY usuario_id ORDER BY count(*) DESC LIMIT 1`).Scan(&grande); err != nil {
		t.Fatal(err)
	}

	explicar := func(nombre, query string, args ...any) string {
		t.Helper()
		filas, err := pool.Query(ctx, "EXPLAIN (ANALYZE, BUFFERS) "+query, args...)
		if err != nil {
			t.Fatalf("%s: %v", nombre, err)
		}
		defer filas.Close()
		var plan []string
		for filas.Next() {
			var linea string
			if err := filas.Scan(&linea); err != nil {
				t.Fatal(err)
			}
			plan = append(plan, linea)
		}
		texto := strings.Join(plan, "\n")
		t.Logf("EXPLAIN ANALYZE %s:\n%s", nombre, texto)
		return texto
	}

	lejos := time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC)
	plan := explicar("mis recetas (primera página)", listarRecetasDeUsuario, grande, lejos, uuid.Max, 21)
	if !strings.Contains(plan, "recetas_usuario_actualizada") || strings.Contains(plan, "Sort") {
		t.Errorf("mis recetas debe recorrer el índice ya ordenado, sin Sort")
	}
	medio := time.Now().Add(-1000 * time.Minute)
	plan = explicar("mis recetas (página del medio)", listarRecetasDeUsuario, grande, medio, uuid.Max, 21)
	if !strings.Contains(plan, "Index Cond") || !strings.Contains(plan, "actualizada_en") {
		t.Errorf("el cursor debe ser condición del índice (keyset), no un filtro")
	}
	plan = explicar("mis tags", tagsDeUsuario, grande, "sa", 10)
	if !strings.Contains(plan, "recetas_usuario") {
		t.Errorf("mis tags debe filtrar por el índice de usuario")
	}
}

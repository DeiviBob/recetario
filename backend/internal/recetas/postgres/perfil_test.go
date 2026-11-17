package postgres

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"recetario/internal/plataforma/db/testdb"
)

// TestPlanes_Perfil verifica los planes de la Fase 6 en recetas (perfil público y
// tarjetas de las colecciones) con ~42k recetas, un tercio públicas, y un usuario con
// 2000. Deja el EXPLAIN ANALYZE en el log (-v).
func TestPlanes_Perfil(t *testing.T) {
	pool := testdb.Pool(t)
	ctx := t.Context()
	prefijo := "perf" + strconv.FormatInt(time.Now().UnixNano()%1e9, 36) + "_"
	_, err := pool.Exec(ctx, `
		WITH u AS (
		  INSERT INTO usuarios (id, nick)
		  SELECT gen_random_uuid(), $1 || substr(md5(random()::text), 1, 12) FROM generate_series(1, 2001)
		  RETURNING id
		), numerados AS (
		  SELECT id, row_number() OVER () AS n FROM u
		)
		INSERT INTO recetas (id, usuario_id, visibilidad, nombre, porciones_base, ingredientes, pasos, observaciones,
		                     fotos, tags, tags_busqueda, nombre_busqueda, ingredientes_busqueda, creada_en, actualizada_en)
		SELECT gen_random_uuid(), numerados.id, CASE WHEN g % 3 = 0 THEN 'publica' ELSE 'privada' END,
		       'Receta ' || g, 4, '[]', '[]', '[]', '[]', '{}', '{}', 'receta ' || g, '',
		       now() - g * interval '1 minute', now() - g * interval '1 minute'
		FROM numerados, generate_series(1, CASE WHEN numerados.n = 1 THEN 2000 ELSE 20 END) AS g`, prefijo)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "ANALYZE recetas"); err != nil {
		t.Fatal(err)
	}
	var grande uuid.UUID
	if err := pool.QueryRow(ctx, `
		SELECT r.usuario_id FROM recetas r JOIN usuarios u ON u.id = r.usuario_id
		WHERE u.nick LIKE $1 || '%' GROUP BY r.usuario_id ORDER BY count(*) DESC LIMIT 1`, prefijo).Scan(&grande); err != nil {
		t.Fatal(err)
	}
	var pagina []uuid.UUID // 50 ids al azar: una página de colección
	filas, err := pool.Query(ctx, `SELECT id FROM recetas ORDER BY random() LIMIT 50`)
	if err != nil {
		t.Fatal(err)
	}
	for filas.Next() {
		var id uuid.UUID
		if err := filas.Scan(&id); err != nil {
			t.Fatal(err)
		}
		pagina = append(pagina, id)
	}
	filas.Close()

	explicar := func(nombre, query string, args ...any) string {
		t.Helper()
		var plan []string
		filas, err := pool.Query(ctx, "EXPLAIN (ANALYZE, BUFFERS) "+query, args...)
		if err != nil {
			t.Fatalf("%s: %v", nombre, err)
		}
		defer filas.Close()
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
	plan := explicar("perfil: recetas públicas (primera página)", listarPublicasDeUsuario, grande, lejos, uuid.Max, 21)
	if !strings.Contains(plan, "recetas_usuario_publica") || strings.Contains(plan, "Sort") {
		t.Errorf("el perfil debe recorrer recetas_usuario_publica ya ordenado, sin Sort")
	}
	medio := time.Now().Add(-1000 * time.Minute)
	plan = explicar("perfil: recetas públicas (página del medio)", listarPublicasDeUsuario, grande, medio, uuid.Max, 21)
	// Páginas siguientes: el cursor acota el índice (Index Cond). Con pocos cientos de
	// públicas por usuario Postgres puede elegir bitmap + top-N Sort, que es más barato.
	if !strings.Contains(plan, "recetas_usuario_publica") || !strings.Contains(plan, "Index Cond") || !strings.Contains(plan, "actualizada_en") {
		t.Errorf("el cursor del perfil debe ser condición de recetas_usuario_publica")
	}
	plan = explicar("perfil: contar públicas", contarPublicasDeUsuario, grande)
	if !strings.Contains(plan, "recetas_usuario_publica") {
		t.Errorf("el conteo del perfil debe usar recetas_usuario_publica")
	}
	plan = explicar("colección: resúmenes visibles (50 ids)", resumenesVisibles, pagina, grande)
	if !strings.Contains(plan, "recetas_pkey") {
		t.Errorf("las tarjetas de una colección deben buscarse por PK")
	}
}

package postgres

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"recetario/internal/plataforma/db/testdb"
)

// TestPlanes_Media verifica los planes de la limpieza y de asociar/desasociar con
// ~40k recetas y ~120k fotos (3 por receta) + 2000 sin receta. Las queries que
// escriben corren en una transacción que se deshace. EXPLAIN ANALYZE en el log (-v).
func TestPlanes_Media(t *testing.T) {
	pool := testdb.Pool(t)
	ctx := t.Context()
	prefijo := "med" + strconv.FormatInt(time.Now().UnixNano()%1e9, 36) + "_"

	if _, err := pool.Exec(ctx, `
		WITH u AS (
		  INSERT INTO usuarios (id, nick)
		  SELECT gen_random_uuid(), $1 || substr(md5(random()::text), 1, 12) FROM generate_series(1, 2000)
		  RETURNING id
		), r AS (
		  INSERT INTO recetas (id, usuario_id, nombre, porciones_base, ingredientes, pasos, observaciones, fotos,
		                       tags, tags_busqueda, nombre_busqueda, ingredientes_busqueda, creada_en, actualizada_en)
		  SELECT gen_random_uuid(), u.id, 'R', 1, '[]', '[]', '[]', '[]', '{}', '{}', 'r', '', now(), now()
		  FROM u, generate_series(1, 20)
		  RETURNING id, usuario_id
		)
		INSERT INTO media (id, usuario_id, receta_id, clave_miniatura, clave_pantalla, ancho, alto, bytes, creado_en, asociado_en)
		SELECT gen_random_uuid(), r.usuario_id, r.id, 'm' || g, 'p' || g, 10, 10, 10, now() - interval '10 days', now() - interval '10 days'
		FROM r, LATERAL (SELECT r.id::text || '-' || n AS g FROM generate_series(1, 3) n) x`, prefijo); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO media (id, usuario_id, clave_miniatura, clave_pantalla, ancho, alto, bytes, creado_en)
		SELECT gen_random_uuid(), (SELECT id FROM usuarios WHERE nick LIKE $1 || '%' LIMIT 1), 'hm' || g, 'hp' || g, 10, 10, 10,
		       now() - g * interval '1 minute'
		FROM generate_series(1, 2000) AS g`, prefijo); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "ANALYZE media"); err != nil {
		t.Fatal(err)
	}
	var receta, usuario uuid.UUID
	var ids []uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT receta_id, usuario_id, array_agg(id) FROM media
		WHERE receta_id IS NOT NULL GROUP BY receta_id, usuario_id LIMIT 1`).Scan(&receta, &usuario, &ids); err != nil {
		t.Fatal(err)
	}

	explicar := func(nombre, query string, args ...any) string {
		t.Helper()
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		filas, err := tx.Query(ctx, "EXPLAIN (ANALYZE, BUFFERS) "+query, args...)
		if err != nil {
			t.Fatalf("%s: %v", nombre, err)
		}
		var plan []string
		for filas.Next() {
			var linea string
			if err := filas.Scan(&linea); err != nil {
				t.Fatal(err)
			}
			plan = append(plan, linea)
		}
		filas.Close()
		texto := strings.Join(plan, "\n")
		t.Logf("EXPLAIN ANALYZE %s:\n%s", nombre, texto)
		return texto
	}

	plan := explicar("huérfanas (limpieza)", mediaHuerfanas, time.Now().Add(-24*time.Hour), 500)
	if !strings.Contains(plan, "media_huerfanas") {
		t.Errorf("la limpieza debe usar el índice parcial media_huerfanas")
	}
	plan = explicar("desasociar (fotos quitadas)", desasociarMedia, time.Now(), receta, ids[:1])
	if !strings.Contains(plan, "media_receta") {
		t.Errorf("desasociar debe usar media_receta")
	}
	plan = explicar("asociar", asociarMedia, receta, time.Now(), ids, usuario)
	if !strings.Contains(plan, "media_pkey") {
		t.Errorf("asociar debe buscar por PK")
	}
	var huerfana uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT id FROM media WHERE receta_id IS NULL AND clave_pantalla LIKE 'hp%' LIMIT 1`).Scan(&huerfana); err != nil {
		t.Fatal(err)
	}
	plan = explicar("borrar (limpieza, ¿la clave sigue en uso?)", borrarMedia, huerfana)
	if !strings.Contains(plan, "media_clave_pantalla") || !strings.Contains(plan, "media_pkey") {
		t.Errorf("borrar debe usar la PK y media_clave_pantalla")
	}
	nuevos := make([]uuid.UUID, len(ids))
	for i := range nuevos {
		nuevos[i] = uuid.Must(uuid.NewV7())
	}
	plan = explicar("duplicar (copia de receta)", duplicarMedia, usuario, time.Now(), ids, nuevos, receta)
	if strings.Contains(plan, "Seq Scan on media") || !strings.Contains(plan, "media_receta") && !strings.Contains(plan, "media_pkey") {
		t.Errorf("duplicar debe buscar las originales por media_receta o la PK")
	}
}

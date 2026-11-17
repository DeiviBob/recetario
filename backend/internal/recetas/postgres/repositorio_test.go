package postgres

import (
	"strconv"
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

// TestPlanes_Referencias verifica los planes de la Fase 3 con ~42k recetas: un
// "caldo base" público que usan 5000 recetas y un grafo de referencias al azar
// (2 por receta) para el recorrido de ciclos. Deja el EXPLAIN ANALYZE en el log (-v).
func TestPlanes_Referencias(t *testing.T) {
	pool := testdb.Pool(t)
	ctx := t.Context()
	// Prefijo de esta corrida: la base de test es compartida (y -count=N repite el test).
	prefijo := "ref" + strconv.FormatInt(time.Now().UnixNano()%1e9, 36) + "_"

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
		       'Receta ' || g || ' ' || substr(md5(numerados.n || '-' || g), 1, 8), 4, '[]', '[]', '[]', '[]',
		       '{}', '{}', 'receta ' || g || ' ' || substr(md5(numerados.n || '-' || g), 1, 8), '',
		       now() - g * interval '1 minute', now() - g * interval '1 minute'
		FROM numerados, generate_series(1, CASE WHEN numerados.n = 1 THEN 2000 ELSE 20 END) AS g`, prefijo)
	if err != nil {
		t.Fatal(err)
	}
	var caldo, grande uuid.UUID
	if err := pool.QueryRow(ctx, `
		SELECT r.usuario_id FROM recetas r JOIN usuarios u ON u.id = r.usuario_id
		WHERE u.nick LIKE $1 || '%' GROUP BY r.usuario_id ORDER BY count(*) DESC LIMIT 1`, prefijo).Scan(&grande); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `
		UPDATE recetas SET visibilidad = 'publica', nombre = 'Caldo base', nombre_busqueda = 'caldo base'
		WHERE id = (SELECT id FROM recetas WHERE usuario_id = $1 ORDER BY id LIMIT 1) RETURNING id`, grande).Scan(&caldo); err != nil {
		t.Fatal(err)
	}
	// 5000 recetas usan el caldo; cada receta usa 2 al azar (grafo para los ciclos).
	if _, err := pool.Exec(ctx, `
		INSERT INTO receta_referencias (receta_id, referenciada_id)
		SELECT id, $1 FROM recetas WHERE id <> $1 ORDER BY random() LIMIT 5000
		ON CONFLICT DO NOTHING`, caldo); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		WITH r AS (SELECT id, row_number() OVER (ORDER BY random()) AS n, count(*) OVER () AS total FROM recetas)
		INSERT INTO receta_referencias (receta_id, referenciada_id)
		SELECT a.id, b.id FROM r a CROSS JOIN generate_series(1, 2) AS k JOIN r b ON b.n = (a.n * 7 + k) % a.total + 1
		WHERE a.id <> b.id
		ON CONFLICT DO NOTHING`); err != nil {
		t.Fatal(err)
	}
	for _, tabla := range []string{"recetas", "receta_referencias"} {
		if _, err := pool.Exec(ctx, "ANALYZE "+tabla); err != nil {
			t.Fatal(err)
		}
	}
	var alguna uuid.UUID
	var nombre string
	if err := pool.QueryRow(ctx, `
		SELECT id, nombre_busqueda FROM recetas WHERE visibilidad = 'publica' AND id <> $1 ORDER BY id LIMIT 1`, caldo).
		Scan(&alguna, &nombre); err != nil {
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

	plan := explicar("usada en (caldo con 5000)", usadaEnPagina, caldo, uuid.Max, grande, 21)
	if !strings.Contains(plan, "receta_referencias_referenciada") || strings.Contains(plan, "Sort") {
		t.Errorf("usada en debe recorrer receta_referencias_referenciada en orden (keyset), sin Sort")
	}
	plan = explicar("contar usada en (R7)", contarUsadaEn, caldo, uuid.Nil, grande, 1001)
	if !strings.Contains(plan, "receta_referencias_referenciada") {
		t.Errorf("el conteo de R7 debe usar receta_referencias_referenciada")
	}
	plan = explicar("usada en visibles (409)", usadaEnVisibles, caldo, uuid.Nil, grande, 20)
	if !strings.Contains(plan, "receta_referencias_referenciada") {
		t.Errorf("la lista del 409 debe usar receta_referencias_referenciada")
	}
	plan = explicar("ciclo desde una receta", cicloDesde, alguna)
	if !strings.Contains(plan, "receta_referencias_pkey") {
		t.Errorf("cada salto del ciclo debe usar la PK de receta_referencias")
	}
	plan = explicar("visibles para", visiblesPara, []uuid.UUID{caldo, alguna}, grande)
	if !strings.Contains(plan, "recetas_pkey") {
		t.Errorf("visibles para debe buscar por PK")
	}
	// Como la corre el repositorio (ReferenciablesPublicas): bitmap scan forzado en la transacción.
	explicarForzado := func(nombre, query string, args ...any) string {
		t.Helper()
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		for _, set := range []string{"SET LOCAL enable_indexscan = off", "SET LOCAL enable_seqscan = off"} {
			if _, err := tx.Exec(ctx, set); err != nil {
				t.Fatal(err)
			}
		}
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
	plan = explicarForzado("referenciables (q largo, bitmap como en el repositorio)", referenciablesPublicasIndice, nombre[len(nombre)-8:], grande, uuid.Nil, 10)
	if !strings.Contains(plan, "recetas_nombre_trgm_publica") {
		t.Errorf("referenciables con q largo debe usar el índice trigram")
	}
	plan = explicar("referenciables propias (q corto)", referenciablesPropias, grande, uuid.Nil, "re", 10)
	if !strings.Contains(plan, "recetas_usuario") {
		t.Errorf("referenciables propias debe usar el índice por usuario")
	}
}

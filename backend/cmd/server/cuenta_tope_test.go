package main

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"recetario/internal/plataforma/db/testdb"
)

// Tope de 5000 recetas por usuario (ARQUITECTURA §5 y §13.30) y cuánto tarda borrar
// una cuenta que llegó al tope (criterio: < 4 s).

// insertarRecetas agrega n recetas de usuario por SQL, con contenido parecido al real
// (8 ingredientes, 5 pasos, 3 tags, columnas de búsqueda) para que cada UPDATE del
// borrado toque todos los índices como en producción. Una de cada dos es pública.
func insertarRecetas(t *testing.T, pool *pgxpool.Pool, usuario uuid.UUID, n int) {
	t.Helper()
	_, err := pool.Exec(t.Context(), `
		INSERT INTO recetas (id, usuario_id, visibilidad, nombre, porciones_base, ingredientes, pasos, observaciones,
		                     fotos, tags, tags_busqueda, nombre_busqueda, ingredientes_busqueda, creada_en, actualizada_en)
		SELECT gen_random_uuid(), $1, CASE WHEN g % 2 = 0 THEN 'publica' ELSE 'privada' END,
		       'Salsa de tomate número ' || g, 4,
		       (SELECT jsonb_agg(jsonb_build_object('id', gen_random_uuid(), 'orden', i - 1, 'nombre', 'ingrediente ' || i || ' cebolla',
		                                            'cantidad', i * 10, 'unidad', 'g', 'nota', null)) FROM generate_series(1, 8) i),
		       (SELECT jsonb_agg(jsonb_build_object('id', gen_random_uuid(), 'orden', i - 1, 'texto', repeat('Picar y rehogar. ', 10)))
		          FROM generate_series(1, 5) i),
		       '[]', '[]', ARRAY['salsa', 'tomate', 'tag-' || (g % 50)], ARRAY['salsa', 'tomate', 'tag-' || (g % 50)],
		       'salsa de tomate numero ' || g, 'ingrediente cebolla ajo tomate pimienta',
		       now() - g * interval '1 minute', now() - g * interval '1 minute'
		FROM generate_series(1, $2::int) g`, usuario, n)
	if err != nil {
		t.Fatal(err)
	}
}

func TestPuntaAPunta_TopeDeRecetas(t *testing.T) {
	p := nuevaPila(t)
	pool := testdb.Pool(t)
	ana := p.registrarCuenta()
	anaID := idDeNick(t, pool, ana.nick)
	insertarRecetas(t, pool, anaID, 4999)
	// Una borrada no cuenta.
	if _, err := pool.Exec(t.Context(), `UPDATE recetas SET eliminado_en = now()
		WHERE id = (SELECT id FROM recetas WHERE usuario_id = $1 LIMIT 1)`, anaID); err != nil {
		t.Fatal(err)
	}
	if r := p.json(http.MethodPost, "/recetas", recetaBusqueda("La 4999", nil, nil), ana.token); r.status != http.StatusCreated {
		t.Fatalf("la 4999: %d %s", r.status, r.cuerpo)
	}
	// Con 4999 vigentes, dos altas a la vez: una entra (5000) y la otra no.
	var r1, r2 resp
	enParalelo(
		func() { r1 = p.json(http.MethodPost, "/recetas", recetaBusqueda("Una", nil, nil), ana.token) },
		func() { r2 = p.json(http.MethodPost, "/recetas", recetaBusqueda("Otra", nil, nil), ana.token) },
	)
	estados := []int{r1.status, r2.status}
	slices.Sort(estados)
	if !slices.Equal(estados, []int{http.StatusCreated, http.StatusUnprocessableEntity}) {
		t.Fatalf("altas en paralelo: %d %s / %d %s", r1.status, r1.cuerpo, r2.status, r2.cuerpo)
	}
	r := p.json(http.MethodPost, "/recetas", recetaBusqueda("La 5001", nil, nil), ana.token)
	if r.status != http.StatusUnprocessableEntity || !strings.Contains(string(r.cuerpo), `"campo":"recetas","codigo":"demasiadas_recetas"`) {
		t.Errorf("la 5001: %d %s", r.status, r.cuerpo)
	}
	var vigentes int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM recetas WHERE usuario_id = $1 AND eliminado_en IS NULL`, anaID).Scan(&vigentes); err != nil {
		t.Fatal(err)
	}
	if vigentes != 5000 {
		t.Errorf("vigentes = %d, se esperaba 5000", vigentes)
	}
}

// Borrar una cuenta con 5000 recetas (2500 públicas), fotos y referencias. Deja en el log
// (-v) el tiempo y el EXPLAIN ANALYZE de cada sentencia del borrado.
func TestPuntaAPunta_EliminarCuentaGrandeTiempo(t *testing.T) {
	if testing.Short() {
		t.Skip("carga: se salta con -short")
	}
	p := nuevaPila(t)
	pool := testdb.Pool(t)
	ctx := t.Context()

	preparar := func() (cuenta, uuid.UUID) {
		c := p.registrarCuenta()
		id := idDeNick(t, pool, c.nick)
		insertarRecetas(t, pool, id, 5000)
		// 2000 fotos (una cada dos públicas y privadas alternadas), 1000 referencias y 50 colecciones.
		if _, err := pool.Exec(ctx, `
			INSERT INTO media (id, usuario_id, receta_id, clave_miniatura, clave_pantalla, ancho, alto, bytes, creado_en, asociado_en)
			SELECT gen_random_uuid(), $1, r.id, 'xx/m.jpg', 'xx/p.jpg', 800, 600, 50000, now(), now()
			FROM (SELECT id FROM recetas WHERE usuario_id = $1 ORDER BY id LIMIT 2000) r`, id); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `
			INSERT INTO receta_referencias (receta_id, referenciada_id)
			SELECT a.id, b.id FROM
			  (SELECT id, row_number() OVER (ORDER BY id) n FROM recetas WHERE usuario_id = $1) a
			  JOIN (SELECT id, row_number() OVER (ORDER BY id DESC) n FROM recetas WHERE usuario_id = $1) b ON a.n = b.n
			WHERE a.n <= 1000 AND a.id <> b.id`, id); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `
			INSERT INTO colecciones (id, usuario_id, nombre, creada_en, actualizada_en)
			SELECT gen_random_uuid(), $1, 'Colección ' || g, now(), now() FROM generate_series(1, 50) g`, id); err != nil {
			t.Fatal(err)
		}
		return c, id
	}
	// Relleno: 2000 usuarios × 20 recetas, para que la cuenta grande sea una parte chica
	// de la tabla (en una base de 2M recetas, 5000 son el 0,25 %) y los planes sean los reales.
	if _, err := pool.Exec(ctx, `
		WITH u AS (
		  INSERT INTO usuarios (id, nick)
		  SELECT gen_random_uuid(), 'relleno_' || substr(md5(random()::text), 1, 12) FROM generate_series(1, 2000)
		  RETURNING id
		)
		INSERT INTO recetas (id, usuario_id, visibilidad, nombre, porciones_base, ingredientes, pasos, observaciones, fotos,
		                     tags, tags_busqueda, nombre_busqueda, ingredientes_busqueda, creada_en, actualizada_en)
		SELECT gen_random_uuid(), u.id, 'publica', 'Relleno ' || g, 4, '[]', '[]', '[]', '[]', '{}', '{}', 'relleno ' || g, '', now(), now()
		FROM u, generate_series(1, 20) g`); err != nil {
		t.Fatal(err)
	}
	medida, medidaID := preparar()
	_, explicadaID := preparar()
	for _, tabla := range []string{"recetas", "media", "colecciones", "sesiones"} {
		if _, err := pool.Exec(ctx, "ANALYZE "+tabla); err != nil {
			t.Fatal(err)
		}
	}

	// Planes de cada sentencia del borrado (el mismo SQL que recetas/, media/, colecciones/
	// y usuarios/postgres/queries.sql), en una transacción que se deshace.
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	sentencias := []struct{ nombre, sql string }{
		{"bloquear usuario", `SELECT password_hash FROM usuarios WHERE id = $1 AND eliminado_en IS NULL FOR UPDATE`},
		{"bloquear recetas", `SELECT id FROM recetas WHERE (usuario_id = $1 AND eliminado_en IS NULL) OR basada_en_usuario_id = $1 ORDER BY id FOR UPDATE`},
		// TransferirMedia recibe los ids que devuelve "anonimizar públicas"; acá, los mismos por subconsulta.
		{"transferir media", `UPDATE media SET usuario_id = '00000000-0000-7000-8000-000000000000' WHERE receta_id = ANY (ARRAY(SELECT id FROM recetas WHERE usuario_id = $1 AND eliminado_en IS NULL AND visibilidad = 'publica'))`},
		{"anonimizar públicas", `UPDATE recetas SET usuario_id = '00000000-0000-7000-8000-000000000000' WHERE usuario_id = $1 AND eliminado_en IS NULL AND visibilidad = 'publica' RETURNING id`},
		{"basada en", `UPDATE recetas SET basada_en_usuario_id = '00000000-0000-7000-8000-000000000000' WHERE basada_en_usuario_id = $1`},
		{"borrar el resto", `UPDATE recetas SET eliminado_en = now() WHERE usuario_id = $1 AND eliminado_en IS NULL`},
		{"liberar media", `UPDATE media SET receta_id = NULL, asociado_en = now() WHERE usuario_id = $1 AND receta_id IS NOT NULL`},
		{"borrar colecciones", `UPDATE colecciones SET eliminado_en = now() WHERE usuario_id = $1 AND eliminado_en IS NULL`},
		{"marcar usuario", `UPDATE usuarios SET eliminado_en = now(), password_hash = NULL WHERE id = $1`},
		{"borrar sesiones", `DELETE FROM sesiones WHERE usuario_id = $1`},
	}
	for _, s := range sentencias {
		filas, err := tx.Query(ctx, "EXPLAIN (ANALYZE, BUFFERS) "+s.sql, explicadaID)
		if err != nil {
			t.Fatalf("%s: %v", s.nombre, err)
		}
		var plan []string
		for filas.Next() {
			var l string
			if err := filas.Scan(&l); err != nil {
				t.Fatal(err)
			}
			plan = append(plan, l)
		}
		filas.Close()
		texto := strings.Join(plan, "\n")
		t.Logf("%s:\n%s", s.nombre, texto)
		// En las tablas chicas del test (colecciones, sesiones) el Seq Scan es lo que elige
		// Postgres con razón; las que importan son las grandes.
		if strings.Contains(texto, "Seq Scan on recetas") || strings.Contains(texto, "Seq Scan on media") {
			t.Errorf("%s recorre la tabla entera", s.nombre)
		}
	}
	_ = tx.Rollback(ctx)

	inicio := time.Now()
	r := p.eliminarCuenta(medida.token, contrasenaTest, true)
	duracion := time.Since(inicio)
	if r.status != http.StatusNoContent {
		t.Fatalf("eliminar: %d %s", r.status, r.cuerpo)
	}
	t.Logf("borrado de una cuenta con 5000 recetas (2500 públicas), 2000 fotos, 50 colecciones: %v", duracion)
	if duracion > 4*time.Second {
		t.Errorf("el borrado tardó %v (criterio: < 4 s)", duracion)
	}
	var anonimizadas, borradas int
	if err := pool.QueryRow(ctx, `SELECT
	    (SELECT count(*) FROM recetas WHERE usuario_id = '00000000-0000-7000-8000-000000000000' AND nombre LIKE 'Salsa de tomate número %'
	       AND id IN (SELECT receta_id FROM media WHERE usuario_id = '00000000-0000-7000-8000-000000000000')),
	    (SELECT count(*) FROM recetas WHERE usuario_id = $1 AND eliminado_en IS NOT NULL)`, medidaID).Scan(&anonimizadas, &borradas); err != nil {
		t.Fatal(err)
	}
	if borradas != 2500 || anonimizadas < 1 {
		t.Errorf("borradas = %d (se esperaban 2500), públicas con foto anonimizadas = %d", borradas, anonimizadas)
	}
}

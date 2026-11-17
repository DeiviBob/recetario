package postgres

import (
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"recetario/internal/plataforma/db/testdb"
)

// TestPlanes_Colecciones verifica los planes de la Fase 6 con 2000 usuarios × 3
// colecciones (un tercio públicas) más uno con 100 (el tope), y colecciones de 20
// recetas salvo una de 500. Deja el EXPLAIN ANALYZE en el log (-v).
func TestPlanes_Colecciones(t *testing.T) {
	pool := testdb.Pool(t)
	ctx := t.Context()
	prefijo := "pcol" + strconv.FormatInt(time.Now().UnixNano()%1e9, 36) + "_"
	_, err := pool.Exec(ctx, `
		WITH u AS (
		  INSERT INTO usuarios (id, nick)
		  SELECT gen_random_uuid(), $1 || substr(md5(random()::text), 1, 12) FROM generate_series(1, 2001)
		  RETURNING id
		), numerados AS (
		  SELECT id, row_number() OVER () AS n FROM u
		)
		INSERT INTO colecciones (id, usuario_id, nombre, visibilidad, cantidad_recetas, creada_en, actualizada_en)
		SELECT gen_random_uuid(), numerados.id, 'Colección ' || g, CASE WHEN g % 3 = 0 THEN 'publica' ELSE 'privada' END,
		       CASE WHEN numerados.n = 1 AND g = 1 THEN 500 ELSE 20 END,
		       now() - g * interval '1 minute', now() - g * interval '1 minute'
		FROM numerados, generate_series(1, CASE WHEN numerados.n = 1 THEN 100 ELSE 3 END) AS g`, prefijo)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO coleccion_recetas (coleccion_id, receta_id, orden, agregada_en)
		SELECT c.id, gen_random_uuid(), g - 1, now()
		FROM colecciones c JOIN usuarios u ON u.id = c.usuario_id, generate_series(1, c.cantidad_recetas) AS g
		WHERE u.nick LIKE $1 || '%'`, prefijo); err != nil {
		t.Fatal(err)
	}
	for _, tabla := range []string{"colecciones", "coleccion_recetas"} {
		if _, err := pool.Exec(ctx, "ANALYZE "+tabla); err != nil {
			t.Fatal(err)
		}
	}
	var grande, llena uuid.UUID
	var unaReceta uuid.UUID
	if err := pool.QueryRow(ctx, `
		SELECT c.usuario_id, c.id FROM colecciones c JOIN usuarios u ON u.id = c.usuario_id
		WHERE u.nick LIKE $1 || '%' AND c.cantidad_recetas = 500`, prefijo).Scan(&grande, &llena); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT receta_id FROM coleccion_recetas WHERE coleccion_id = $1 AND orden = 250`, llena).Scan(&unaReceta); err != nil {
		t.Fatal(err)
	}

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
	sinSort := func(nombre, plan, indice string) {
		t.Helper()
		if !strings.Contains(plan, indice) || strings.Contains(plan, "Sort") {
			t.Errorf("%s: se esperaba %s ya ordenado, sin Sort", nombre, indice)
		}
	}
	// acotado: un usuario tiene como mucho 100 colecciones, así que Postgres puede elegir
	// bitmap + Sort de esas pocas filas (es más barato que recorrer el índice en orden).
	// Se exige el índice por usuario y un tiempo chico.
	acotado := func(nombre, plan, indice string) {
		t.Helper()
		if !strings.Contains(plan, indice) || tiempoMs(t, plan) > 5 {
			t.Errorf("%s: se esperaba %s y menos de 5 ms", nombre, indice)
		}
	}

	lejos := time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC)
	plan := explicar("mis colecciones con contieneReceta (100)", listarColeccionesDeUsuario, unaReceta, grande, lejos, uuid.Max, 101)
	acotado("mis colecciones", plan, "colecciones_usuario_actualizada")
	if !strings.Contains(plan, "coleccion_recetas_pkey") {
		t.Errorf("contieneReceta debe usar la PK de coleccion_recetas")
	}
	plan = explicar("perfil: colecciones públicas", listarPublicasDeUsuario, grande, lejos, uuid.Max, 21)
	acotado("perfil", plan, "colecciones_usuario_publica")
	plan = explicar("perfil: contar colecciones públicas", contarPublicasDeUsuario, grande)
	if !strings.Contains(plan, "colecciones_usuario_publica") {
		t.Errorf("el conteo del perfil debe usar colecciones_usuario_publica")
	}
	plan = explicar("tope de colecciones por usuario", contarColeccionesDeUsuario, grande)
	if !strings.Contains(plan, "colecciones_usuario_actualizada") {
		t.Errorf("el tope debe contar por colecciones_usuario_actualizada")
	}
	plan = explicar("ítems (primera página)", listarItems, llena, -1, 51)
	sinSort("ítems", plan, "coleccion_recetas_orden")
	plan = explicar("ítems (página del medio)", listarItems, llena, 250, 51)
	if !strings.Contains(plan, "Index Cond") || strings.Contains(plan, "Sort") {
		t.Errorf("el cursor de los ítems debe ser condición del índice")
	}
	plan = explicar("¿ya está? (orden de la receta)", ordenDeReceta, llena, unaReceta)
	if !strings.Contains(plan, "coleccion_recetas_pkey") {
		t.Errorf("OrdenDeReceta debe usar la PK")
	}

	// Escrituras en una transacción que se deshace: mover y compactar en la colección de 500.
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	for _, c := range []struct {
		nombre, query string
		args          []any
	}{
		{"mover de 250 a 0 (desplaza 251 filas)", moverItem, []any{unaReceta, 0, 250, llena}},
		{"compactar desde 100", compactarOrden, []any{llena, 100}},
	} {
		filas, err := tx.Query(ctx, "EXPLAIN (ANALYZE, BUFFERS) "+c.query, c.args...)
		if err != nil {
			t.Fatalf("%s: %v", c.nombre, err)
		}
		var plan []string
		for filas.Next() {
			var linea string
			_ = filas.Scan(&linea)
			plan = append(plan, linea)
		}
		filas.Close()
		texto := strings.Join(plan, "\n")
		t.Logf("EXPLAIN ANALYZE %s:\n%s", c.nombre, texto)
		if !strings.Contains(texto, "coleccion_recetas_orden") && !strings.Contains(texto, "coleccion_recetas_pkey") {
			t.Errorf("%s: debe usar un índice de la colección", c.nombre)
		}
	}
}

var reTiempo = regexp.MustCompile(`Execution Time: ([0-9.]+) ms`)

func tiempoMs(t *testing.T, plan string) float64 {
	t.Helper()
	m := reTiempo.FindStringSubmatch(plan)
	if m == nil {
		t.Fatalf("plan sin Execution Time:\n%s", plan)
	}
	v, err := strconv.ParseFloat(m[1], 64)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

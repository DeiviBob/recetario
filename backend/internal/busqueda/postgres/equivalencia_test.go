package postgres

import (
	"context"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"recetario/internal/busqueda"
	"recetario/internal/plataforma/db"
	"recetario/internal/plataforma/db/testdb"
	"recetario/internal/plataforma/limite"
)

// contador cuenta qué queries de nivel corrieron (para saber qué camino se usó).
type contador struct {
	base            db.DBTX
	ventana, indice *atomic.Int64
}

func (c contador) contar(sql string) {
	switch {
	case strings.Contains(sql, "Ventana :many"):
		c.ventana.Add(1)
	case strings.Contains(sql, "Indice :many"), strings.Contains(sql, "TagPublicas :many"):
		c.indice.Add(1)
	}
}

func (c contador) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	return c.base.Exec(ctx, sql, args...)
}

func (c contador) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	c.contar(sql)
	return c.base.Query(ctx, sql, args...)
}

func (c contador) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	c.contar(sql)
	return c.base.QueryRow(ctx, sql, args...)
}

type autoresEq struct{}

func (autoresEq) NicksDe(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	out := map[uuid.UUID]string{}
	for _, id := range ids {
		out[id] = "x"
	}
	return out, nil
}

// TestEquivalencia_VentanaEIndice: la ventana (las públicas más nuevas) y el
// camino por GIN tienen que devolver exactamente los mismos ids en el mismo orden,
// para varias consultas y las páginas 1 a 10. Bordes: una palabra con 19, 20 y 21
// coincidencias dentro de las 3000 más nuevas (la página 1 pide 21: con 21 alcanza
// la ventana, con 19 o 20 se pasa al índice) y otra cuya última coincidencia de
// la ventana es justo la 3000.ª pública, con más afuera.
func TestEquivalencia_VentanaEIndice(t *testing.T) {
	pool := testdb.Pool(t)
	ctx := t.Context()
	for _, q := range []string{"DELETE FROM receta_referencias", "DELETE FROM media", "DELETE FROM recetas"} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	dueno := uuid.Must(uuid.NewV7())
	if _, err := pool.Exec(ctx, "INSERT INTO usuarios (id, nick) VALUES ($1, $2)", dueno, "eq_"+dueno.String()[30:]); err != nil {
		t.Fatal(err)
	}
	// 6000 recetas: 3 de cada 4 públicas; de a pares con la misma fecha (desempate por id).
	if _, err := pool.Exec(ctx, `
		INSERT INTO recetas (id, usuario_id, visibilidad, nombre, porciones_base, ingredientes, pasos, observaciones, fotos,
		                     tags, tags_busqueda, nombre_busqueda, ingredientes_busqueda, creada_en, actualizada_en)
		SELECT gen_random_uuid(), $1, CASE WHEN g % 4 = 0 THEN 'privada' ELSE 'publica' END, x.nombre, 2,
		       '[]', '[]', '[]', '[]', x.tags, x.tags, normalizar(x.nombre), x.ings,
		       now() - interval '1 day' + (g / 2) * interval '1 second', now() - interval '1 day' + (g / 2) * interval '1 second'
		FROM generate_series(1, 6000) AS g,
		LATERAL (SELECT
		  CASE WHEN g IN (10, 500, 900) THEN 'Kiveve de la abuela'
		       ELSE (ARRAY['Pollo al horno', 'Salsa de tomate', 'Tarta de verdura', 'Pollo con papas',
		                   'Guiso de lentejas', 'Ensalada', 'Torta de chocolate'])[g % 7 + 1] END AS nombre,
		  CASE g % 5 WHEN 0 THEN ARRAY['vegetariano'] WHEN 1 THEN ARRAY['pollo'] WHEN 2 THEN ARRAY['salsa', 'tomate']
		              WHEN 3 THEN ARRAY[]::text[] ELSE ARRAY['postre'] END AS tags,
		  CASE WHEN g % 3 = 0 THEN 'tomate cebolla' ELSE 'harina' END AS ings) AS x`, dueno); err != nil {
		t.Fatal(err)
	}
	// Bordes: se renombran públicas por su puesto en el orden de la ventana (1 = la más nueva).
	renombrar := func(palabra string, desde, hasta int) {
		t.Helper()
		if _, err := pool.Exec(ctx, `
			WITH puesto AS (
			  SELECT id, row_number() OVER (ORDER BY actualizada_en DESC, id DESC) AS n
			  FROM recetas WHERE eliminado_en IS NULL AND visibilidad = 'publica')
			UPDATE recetas r SET nombre = $1 || ' especial', nombre_busqueda = normalizar($1 || ' especial'),
			                     tags = '{}', tags_busqueda = '{}', ingredientes_busqueda = 'agua'
			FROM puesto p WHERE r.id = p.id AND p.n BETWEEN $2 AND $3`, palabra, desde, hasta); err != nil {
			t.Fatal(err)
		}
	}
	renombrar("bordeuno", 100, 118)  // 19 dentro de la ventana
	renombrar("bordedos", 200, 219)  // 20
	renombrar("bordetres", 300, 320) // 21
	for _, p := range []string{"bordeuno", "bordedos", "bordetres"} {
		off := map[string]int{"bordeuno": 3500, "bordedos": 3600, "bordetres": 3700}[p]
		renombrar(p, off, off+14) // y 15 más viejas, fuera de la ventana
	}
	renombrar("frontera", 2981, 3001) // 20 dentro (la última, justo la 3000.ª) y 1 afuera
	// #tag (Fase 9): el mismo borde con tags, y uno raro y viejo (solo por el índice).
	etiquetar := func(tag string, desde, hasta int) {
		t.Helper()
		if _, err := pool.Exec(ctx, `
			WITH puesto AS (
			  SELECT id, row_number() OVER (ORDER BY actualizada_en DESC, id DESC) AS n
			  FROM recetas WHERE eliminado_en IS NULL AND visibilidad = 'publica')
			UPDATE recetas r SET tags = ARRAY[$1], tags_busqueda = ARRAY[$1]
			FROM puesto p WHERE r.id = p.id AND p.n BETWEEN $2 AND $3`, tag, desde, hasta); err != nil {
			t.Fatal(err)
		}
	}
	etiquetar("tagborde", 400, 418) // 19 en la ventana
	etiquetar("tagborde", 3800, 3814)
	etiquetar("tagvecino", 500, 520) // 21 en la ventana
	etiquetar("tagraro", 3900, 3902) // 3, fuera de la ventana
	if _, err := pool.Exec(ctx, "ANALYZE recetas"); err != nil {
		t.Fatal(err)
	}

	var ventanas, indices atomic.Int64
	nuevoSvc := func(soloIndice bool) *busqueda.Servicio {
		r := NuevoRepositorio(pool, 5*time.Second)
		r.soloIndice = soloIndice
		r.envolver = func(d db.DBTX) db.DBTX { return contador{base: d, ventana: &ventanas, indice: &indices} }
		return busqueda.NuevoServicio(r, autoresEq{}, limite.SinLimite{})
	}
	rapido, porIndice := nuevoSvc(false), nuevoSvc(true)

	buscar := func(svc *busqueda.Servicio, q string, pagina int) ([]uuid.UUID, bool) {
		t.Helper()
		p, err := svc.Recetas(ctx, "1", q, pagina)
		if err != nil {
			t.Fatalf("%q página %d: %v", q, pagina, err)
		}
		ids := make([]uuid.UUID, len(p.Recetas))
		for i, r := range p.Recetas {
			ids[i] = r.ID
		}
		return ids, p.HaySiguiente
	}

	consultas := []string{"pollo", "pol", "tomate", "salsa de tomate", "torta de chocolate", "vegetariano", "cebolla",
		"kiveve", "#vegetariano", "#salsa", "bordeuno", "bordedos", "bordetres", "frontera", "inexistentezz",
		"#tagborde", "#tagvecino", "#tagraro", "#taginexistente"}
	for _, q := range consultas {
		for pagina := 1; pagina <= busqueda.PaginasMax; pagina++ {
			a, hayA := buscar(rapido, q, pagina)
			b, hayB := buscar(porIndice, q, pagina)
			if !slices.Equal(a, b) || hayA != hayB {
				t.Errorf("%q página %d: ventana %d ids (siguiente %v), índice %d ids (siguiente %v); difieren",
					q, pagina, len(a), hayA, len(b), hayB)
			}
		}
	}

	// Los bordes ejercitan de verdad cada camino en la página 1.
	camino := func(q string) (ventana, indice int64) {
		t.Helper()
		ventanas.Store(0)
		indices.Store(0)
		buscar(rapido, q, 1)
		return ventanas.Load(), indices.Load()
	}
	if v, i := camino("bordetres"); v != 1 || i != 0 {
		t.Errorf("21 en la ventana: tendría que alcanzar la ventana (ventana %d, índice %d)", v, i)
	}
	if v, i := camino("#tagvecino"); v != 1 || i != 0 {
		t.Errorf("#tag con 21 en la ventana: tendría que alcanzar la ventana (ventana %d, índice %d)", v, i)
	}
	for _, q := range []string{"bordeuno", "bordedos", "frontera", "#tagborde", "#tagraro"} {
		if _, i := camino(q); i == 0 {
			t.Errorf("%q (menos de 21 en la ventana): tendría que pasar al índice", q)
		}
	}
	// Y los resultados son los esperados: 34 de "bordeuno" (19 + 15), 21 de "frontera".
	for q, total := range map[string]int{"bordeuno": 34, "bordedos": 35, "bordetres": 36, "frontera": 21,
		"#tagborde": 34, "#tagvecino": 21, "#tagraro": 3} {
		var n int
		for pagina := 1; pagina <= 2; pagina++ {
			ids, _ := buscar(rapido, q, pagina)
			n += len(ids)
		}
		if n != total {
			t.Errorf("%q: %d resultados, se esperaban %d", q, n, total)
		}
	}
	// La primera página de "frontera" llega hasta la que está fuera de la ventana.
	ids, _ := buscar(rapido, "frontera", 1)
	if len(ids) != 20 {
		t.Fatalf("frontera página 1: %d", len(ids))
	}
}

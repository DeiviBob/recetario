package postgres

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"recetario/internal/busqueda"
	"recetario/internal/plataforma/db"
	"recetario/internal/plataforma/db/explicar"
	"recetario/internal/plataforma/limite"
)

type autoresCarga struct{}

func (autoresCarga) NicksDe(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	out := make(map[uuid.UUID]string, len(ids))
	for _, id := range ids {
		out[id] = "x"
	}
	return out, nil
}

// TestPlanes_Carga corre EXPLAIN (ANALYZE, BUFFERS) de cada consulta que hace una
// búsqueda real (el servicio con este repositorio: niveles, ventana o índice,
// corrector) sobre la base de carga (make carga: 100k usuarios, ~2M recetas).
// Solo corre con CARGA_DATABASE_URL:
//
//	CARGA_DATABASE_URL=postgres://…/recetario_carga go test ./internal/busqueda/postgres -run Planes_Carga -v
//
// Cada búsqueda corre dos veces y se informa la segunda (caché caliente): la suma
// de los Execution Time de todas sus consultas.
func TestPlanes_Carga(t *testing.T) {
	url := os.Getenv("CARGA_DATABASE_URL")
	if url == "" {
		t.Skip("sin CARGA_DATABASE_URL (make carga)")
	}
	ctx := t.Context()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var grande uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT usuario_id FROM recetas GROUP BY usuario_id ORDER BY count(*) DESC LIMIT 1`).Scan(&grande); err != nil {
		t.Fatal(err)
	}

	medir := func(nombre string, fn func(svc *busqueda.Servicio) error) {
		t.Helper()
		var e *explicar.Ejecutor
		for range 2 {
			e = &explicar.Ejecutor{}
			repo := NuevoRepositorio(pool, 2*time.Second)
			repo.envolver = func(d db.DBTX) db.DBTX { e.Base = d; return e }
			svc := busqueda.NuevoServicio(repo, autoresCarga{}, limite.SinLimite{})
			if err := fn(svc); err != nil {
				t.Errorf("%s: %v", nombre, err)
				return
			}
		}
		total := 0.0
		var tiempos []string
		for _, p := range e.Planes {
			ms := explicar.Milisegundos(p)
			total += ms
			tiempos = append(tiempos, explicar.Tiempo(p))
		}
		t.Logf("%s → %.1f ms en %d consultas (%s)\n%s", nombre, total, len(e.Planes), strings.Join(tiempos, " | "),
			strings.Join(e.Planes, "\n---\n"))
		if total > 150 {
			t.Errorf("%s: %.1f ms en la base (el p95 de punta a punta tiene que ser < 150 ms)", nombre, total)
		}
	}

	for _, q := range []string{"salsa", "pollo", "torta", "pol", "sal", "salsa de tomate", "torta de chocolate",
		"pollo al horno", "chipa guasu", "mbeju", "vori vori", "kiveve", "cebolla", "mandioca", "laurel", "comino",
		"pimienta", "postre", "vegetariano", "queso paraguay", "tomte", "polo", "empanda", "lazaña", "chocolat",
		"#salsa", "#vegetariano", "#keto", "#limón", "#cocina-paraguaya", "#carga", "#taginexistente", "xyzzy"} {
		medir("públicas «"+q+"»", func(svc *busqueda.Servicio) error {
			_, err := svc.Recetas(ctx, "1", q, 1)
			return err
		})
	}
	for _, p := range []int{3, 10} {
		medir("públicas «pollo» página "+strconv.Itoa(p), func(svc *busqueda.Servicio) error {
			_, err := svc.Recetas(ctx, "1", "pollo", p)
			return err
		})
	}
	medir("públicas «tarta» página 10", func(svc *busqueda.Servicio) error {
		_, err := svc.Recetas(ctx, "1", "tarta", 10)
		return err
	})
	for _, q := range []string{"salsa", "cebolla", "#salsa"} {
		medir("mis recetas «"+q+"» (usuario con más recetas)", func(svc *busqueda.Servicio) error {
			_, _, err := svc.BuscarMias(ctx, grande, q, "", 1)
			return err
		})
	}
	// Fase 9, después de 00014: la cuenta con más recetas (en la base de carga hay una con el
	// tope de 5000, carga_5000; ver PLAN): GET /mis/recetas?q= y ?tag= en la primera y la
	// última página, y una palabra que no está (recorre las 5000).
	for _, c := range []struct{ q, tag string }{{"salsa", ""}, {"", "salsa"}, {"", "vegetariano"}, {"xyzzy", ""}} {
		for _, pagina := range []int{1, 10} {
			nombre := fmt.Sprintf("mis recetas q=%q tag=%q página %d (usuario con más recetas)", c.q, c.tag, pagina)
			medir(nombre, func(svc *busqueda.Servicio) error {
				_, _, err := svc.BuscarMias(ctx, grande, c.q, c.tag, pagina)
				return err
			})
		}
	}
	for _, q := range []string{"mar", "gonzalez", "ana_"} {
		medir("usuarios «"+q+"»", func(svc *busqueda.Servicio) error {
			_, err := svc.Usuarios(ctx, "1", q)
			return err
		})
	}
}

package postgres

import (
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"recetario/internal/plataforma/db/explicar"
)

// TestPlanes_Carga mide sobre la base de carga (make carga) lo de recetas que la
// Fase 3 dejó pendiente de medir con datos reales: ContarUsadaEn / UsadaEnVisibles
// con la receta base más usada (~90k recetas la usan) y el autocompletado de [[.
//
//	CARGA_DATABASE_URL=postgres://…/recetario_carga go test ./internal/recetas/postgres -run Planes_Carga -v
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

	var base, dueno, grande uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT rr.referenciada_id, r.usuario_id FROM receta_referencias rr JOIN recetas r ON r.id = rr.referenciada_id
		GROUP BY 1, 2 ORDER BY count(*) DESC LIMIT 1`).Scan(&base, &dueno); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT usuario_id FROM recetas GROUP BY usuario_id ORDER BY count(*) DESC LIMIT 1`).Scan(&grande); err != nil {
		t.Fatal(err)
	}

	medir := func(nombre string, fn func(q *Queries) error) {
		t.Helper()
		var e *explicar.Ejecutor
		for range 2 {
			e = &explicar.Ejecutor{Base: pool}
			if err := fn(New(e)); err != nil {
				t.Errorf("%s: %v", nombre, err)
				return
			}
		}
		t.Logf("%s → %s\n%s", nombre, explicar.Tiempo(e.Planes[0]), e.Planes[0])
	}
	medir("ContarUsadaEn (borrar la base más usada)", func(q *Queries) error {
		_, err := q.ContarUsadaEn(ctx, ContarUsadaEnParams{ReferenciadaID: base, Viewer: dueno, ExcluirUsuario: uuid.Nil, Tope: 1001})
		return err
	})
	medir("ContarUsadaEn (pasarla a privada: sin las del dueño)", func(q *Queries) error {
		_, err := q.ContarUsadaEn(ctx, ContarUsadaEnParams{ReferenciadaID: base, Viewer: dueno, ExcluirUsuario: dueno, Tope: 1001})
		return err
	})
	medir("UsadaEnVisibles (lista del 409)", func(q *Queries) error {
		_, err := q.UsadaEnVisibles(ctx, UsadaEnVisiblesParams{ReferenciadaID: base, Viewer: dueno, ExcluirUsuario: uuid.Nil, Limite: 20})
		return err
	})
	medir("UsadaEnPagina (Usada en, primera página)", func(q *Queries) error {
		_, err := q.UsadaEnPagina(ctx, UsadaEnPaginaParams{ReferenciadaID: base, CursorID: uuid.Max, Viewer: dueno, Limite: 21})
		return err
	})
	// El autocompletado completo (propias, ventana y, si hace falta, índice) por el
	// repositorio: se informa el mejor de 3 tiempos de punta a punta.
	repo := NuevoRepositorio(pool)
	for _, p := range []string{"sal", "salsa", "chipa", "pollo al", "mbeju", "xyz"} {
		mejor := time.Hour
		var n int
		for range 3 {
			inicio := time.Now()
			lista, err := repo.Referenciables(ctx, grande, p, uuid.Nil, true, 10)
			if err != nil {
				t.Fatal(err)
			}
			n = len(lista)
			mejor = min(mejor, time.Since(inicio))
		}
		t.Logf("Referenciables «%s» → %s (%d resultados)", p, mejor.Round(10*time.Microsecond), n)
		if mejor > 150*time.Millisecond {
			t.Errorf("Referenciables «%s»: %s", p, mejor)
		}
	}
	medir("ReferenciablesPublicasVentana «sal»", func(q *Queries) error {
		_, err := q.ReferenciablesPublicasVentana(ctx, ReferenciablesPublicasVentanaParams{Ventana: VentanaReferenciables,
			Patron: "sal", UsuarioID: grande, Excluir: uuid.Nil, Limite: 10})
		return err
	})
	medir("ReferenciablesPropias «sa» (usuario con más recetas)", func(q *Queries) error {
		_, err := q.ReferenciablesPropias(ctx, ReferenciablesPropiasParams{UsuarioID: grande, Excluir: uuid.Nil, Patron: "sa", Limite: 10})
		return err
	})
}

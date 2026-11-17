package main

import (
	"context"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"recetario/internal/plataforma/db/testdb"
)

// Borrado de cuenta al mismo tiempo que otras escrituras (ARQUITECTURA §9): ninguna
// combinación termina en deadlock (40P01 → 503/500) y el estado final es coherente.
// Correr con -race -count=5.

const corridasConcurrencia = 5

// enParalelo corre las funciones a la vez (arrancan juntas) y espera a todas.
func enParalelo(fns ...func()) {
	var listo, fin sync.WaitGroup
	listo.Add(1)
	for _, f := range fns {
		fin.Add(1)
		go func() {
			defer fin.Done()
			listo.Wait()
			f()
		}()
	}
	listo.Done()
	fin.Wait()
}

func TestConcurrencia_EliminarCuentaMientrasGuarda(t *testing.T) {
	p := nuevaPila(t)
	for range corridasConcurrencia {
		ana := p.registrarCuenta()
		rec := p.crearConCuerpo(ana.token, recetaBusqueda("Para editar", nil, nil))
		otra := p.crearConCuerpo(ana.token, recetaBusqueda("Para publicar", nil, nil))

		var borrado, edicion, visibilidad, alta resp
		enParalelo(
			func() { borrado = p.eliminarCuenta(ana.token, contrasenaTest, true) },
			func() {
				edicion = p.json(http.MethodPut, "/recetas/"+rec.ID, map[string]any{
					"version": rec.Version, "nombre": "Editada", "porcionesBase": 3, "ingredientes": []any{},
					"pasos": []any{}, "observaciones": []any{}, "tags": []any{}, "fotos": []any{},
				}, ana.token)
			},
			func() {
				visibilidad = p.json(http.MethodPut, "/recetas/"+otra.ID+"/visibilidad",
					map[string]any{"visibilidad": "publica", "version": otra.Version}, ana.token)
			},
			func() { alta = p.json(http.MethodPost, "/recetas", recetaBusqueda("Nueva", nil, nil), ana.token) },
		)
		if borrado.status != http.StatusNoContent {
			t.Fatalf("borrado: %d %s", borrado.status, borrado.cuerpo)
		}
		// Cada escritura terminó antes (200/201) o vio la cuenta ya borrada (401/403/404).
		for nombre, r := range map[string]resp{"edición": edicion, "visibilidad": visibilidad, "alta": alta} {
			switch r.status {
			case http.StatusOK, http.StatusCreated, http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound:
			default:
				t.Errorf("%s: %d %s", nombre, r.status, r.cuerpo)
			}
		}
		// Nada de Ana queda vigente a su nombre: ni lo editado, ni lo creado a la vez.
		var vigentes int
		if err := testdb.Pool(t).QueryRow(t.Context(),
			`SELECT count(*) FROM recetas WHERE usuario_id = (SELECT id FROM usuarios WHERE nick = $1) AND eliminado_en IS NULL`,
			ana.nick).Scan(&vigentes); err != nil {
			t.Fatal(err)
		}
		if vigentes != 0 {
			t.Errorf("quedaron %d recetas vigentes de la cuenta borrada", vigentes)
		}
		// Si la visibilidad ganó, la receta es pública cuando se borra: con "Sí" se conserva.
		if visibilidad.status == http.StatusOK {
			if s, d, _ := p.detalle("", otra.ID); s != http.StatusOK || d.Autor.Nick != "anonimo" {
				t.Errorf("la que pasó a pública antes del borrado: %d %+v", s, d)
			}
		}
	}
}

// Dos borrados de cuenta con copias cruzadas (basada_en de una a la otra): cada uno
// bloquea recetas del otro. Bloqueando en orden de id no hay deadlock.
func TestConcurrencia_DosBorradosConCopiasCruzadas(t *testing.T) {
	p := nuevaPila(t)
	pool := testdb.Pool(t)
	for range corridasConcurrencia {
		ana, beto := p.registrarCuenta(), p.registrarCuenta()
		anaID, betoID := idDeNick(t, pool, ana.nick), idDeNick(t, pool, beto.nick)
		var deAna, deBeto []string
		for range 10 {
			deAna = append(deAna, p.crearConCuerpo(ana.token, recetaBusqueda("De Ana", nil, nil)).ID)
			deBeto = append(deBeto, p.crearConCuerpo(beto.token, recetaBusqueda("De Beto", nil, nil)).ID)
		}
		if _, err := pool.Exec(t.Context(), `UPDATE recetas SET basada_en_usuario_id = $1, basada_en_receta_id = $2 WHERE id = ANY($3::uuid[])`,
			betoID, deBeto[0], deAna); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(t.Context(), `UPDATE recetas SET basada_en_usuario_id = $1, basada_en_receta_id = $2 WHERE id = ANY($3::uuid[])`,
			anaID, deAna[0], deBeto); err != nil {
			t.Fatal(err)
		}
		var ra, rb resp
		enParalelo(
			func() { ra = p.eliminarCuenta(ana.token, contrasenaTest, true) },
			func() { rb = p.eliminarCuenta(beto.token, contrasenaTest, false) },
		)
		if ra.status != http.StatusNoContent || rb.status != http.StatusNoContent {
			t.Fatalf("borrados: %d %s / %d %s", ra.status, ra.cuerpo, rb.status, rb.cuerpo)
		}
		var apuntan int
		if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM recetas WHERE basada_en_usuario_id = ANY($1::uuid[])`,
			[]uuid.UUID{anaID, betoID}).Scan(&apuntan); err != nil {
			t.Fatal(err)
		}
		if apuntan != 0 {
			t.Errorf("quedaron %d recetas basadas en las cuentas borradas", apuntan)
		}
	}
}

// esperarBloqueados espera hasta que n backends estén esperando un bloqueo que tiene
// alguno de bloqueadores (pg_blocking_pids) y devuelve sus pids.
func esperarBloqueados(t *testing.T, pool *pgxpool.Pool, bloqueadores []int32, n int) []int32 {
	t.Helper()
	limite := time.Now().Add(5 * time.Second)
	for {
		var pids []int32
		if err := pool.QueryRow(t.Context(),
			`SELECT coalesce(array_agg(pid), '{}') FROM pg_stat_activity WHERE pg_blocking_pids(pid) && $1::int[]`,
			bloqueadores).Scan(&pids); err != nil {
			t.Fatal(err)
		}
		if len(pids) >= n {
			return pids
		}
		if time.Now().After(limite) {
			t.Fatalf("esperaba %d bloqueados por %v, hay %v", n, bloqueadores, pids)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// Un guardado (o un borrado) que leyó la receta antes del borrado de cuenta y escribe
// después de que el borrado la pasó a @anonimo ("Sí", R15) no la toca: ya no es de esa
// cuenta (R12, ARQUITECTURA §9). El orden se fuerza con un bloqueo de prueba sobre la
// receta: el borrado espera primero, el guardado después, y se sueltan en ese orden.
func TestConcurrencia_EscrituraDespuesDeAnonimizarNoLaToca(t *testing.T) {
	escrituras := map[string]func(p *pila, token string, rec recetaResp) resp{
		"edición": func(p *pila, token string, rec recetaResp) resp {
			cuerpo := recetaBusqueda("Editada tarde", nil, nil)
			cuerpo["version"] = rec.Version
			return p.json(http.MethodPut, "/recetas/"+rec.ID, cuerpo, token)
		},
		"borrado": func(p *pila, token string, rec recetaResp) resp {
			return p.hacer(http.MethodDelete, "/recetas/"+rec.ID+"?confirmar=true", "", nil, token)
		},
	}
	for nombre, escribir := range escrituras {
		t.Run(nombre, func(t *testing.T) {
			p := nuevaPila(t)
			pool := testdb.Pool(t)
			ana := p.registrarCuenta()
			rec := p.crearConCuerpo(ana.token, recetaBusqueda("Pública de Ana", nil, nil))
			p.publicar(ana.token, rec.ID)
			var antes struct {
				version int
				act     time.Time
			}
			if err := pool.QueryRow(t.Context(), `SELECT version, actualizada_en FROM recetas WHERE id = $1`, rec.ID).
				Scan(&antes.version, &antes.act); err != nil {
				t.Fatal(err)
			}
			rec.Version = antes.version

			// Bloqueo de prueba sobre la receta.
			tx, err := pool.Begin(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback(context.Background()) }()
			var pidPrueba int32
			if err := tx.QueryRow(t.Context(), `SELECT pg_backend_pid() FROM recetas WHERE id = $1 FOR UPDATE`, rec.ID).Scan(&pidPrueba); err != nil {
				t.Fatal(err)
			}

			var borrado, escritura resp
			var wg sync.WaitGroup
			wg.Go(func() { borrado = p.eliminarCuenta(ana.token, contrasenaTest, true) })
			pidBorrado := esperarBloqueados(t, pool, []int32{pidPrueba}, 1)
			wg.Go(func() { escritura = escribir(p, ana.token, rec) })
			esperarBloqueados(t, pool, append([]int32{pidPrueba}, pidBorrado...), 2)
			if err := tx.Commit(t.Context()); err != nil {
				t.Fatal(err)
			}
			wg.Wait()

			if borrado.status != http.StatusNoContent {
				t.Fatalf("borrado de cuenta: %d %s", borrado.status, borrado.cuerpo)
			}
			if escritura.status < 400 {
				t.Errorf("la %s después de anonimizar respondió %d: %s", nombre, escritura.status, escritura.cuerpo)
			}
			var (
				usuario   uuid.UUID
				nombreRec string
				version   int
				act       time.Time
				borrada   bool
			)
			if err := pool.QueryRow(t.Context(),
				`SELECT usuario_id, nombre, version, actualizada_en, eliminado_en IS NOT NULL FROM recetas WHERE id = $1`, rec.ID).
				Scan(&usuario, &nombreRec, &version, &act, &borrada); err != nil {
				t.Fatal(err)
			}
			if usuario != idAnonimo || nombreRec != "Pública de Ana" || version != antes.version || !act.Equal(antes.act) || borrada {
				t.Errorf("la anonimizada cambió: usuario %s, nombre %q, version %d→%d, actualizada %v→%v, borrada %v",
					usuario, nombreRec, antes.version, version, antes.act, act, borrada)
			}
		})
	}
}

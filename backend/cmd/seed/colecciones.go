package main

import (
	"context"
	"fmt"
	"math/rand/v2"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Proporciones de las colecciones (Fase 6). Usan su propio generador aleatorio
// (derivado de la semilla) para que las recetas sigan siendo las mismas que antes.
const (
	probConColecciones = 0.2
	probColPublica     = 0.4
	probItemPropio     = 0.4
	// muestraPublicas es cuántas recetas públicas se guardan para elegir de ahí
	// (muestreo de reservorio: no hace falta tener todas en memoria).
	muestraPublicas = 50_000
	// tandaItems es cuántos ítems se cargan por vez.
	tandaItems = 200_000
)

var nombresColeccion = []string{
	"Favoritas", "Para el finde", "Cenas rápidas", "Para invitar", "De la abuela",
	"Postres", "Sin horno", "Para el táper", "Verano", "Invierno", "Fiestas",
	"Vegetarianas", "Para probar", "Clásicos", "Domingo en familia", "Con lo que hay",
}

type coleccionSeed struct {
	id, usuario         uuid.UUID
	nombre, visibilidad string
	creada, actualizada time.Time
	recetas             []uuid.UUID
}

type generadorColecciones struct {
	rng      *rand.Rand
	ahora    time.Time
	publicas []uuid.UUID
	vistas   int
}

func nuevoGeneradorColecciones(semilla uint64, ahora time.Time) *generadorColecciones {
	return &generadorColecciones{
		rng:   rand.New(rand.NewPCG(semilla^0xc01ec, semilla+0xc01ec)), //nolint:gosec // datos de prueba
		ahora: ahora,
	}
}

// observar registra cada receta generada: las públicas entran a la muestra (también
// algunas que después quedan borradas: en las colecciones se ven "no disponible").
func (g *generadorColecciones) observar(r receta) {
	if r.visibilidad != "publica" {
		return
	}
	g.vistas++
	if len(g.publicas) < muestraPublicas {
		g.publicas = append(g.publicas, r.id)
		return
	}
	if i := g.rng.IntN(g.vistas); i < muestraPublicas {
		g.publicas[i] = r.id
	}
}

// deUsuario arma de 1 a 4 colecciones (a veces ninguna) de 3 a 30 recetas, mezcla
// de propias (también privadas: en una colección pública se ven "no disponible") y
// públicas de otros.
func (g *generadorColecciones) deUsuario(usuario uuid.UUID, propias []uuid.UUID) []coleccionSeed {
	if g.rng.Float64() >= probConColecciones || len(g.publicas) == 0 {
		return nil
	}
	out := make([]coleccionSeed, 1+g.rng.IntN(4))
	for i := range out {
		creada := g.ahora.Add(-time.Duration(g.rng.Int64N(int64(antiguedadMax))))
		c := coleccionSeed{
			id: uuid.Must(uuid.NewV7()), usuario: usuario, visibilidad: "privada",
			nombre:      nombresColeccion[g.rng.IntN(len(nombresColeccion))],
			creada:      creada,
			actualizada: creada.Add(time.Duration(g.rng.Int64N(int64(g.ahora.Sub(creada)) + 1))),
		}
		if g.rng.Float64() < probColPublica {
			c.visibilidad = "publica"
		}
		vistas := map[uuid.UUID]bool{}
		for n := 3 + g.rng.IntN(28); len(c.recetas) < n; {
			var id uuid.UUID
			if len(propias) > 0 && g.rng.Float64() < probItemPropio {
				id = propias[g.rng.IntN(len(propias))]
			} else {
				id = g.publicas[g.rng.IntN(len(g.publicas))]
			}
			if vistas[id] {
				if len(vistas) >= len(propias)+len(g.publicas) {
					break
				}
				continue
			}
			vistas[id] = true
			c.recetas = append(c.recetas, id)
		}
		out[i] = c
	}
	return out
}

// cargarColecciones copia las colecciones y sus ítems (orden 0..n-1).
func cargarColecciones(ctx context.Context, pool *pgxpool.Pool, cols []coleccionSeed) (items int, err error) {
	filas := make([][]any, len(cols))
	var itemFilas [][]any
	for i, c := range cols {
		filas[i] = []any{c.id, c.usuario, c.nombre, c.visibilidad, len(c.recetas), c.creada, c.actualizada}
		for orden, r := range c.recetas {
			itemFilas = append(itemFilas, []any{c.id, r, orden, c.actualizada})
		}
	}
	if _, err := pool.CopyFrom(ctx, pgx.Identifier{"colecciones"},
		[]string{"id", "usuario_id", "nombre", "visibilidad", "cantidad_recetas", "creada_en", "actualizada_en"},
		pgx.CopyFromRows(filas)); err != nil {
		return 0, fmt.Errorf("cargar colecciones: %w", err)
	}
	if _, err := pool.CopyFrom(ctx, pgx.Identifier{"coleccion_recetas"},
		[]string{"coleccion_id", "receta_id", "orden", "agregada_en"}, pgx.CopyFromRows(itemFilas)); err != nil {
		return 0, fmt.Errorf("cargar ítems de colecciones: %w", err)
	}
	return len(itemFilas), nil
}

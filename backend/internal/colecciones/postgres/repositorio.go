// Package postgres implementa colecciones.Repositorio con las queries de sqlc.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"recetario/internal/colecciones"
	"recetario/internal/plataforma/db"
)

// Repositorio usa la transacción del contexto si hay una (plataforma/db).
type Repositorio struct {
	pool *pgxpool.Pool
}

var _ colecciones.Repositorio = (*Repositorio)(nil)

// NuevoRepositorio crea el repositorio.
func NuevoRepositorio(pool *pgxpool.Pool) *Repositorio {
	return &Repositorio{pool: pool}
}

func (r *Repositorio) q(ctx context.Context) *Queries {
	return New(db.Ejecutor(ctx, r.pool))
}

func noEncontrada(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return colecciones.ErrNoEncontrada
	}
	return err
}

func texto(s *string) pgtype.Text {
	if s == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *s, Valid: true}
}

// fila son las columnas de una colección, iguales en todas las queries que la leen.
type fila struct {
	ID              uuid.UUID
	UsuarioID       uuid.UUID
	Nombre          string
	Descripcion     pgtype.Text
	Visibilidad     string
	CantidadRecetas int32
	CreadaEn        time.Time
	ActualizadaEn   time.Time
	Version         int32
}

func (f fila) coleccion() colecciones.Coleccion {
	c := colecciones.Coleccion{
		ID: f.ID, UsuarioID: f.UsuarioID, Nombre: f.Nombre,
		Visibilidad: colecciones.Visibilidad(f.Visibilidad), CantidadRecetas: int(f.CantidadRecetas),
		CreadaEn: f.CreadaEn, ActualizadaEn: f.ActualizadaEn, Version: int(f.Version),
	}
	if f.Descripcion.Valid {
		d := f.Descripcion.String
		c.Descripcion = &d
	}
	return c
}

// EnTx implementa colecciones.Repositorio.
func (r *Repositorio) EnTx(ctx context.Context, fn func(ctx context.Context) error) error {
	return db.EnTx(ctx, r.pool, fn)
}

// BloquearUsuario implementa colecciones.Repositorio.
func (r *Repositorio) BloquearUsuario(ctx context.Context, usuarioID uuid.UUID) (bool, error) {
	filas, err := r.q(ctx).BloquearUsuario(ctx, usuarioID)
	if err != nil {
		return false, fmt.Errorf("bloquear usuario: %w", err)
	}
	return len(filas) > 0, nil
}

// EliminarDeUsuario implementa colecciones.Repositorio.
func (r *Repositorio) EliminarDeUsuario(ctx context.Context, usuarioID uuid.UUID, ahora time.Time) error {
	if err := r.q(ctx).EliminarColeccionesDe(ctx, EliminarColeccionesDeParams{
		UsuarioID: usuarioID, EliminadoEn: ahora,
	}); err != nil {
		return fmt.Errorf("eliminar colecciones: %w", err)
	}
	return nil
}

// ContarDeUsuario implementa colecciones.Repositorio.
func (r *Repositorio) ContarDeUsuario(ctx context.Context, usuarioID uuid.UUID) (int, error) {
	n, err := r.q(ctx).ContarColeccionesDeUsuario(ctx, usuarioID)
	if err != nil {
		return 0, fmt.Errorf("contar colecciones: %w", err)
	}
	return int(n), nil
}

// Crear implementa colecciones.Repositorio.
func (r *Repositorio) Crear(ctx context.Context, id, usuarioID uuid.UUID, d colecciones.Datos, ahora time.Time) error {
	err := r.q(ctx).CrearColeccion(ctx, CrearColeccionParams{
		ID: id, UsuarioID: usuarioID, Nombre: d.Nombre, Descripcion: texto(d.Descripcion), Ahora: ahora,
	})
	if err != nil {
		return fmt.Errorf("crear colección: %w", err)
	}
	return nil
}

// PorID implementa colecciones.Repositorio.
func (r *Repositorio) PorID(ctx context.Context, id uuid.UUID) (colecciones.Coleccion, error) {
	f, err := r.q(ctx).ColeccionPorID(ctx, id)
	if err != nil {
		return colecciones.Coleccion{}, noEncontrada(err)
	}
	return fila(f).coleccion(), nil
}

// Bloquear implementa colecciones.Repositorio.
func (r *Repositorio) Bloquear(ctx context.Context, id uuid.UUID) (colecciones.Coleccion, error) {
	f, err := r.q(ctx).BloquearColeccion(ctx, id)
	if err != nil {
		return colecciones.Coleccion{}, noEncontrada(err)
	}
	return fila(f).coleccion(), nil
}

// Actualizar implementa colecciones.Repositorio.
func (r *Repositorio) Actualizar(ctx context.Context, id uuid.UUID, version int, d colecciones.Datos, v colecciones.Visibilidad, ahora time.Time) (int, error) {
	nueva, err := r.q(ctx).ActualizarColeccion(ctx, ActualizarColeccionParams{
		ID: id, Version: int32(version), //nolint:gosec // versión de la base
		Nombre: d.Nombre, Descripcion: texto(d.Descripcion), Visibilidad: string(v), Ahora: ahora,
	})
	if err != nil {
		return 0, noEncontrada(err)
	}
	return int(nueva), nil
}

// Eliminar implementa colecciones.Repositorio.
func (r *Repositorio) Eliminar(ctx context.Context, id uuid.UUID, ahora time.Time) error {
	n, err := r.q(ctx).EliminarColeccion(ctx, EliminarColeccionParams{ID: id, Ahora: ahora})
	if err != nil {
		return fmt.Errorf("eliminar colección: %w", err)
	}
	if n == 0 {
		return colecciones.ErrNoEncontrada
	}
	return nil
}

// Tocar implementa colecciones.Repositorio.
func (r *Repositorio) Tocar(ctx context.Context, id uuid.UUID, delta int, ahora time.Time) error {
	err := r.q(ctx).TocarColeccion(ctx, TocarColeccionParams{ID: id, Delta: int32(delta), Ahora: ahora}) //nolint:gosec // -1, 0 o 1
	if err != nil {
		return fmt.Errorf("tocar colección: %w", err)
	}
	return nil
}

// ListarDeUsuario implementa colecciones.Repositorio.
func (r *Repositorio) ListarDeUsuario(ctx context.Context, usuarioID, receta uuid.UUID, antesDe colecciones.Cursor, limite int) ([]colecciones.ConReceta, error) {
	filas, err := r.q(ctx).ListarColeccionesDeUsuario(ctx, ListarColeccionesDeUsuarioParams{
		UsuarioID: usuarioID, RecetaID: receta,
		CursorActualizada: antesDe.ActualizadaEn, CursorID: antesDe.ID,
		Limite: int32(limite), //nolint:gosec // acotado por el servicio
	})
	if err != nil {
		return nil, fmt.Errorf("listar colecciones: %w", err)
	}
	out := make([]colecciones.ConReceta, len(filas))
	for i, f := range filas {
		out[i] = colecciones.ConReceta{
			Coleccion: fila{
				ID: f.ID, UsuarioID: f.UsuarioID, Nombre: f.Nombre, Descripcion: f.Descripcion,
				Visibilidad: f.Visibilidad, CantidadRecetas: f.CantidadRecetas,
				CreadaEn: f.CreadaEn, ActualizadaEn: f.ActualizadaEn, Version: f.Version,
			}.coleccion(),
			ContieneReceta: f.ContieneReceta,
		}
	}
	return out, nil
}

// ListarPublicasDeUsuario implementa colecciones.Repositorio.
func (r *Repositorio) ListarPublicasDeUsuario(ctx context.Context, usuarioID uuid.UUID, antesDe colecciones.Cursor, limite int) ([]colecciones.Coleccion, error) {
	filas, err := r.q(ctx).ListarPublicasDeUsuario(ctx, ListarPublicasDeUsuarioParams{
		UsuarioID: usuarioID, CursorActualizada: antesDe.ActualizadaEn, CursorID: antesDe.ID,
		Limite: int32(limite), //nolint:gosec // acotado por el servicio
	})
	if err != nil {
		return nil, fmt.Errorf("listar colecciones públicas: %w", err)
	}
	out := make([]colecciones.Coleccion, len(filas))
	for i, f := range filas {
		out[i] = fila(f).coleccion()
	}
	return out, nil
}

// ContarPublicasDeUsuario implementa colecciones.Repositorio.
func (r *Repositorio) ContarPublicasDeUsuario(ctx context.Context, usuarioID uuid.UUID) (int, error) {
	n, err := r.q(ctx).ContarPublicasDeUsuario(ctx, usuarioID)
	if err != nil {
		return 0, fmt.Errorf("contar colecciones públicas: %w", err)
	}
	return int(n), nil
}

// OrdenDe implementa colecciones.Repositorio.
func (r *Repositorio) OrdenDe(ctx context.Context, coleccionID, recetaID uuid.UUID) (int, bool, error) {
	o, err := r.q(ctx).OrdenDeReceta(ctx, OrdenDeRecetaParams{ColeccionID: coleccionID, RecetaID: recetaID})
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("orden de la receta: %w", err)
	}
	return int(o), true, nil
}

// Insertar implementa colecciones.Repositorio.
func (r *Repositorio) Insertar(ctx context.Context, coleccionID, recetaID uuid.UUID, orden int, ahora time.Time) error {
	err := r.q(ctx).InsertarItem(ctx, InsertarItemParams{
		ColeccionID: coleccionID, RecetaID: recetaID, Orden: int32(orden), AgregadaEn: ahora, //nolint:gosec // ≤ RecetasMax
	})
	if err != nil {
		return fmt.Errorf("agregar receta: %w", err)
	}
	return nil
}

// Quitar implementa colecciones.Repositorio.
func (r *Repositorio) Quitar(ctx context.Context, coleccionID, recetaID uuid.UUID) (bool, error) {
	q := r.q(ctx)
	orden, err := q.BorrarItem(ctx, BorrarItemParams{ColeccionID: coleccionID, RecetaID: recetaID})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("quitar receta: %w", err)
	}
	if err := q.CompactarOrden(ctx, CompactarOrdenParams{ColeccionID: coleccionID, Orden: orden}); err != nil {
		return false, fmt.Errorf("compactar orden: %w", err)
	}
	return true, nil
}

// Mover implementa colecciones.Repositorio.
func (r *Repositorio) Mover(ctx context.Context, coleccionID, recetaID uuid.UUID, desde, hasta int) error {
	err := r.q(ctx).MoverItem(ctx, MoverItemParams{
		ColeccionID: coleccionID, RecetaID: recetaID,
		Desde: int32(desde), Hasta: int32(hasta), //nolint:gosec // < RecetasMax
	})
	if err != nil {
		return fmt.Errorf("mover receta: %w", err)
	}
	return nil
}

// ListarItems implementa colecciones.Repositorio.
func (r *Repositorio) ListarItems(ctx context.Context, coleccionID uuid.UUID, despuesDe, limite int) ([]colecciones.Item, error) {
	filas, err := r.q(ctx).ListarItems(ctx, ListarItemsParams{
		ColeccionID: coleccionID, DespuesDe: int32(despuesDe), Limite: int32(limite), //nolint:gosec // acotados por el servicio
	})
	if err != nil {
		return nil, fmt.Errorf("listar recetas de la colección: %w", err)
	}
	out := make([]colecciones.Item, len(filas))
	for i, f := range filas {
		out[i] = colecciones.Item{RecetaID: f.RecetaID, Orden: int(f.Orden)}
	}
	return out, nil
}

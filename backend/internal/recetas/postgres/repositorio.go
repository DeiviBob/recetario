// Package postgres implementa recetas.Repositorio con las queries de sqlc.
package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"recetario/internal/plataforma/db"
	"recetario/internal/recetas"
)

// Repositorio usa la transacción del contexto si hay una (plataforma/db).
type Repositorio struct {
	pool *pgxpool.Pool
}

var _ recetas.Repositorio = (*Repositorio)(nil)

// NuevoRepositorio crea el repositorio.
func NuevoRepositorio(pool *pgxpool.Pool) *Repositorio {
	return &Repositorio{pool: pool}
}

func (r *Repositorio) q(ctx context.Context) *Queries {
	return New(db.Ejecutor(ctx, r.pool))
}

func noEncontrada(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return recetas.ErrNoEncontrada
	}
	return err
}

// EnTx implementa recetas.Repositorio.
func (r *Repositorio) EnTx(ctx context.Context, fn func(ctx context.Context) error) error {
	return db.EnTx(ctx, r.pool, fn)
}

type contenidoJSON struct {
	ingredientes, pasos, observaciones, fotos []byte
}

func codificar(c recetas.Contenido) (contenidoJSON, error) {
	var out contenidoJSON
	var err error
	if out.ingredientes, err = json.Marshal(c.Ingredientes); err != nil {
		return out, fmt.Errorf("codificar ingredientes: %w", err)
	}
	if out.pasos, err = json.Marshal(c.Pasos); err != nil {
		return out, fmt.Errorf("codificar pasos: %w", err)
	}
	if out.observaciones, err = json.Marshal(c.Observaciones); err != nil {
		return out, fmt.Errorf("codificar observaciones: %w", err)
	}
	if out.fotos, err = json.Marshal(c.Fotos); err != nil {
		return out, fmt.Errorf("codificar fotos: %w", err)
	}
	return out, nil
}

// Crear implementa recetas.Repositorio.
func (r *Repositorio) Crear(ctx context.Context, id, usuarioID uuid.UUID, c recetas.Contenido, ahora time.Time) error {
	j, err := codificar(c)
	if err != nil {
		return err
	}
	err = r.q(ctx).CrearReceta(ctx, CrearRecetaParams{
		ID:                   id,
		UsuarioID:            usuarioID,
		Nombre:               c.Nombre,
		PorcionesBase:        int32(c.PorcionesBase), //nolint:gosec // validado ≤ PorcionesMax
		Ingredientes:         j.ingredientes,
		Pasos:                j.pasos,
		Observaciones:        j.observaciones,
		Fotos:                j.fotos,
		Tags:                 c.Tags,
		IngredientesBusqueda: recetas.NombresIngredientes(c.Ingredientes),
		CreadaEn:             ahora,
	})
	if err != nil {
		return fmt.Errorf("crear receta: %w", err)
	}
	return nil
}

// PorID implementa recetas.Repositorio.
func (r *Repositorio) PorID(ctx context.Context, id uuid.UUID) (recetas.Receta, error) {
	f, err := r.q(ctx).RecetaPorID(ctx, id)
	if err != nil {
		return recetas.Receta{}, noEncontrada(err)
	}
	rec := recetas.Receta{
		ID:          f.ID,
		UsuarioID:   f.UsuarioID,
		Visibilidad: recetas.Visibilidad(f.Visibilidad),
		Contenido: recetas.Contenido{
			Nombre:        f.Nombre,
			PorcionesBase: int(f.PorcionesBase),
			Tags:          f.Tags,
		},
		CreadaEn:      f.CreadaEn,
		ActualizadaEn: f.ActualizadaEn,
		Version:       int(f.Version),
	}
	if f.BasadaEnRecetaID.Valid && f.BasadaEnUsuarioID.Valid {
		rec.BasadaEn = &recetas.BasadaEn{RecetaID: f.BasadaEnRecetaID.UUID, UsuarioID: f.BasadaEnUsuarioID.UUID}
	}
	for _, campo := range []struct {
		nombre string
		datos  []byte
		dest   any
	}{
		{"ingredientes", f.Ingredientes, &rec.Ingredientes},
		{"pasos", f.Pasos, &rec.Pasos},
		{"observaciones", f.Observaciones, &rec.Observaciones},
		{"fotos", f.Fotos, &rec.Fotos},
	} {
		if err := json.Unmarshal(campo.datos, campo.dest); err != nil {
			return recetas.Receta{}, fmt.Errorf("leer %s de la receta %s: %w", campo.nombre, id, err)
		}
	}
	return rec, nil
}

// Actualizar implementa recetas.Repositorio.
func (r *Repositorio) Actualizar(ctx context.Context, id uuid.UUID, version int, c recetas.Contenido, ahora time.Time) (int, error) {
	j, err := codificar(c)
	if err != nil {
		return 0, err
	}
	v, err := r.q(ctx).ActualizarReceta(ctx, ActualizarRecetaParams{
		ID:                   id,
		Version:              int32(version), //nolint:gosec // versión leída de la base
		Nombre:               c.Nombre,
		PorcionesBase:        int32(c.PorcionesBase), //nolint:gosec // validado ≤ PorcionesMax
		Ingredientes:         j.ingredientes,
		Pasos:                j.pasos,
		Observaciones:        j.observaciones,
		Fotos:                j.fotos,
		Tags:                 c.Tags,
		IngredientesBusqueda: recetas.NombresIngredientes(c.Ingredientes),
		ActualizadaEn:        ahora,
	})
	if err != nil {
		return 0, noEncontrada(err)
	}
	return int(v), nil
}

// CambiarVisibilidad implementa recetas.Repositorio.
func (r *Repositorio) CambiarVisibilidad(ctx context.Context, id uuid.UUID, version int, vis recetas.Visibilidad, ahora time.Time) (int, error) {
	v, err := r.q(ctx).CambiarVisibilidad(ctx, CambiarVisibilidadParams{
		ID:            id,
		Version:       int32(version), //nolint:gosec // versión leída de la base
		Visibilidad:   string(vis),
		ActualizadaEn: ahora,
	})
	if err != nil {
		return 0, noEncontrada(err)
	}
	return int(v), nil
}

// Eliminar implementa recetas.Repositorio.
func (r *Repositorio) Eliminar(ctx context.Context, id uuid.UUID, ahora time.Time) error {
	n, err := r.q(ctx).EliminarReceta(ctx, EliminarRecetaParams{ID: id, EliminadoEn: ahora})
	if err != nil {
		return fmt.Errorf("eliminar receta: %w", err)
	}
	if n == 0 {
		return recetas.ErrNoEncontrada
	}
	return nil
}

// ListarDeUsuario implementa recetas.Repositorio.
func (r *Repositorio) ListarDeUsuario(ctx context.Context, usuarioID uuid.UUID, antesDe recetas.Cursor, limite int) ([]recetas.Resumen, error) {
	filas, err := r.q(ctx).ListarRecetasDeUsuario(ctx, ListarRecetasDeUsuarioParams{
		UsuarioID:         usuarioID,
		CursorActualizada: antesDe.ActualizadaEn,
		CursorID:          antesDe.ID,
		Limite:            int32(limite), //nolint:gosec // acotado por el servicio
	})
	if err != nil {
		return nil, fmt.Errorf("listar recetas: %w", err)
	}
	out := make([]recetas.Resumen, len(filas))
	for i, f := range filas {
		out[i] = recetas.Resumen{
			ID:            f.ID,
			Nombre:        f.Nombre,
			Visibilidad:   recetas.Visibilidad(f.Visibilidad),
			PorcionesBase: int(f.PorcionesBase),
			Tags:          f.Tags,
			ActualizadaEn: f.ActualizadaEn,
		}
	}
	return out, nil
}

// TagsDeUsuario implementa recetas.Repositorio.
func (r *Repositorio) TagsDeUsuario(ctx context.Context, usuarioID uuid.UUID, prefijo string, limite int) ([]string, error) {
	tags, err := r.q(ctx).TagsDeUsuario(ctx, TagsDeUsuarioParams{
		UsuarioID: usuarioID,
		Prefijo:   prefijo,
		Limite:    int32(limite), //nolint:gosec // constante del servicio
	})
	if err != nil {
		return nil, fmt.Errorf("tags del usuario: %w", err)
	}
	if tags == nil {
		tags = []string{}
	}
	return tags, nil
}

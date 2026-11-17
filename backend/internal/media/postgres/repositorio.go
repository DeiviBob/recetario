// Package postgres implementa media.Repositorio con las queries de sqlc.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"recetario/internal/media"
	"recetario/internal/plataforma/db"
)

// Repositorio usa la transacción del contexto si hay una (plataforma/db): así
// asociar fotos entra en la misma transacción que el guardado de la receta.
type Repositorio struct {
	pool *pgxpool.Pool
}

var _ media.Repositorio = (*Repositorio)(nil)

// NuevoRepositorio crea el repositorio.
func NuevoRepositorio(pool *pgxpool.Pool) *Repositorio {
	return &Repositorio{pool: pool}
}

func (r *Repositorio) q(ctx context.Context) *Queries {
	return New(db.Ejecutor(ctx, r.pool))
}

// noNil: pgx manda un slice nil como NULL, y "id = ANY(NULL)" no es falso sino NULL.
func noNil(ids []uuid.UUID) []uuid.UUID {
	if ids == nil {
		return []uuid.UUID{}
	}
	return ids
}

// Crear implementa media.Repositorio.
func (r *Repositorio) Crear(ctx context.Context, m media.Media) error {
	err := r.q(ctx).CrearMedia(ctx, CrearMediaParams{
		ID: m.ID, UsuarioID: m.UsuarioID, ClaveMiniatura: m.ClaveMiniatura, ClavePantalla: m.ClavePantalla,
		Ancho: int32(m.Ancho), Alto: int32(m.Alto), Bytes: int32(m.Bytes), //nolint:gosec // acotados por media.Inspeccionar
		CreadoEn: m.CreadoEn,
	})
	if err != nil {
		return fmt.Errorf("crear media: %w", err)
	}
	return nil
}

func desdeFila(id, usuario uuid.UUID, receta uuid.NullUUID, mini, pantalla string, ancho, alto, bytes int32, creado time.Time) media.Media {
	m := media.Media{
		ID: id, UsuarioID: usuario, ClaveMiniatura: mini, ClavePantalla: pantalla,
		Ancho: int(ancho), Alto: int(alto), Bytes: int(bytes), CreadoEn: creado,
	}
	if receta.Valid {
		r := receta.UUID
		m.RecetaID = &r
	}
	return m
}

// PorID implementa media.Repositorio.
func (r *Repositorio) PorID(ctx context.Context, id uuid.UUID) (media.Media, error) {
	f, err := r.q(ctx).MediaPorID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return media.Media{}, media.ErrNoEncontrada
	}
	if err != nil {
		return media.Media{}, fmt.Errorf("media por id: %w", err)
	}
	return desdeFila(f.ID, f.UsuarioID, f.RecetaID, f.ClaveMiniatura, f.ClavePantalla, f.Ancho, f.Alto, f.Bytes, f.CreadoEn), nil
}

// Asociar implementa media.Repositorio.
func (r *Repositorio) Asociar(ctx context.Context, usuario, recetaID uuid.UUID, ids []uuid.UUID, ahora time.Time) ([]uuid.UUID, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	asociadas, err := r.q(ctx).AsociarMedia(ctx, AsociarMediaParams{
		RecetaID: recetaID, Ahora: ahora, Ids: ids, UsuarioID: usuario,
	})
	if err != nil {
		return nil, fmt.Errorf("asociar media: %w", err)
	}
	return asociadas, nil
}

// Desasociar implementa media.Repositorio.
func (r *Repositorio) Desasociar(ctx context.Context, recetaID uuid.UUID, conservar []uuid.UUID, ahora time.Time) error {
	if err := r.q(ctx).DesasociarMedia(ctx, DesasociarMediaParams{
		Ahora: ahora, RecetaID: recetaID, Conservar: noNil(conservar),
	}); err != nil {
		return fmt.Errorf("desasociar media: %w", err)
	}
	return nil
}

// Transferir implementa media.Repositorio.
func (r *Repositorio) Transferir(ctx context.Context, recetaIDs []uuid.UUID, destino uuid.UUID) error {
	if len(recetaIDs) == 0 {
		return nil
	}
	if err := r.q(ctx).TransferirMedia(ctx, TransferirMediaParams{Destino: destino, RecetaIds: recetaIDs}); err != nil {
		return fmt.Errorf("transferir media: %w", err)
	}
	return nil
}

// LiberarDe implementa media.Repositorio.
func (r *Repositorio) LiberarDe(ctx context.Context, usuarioID uuid.UUID, ahora time.Time) error {
	if err := r.q(ctx).LiberarMediaDe(ctx, LiberarMediaDeParams{Ahora: ahora, UsuarioID: usuarioID}); err != nil {
		return fmt.Errorf("liberar media: %w", err)
	}
	return nil
}

// Huerfanas implementa media.Repositorio.
func (r *Repositorio) Huerfanas(ctx context.Context, limite time.Time, maximo int) ([]media.Media, error) {
	filas, err := r.q(ctx).MediaHuerfanas(ctx, MediaHuerfanasParams{
		Limite: limite, Max: int32(maximo), //nolint:gosec // constante del servicio
	})
	if err != nil {
		return nil, fmt.Errorf("media huérfana: %w", err)
	}
	out := make([]media.Media, len(filas))
	for i, f := range filas {
		out[i] = desdeFila(f.ID, f.UsuarioID, f.RecetaID, f.ClaveMiniatura, f.ClavePantalla, f.Ancho, f.Alto, f.Bytes, f.CreadoEn)
	}
	return out, nil
}

// Borrar implementa media.Repositorio.
func (r *Repositorio) Borrar(ctx context.Context, id uuid.UUID) (bool, bool, error) {
	f, err := r.q(ctx).BorrarMedia(ctx, id)
	if err != nil {
		return false, false, fmt.Errorf("borrar media: %w", err)
	}
	return f.Borrada, f.EnUso, nil
}

// Duplicar implementa media.Repositorio.
func (r *Repositorio) Duplicar(ctx context.Context, usuario, recetaOrigen uuid.UUID, originales, nuevos []uuid.UUID, ahora time.Time) ([]uuid.UUID, error) {
	if len(originales) == 0 {
		return nil, nil
	}
	creadas, err := r.q(ctx).DuplicarMedia(ctx, DuplicarMediaParams{
		UsuarioID: usuario, Ahora: ahora, Originales: originales, Nuevos: nuevos, RecetaOrigen: recetaOrigen,
	})
	if err != nil {
		return nil, fmt.Errorf("duplicar media: %w", err)
	}
	return creadas, nil
}

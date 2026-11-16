// Package postgres implementa usuarios.Repositorio con las queries de sqlc.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"recetario/internal/plataforma/db"
	"recetario/internal/usuarios"
)

const codigoUnicoViolado = "23505"

// Repositorio usa la transacción del contexto si hay una (plataforma/db).
type Repositorio struct {
	pool *pgxpool.Pool
}

var _ usuarios.Repositorio = (*Repositorio)(nil)

// NuevoRepositorio crea el repositorio.
func NuevoRepositorio(pool *pgxpool.Pool) *Repositorio {
	return &Repositorio{pool: pool}
}

func (r *Repositorio) q(ctx context.Context) *Queries {
	return New(db.Ejecutor(ctx, r.pool))
}

func noEncontrado(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return usuarios.ErrNoEncontrado
	}
	return err
}

// CrearUsuario implementa usuarios.Repositorio.
func (r *Repositorio) CrearUsuario(ctx context.Context, u usuarios.Usuario, passwordHash string, creado time.Time) error {
	err := r.q(ctx).CrearUsuario(ctx, CrearUsuarioParams{
		ID:           u.ID,
		Nick:         string(u.Nick),
		PasswordHash: pgtype.Text{String: passwordHash, Valid: true},
		CreadoEn:     creado,
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == codigoUnicoViolado {
		return usuarios.ErrNickTomado
	}
	if err != nil {
		return fmt.Errorf("crear usuario: %w", err)
	}
	return nil
}

// CuentaPorNick implementa usuarios.Repositorio.
func (r *Repositorio) CuentaPorNick(ctx context.Context, nick usuarios.Nick) (usuarios.Cuenta, error) {
	f, err := r.q(ctx).UsuarioPorNick(ctx, string(nick))
	if err != nil {
		return usuarios.Cuenta{}, noEncontrado(err)
	}
	return usuarios.Cuenta{
		Usuario:      usuarios.Usuario{ID: f.ID, Nick: usuarios.Nick(f.Nick)},
		PasswordHash: f.PasswordHash.String, // NULL → "" (no puede ingresar)
	}, nil
}

// UsuarioPorID implementa usuarios.Repositorio.
func (r *Repositorio) UsuarioPorID(ctx context.Context, id uuid.UUID) (usuarios.Usuario, error) {
	f, err := r.q(ctx).UsuarioPorID(ctx, id)
	if err != nil {
		return usuarios.Usuario{}, noEncontrado(err)
	}
	return usuarios.Usuario{ID: f.ID, Nick: usuarios.Nick(f.Nick)}, nil
}

// AutorPorID implementa usuarios.Repositorio.
func (r *Repositorio) AutorPorID(ctx context.Context, id uuid.UUID) (usuarios.Nick, bool, error) {
	f, err := r.q(ctx).AutorPorID(ctx, id)
	if err != nil {
		return "", false, noEncontrado(err)
	}
	return usuarios.Nick(f.Nick), f.Eliminado, nil
}

// AutoresPorIDs implementa usuarios.Repositorio.
func (r *Repositorio) AutoresPorIDs(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]usuarios.Autor, error) {
	filas, err := r.q(ctx).AutoresPorIDs(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("autores: %w", err)
	}
	out := make(map[uuid.UUID]usuarios.Autor, len(filas))
	for _, f := range filas {
		out[f.ID] = usuarios.Autor{Nick: usuarios.Nick(f.Nick), Eliminado: f.Eliminado}
	}
	return out, nil
}

// CrearSesion implementa usuarios.Repositorio.
func (r *Repositorio) CrearSesion(ctx context.Context, s usuarios.Sesion) error {
	if err := r.q(ctx).CrearSesion(ctx, CrearSesionParams{
		TokenHash: s.TokenHash, UsuarioID: s.UsuarioID, CreadaEn: s.CreadaEn, ExpiraEn: s.ExpiraEn,
	}); err != nil {
		return fmt.Errorf("crear sesión: %w", err)
	}
	return nil
}

// SesionVigente implementa usuarios.Repositorio.
func (r *Repositorio) SesionVigente(ctx context.Context, tokenHash []byte, ahora time.Time) (usuarios.Sesion, error) {
	f, err := r.q(ctx).SesionVigente(ctx, SesionVigenteParams{TokenHash: tokenHash, Ahora: ahora})
	if err != nil {
		return usuarios.Sesion{}, noEncontrado(err)
	}
	return usuarios.Sesion{
		TokenHash: tokenHash, UsuarioID: f.UsuarioID,
		CreadaEn: f.CreadaEn, ExpiraEn: f.ExpiraEn, UltimoUsoEn: f.UltimoUsoEn,
	}, nil
}

// TocarSesion implementa usuarios.Repositorio.
func (r *Repositorio) TocarSesion(ctx context.Context, tokenHash []byte, ahora, expira time.Time) error {
	if err := r.q(ctx).TocarSesion(ctx, TocarSesionParams{Ahora: ahora, ExpiraEn: expira, TokenHash: tokenHash}); err != nil {
		return fmt.Errorf("renovar sesión: %w", err)
	}
	return nil
}

// BorrarSesion implementa usuarios.Repositorio.
func (r *Repositorio) BorrarSesion(ctx context.Context, tokenHash []byte) error {
	if err := r.q(ctx).BorrarSesion(ctx, tokenHash); err != nil {
		return fmt.Errorf("borrar sesión: %w", err)
	}
	return nil
}

// BorrarSesionesVencidas implementa usuarios.Repositorio.
func (r *Repositorio) BorrarSesionesVencidas(ctx context.Context, usuarioID uuid.UUID, ahora time.Time) error {
	if err := r.q(ctx).BorrarSesionesVencidas(ctx, BorrarSesionesVencidasParams{UsuarioID: usuarioID, Ahora: ahora}); err != nil {
		return fmt.Errorf("borrar sesiones vencidas: %w", err)
	}
	return nil
}

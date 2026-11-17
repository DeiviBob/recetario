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
	return errDeAlta(r.q(ctx).CrearUsuario(ctx, CrearUsuarioParams{
		ID:           u.ID,
		Nick:         string(u.Nick),
		PasswordHash: pgtype.Text{String: passwordHash, Valid: true},
		CreadoEn:     creado,
	}))
}

// CrearUsuarioSistema implementa usuarios.Repositorio.
func (r *Repositorio) CrearUsuarioSistema(ctx context.Context, u usuarios.Usuario, passwordHash string, creado time.Time) error {
	return errDeAlta(r.q(ctx).CrearUsuarioSistema(ctx, CrearUsuarioSistemaParams{
		ID:           u.ID,
		Nick:         string(u.Nick),
		PasswordHash: pgtype.Text{String: passwordHash, Valid: true},
		CreadoEn:     creado,
	}))
}

func errDeAlta(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == codigoUnicoViolado {
		return usuarios.ErrNickTomado
	}
	if err != nil {
		return fmt.Errorf("crear usuario: %w", err)
	}
	return nil
}

// EstadoDeNick implementa usuarios.Repositorio.
func (r *Repositorio) EstadoDeNick(ctx context.Context, nick usuarios.Nick) (bool, bool, error) {
	f, err := r.q(ctx).EstadoDeNick(ctx, string(nick))
	if err != nil {
		return false, false, noEncontrado(err)
	}
	return f.EsSistema, f.Eliminado, nil
}

// CambiarHashSistema implementa usuarios.Repositorio.
func (r *Repositorio) CambiarHashSistema(ctx context.Context, nick usuarios.Nick, passwordHash string) (uuid.UUID, error) {
	id, err := r.q(ctx).CambiarHashSistema(ctx, CambiarHashSistemaParams{
		Nick:         string(nick),
		PasswordHash: pgtype.Text{String: passwordHash, Valid: true},
	})
	if err != nil {
		return uuid.Nil, noEncontrado(err)
	}
	return id, nil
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
		EsSistema:    f.EsSistema,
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

// BarrerSesionesVencidas implementa usuarios.Repositorio.
func (r *Repositorio) BarrerSesionesVencidas(ctx context.Context, ahora time.Time, lote int) (int, error) {
	n, err := r.q(ctx).BarrerSesionesVencidas(ctx, BarrerSesionesVencidasParams{Ahora: ahora, Lote: int32(lote)}) //nolint:gosec // lote es una constante chica
	if err != nil {
		return 0, fmt.Errorf("barrer sesiones vencidas: %w", err)
	}
	return int(n), nil
}

// EnTx implementa usuarios.Repositorio.
func (r *Repositorio) EnTx(ctx context.Context, fn func(ctx context.Context) error) error {
	return db.EnTx(ctx, r.pool, fn)
}

// HashPorID implementa usuarios.Repositorio.
func (r *Repositorio) HashPorID(ctx context.Context, id uuid.UUID) (string, bool, error) {
	f, err := r.q(ctx).HashPorID(ctx, id)
	if err != nil {
		return "", false, noEncontrado(err)
	}
	return f.PasswordHash.String, f.EsSistema, nil
}

// BloquearParaEliminar implementa usuarios.Repositorio. El plazo vale hasta el fin de
// la transacción (set_config local = SET LOCAL lock_timeout).
func (r *Repositorio) BloquearParaEliminar(ctx context.Context, id uuid.UUID, plazo time.Duration) (string, error) {
	if err := r.q(ctx).FijarPlazoBloqueo(ctx, fmt.Sprintf("%dms", max(plazo.Milliseconds(), 1))); err != nil {
		return "", fmt.Errorf("lock_timeout: %w", err)
	}
	h, err := r.q(ctx).BloquearParaEliminar(ctx, id)
	if err != nil {
		return "", noEncontrado(err)
	}
	return h.String, nil
}

// MarcarEliminado implementa usuarios.Repositorio.
func (r *Repositorio) MarcarEliminado(ctx context.Context, id uuid.UUID, ahora time.Time) error {
	if err := r.q(ctx).MarcarEliminado(ctx, MarcarEliminadoParams{ID: id, Ahora: pgtype.Timestamptz{Time: ahora, Valid: true}}); err != nil {
		return fmt.Errorf("marcar eliminado: %w", err)
	}
	return nil
}

// BorrarSesionesDe implementa usuarios.Repositorio.
func (r *Repositorio) BorrarSesionesDe(ctx context.Context, usuarioID uuid.UUID) error {
	if err := r.q(ctx).BorrarSesionesDe(ctx, usuarioID); err != nil {
		return fmt.Errorf("borrar sesiones: %w", err)
	}
	return nil
}

// BloquearVigente implementa usuarios.Repositorio.
func (r *Repositorio) BloquearVigente(ctx context.Context, id uuid.UUID) (bool, *int, error) {
	tope, err := r.q(ctx).BloquearVigente(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil, nil
	}
	if err != nil {
		return false, nil, fmt.Errorf("bloquear usuario: %w", err)
	}
	if !tope.Valid {
		return true, nil, nil
	}
	n := int(tope.Int32)
	return true, &n, nil
}

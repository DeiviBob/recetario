// Package db maneja el pool de Postgres y las transacciones que cruzan módulos:
// la transacción viaja en el contexto, y cada repositorio pide su ejecutor con
// Ejecutor(ctx), que devuelve la tx activa o el pool.
package db

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// DBTX es lo que necesita el código generado por sqlc (lo cumplen *pgxpool.Pool y pgx.Tx).
type DBTX interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// NombreAPI es el application_name con el que conecta el servidor. Lo busca
// cmd/respaldo en pg_stat_activity para no respaldar ni restaurar con la API escribiendo.
const NombreAPI = "recetario-api"

// Conectar abre el pool y verifica que la base responda.
func Conectar(ctx context.Context, url string) (*pgxpool.Pool, error) {
	return ConectarComo(ctx, url, "")
}

// ConectarComo es Conectar con un application_name (vacío = el de la URL o ninguno).
func ConectarComo(ctx context.Context, url, nombre string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("parsear DATABASE_URL: %w", err)
	}
	if nombre != "" {
		cfg.ConnConfig.RuntimeParams["application_name"] = nombre
	}
	// JIT no ayuda en consultas cortas como las de esta app: en la carga de la
	// Fase 5 compilar costaba más que ejecutar (hasta ~175 ms en una búsqueda).
	cfg.ConnConfig.RuntimeParams["jit"] = "off"
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("crear pool: %w", err)
	}
	ctxPing, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := pool.Ping(ctxPing); err != nil {
		pool.Close()
		return nil, fmt.Errorf("conectar a postgres: %w", err)
	}
	return pool, nil
}

type claveTx struct{}

// Ejecutor devuelve la transacción del contexto si hay una; si no, el pool.
func Ejecutor(ctx context.Context, pool *pgxpool.Pool) DBTX {
	if tx, ok := ctx.Value(claveTx{}).(pgx.Tx); ok {
		return tx
	}
	return pool
}

// EnTx corre fn dentro de una transacción. Si ya hay una en el contexto, la
// reutiliza (no anida). Hace commit si fn devuelve nil y rollback si no.
func EnTx(ctx context.Context, pool *pgxpool.Pool, fn func(ctx context.Context) error) (err error) {
	if _, ok := ctx.Value(claveTx{}).(pgx.Tx); ok {
		return fn(ctx)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("iniciar transacción: %w", err)
	}
	defer func() {
		if err != nil {
			if errRb := tx.Rollback(context.WithoutCancel(ctx)); errRb != nil && !errors.Is(errRb, pgx.ErrTxClosed) {
				err = errors.Join(err, fmt.Errorf("rollback: %w", errRb))
			}
		}
	}()
	if err = fn(context.WithValue(ctx, claveTx{}, tx)); err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}

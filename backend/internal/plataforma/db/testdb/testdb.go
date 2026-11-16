// Package testdb levanta un Postgres 17 real (testcontainers) con las
// migraciones aplicadas, para tests de integración. Nada de mocks de DB.
//
// El contenedor se crea una vez por paquete de test y lo limpia el reaper de
// testcontainers al terminar el proceso. Los tests deben aislarse entre sí
// (datos propios o transacción con rollback).
package testdb

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"recetario/migrations"
)

// Imagen es la misma que usa docker-compose.yml.
const Imagen = "postgres:17-alpine"

var (
	once   sync.Once
	urlDB  string
	errIni error
)

// Pool devuelve un pool conectado a la base de test con todas las migraciones.
func Pool(t testing.TB) *pgxpool.Pool {
	t.Helper()
	if testing.Short() {
		t.Skip("test de integración con Postgres: se saltea con -short")
	}
	once.Do(func() { urlDB, errIni = iniciar() })
	if errIni != nil {
		t.Fatalf("levantar Postgres de test (¿está Docker corriendo?): %v", errIni)
	}
	pool, err := pgxpool.New(t.Context(), urlDB)
	if err != nil {
		t.Fatalf("conectar a la base de test: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func iniciar() (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	c, err := postgres.Run(ctx, Imagen,
		postgres.WithDatabase("recetario"),
		postgres.WithUsername("recetario"),
		postgres.WithPassword("recetario"),
		postgres.BasicWaitStrategies(),
	)
	if err != nil {
		return "", fmt.Errorf("iniciar contenedor: %w", err)
	}
	url, err := c.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		return "", fmt.Errorf("connection string: %w", err)
	}
	if err := Migrar(ctx, url); err != nil {
		return "", err
	}
	return url, nil
}

// Migrar aplica todas las migraciones embebidas.
func Migrar(ctx context.Context, url string) error {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return fmt.Errorf("pool para migrar: %w", err)
	}
	defer pool.Close()
	sqlDB := stdlib.OpenDBFromPool(pool)
	defer func() { _ = sqlDB.Close() }()

	p, err := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations.FS)
	if err != nil {
		return fmt.Errorf("crear provider de goose: %w", err)
	}
	if _, err := p.Up(ctx); err != nil {
		return fmt.Errorf("aplicar migraciones: %w", err)
	}
	return nil
}

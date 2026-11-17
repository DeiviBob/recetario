package testdb

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// plazoCarga es cuánto se espera a que la base de carga responda antes de saltear.
const plazoCarga = 5 * time.Second

// PoolDeCarga devuelve un pool a la base de la prueba de carga (make carga: 100k
// usuarios, ~2M recetas) en CARGA_DATABASE_URL. Saltea el test si la variable está
// vacía o si la base no existe o no responde: en un clon nuevo no hay base de carga y
// make test tiene que pasar igual. Una URL mal escrita sí es un error.
func PoolDeCarga(t testing.TB) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("CARGA_DATABASE_URL")
	if url == "" {
		t.Skip("test de carga salteado: CARGA_DATABASE_URL está vacía (corré make carga y pasala a go test)")
	}
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatalf("CARGA_DATABASE_URL inválida: %v", err)
	}
	pool, err := pgxpool.NewWithConfig(t.Context(), cfg)
	if err != nil {
		t.Fatalf("pool de carga: %v", err)
	}
	t.Cleanup(pool.Close)
	ctx, cancel := context.WithTimeout(t.Context(), plazoCarga)
	defer cancel()
	if err := pool.Ping(ctx); err != nil {
		t.Skipf("test de carga salteado: la base de carga (%s en %s) no existe o no responde (¿corriste make carga?): %v",
			cfg.ConnConfig.Database, cfg.ConnConfig.Host, err)
	}
	return pool
}

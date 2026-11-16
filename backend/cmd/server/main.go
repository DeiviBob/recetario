// Comando server: cablea configuración, base, módulos y router, y sirve la API.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"recetario/internal/plataforma/config"
	"recetario/internal/plataforma/db"
	phttp "recetario/internal/plataforma/http"
	"recetario/internal/plataforma/limite"
	plog "recetario/internal/plataforma/log"
	"recetario/internal/plataforma/salud"
	saludhttp "recetario/internal/plataforma/salud/http"
	saludpg "recetario/internal/plataforma/salud/postgres"
	"recetario/internal/plataforma/sesion"
	"recetario/internal/recetas"
	recetashttp "recetario/internal/recetas/http"
	recetaspg "recetario/internal/recetas/postgres"
	"recetario/internal/usuarios"
	usuarioshttp "recetario/internal/usuarios/http"
	usuariospg "recetario/internal/usuarios/postgres"
	"recetario/migrations"
)

const plazoApagado = 15 * time.Second

func main() {
	if err := correr(); err != nil {
		slog.Error("el servidor terminó con error", "err", err)
		os.Exit(1)
	}
}

func correr() error {
	cfg, err := config.Cargar(os.LookupEnv)
	if err != nil {
		return fmt.Errorf("configuración: %w", err)
	}
	logger := plog.Nuevo(os.Stdout, cfg.LogNivel)
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.Conectar(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	if err := verificarMigraciones(ctx, pool); err != nil {
		return err
	}

	var limitador limite.Limitador = limite.NuevoEnMemoria(time.Now)
	if cfg.LimitesDesactivados {
		logger.Warn("rate limit desactivado (LIMITES_DESACTIVADOS=1, solo dev)")
		limitador = limite.SinLimite{}
	}
	cookies := sesion.Cookies{Secure: cfg.Entorno != config.EntornoDev}

	usuariosSvc := usuarios.NuevoServicio(
		usuariospg.NuevoRepositorio(pool),
		usuarios.NuevoArgon2(usuarios.ParamsProduccion, runtime.NumCPU()),
		limitador, time.Now,
	)

	// usuarios.Servicio implementa recetas.Autores (nick visible del autor).
	recetasSvc := recetas.NuevoServicio(recetaspg.NuevoRepositorio(pool), usuariosSvc, time.Now)

	saludH := saludhttp.NuevoServidor(salud.NuevoServicio(saludpg.New(pool)), logger)
	usuariosH := usuarioshttp.NuevoServidor(usuariosSvc, cookies, time.Now)
	router := phttp.NuevoRouter(logger,
		phttp.Opciones{
			OrigenesPermitidos: cfg.OrigenesPermitidos,
			Middlewares:        []func(http.Handler) http.Handler{sesion.Cargar(usuariosSvc, cookies, time.Now, logger)},
		},
		saludhttp.Montar(saludH, logger),
		usuarioshttp.Montar(usuariosH, logger),
		recetashttp.Montar(recetashttp.NuevoServidor(recetasSvc), logger),
	)

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelWarn),
	}

	errServidor := make(chan error, 1)
	go func() {
		logger.Info("API escuchando", "addr", cfg.HTTPAddr, "entorno", cfg.Entorno)
		errServidor <- srv.ListenAndServe()
	}()

	select {
	case err := <-errServidor:
		if !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("servidor http: %w", err)
		}
		return nil
	case <-ctx.Done():
	}

	logger.Info("apagando el servidor")
	ctxApagado, cancel := context.WithTimeout(context.Background(), plazoApagado)
	defer cancel()
	if err := srv.Shutdown(ctxApagado); err != nil {
		return fmt.Errorf("apagar servidor: %w", err)
	}
	return nil
}

// verificarMigraciones no arranca si hay migraciones sin aplicar: es mejor
// fallar al inicio que con errores raros en las queries.
func verificarMigraciones(ctx context.Context, pool *pgxpool.Pool) error {
	sqlDB := stdlib.OpenDBFromPool(pool)
	defer func() { _ = sqlDB.Close() }()
	p, err := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations.FS)
	if err != nil {
		return fmt.Errorf("leer migraciones: %w", err)
	}
	pendientes, err := p.HasPending(ctx)
	if err != nil {
		return fmt.Errorf("consultar migraciones: %w", err)
	}
	if pendientes {
		return errors.New("hay migraciones sin aplicar: corré `make migrate`")
	}
	return nil
}

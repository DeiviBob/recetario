package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"runtime"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"recetario/internal/media"
	"recetario/internal/media/disco"
	mediahttp "recetario/internal/media/http"
	mediapg "recetario/internal/media/postgres"
	"recetario/internal/plataforma/config"
	phttp "recetario/internal/plataforma/http"
	"recetario/internal/plataforma/limite"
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
)

// app es la API armada: el router y lo que main necesita para las tareas de fondo.
type app struct {
	handler http.Handler
	media   *media.Servicio
	cerrar  func() error
}

// armar cablea los módulos (CLAUDE.md: se comunican solo por sus puertos). Los
// tests de cmd/server la usan para probar la pila completa contra Postgres real.
func armar(cfg config.Config, pool *pgxpool.Pool, logger *slog.Logger, argon usuarios.ParamsArgon2) (app, error) {
	var limitador limite.Limitador = limite.NuevoEnMemoria(time.Now)
	if cfg.LimitesDesactivados {
		logger.Warn("rate limit desactivado (LIMITES_DESACTIVADOS=1, solo dev)")
		limitador = limite.SinLimite{}
	}
	cookies := sesion.Cookies{Secure: cfg.Entorno != config.EntornoDev}

	usuariosSvc := usuarios.NuevoServicio(
		usuariospg.NuevoRepositorio(pool),
		usuarios.NuevoArgon2(argon, runtime.NumCPU()),
		limitador, time.Now,
	)

	almacen, err := disco.Nuevo(cfg.MediaDir)
	if err != nil {
		return app{}, fmt.Errorf("almacén de media: %w", err)
	}
	// media pregunta a recetas si se puede ver una receta, y recetas le pide a media
	// asociar fotos: recetasSvc se asigna abajo y la función lo lee en cada llamada.
	var recetasSvc *recetas.Servicio
	visibilidad := media.RecetasFunc(func(ctx context.Context, viewer uuid.UUID, conSesion bool, id uuid.UUID) (bool, error) {
		return recetasSvc.PuedeVerReceta(ctx, viewer, conSesion, id)
	})
	mediaSvc := media.NuevoServicio(mediapg.NuevoRepositorio(pool), almacen, visibilidad,
		media.NuevoPresupuesto(cfg.MediaMemoriaBytes), limitador, time.Now)
	// usuarios.Servicio implementa recetas.Autores; media.Servicio, recetas.Fotos.
	recetasSvc = recetas.NuevoServicio(recetaspg.NuevoRepositorio(pool), usuariosSvc, mediaSvc, time.Now)

	router := phttp.NuevoRouter(logger,
		phttp.Opciones{
			OrigenesPermitidos: cfg.OrigenesPermitidos,
			Middlewares:        []func(http.Handler) http.Handler{sesion.Cargar(usuariosSvc, cookies, time.Now, logger)},
		},
		saludhttp.Montar(saludhttp.NuevoServidor(salud.NuevoServicio(saludpg.New(pool)), logger), logger),
		usuarioshttp.Montar(usuarioshttp.NuevoServidor(usuariosSvc, cookies, time.Now), logger),
		recetashttp.Montar(recetashttp.NuevoServidor(recetasSvc), logger),
		mediahttp.Montar(mediahttp.NuevoServidor(mediaSvc), logger),
	)
	return app{handler: router, media: mediaSvc, cerrar: almacen.Cerrar}, nil
}

// IntervaloLimpieza es cada cuánto se borran las fotos huérfanas (ARQUITECTURA §8).
const IntervaloLimpieza = time.Hour

// limpiarMedia corre la limpieza al arrancar y después cada IntervaloLimpieza,
// hasta que se cancele ctx. Si una pasada llega al tope, sigue en la próxima.
func limpiarMedia(ctx context.Context, s *media.Servicio, logger *slog.Logger) {
	pasada := func() {
		n, err := s.LimpiarHuerfanas(ctx)
		if err != nil && ctx.Err() == nil {
			logger.ErrorContext(ctx, "limpieza de media huérfana", "err", err, "borradas", n)
			return
		}
		if n > 0 {
			logger.InfoContext(ctx, "media huérfana borrada", "cantidad", n)
		}
	}
	pasada()
	t := time.NewTicker(IntervaloLimpieza)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			pasada()
		}
	}
}

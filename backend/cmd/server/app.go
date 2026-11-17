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

	"recetario/internal/busqueda"
	busquedahttp "recetario/internal/busqueda/http"
	busquedapg "recetario/internal/busqueda/postgres"
	"recetario/internal/colecciones"
	coleccioneshttp "recetario/internal/colecciones/http"
	coleccionespg "recetario/internal/colecciones/postgres"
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
	handler  http.Handler
	media    *media.Servicio
	busqueda *busqueda.Servicio
	usuarios *usuarios.Servicio
	cerrar   func() error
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
	// busqueda lee las tablas de recetas con su propio repositorio; implementa recetas.Buscador.
	busquedaSvc := busqueda.NuevoServicio(busquedapg.NuevoRepositorio(pool, PlazoBusqueda), usuariosSvc, limitador)
	recetasSvc = recetas.NuevoServicio(recetaspg.NuevoRepositorio(pool), usuariosSvc, mediaSvc, busquedaSvc, time.Now)
	// colecciones pregunta a recetas qué recetas puede ver cada uno (R8) y a usuarios los
	// nicks; usuarios cuenta lo público del perfil con recetas y colecciones.
	coleccionesSvc := colecciones.NuevoServicio(coleccionespg.NuevoRepositorio(pool), recetasSvc, usuariosSvc, time.Now)
	usuariosSvc.UsarContadores(recetasSvc, coleccionesSvc)
	// El borrado de cuenta (§9) anonimiza o borra recetas (y su media) y borra colecciones.
	usuariosSvc.UsarBorrado(recetasSvc, coleccionesSvc)

	router := phttp.NuevoRouter(logger,
		phttp.Opciones{
			OrigenesPermitidos: cfg.OrigenesPermitidos,
			Middlewares:        []func(http.Handler) http.Handler{sesion.Cargar(usuariosSvc, cookies, time.Now, logger)},
		},
		saludhttp.Montar(saludhttp.NuevoServidor(salud.NuevoServicio(saludpg.New(pool)), logger), logger),
		usuarioshttp.Montar(usuarioshttp.NuevoServidor(usuariosSvc, cookies, time.Now), logger),
		recetashttp.Montar(recetashttp.NuevoServidor(recetasSvc), logger),
		mediahttp.Montar(mediahttp.NuevoServidor(mediaSvc), logger),
		busquedahttp.Montar(busquedahttp.NuevoServidor(busquedaSvc), logger),
		coleccioneshttp.Montar(coleccioneshttp.NuevoServidor(coleccionesSvc), logger),
	)
	return app{handler: router, media: mediaSvc, busqueda: busquedaSvc, usuarios: usuariosSvc, cerrar: almacen.Cerrar}, nil
}

// PlazoBusqueda es el statement_timeout de cada consulta de búsqueda (ARQUITECTURA §6).
const PlazoBusqueda = 2 * time.Second

// IntervaloTareas es cada cuánto corren las tareas de fondo: la limpieza de fotos
// huérfanas (ARQUITECTURA §8), el barrido de sesiones vencidas (§4) y el refresco
// del vocabulario del corrector (§6).
const IntervaloTareas = time.Hour

// tareasDeFondo corre las tareas al arrancar y después cada IntervaloTareas, hasta
// que se cancele ctx. Si una pasada de la limpieza llega al tope, sigue en la próxima.
func tareasDeFondo(ctx context.Context, a app, logger *slog.Logger) {
	pasada := func() {
		n, err := a.media.LimpiarHuerfanas(ctx)
		switch {
		case err != nil && ctx.Err() == nil:
			logger.ErrorContext(ctx, "limpieza de media huérfana", "err", err, "borradas", n)
		case n > 0:
			logger.InfoContext(ctx, "media huérfana borrada", "cantidad", n)
		}
		n, err = a.usuarios.BarrerSesionesVencidas(ctx)
		switch {
		case err != nil && ctx.Err() == nil:
			logger.ErrorContext(ctx, "barrido de sesiones vencidas", "err", err, "borradas", n)
		case n > 0:
			logger.InfoContext(ctx, "sesiones vencidas borradas", "cantidad", n)
		}
		if err := a.busqueda.RefrescarVocabulario(ctx); err != nil && ctx.Err() == nil {
			logger.ErrorContext(ctx, "refresco del vocabulario de búsqueda", "err", err)
		}
	}
	pasada()
	t := time.NewTicker(IntervaloTareas)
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

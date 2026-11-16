package http

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
)

// Prefijo de todas las rutas de la API.
const Prefijo = "/api/v1"

const (
	// PlazoSolicitud es el timeout por solicitud (PLAN Fase 0). Revisar para /media en la Fase 4.
	PlazoSolicitud = 10 * time.Second
	// LimiteCuerpoBytes es el máximo de cuerpo salvo en /media.
	LimiteCuerpoBytes = 1 << 20
)

// Montaje registra las rutas de un módulo dentro de /api/v1.
type Montaje func(r chi.Router)

// NuevoRouter arma el router con los middlewares de plataforma y monta cada módulo.
func NuevoRouter(logger *slog.Logger, montajes ...Montaje) http.Handler {
	r := chi.NewRouter()
	// Orden: el request id primero (lo usan los logs), el log de acceso afuera
	// del recover para registrar también los 500 por panic.
	r.Use(RequestID, LogAcceso(logger), Recuperar(logger),
		Timeout(PlazoSolicitud), LimiteCuerpo(LimiteCuerpoBytes, Prefijo+"/media"))

	r.NotFound(func(w http.ResponseWriter, _ *http.Request) {
		Escribir(w, NuevoProblema(http.StatusNotFound, CodigoNoEncontrado, "No encontrado"))
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, _ *http.Request) {
		Escribir(w, NuevoProblema(http.StatusMethodNotAllowed, CodigoMetodoNoPermitido, "Método no permitido"))
	})

	r.Route(Prefijo, func(api chi.Router) {
		for _, m := range montajes {
			m(api)
		}
	})
	return r
}

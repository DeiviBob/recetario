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
	// PlazoSolicitud es el timeout por solicitud (PLAN Fase 0). POST /media pone
	// los suyos (media/http: 2 min para el cuerpo y 30 s para procesar).
	PlazoSolicitud = 10 * time.Second
	// LimiteCuerpoBytes es el máximo de cuerpo salvo en /media.
	LimiteCuerpoBytes = 1 << 20
)

// Montaje registra las rutas de un módulo dentro de /api/v1.
type Montaje func(r chi.Router)

// Opciones del router que dependen de la configuración.
type Opciones struct {
	// OrigenesPermitidos para métodos que escriben (ver ProtegerEscrituras).
	OrigenesPermitidos []string
	// Middlewares extra que corren después de los de plataforma (ej. sesión).
	Middlewares []func(http.Handler) http.Handler
}

// esSubidaDeMedia es POST /media: tiene sus propios plazos y tope de cuerpo.
func esSubidaDeMedia(r *http.Request) bool {
	return r.Method == http.MethodPost && r.URL.Path == Prefijo+"/media"
}

// NuevoRouter arma el router con los middlewares de plataforma y monta cada módulo.
func NuevoRouter(logger *slog.Logger, opc Opciones, montajes ...Montaje) http.Handler {
	r := chi.NewRouter()
	media := Prefijo + "/media"
	// Orden: los headers de seguridad antes que nada (también en un 500 o un 404),
	// después el request id (lo usan los logs), el log de acceso afuera
	// del recover para registrar también los 500 por panic. CSRF antes que la
	// sesión: una escritura de un origen ajeno ni siquiera toca la base. Nada de la API
	// se cachea salvo las fotos (SinCache, §15.1).
	r.Use(EncabezadosSeguridad, SinCache(media+"/"), RequestID, LogAcceso(logger), Recuperar(logger),
		Timeout(PlazoSolicitud, esSubidaDeMedia), LimiteCuerpo(LimiteCuerpoBytes, media),
		IP, ProtegerEscrituras(opc.OrigenesPermitidos, media))
	r.Use(opc.Middlewares...)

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

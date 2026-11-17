package http

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"recetario/internal/plataforma/ids"
	plog "recetario/internal/plataforma/log"
)

// HeaderRequestID es el header donde se devuelve (y se acepta) el request id.
const HeaderRequestID = "X-Request-Id"

// largoMaxRequestIDEntrante evita que un cliente meta basura larga en los logs.
const largoMaxRequestIDEntrante = 64

// RequestID usa el X-Request-Id entrante si es razonable o genera un UUIDv7, lo
// pone en el contexto (para los logs) y lo devuelve en la respuesta.
func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get(HeaderRequestID)
		if id == "" || len(id) > largoMaxRequestIDEntrante || !imprimible(id) {
			if nuevo, err := ids.Nuevo(); err == nil {
				id = nuevo.String()
			} else {
				id = "sin-id"
			}
		}
		w.Header().Set(HeaderRequestID, id)
		next.ServeHTTP(w, r.WithContext(plog.ConRequestID(r.Context(), id)))
	})
}

// EncabezadosSeguridad pone en todas las respuestas de la API los headers que
// impiden usarla como documento: nada se carga ni se ejecuta (CSP), no se puede
// meter en un frame, no se manda el Referer y el navegador no adivina el tipo.
// El SPA tiene los suyos (frontend/seguridad.ts). Ver ARQUITECTURA §15.
func EncabezadosSeguridad(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Content-Type-Options", "nosniff")
		next.ServeHTTP(w, r)
	})
}

// SinCache marca las respuestas de la API como no almacenables (Cache-Control: private,
// no-store y Vary: Cookie): casi todas dependen de quién mira (recetas privadas, /mis/*,
// /auth/yo) y un proxy o CDN que cachee por URL se las serviría a otra persona (R8). Las
// rutas que empiezan con alguno de los prefijos exceptuados (las fotos, que revalidan con
// ETag, ARQUITECTURA §8) ponen sus propios headers. Ver ARQUITECTURA §15.1.
func SinCache(prefijosExceptuados ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			for _, p := range prefijosExceptuados {
				if strings.HasPrefix(r.URL.Path, p) {
					next.ServeHTTP(w, r)
					return
				}
			}
			h := w.Header()
			h.Set("Cache-Control", "private, no-store")
			h.Add("Vary", "Cookie")
			next.ServeHTTP(w, r)
		})
	}
}

func imprimible(s string) bool {
	for _, c := range s {
		if c < 0x21 || c > 0x7e {
			return false
		}
	}
	return true
}

// Recuperar convierte un panic en un 500 problem+json y lo registra con el stack.
func Recuperar(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			rw := envolver(w)
			defer func() {
				v := recover()
				if v == nil {
					return
				}
				if err, ok := v.(error); ok && errors.Is(err, http.ErrAbortHandler) {
					return // el cliente cortó la conexión; no hay nada que responder
				}
				logger.ErrorContext(r.Context(), "panic al atender la solicitud",
					"panic", v, "stack", string(debug.Stack()))
				if !rw.escrito {
					Escribir(rw, NuevoProblema(http.StatusInternalServerError, CodigoErrorInterno, "Ocurrió un error inesperado"))
				}
			}()
			next.ServeHTTP(rw, r)
		})
	}
}

// LogAcceso registra cada solicitud al terminar.
func LogAcceso(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			inicio := time.Now()
			rw := envolver(w)
			next.ServeHTTP(rw, r)
			logger.InfoContext(r.Context(), "solicitud",
				"metodo", r.Method,
				"ruta", r.URL.Path,
				"status", rw.statusFinal(),
				"bytes", rw.bytes,
				"duracion_ms", time.Since(inicio).Milliseconds(),
			)
		})
	}
}

// Timeout pone un plazo al contexto de la solicitud. Las operaciones que
// respetan el contexto (pgx, llamadas salientes) se cancelan; si el handler
// vuelve sin haber escrito nada y el plazo venció, responde 503 tiempo_agotado.
// Las solicitudes para las que algún excepto da true ponen sus propios plazos
// (subida de fotos, ARQUITECTURA §8).
func Timeout(plazo time.Duration, excepto ...func(*http.Request) bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			for _, e := range excepto {
				if e(r) {
					next.ServeHTTP(w, r)
					return
				}
			}
			ctx, cancel := context.WithTimeout(r.Context(), plazo)
			defer cancel()
			rw := envolver(w)
			next.ServeHTTP(rw, r.WithContext(ctx))
			if !rw.escrito && errors.Is(ctx.Err(), context.DeadlineExceeded) {
				Escribir(rw, ProblemaDe(context.DeadlineExceeded))
			}
		})
	}
}

// LimiteCuerpo corta los cuerpos de más de max bytes. Las rutas que empiezan
// con alguno de los prefijos exceptuados (subida de fotos) quedan afuera: ellas
// ponen su propio límite.
func LimiteCuerpo(max int64, prefijosExceptuados ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			for _, p := range prefijosExceptuados {
				if strings.HasPrefix(r.URL.Path, p) {
					next.ServeHTTP(w, r)
					return
				}
			}
			if r.ContentLength > max {
				Escribir(w, ProblemaDe(&http.MaxBytesError{Limit: max}))
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, max)
			next.ServeHTTP(w, r)
		})
	}
}

// respuesta registra status, bytes y si ya se escribió algo.
type respuesta struct {
	http.ResponseWriter
	status  int
	bytes   int
	escrito bool
}

func envolver(w http.ResponseWriter) *respuesta {
	if rw, ok := w.(*respuesta); ok {
		return rw
	}
	return &respuesta{ResponseWriter: w}
}

func (r *respuesta) WriteHeader(status int) {
	if r.escrito {
		return
	}
	r.status = status
	r.escrito = true
	r.ResponseWriter.WriteHeader(status)
}

func (r *respuesta) Write(b []byte) (int, error) {
	if !r.escrito {
		r.WriteHeader(http.StatusOK)
	}
	n, err := r.ResponseWriter.Write(b)
	r.bytes += n
	return n, err
}

// Unwrap permite a http.ResponseController llegar al writer original (Flush, deadlines).
func (r *respuesta) Unwrap() http.ResponseWriter { return r.ResponseWriter }

func (r *respuesta) statusFinal() int {
	if r.status == 0 {
		return http.StatusOK
	}
	return r.status
}

// Package http expone las fotos (tag media del contrato) con el strict server
// de oapi-codegen. Solo traduce: la autorización vive en el servicio.
package http

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"recetario/internal/media"
	phttp "recetario/internal/plataforma/http"
	"recetario/internal/plataforma/sesion"
)

// Plazos de POST /media (ARQUITECTURA §8; la ruta queda fuera del timeout global
// de 10 s): hasta 2 minutos para recibir el cuerpo (10 MB desde un celular con
// 1 Mbps son ~80 s) y después 30 s para procesar y guardar.
const (
	PlazoCuerpo     = 2 * time.Minute
	PlazoProcesar   = 30 * time.Second
	margenMultipart = 64 << 10
)

// Headers de las versiones servidas: el navegador revalida siempre y el servidor
// vuelve a verificar la visibilidad antes de responder 304 (R9).
var (
	cacheControl = "private, no-cache"
	vary         = "Cookie"
	nosniff      = "nosniff"
)

// Servidor implementa StrictServerInterface (generada desde api/openapi.yaml, tag media).
type Servidor struct {
	servicio *media.Servicio
}

var _ StrictServerInterface = (*Servidor)(nil)

// NuevoServidor crea el handler.
func NuevoServidor(s *media.Servicio) *Servidor {
	return &Servidor{servicio: s}
}

// SubirMedia lee el campo "archivo" del multipart y guarda la foto. La sesión y el
// límite ya los verificó AntesDelCuerpo.
func (h *Servidor) SubirMedia(ctx context.Context, req SubirMediaRequestObject) (SubirMediaResponseObject, error) {
	yo, ok := sesion.UsuarioDe(ctx)
	if !ok {
		return nil, problemaDe(media.ErrNoAutenticado)
	}
	datos, err := leerArchivo(req)
	if err != nil {
		return nil, problemaDe(err)
	}
	ctx, cancel := context.WithTimeout(ctx, PlazoProcesar)
	defer cancel()
	m, err := h.servicio.Subir(ctx, yo, datos)
	if err != nil {
		return nil, problemaDe(err)
	}
	return SubirMedia201JSONResponse(MediaSubida{MediaId: m.ID, Ancho: m.Ancho, Alto: m.Alto}), nil
}

// leerArchivo busca la parte "archivo" y la lee hasta BytesMax + 1 (para saber si se pasó).
func leerArchivo(req SubirMediaRequestObject) ([]byte, error) {
	if req.Body == nil {
		return nil, solicitudInvalida()
	}
	for {
		parte, err := req.Body.NextPart()
		if errors.Is(err, io.EOF) {
			return nil, solicitudInvalida()
		}
		if err != nil {
			return nil, err
		}
		if parte.FormName() != "archivo" {
			continue
		}
		datos, err := io.ReadAll(io.LimitReader(parte, media.BytesMax+1))
		if err != nil {
			return nil, err
		}
		if len(datos) > media.BytesMax {
			return nil, media.ErrArchivoMuyGrande
		}
		return datos, nil
	}
}

// ObtenerMedia sirve una versión si quien pide puede ver la foto.
func (h *Servidor) ObtenerMedia(ctx context.Context, req ObtenerMediaRequestObject) (ObtenerMediaResponseObject, error) {
	yo, ok := sesion.UsuarioDe(ctx)
	siNoCoincide := ""
	if req.Params.IfNoneMatch != nil {
		siNoCoincide = *req.Params.IfNoneMatch
	}
	a, err := h.servicio.Abrir(ctx, yo, ok, req.Id, media.Tamano(req.Tamano), siNoCoincide)
	if err != nil {
		return nil, problemaDe(err)
	}
	etag := a.ETag
	if a.NoCambio {
		return ObtenerMedia304Response{Headers: ObtenerMedia304ResponseHeaders{
			CacheControl: &cacheControl, ETag: &etag, Vary: &vary,
		}}, nil
	}
	return ObtenerMedia200ImagejpegResponse{
		Body:          bytes.NewReader(a.Datos),
		ContentLength: int64(len(a.Datos)),
		Headers: ObtenerMedia200ResponseHeaders{
			CacheControl: &cacheControl, ETag: &etag, Vary: &vary, XContentTypeOptions: &nosniff,
		},
	}, nil
}

func solicitudInvalida() error {
	return phttp.NuevoProblema(http.StatusBadRequest, phttp.CodigoSolicitudInvalida, "Mandá la foto en el campo «archivo»")
}

// problemaDe traduce los errores del servicio a problem+json. Lo que no es de
// dominio sigue como error y termina en un 500 (registrado), salvo el plazo vencido (503).
func problemaDe(err error) error {
	var limite *media.LimiteExcedido
	if errors.As(err, &limite) {
		p := phttp.NuevoProblema(http.StatusTooManyRequests, media.Codigo(err), "Subiste demasiadas fotos. Probá más tarde.")
		segundos := int(math.Ceil(limite.Espera.Seconds()))
		p.Encabezados = http.Header{"Retry-After": {strconv.Itoa(max(segundos, 1))}}
		return p
	}
	var maxBytes *http.MaxBytesError
	switch {
	case errors.As(err, &maxBytes), errors.Is(err, media.ErrArchivoMuyGrande):
		return phttp.NuevoProblema(http.StatusRequestEntityTooLarge, media.Codigo(media.ErrArchivoMuyGrande), "La foto pesa más de 10 MB")
	case errors.Is(err, media.ErrNoAutenticado):
		return phttp.NuevoProblema(http.StatusUnauthorized, media.Codigo(err), "Tenés que ingresar")
	case errors.Is(err, media.ErrNoEncontrada):
		return phttp.NuevoProblema(http.StatusNotFound, phttp.CodigoNoEncontrado, "No encontrado")
	case errors.Is(err, media.ErrFormatoNoSoportado):
		return phttp.NuevoProblema(http.StatusUnsupportedMediaType, media.Codigo(err), "La foto tiene que ser JPEG, PNG o WebP")
	case errors.Is(err, media.ErrImagenInvalida):
		return phttp.NuevoProblema(http.StatusUnprocessableEntity, media.Codigo(media.ErrImagenInvalida), "No pudimos leer la imagen")
	case errors.Is(err, media.ErrImagenMuyGrande):
		return phttp.NuevoProblema(http.StatusUnprocessableEntity, media.Codigo(err), "La imagen es demasiado grande")
	case errors.Is(err, context.DeadlineExceeded):
		return phttp.ProblemaDe(err)
	}
	return err
}

// AntesDelCuerpo atiende POST /media antes del strict handler: verifica la sesión
// y el límite de subidas sin leer el cuerpo, y recién después extiende los plazos
// de lectura y escritura de la conexión y pone el tope de tamaño.
func AntesDelCuerpo(s *media.Servicio) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost {
				next.ServeHTTP(w, r)
				return
			}
			yo, ok := sesion.UsuarioDe(r.Context())
			if err := s.PermitirSubida(yo, ok); err != nil {
				phttp.Escribir(w, phttp.ProblemaDe(problemaDe(err)))
				return
			}
			rc := http.NewResponseController(w)
			ahora := time.Now()
			// Si el writer no lo soporta (tests con httptest), sigue con los plazos del servidor.
			_ = rc.SetReadDeadline(ahora.Add(PlazoCuerpo))
			_ = rc.SetWriteDeadline(ahora.Add(PlazoCuerpo + PlazoProcesar))
			r.Body = http.MaxBytesReader(w, r.Body, media.BytesMax+margenMultipart)
			next.ServeHTTP(w, r)
		})
	}
}

// Montar registra las rutas del tag media.
func Montar(h *Servidor, logger *slog.Logger) phttp.Montaje {
	return func(r chi.Router) {
		si := NewStrictHandlerWithOptions(h, nil, StrictHTTPServerOptions{
			RequestErrorHandlerFunc:  phttp.ErrorDeSolicitud(logger),
			ResponseErrorHandlerFunc: errorDeRespuesta(logger),
		})
		HandlerWithOptions(si, ChiServerOptions{
			BaseRouter:       r,
			ErrorHandlerFunc: phttp.ErrorDeSolicitud(logger),
			Middlewares:      []MiddlewareFunc{AntesDelCuerpo(h.servicio)},
		})
	}
}

// errorDeRespuesta pasa por problemaDe los errores que no vienen ya traducidos
// (ej. un MaxBytesError al leer el multipart) antes del manejo común.
func errorDeRespuesta(logger *slog.Logger) func(http.ResponseWriter, *http.Request, error) {
	comun := phttp.ErrorDeRespuesta(logger)
	return func(w http.ResponseWriter, r *http.Request, err error) {
		comun(w, r, problemaDe(err))
	}
}

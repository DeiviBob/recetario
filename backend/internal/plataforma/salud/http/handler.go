// Package http expone el healthcheck (GET /salud) con el strict server de oapi-codegen.
package http

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	phttp "recetario/internal/plataforma/http"
	"recetario/internal/plataforma/salud"
)

// Servidor implementa StrictServerInterface (generada desde api/openapi.yaml, tag salud).
type Servidor struct {
	servicio *salud.Servicio
	logger   *slog.Logger
}

var _ StrictServerInterface = (*Servidor)(nil)

// NuevoServidor crea el handler.
func NuevoServidor(s *salud.Servicio, logger *slog.Logger) *Servidor {
	return &Servidor{servicio: s, logger: logger}
}

// ObtenerSalud responde 200 si la base responde y 503 si no.
func (h *Servidor) ObtenerSalud(ctx context.Context, _ ObtenerSaludRequestObject) (ObtenerSaludResponseObject, error) {
	if err := h.servicio.Verificar(ctx); err != nil {
		h.logger.WarnContext(ctx, "salud: servicio no disponible", "err", err)
		p := phttp.NuevoProblema(http.StatusServiceUnavailable, phttp.CodigoNoDisponible, "El servicio no está disponible")
		return ObtenerSalud503ApplicationProblemPlusJSONResponse{NoDisponibleApplicationProblemPlusJSONResponse{
			Type: p.Type, Title: p.Title, Status: p.Status, Codigo: p.Codigo,
		}}, nil
	}
	return ObtenerSalud200JSONResponse{Estado: Ok}, nil
}

// Montar registra las rutas del tag salud.
func Montar(h *Servidor, logger *slog.Logger) phttp.Montaje {
	return func(r chi.Router) {
		si := NewStrictHandlerWithOptions(h, nil, StrictHTTPServerOptions{
			RequestErrorHandlerFunc:  phttp.ErrorDeSolicitud(logger),
			ResponseErrorHandlerFunc: phttp.ErrorDeRespuesta(logger),
		})
		HandlerWithOptions(si, ChiServerOptions{
			BaseRouter:       r,
			ErrorHandlerFunc: phttp.ErrorDeSolicitud(logger),
		})
	}
}

// Package http tiene lo transversal de la capa HTTP: respuestas de error
// problem+json (RFC 9457), middlewares y el router base.
package http

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
)

// TipoProblema es el content type de los errores.
const TipoProblema = "application/problem+json"

// Códigos estables de error de plataforma. Los módulos definen los suyos.
const (
	CodigoErrorInterno      = "error_interno"
	CodigoNoEncontrado      = "no_encontrado"
	CodigoMetodoNoPermitido = "metodo_no_permitido"
	CodigoCuerpoMuyGrande   = "cuerpo_muy_grande"
	CodigoSolicitudInvalida = "solicitud_invalida"
	CodigoTiempoAgotado     = "tiempo_agotado"
	CodigoNoDisponible      = "servicio_no_disponible"
)

// ErrorCampo es un error de validación de un campo (422).
type ErrorCampo struct {
	Campo  string `json:"campo"`
	Codigo string `json:"codigo"`
	// Ref es el id de la receta referenciada que causó el error, si aplica.
	Ref string `json:"ref,omitempty"`
}

// Problema es el cuerpo de un error (ARQUITECTURA §11). Implementa error para
// que el servicio o el handler puedan devolverlo y EscribirError lo respete.
type Problema struct {
	Type    string         `json:"type"`
	Title   string         `json:"title"`
	Status  int            `json:"status"`
	Codigo  string         `json:"codigo"`
	Detalle map[string]any `json:"detalle,omitempty"`
	Errores []ErrorCampo   `json:"errores,omitempty"`
	// Encabezados extra de la respuesta (ej. Retry-After en un 429). No van en el cuerpo.
	Encabezados http.Header `json:"-"`
}

func (p *Problema) Error() string { return p.Codigo + ": " + p.Title }

// NuevoProblema arma un Problema con type "about:blank".
func NuevoProblema(status int, codigo, titulo string) *Problema {
	return &Problema{Type: "about:blank", Title: titulo, Status: status, Codigo: codigo}
}

// Escribir manda el problema como respuesta.
func Escribir(w http.ResponseWriter, p *Problema) {
	for k, vs := range p.Encabezados {
		for _, v := range vs {
			w.Header().Add(k, v)
		}
	}
	w.Header().Set("Content-Type", TipoProblema)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(p.Status)
	_ = json.NewEncoder(w).Encode(p)
}

// ProblemaDe traduce un error cualquiera al Problema que corresponde. Lo que no
// se reconoce es un 500 genérico: el detalle interno nunca llega al cliente.
func ProblemaDe(err error) *Problema {
	var p *Problema
	var maxBytes *http.MaxBytesError
	switch {
	case errors.As(err, &p):
		return p
	case errors.As(err, &maxBytes):
		return NuevoProblema(http.StatusRequestEntityTooLarge, CodigoCuerpoMuyGrande, "El cuerpo de la solicitud es demasiado grande")
	case errors.Is(err, context.DeadlineExceeded):
		return NuevoProblema(http.StatusServiceUnavailable, CodigoTiempoAgotado, "La solicitud tardó demasiado")
	default:
		return NuevoProblema(http.StatusInternalServerError, CodigoErrorInterno, "Ocurrió un error inesperado")
	}
}

// EscribirError registra el error (si es un 5xx) y responde con su Problema.
func EscribirError(logger *slog.Logger, w http.ResponseWriter, r *http.Request, err error) {
	p := ProblemaDe(err)
	if p.Status >= http.StatusInternalServerError {
		logger.ErrorContext(r.Context(), "error al atender la solicitud", "err", err, "codigo", p.Codigo)
	}
	Escribir(w, p)
}

// ErrorDeSolicitud es para RequestErrorHandlerFunc del strict server de
// oapi-codegen: parámetros o JSON mal formados → 400 (o 413 si el cuerpo excede el límite).
func ErrorDeSolicitud(logger *slog.Logger) func(http.ResponseWriter, *http.Request, error) {
	return func(w http.ResponseWriter, r *http.Request, err error) {
		var maxBytes *http.MaxBytesError
		if errors.As(err, &maxBytes) {
			EscribirError(logger, w, r, err)
			return
		}
		Escribir(w, NuevoProblema(http.StatusBadRequest, CodigoSolicitudInvalida, "La solicitud no es válida"))
	}
}

// ErrorDeRespuesta es para ResponseErrorHandlerFunc del strict server: errores
// que devuelve el handler.
func ErrorDeRespuesta(logger *slog.Logger) func(http.ResponseWriter, *http.Request, error) {
	return func(w http.ResponseWriter, r *http.Request, err error) {
		EscribirError(logger, w, r, err)
	}
}

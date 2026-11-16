// Package http expone la búsqueda (tag busqueda del contrato) con el strict
// server de oapi-codegen. Solo traduce: la lógica vive en el servicio.
package http

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"recetario/internal/busqueda"
	phttp "recetario/internal/plataforma/http"
)

// Servidor implementa StrictServerInterface (generada desde api/openapi.yaml, tag busqueda).
type Servidor struct {
	servicio *busqueda.Servicio
}

var _ StrictServerInterface = (*Servidor)(nil)

// NuevoServidor crea el handler.
func NuevoServidor(s *busqueda.Servicio) *Servidor {
	return &Servidor{servicio: s}
}

// BuscarRecetas busca entre las recetas públicas.
func (h *Servidor) BuscarRecetas(ctx context.Context, req BuscarRecetasRequestObject) (BuscarRecetasResponseObject, error) {
	pagina := 1
	if req.Params.Pagina != nil {
		pagina = *req.Params.Pagina
	}
	p, err := h.servicio.Recetas(ctx, phttp.IPCliente(ctx), req.Params.Q, pagina)
	if err != nil {
		return nil, ProblemaDe(err)
	}
	out := PaginaBusqueda{Recetas: make([]ResultadoReceta, len(p.Recetas)), Pagina: p.Pagina, HaySiguiente: p.HaySiguiente}
	if p.Correccion != "" {
		out.Correccion = &p.Correccion
	}
	for i, r := range p.Recetas {
		tags := r.Tags
		if tags == nil {
			tags = []string{}
		}
		out.Recetas[i] = ResultadoReceta{Id: r.ID, Nombre: r.Nombre, Autor: Autor{Nick: r.AutorNick},
			PorcionesBase: r.PorcionesBase, Tags: tags, Portada: r.Portada}
	}
	return BuscarRecetas200JSONResponse(out), nil
}

// BuscarUsuarios busca usuarios por nick.
func (h *Servidor) BuscarUsuarios(ctx context.Context, req BuscarUsuariosRequestObject) (BuscarUsuariosResponseObject, error) {
	nicks, err := h.servicio.Usuarios(ctx, phttp.IPCliente(ctx), req.Params.Q)
	if err != nil {
		return nil, ProblemaDe(err)
	}
	out := ListaUsuarios{Usuarios: make([]UsuarioEncontrado, len(nicks))}
	for i, n := range nicks {
		out.Usuarios[i] = UsuarioEncontrado{Nick: n}
	}
	return BuscarUsuarios200JSONResponse(out), nil
}

// ProblemaDe traduce los errores de la búsqueda a problem+json. La usa también
// el handler de recetas para GET /mis/recetas?q=. Lo que no es de la búsqueda
// vuelve tal cual.
func ProblemaDe(err error) error {
	var limite *busqueda.LimiteExcedido
	if errors.As(err, &limite) {
		p := phttp.NuevoProblema(http.StatusTooManyRequests, busqueda.Codigo(err), "Hiciste muchas búsquedas seguidas. Probá en un rato.")
		segundos := int(math.Ceil(limite.Espera.Seconds()))
		p.Encabezados = http.Header{"Retry-After": {strconv.Itoa(max(segundos, 1))}}
		return p
	}
	switch {
	case errors.Is(err, busqueda.ErrBusquedaInvalida):
		return phttp.NuevoProblema(http.StatusUnprocessableEntity, busqueda.Codigo(busqueda.ErrBusquedaInvalida), "Escribí entre 2 y 100 caracteres")
	case errors.Is(err, busqueda.ErrPaginaInvalida):
		return phttp.NuevoProblema(http.StatusUnprocessableEntity, busqueda.Codigo(busqueda.ErrPaginaInvalida), "La página tiene que ser de 1 a 10")
	case errors.Is(err, busqueda.ErrTiempoAgotado):
		return phttp.NuevoProblema(http.StatusServiceUnavailable, busqueda.Codigo(busqueda.ErrTiempoAgotado), "La búsqueda tardó demasiado")
	}
	return err
}

// Montar registra las rutas del tag busqueda.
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

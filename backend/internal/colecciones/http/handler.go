// Package http expone las colecciones (tag colecciones del contrato) con el strict
// server de oapi-codegen. Solo traduce: la autorización vive en el servicio.
package http

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"recetario/internal/colecciones"
	phttp "recetario/internal/plataforma/http"
	"recetario/internal/plataforma/sesion"
)

// Servidor implementa StrictServerInterface (generada desde api/openapi.yaml, tag colecciones).
type Servidor struct {
	servicio *colecciones.Servicio
}

var _ StrictServerInterface = (*Servidor)(nil)

// NuevoServidor crea el handler.
func NuevoServidor(s *colecciones.Servicio) *Servidor {
	return &Servidor{servicio: s}
}

// CrearColeccion crea una colección privada del usuario de la sesión.
func (h *Servidor) CrearColeccion(ctx context.Context, req CrearColeccionRequestObject) (CrearColeccionResponseObject, error) {
	if req.Body == nil {
		return nil, solicitudInvalida()
	}
	yo, ok := sesion.UsuarioDe(ctx)
	v, err := h.servicio.Crear(ctx, yo, ok, req.Body.Nombre, req.Body.Descripcion)
	if err != nil {
		return nil, problemaDe(err)
	}
	return CrearColeccion201JSONResponse(coleccionJSON(v)), nil
}

// ObtenerColeccion lee una colección (pública o propia).
func (h *Servidor) ObtenerColeccion(ctx context.Context, req ObtenerColeccionRequestObject) (ObtenerColeccionResponseObject, error) {
	yo, ok := sesion.UsuarioDe(ctx)
	v, err := h.servicio.Obtener(ctx, yo, ok, req.Id)
	if err != nil {
		return nil, problemaDe(err)
	}
	return ObtenerColeccion200JSONResponse(coleccionJSON(v)), nil
}

// ActualizarColeccion cambia los datos de una colección propia (R13).
func (h *Servidor) ActualizarColeccion(ctx context.Context, req ActualizarColeccionRequestObject) (ActualizarColeccionResponseObject, error) {
	if req.Body == nil {
		return nil, solicitudInvalida()
	}
	b := req.Body
	yo, ok := sesion.UsuarioDe(ctx)
	v, err := h.servicio.Actualizar(ctx, yo, ok, req.Id, b.Version, b.Nombre, b.Descripcion, colecciones.Visibilidad(b.Visibilidad))
	if err != nil {
		return nil, problemaDe(err)
	}
	return ActualizarColeccion200JSONResponse(coleccionJSON(v)), nil
}

// EliminarColeccion borra una colección propia.
func (h *Servidor) EliminarColeccion(ctx context.Context, req EliminarColeccionRequestObject) (EliminarColeccionResponseObject, error) {
	yo, ok := sesion.UsuarioDe(ctx)
	if err := h.servicio.Eliminar(ctx, yo, ok, req.Id); err != nil {
		return nil, problemaDe(err)
	}
	return EliminarColeccion204Response{}, nil
}

// ListarRecetasDeColeccion devuelve una página de ítems como los ve quien pide.
func (h *Servidor) ListarRecetasDeColeccion(ctx context.Context, req ListarRecetasDeColeccionRequestObject) (ListarRecetasDeColeccionResponseObject, error) {
	cursor, limite := paginaDe(req.Params.Cursor, req.Params.Limite)
	yo, ok := sesion.UsuarioDe(ctx)
	p, err := h.servicio.Items(ctx, yo, ok, req.Id, cursor, limite)
	if err != nil {
		return nil, problemaDe(err)
	}
	out := PaginaItemsColeccion{Recetas: make([]ItemColeccion, len(p.Items)), SiguienteCursor: siguiente(p.SiguienteCursor)}
	for i, it := range p.Items {
		out.Recetas[i] = ItemColeccion{Disponible: it.Disponible, RecetaId: it.RecetaID}
		if t := it.Tarjeta; t != nil {
			out.Recetas[i].Receta = &ResultadoReceta{
				Id: t.ID, Nombre: t.Nombre, Autor: Autor{Nick: t.AutorNick},
				PorcionesBase: t.PorcionesBase, Tags: t.Tags, Portada: t.Portada,
			}
		}
	}
	return ListarRecetasDeColeccion200JSONResponse(out), nil
}

// AgregarRecetaAColeccion agrega una receta (propia o pública) al final.
func (h *Servidor) AgregarRecetaAColeccion(ctx context.Context, req AgregarRecetaAColeccionRequestObject) (AgregarRecetaAColeccionResponseObject, error) {
	if req.Body == nil {
		return nil, solicitudInvalida()
	}
	yo, ok := sesion.UsuarioDe(ctx)
	agregada, err := h.servicio.Agregar(ctx, yo, ok, req.Id, req.Body.RecetaId)
	if err != nil {
		return nil, problemaDe(err)
	}
	if !agregada {
		return AgregarRecetaAColeccion200Response{}, nil
	}
	return AgregarRecetaAColeccion201Response{}, nil
}

// QuitarRecetaDeColeccion saca una receta (idempotente).
func (h *Servidor) QuitarRecetaDeColeccion(ctx context.Context, req QuitarRecetaDeColeccionRequestObject) (QuitarRecetaDeColeccionResponseObject, error) {
	yo, ok := sesion.UsuarioDe(ctx)
	if err := h.servicio.Quitar(ctx, yo, ok, req.Id, req.RecetaId); err != nil {
		return nil, problemaDe(err)
	}
	return QuitarRecetaDeColeccion204Response{}, nil
}

// MoverRecetaEnColeccion lleva una receta a otra posición.
func (h *Servidor) MoverRecetaEnColeccion(ctx context.Context, req MoverRecetaEnColeccionRequestObject) (MoverRecetaEnColeccionResponseObject, error) {
	if req.Body == nil {
		return nil, solicitudInvalida()
	}
	yo, ok := sesion.UsuarioDe(ctx)
	if err := h.servicio.Mover(ctx, yo, ok, req.Id, req.Body.RecetaId, req.Body.Posicion); err != nil {
		return nil, problemaDe(err)
	}
	return MoverRecetaEnColeccion204Response{}, nil
}

// ListarMisColecciones devuelve una página de mis colecciones.
func (h *Servidor) ListarMisColecciones(ctx context.Context, req ListarMisColeccionesRequestObject) (ListarMisColeccionesResponseObject, error) {
	cursor, limite := paginaDe(req.Params.Cursor, req.Params.Limite)
	receta := uuid.Nil
	if req.Params.Receta != nil {
		receta = *req.Params.Receta
	}
	yo, ok := sesion.UsuarioDe(ctx)
	p, err := h.servicio.ListarMias(ctx, yo, ok, receta, cursor, limite)
	if err != nil {
		return nil, problemaDe(err)
	}
	return ListarMisColecciones200JSONResponse(paginaJSON(p)), nil
}

// ListarColeccionesDeUsuario devuelve una página de las colecciones públicas de un perfil.
func (h *Servidor) ListarColeccionesDeUsuario(ctx context.Context, req ListarColeccionesDeUsuarioRequestObject) (ListarColeccionesDeUsuarioResponseObject, error) {
	cursor, limite := paginaDe(req.Params.Cursor, req.Params.Limite)
	p, err := h.servicio.ListarPublicasDe(ctx, req.Nick, cursor, limite)
	if err != nil {
		return nil, problemaDe(err)
	}
	return ListarColeccionesDeUsuario200JSONResponse(paginaJSON(p)), nil
}

func paginaDe(cursor *string, limite *int) (string, int) {
	c, l := "", 0
	if cursor != nil {
		c = *cursor
	}
	if limite != nil {
		l = *limite
		if l == 0 {
			l = -1 // 0 explícito es inválido (0 interno = por defecto)
		}
	}
	return c, l
}

func siguiente(cursor string) *string {
	if cursor == "" {
		return nil
	}
	return &cursor
}

func coleccionJSON(v colecciones.Vista) Coleccion {
	return Coleccion{
		Id: v.ID, UsuarioId: v.UsuarioID, Autor: Autor{Nick: v.AutorNick},
		Nombre: v.Nombre, Descripcion: v.Descripcion, Visibilidad: Visibilidad(v.Visibilidad),
		CantidadRecetas: v.CantidadRecetas, CreadaEn: v.CreadaEn, ActualizadaEn: v.ActualizadaEn,
		Version: v.Version, ContieneReceta: v.ContieneReceta,
	}
}

func paginaJSON(p colecciones.Pagina) PaginaColecciones {
	out := PaginaColecciones{Colecciones: make([]Coleccion, len(p.Colecciones)), SiguienteCursor: siguiente(p.SiguienteCursor)}
	for i, v := range p.Colecciones {
		out.Colecciones[i] = coleccionJSON(v)
	}
	return out
}

func solicitudInvalida() error {
	return phttp.NuevoProblema(http.StatusBadRequest, phttp.CodigoSolicitudInvalida, "La solicitud no es válida")
}

// problemaDe traduce los errores del servicio a problem+json. Lo que no es de
// dominio sigue como error y termina en un 500 (registrado).
func problemaDe(err error) error {
	var validacion *colecciones.ErrorValidacion
	if errors.As(err, &validacion) {
		p := phttp.NuevoProblema(http.StatusUnprocessableEntity, "validacion", "Hay datos inválidos")
		for _, c := range validacion.Campos {
			p.Errores = append(p.Errores, phttp.ErrorCampo{Campo: c.Campo, Codigo: colecciones.Codigo(c.Err)})
		}
		return p
	}
	var conflicto *colecciones.ConflictoVersion
	if errors.As(err, &conflicto) {
		p := phttp.NuevoProblema(http.StatusConflict, colecciones.Codigo(err), "Otro dispositivo guardó cambios en esta colección")
		p.Detalle = map[string]any{"versionActual": conflicto.VersionActual}
		return p
	}
	switch {
	case errors.Is(err, colecciones.ErrNoAutenticado):
		return phttp.NuevoProblema(http.StatusUnauthorized, colecciones.Codigo(err), "Tenés que ingresar")
	case errors.Is(err, colecciones.ErrNoEncontrada):
		return phttp.NuevoProblema(http.StatusNotFound, phttp.CodigoNoEncontrado, "No encontrado")
	case errors.Is(err, colecciones.ErrSinPermiso):
		return phttp.NuevoProblema(http.StatusForbidden, colecciones.Codigo(err), "Esta colección no es tuya")
	case errors.Is(err, colecciones.ErrCursorInvalido):
		return phttp.NuevoProblema(http.StatusBadRequest, phttp.CodigoSolicitudInvalida, "El cursor no es válido")
	}
	return err
}

// Montar registra las rutas del tag colecciones.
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

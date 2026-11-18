// Package http expone las recetas (tag recetas del contrato) con el strict
// server de oapi-codegen. Solo traduce: la autorización vive en el servicio.
package http

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"recetario/internal/busqueda"
	phttp "recetario/internal/plataforma/http"
	"recetario/internal/plataforma/sesion"
	"recetario/internal/recetas"
)

// Servidor implementa StrictServerInterface (generada desde api/openapi.yaml, tag recetas).
type Servidor struct {
	servicio *recetas.Servicio
}

var _ StrictServerInterface = (*Servidor)(nil)

// NuevoServidor crea el handler.
func NuevoServidor(s *recetas.Servicio) *Servidor {
	return &Servidor{servicio: s}
}

// CrearReceta crea una receta privada del usuario de la sesión (R12, R14).
func (h *Servidor) CrearReceta(ctx context.Context, req CrearRecetaRequestObject) (CrearRecetaResponseObject, error) {
	if req.Body == nil {
		return nil, solicitudInvalida()
	}
	yo, ok := sesion.UsuarioDe(ctx)
	d, err := h.servicio.Crear(ctx, yo, ok, contenidoDe(*req.Body))
	if err != nil {
		return nil, problemaDe(err)
	}
	return CrearReceta201JSONResponse(recetaJSON(d)), nil
}

// CopiarReceta guarda una copia privada de una receta visible (Fase 8).
func (h *Servidor) CopiarReceta(ctx context.Context, req CopiarRecetaRequestObject) (CopiarRecetaResponseObject, error) {
	yo, ok := sesion.UsuarioDe(ctx)
	d, err := h.servicio.Copiar(ctx, yo, ok, req.Id)
	if err != nil {
		return nil, problemaDe(err)
	}
	return CopiarReceta201JSONResponse(recetaJSON(d)), nil
}

// ObtenerReceta lee una receta (pública o propia), opcionalmente escalada.
func (h *Servidor) ObtenerReceta(ctx context.Context, req ObtenerRecetaRequestObject) (ObtenerRecetaResponseObject, error) {
	yo, ok := sesion.UsuarioDe(ctx)
	d, err := h.servicio.Obtener(ctx, yo, ok, req.Id, req.Params.Porciones)
	if err != nil {
		return nil, problemaDe(err)
	}
	return ObtenerReceta200JSONResponse(recetaJSON(d)), nil
}

// ActualizarReceta reemplaza el contenido de una receta propia (R13).
func (h *Servidor) ActualizarReceta(ctx context.Context, req ActualizarRecetaRequestObject) (ActualizarRecetaResponseObject, error) {
	if req.Body == nil {
		return nil, solicitudInvalida()
	}
	b := req.Body
	entrada := RecetaEntrada{
		Nombre: b.Nombre, PorcionesBase: b.PorcionesBase, Ingredientes: b.Ingredientes,
		Pasos: b.Pasos, Observaciones: b.Observaciones, Fotos: b.Fotos, Tags: b.Tags,
	}
	yo, ok := sesion.UsuarioDe(ctx)
	d, err := h.servicio.Actualizar(ctx, yo, ok, req.Id, b.Version, contenidoDe(entrada))
	if err != nil {
		return nil, problemaDe(err)
	}
	return ActualizarReceta200JSONResponse(recetaJSON(d)), nil
}

// EliminarReceta borra una receta propia.
func (h *Servidor) EliminarReceta(ctx context.Context, req EliminarRecetaRequestObject) (EliminarRecetaResponseObject, error) {
	yo, ok := sesion.UsuarioDe(ctx)
	if err := h.servicio.Eliminar(ctx, yo, ok, req.Id, confirmado(req.Params.Confirmar)); err != nil {
		return nil, problemaDe(err)
	}
	return EliminarReceta204Response{}, nil
}

// CambiarVisibilidad pasa una receta propia a privada o pública.
func (h *Servidor) CambiarVisibilidad(ctx context.Context, req CambiarVisibilidadRequestObject) (CambiarVisibilidadResponseObject, error) {
	if req.Body == nil {
		return nil, solicitudInvalida()
	}
	yo, ok := sesion.UsuarioDe(ctx)
	d, err := h.servicio.CambiarVisibilidad(ctx, yo, ok, req.Id, req.Body.Version,
		recetas.Visibilidad(req.Body.Visibilidad), confirmado(req.Params.Confirmar))
	if err != nil {
		return nil, problemaDe(err)
	}
	return CambiarVisibilidad200JSONResponse(recetaJSON(d)), nil
}

// ListarMisRecetas devuelve una página de mis recetas.
func (h *Servidor) ListarMisRecetas(ctx context.Context, req ListarMisRecetasRequestObject) (ListarMisRecetasResponseObject, error) {
	cursor, limite := "", 0
	if req.Params.Cursor != nil {
		cursor = *req.Params.Cursor
	}
	if req.Params.Limite != nil {
		limite = *req.Params.Limite
		if limite == 0 {
			limite = -1 // 0 explícito es inválido (0 interno = por defecto)
		}
	}
	yo, ok := sesion.UsuarioDe(ctx)
	var p recetas.Pagina
	var err error
	if q, tag := texto(req.Params.Q), texto(req.Params.Tag); q != "" || tag != "" {
		p, err = h.servicio.BuscarMias(ctx, yo, ok, q, tag, cursor)
	} else {
		p, err = h.servicio.ListarMias(ctx, yo, ok, cursor, limite)
	}
	if err != nil {
		return nil, problemaDeListado(err)
	}
	out := PaginaRecetas{Recetas: make([]ResumenReceta, len(p.Recetas))}
	for i, r := range p.Recetas {
		out.Recetas[i] = ResumenReceta{
			Id: r.ID, Nombre: r.Nombre, Visibilidad: Visibilidad(r.Visibilidad),
			PorcionesBase: r.PorcionesBase, Tags: r.Tags, ActualizadaEn: r.ActualizadaEn, Portada: r.Portada,
		}
	}
	if p.SiguienteCursor != "" {
		out.SiguienteCursor = &p.SiguienteCursor
	}
	return ListarMisRecetas200JSONResponse(out), nil
}

// ListarRecetasDeUsuario devuelve una página de las recetas públicas de un perfil.
func (h *Servidor) ListarRecetasDeUsuario(ctx context.Context, req ListarRecetasDeUsuarioRequestObject) (ListarRecetasDeUsuarioResponseObject, error) {
	cursor, limite := "", 0
	if req.Params.Cursor != nil {
		cursor = *req.Params.Cursor
	}
	if req.Params.Limite != nil {
		limite = *req.Params.Limite
		if limite == 0 {
			limite = -1 // 0 explícito es inválido (0 interno = por defecto)
		}
	}
	p, err := h.servicio.ListarPublicasDe(ctx, req.Nick, cursor, limite)
	if err != nil {
		return nil, problemaDe(err)
	}
	out := PaginaRecetas{Recetas: make([]ResumenReceta, len(p.Recetas))}
	for i, r := range p.Recetas {
		out.Recetas[i] = ResumenReceta{
			Id: r.ID, Nombre: r.Nombre, Visibilidad: Visibilidad(r.Visibilidad),
			PorcionesBase: r.PorcionesBase, Tags: r.Tags, ActualizadaEn: r.ActualizadaEn, Portada: r.Portada,
		}
	}
	if p.SiguienteCursor != "" {
		out.SiguienteCursor = &p.SiguienteCursor
	}
	return ListarRecetasDeUsuario200JSONResponse(out), nil
}

// problemaDeListado agrega a problemaDe los errores de la búsqueda (GET /mis/recetas?q=):
// vienen del módulo busqueda por el puerto recetas.Buscador.
func problemaDeListado(err error) error {
	switch {
	case errors.Is(err, busqueda.ErrBusquedaInvalida), errors.Is(err, busqueda.ErrPaginaInvalida):
		return phttp.NuevoProblema(http.StatusUnprocessableEntity, busqueda.Codigo(err), "La búsqueda no es válida")
	case errors.Is(err, busqueda.ErrTiempoAgotado):
		return phttp.NuevoProblema(http.StatusServiceUnavailable, busqueda.Codigo(busqueda.ErrTiempoAgotado), "La búsqueda tardó demasiado")
	}
	return problemaDe(err)
}

// ListarMisTags sugiere tags que ya usé.
func (h *Servidor) ListarMisTags(ctx context.Context, req ListarMisTagsRequestObject) (ListarMisTagsResponseObject, error) {
	prefijo := ""
	if req.Params.Prefijo != nil {
		prefijo = *req.Params.Prefijo
	}
	yo, ok := sesion.UsuarioDe(ctx)
	tags, err := h.servicio.MisTags(ctx, yo, ok, prefijo)
	if err != nil {
		return nil, problemaDe(err)
	}
	return ListarMisTags200JSONResponse(ListaTags{Tags: tags}), nil
}

// ListarUsadaEn devuelve una página de "Usada en".
func (h *Servidor) ListarUsadaEn(ctx context.Context, req ListarUsadaEnRequestObject) (ListarUsadaEnResponseObject, error) {
	cursor, limite := "", 0
	if req.Params.Cursor != nil {
		cursor = *req.Params.Cursor
	}
	if req.Params.Limite != nil {
		limite = *req.Params.Limite
		if limite == 0 {
			limite = -1 // 0 explícito es inválido (0 interno = por defecto)
		}
	}
	yo, ok := sesion.UsuarioDe(ctx)
	p, err := h.servicio.UsadaEn(ctx, yo, ok, req.Id, cursor, limite)
	if err != nil {
		return nil, problemaDe(err)
	}
	out := PaginaUsadaEn{Recetas: make([]RecetaQueUsa, len(p.Recetas))}
	for i, r := range p.Recetas {
		out.Recetas[i] = RecetaQueUsa{Id: r.ID, Nombre: r.Nombre, Autor: Autor{Nick: r.AutorNick}}
	}
	if p.SiguienteCursor != "" {
		out.SiguienteCursor = &p.SiguienteCursor
	}
	return ListarUsadaEn200JSONResponse(out), nil
}

// ListarReferenciables sugiere recetas para el autocompletado de [[ (provisorio).
func (h *Servidor) ListarReferenciables(ctx context.Context, req ListarReferenciablesRequestObject) (ListarReferenciablesResponseObject, error) {
	q := ""
	if req.Params.Q != nil {
		q = *req.Params.Q
	}
	yo, ok := sesion.UsuarioDe(ctx)
	lista, err := h.servicio.Referenciables(ctx, yo, ok, q, idDe(req.Params.Excluir))
	if err != nil {
		return nil, problemaDe(err)
	}
	out := ListaReferenciables{Recetas: make([]Referenciable, len(lista))}
	for i, r := range lista {
		out.Recetas[i] = Referenciable{Id: r.ID, Nombre: r.Nombre, Autor: Autor{Nick: r.AutorNick}, EsMia: r.EsMia}
	}
	return ListarReferenciables200JSONResponse(out), nil
}

func texto(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func confirmado(p *bool) bool { return p != nil && *p }

func idDe(p *uuid.UUID) uuid.UUID {
	if p == nil {
		return uuid.Nil
	}
	return *p
}

// contenidoDe traduce el cuerpo al dominio. usuarioId y visibilidad no están en
// el contrato de entrada: si vienen, el decoder JSON los ignora (R14, R12).
func contenidoDe(b RecetaEntrada) recetas.Contenido {
	c := recetas.Contenido{
		Nombre:        b.Nombre,
		PorcionesBase: b.PorcionesBase,
		Ingredientes:  make([]recetas.Ingrediente, len(b.Ingredientes)),
		Pasos:         make([]recetas.Paso, len(b.Pasos)),
		Observaciones: make([]recetas.Observacion, len(b.Observaciones)),
		Fotos:         make([]recetas.Foto, len(b.Fotos)),
		Tags:          b.Tags,
	}
	for i, ing := range b.Ingredientes {
		c.Ingredientes[i] = recetas.Ingrediente{
			ID: idDe(ing.Id), Nombre: ing.Nombre, Cantidad: ing.Cantidad, CantidadMax: ing.CantidadMax,
			Unidad: ing.Unidad, Nota: ing.Nota, Seccion: ing.Seccion,
		}
	}
	for i, p := range b.Pasos {
		c.Pasos[i] = recetas.Paso{ID: idDe(p.Id), Texto: p.Texto, Seccion: p.Seccion}
	}
	for i, o := range b.Observaciones {
		c.Observaciones[i] = recetas.Observacion{ID: idDe(o.Id), Texto: o.Texto}
	}
	for i, f := range b.Fotos {
		c.Fotos[i] = recetas.Foto{ID: idDe(f.Id), MediaID: f.MediaId, Descripcion: f.Descripcion}
	}
	return c
}

func recetaJSON(d recetas.Detalle) Receta {
	r := Receta{
		Id:                   d.ID,
		UsuarioId:            d.UsuarioID,
		Autor:                Autor{Nick: d.AutorNick},
		Visibilidad:          Visibilidad(d.Visibilidad),
		Nombre:               d.Nombre,
		PorcionesBase:        d.PorcionesBase,
		PorcionesElegidas:    d.PorcionesElegidas,
		Ingredientes:         make([]Ingrediente, len(d.Escalados)),
		Pasos:                make([]Paso, len(d.Pasos)),
		Observaciones:        make([]Observacion, len(d.Observaciones)),
		Fotos:                make([]Foto, len(d.Fotos)),
		Tags:                 d.Tags,
		Referencias:          d.Referencias,
		ReferenciasResueltas: make(map[string]ReferenciaResuelta, len(d.ReferenciasResueltas)),
		Avisos:               make([]Aviso, len(d.Avisos)),
		CreadaEn:             d.CreadaEn,
		ActualizadaEn:        d.ActualizadaEn,
		Version:              d.Version,
	}
	if r.Tags == nil {
		r.Tags = []string{}
	}
	if r.Referencias == nil {
		r.Referencias = []uuid.UUID{}
	}
	for id, ref := range d.ReferenciasResueltas {
		rr := ReferenciaResuelta{Disponible: ref.Disponible}
		if ref.Disponible {
			nombre := ref.Nombre
			rr.Nombre = &nombre
		}
		r.ReferenciasResueltas[id.String()] = rr
	}
	for i, a := range d.Avisos {
		r.Avisos[i] = Aviso{Codigo: AvisoCodigo(a.Codigo), Ocultas: a.Ocultas, Recetas: enlaces(a.Recetas)}
	}
	if d.BasadaEn != nil {
		r.BasadaEn = &BasadaEn{RecetaId: d.BasadaEn.RecetaID, UsuarioId: d.BasadaEn.UsuarioID}
	}
	if b := d.BasadaEnResuelta; b != nil {
		r.BasadaEnResuelta = &BasadaEnResuelta{Disponible: b.Disponible}
		if b.Disponible {
			nombre := b.Nombre
			r.BasadaEnResuelta.Nombre = &nombre
			r.BasadaEnResuelta.Autor = &Autor{Nick: b.AutorNick}
		}
	}
	for i, e := range d.Escalados {
		r.Ingredientes[i] = Ingrediente{
			Id: e.ID, Orden: e.Orden, Nombre: e.Nombre, Cantidad: e.Cantidad, CantidadMax: e.CantidadMax,
			Unidad: e.Unidad, Nota: e.Nota, Seccion: e.Seccion,
			CantidadEscalada: e.CantidadEscalada, CantidadMaxEscalada: e.CantidadMaxEscalada,
			CantidadMostrada: e.CantidadMostrada,
		}
	}
	for i, p := range d.Pasos {
		r.Pasos[i] = Paso{Id: p.ID, Orden: p.Orden, Texto: p.Texto, Seccion: p.Seccion}
	}
	for i, o := range d.Observaciones {
		r.Observaciones[i] = Observacion{Id: o.ID, Texto: o.Texto}
	}
	for i, f := range d.Fotos {
		r.Fotos[i] = Foto{Id: f.ID, Orden: f.Orden, MediaId: f.MediaID, Descripcion: f.Descripcion}
	}
	return r
}

func enlaces(refs []recetas.ResumenRef) []RecetaEnlace {
	out := make([]RecetaEnlace, len(refs))
	for i, r := range refs {
		out[i] = RecetaEnlace{Id: r.ID, Nombre: r.Nombre}
	}
	return out
}

func solicitudInvalida() error {
	return phttp.NuevoProblema(http.StatusBadRequest, phttp.CodigoSolicitudInvalida, "La solicitud no es válida")
}

// problemaDe traduce los errores del servicio a problem+json. Lo que no es de
// dominio sigue como error y termina en un 500 (registrado).
func problemaDe(err error) error {
	var validacion *recetas.ErrorValidacion
	if errors.As(err, &validacion) {
		p := phttp.NuevoProblema(http.StatusUnprocessableEntity, "validacion", "Hay datos inválidos")
		for _, c := range validacion.Campos {
			e := phttp.ErrorCampo{Campo: c.Campo, Codigo: recetas.Codigo(c.Err)}
			if c.Ref != nil {
				e.Ref = c.Ref.String()
			}
			p.Errores = append(p.Errores, e)
		}
		return p
	}
	var conflicto *recetas.ConflictoVersion
	if errors.As(err, &conflicto) {
		p := phttp.NuevoProblema(http.StatusConflict, recetas.Codigo(err), "Otro dispositivo guardó cambios en esta receta")
		p.Detalle = map[string]any{"versionActual": conflicto.VersionActual}
		return p
	}
	var enUso *recetas.RecetaEnUso
	if errors.As(err, &enUso) {
		p := phttp.NuevoProblema(http.StatusConflict, recetas.Codigo(err), "La receta está en uso")
		p.Detalle = map[string]any{"usadaEn": enlaces(enUso.UsadaEn), "visibles": enUso.Visibles, "ocultas": enUso.Ocultas, "masDe": enUso.MasDe}
		return p
	}
	switch {
	case errors.Is(err, recetas.ErrNoAutenticado):
		return phttp.NuevoProblema(http.StatusUnauthorized, recetas.Codigo(err), "Tenés que ingresar")
	case errors.Is(err, recetas.ErrNoEncontrada):
		return phttp.NuevoProblema(http.StatusNotFound, phttp.CodigoNoEncontrado, "No encontrado")
	case errors.Is(err, recetas.ErrSinPermiso):
		return phttp.NuevoProblema(http.StatusForbidden, recetas.Codigo(err), "Esta receta no es tuya")
	case errors.Is(err, recetas.ErrCursorInvalido):
		return phttp.NuevoProblema(http.StatusBadRequest, phttp.CodigoSolicitudInvalida, "El cursor no es válido")
	}
	return err
}

// Montar registra las rutas del tag recetas.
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

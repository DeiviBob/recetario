// Package http expone registro, ingreso y sesión (tag usuarios del contrato)
// con el strict server de oapi-codegen.
package http

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	phttp "recetario/internal/plataforma/http"
	"recetario/internal/plataforma/sesion"
	"recetario/internal/usuarios"
)

// Servidor implementa StrictServerInterface (generada desde api/openapi.yaml, tag usuarios).
type Servidor struct {
	servicio *usuarios.Servicio
	cookies  sesion.Cookies
	reloj    func() time.Time
}

var _ StrictServerInterface = (*Servidor)(nil)

// NuevoServidor crea el handler.
func NuevoServidor(s *usuarios.Servicio, cookies sesion.Cookies, reloj func() time.Time) *Servidor {
	return &Servidor{servicio: s, cookies: cookies, reloj: reloj}
}

// Registrar crea la cuenta y deja la sesión iniciada.
func (h *Servidor) Registrar(ctx context.Context, req RegistrarRequestObject) (RegistrarResponseObject, error) {
	if req.Body == nil {
		return nil, solicitudInvalida()
	}
	ing, err := h.servicio.Registrar(ctx, phttp.IPCliente(ctx), req.Body.Nick, req.Body.Contrasena)
	if err != nil {
		return nil, problemaDe(err)
	}
	cookie := h.cookies.Crear(ing.Token, ing.ExpiraEn, h.reloj()).String()
	return Registrar201JSONResponse{
		Body:    usuarioJSON(ing.Usuario),
		Headers: Registrar201ResponseHeaders{SetCookie: &cookie},
	}, nil
}

// Ingresar inicia una sesión nueva (y cierra la que traía la solicitud, si había).
func (h *Servidor) Ingresar(ctx context.Context, req IngresarRequestObject) (IngresarResponseObject, error) {
	if req.Body == nil {
		return nil, solicitudInvalida()
	}
	previo, _ := sesion.TokenHashDe(ctx)
	ing, err := h.servicio.Ingresar(ctx, phttp.IPCliente(ctx), req.Body.Nick, req.Body.Contrasena, previo)
	if err != nil {
		return nil, problemaDe(err)
	}
	cookie := h.cookies.Crear(ing.Token, ing.ExpiraEn, h.reloj()).String()
	return Ingresar200JSONResponse{
		Body:    usuarioJSON(ing.Usuario),
		Headers: Ingresar200ResponseHeaders{SetCookie: &cookie},
	}, nil
}

// Salir cierra la sesión actual y borra la cookie. Sin sesión también responde 204.
func (h *Servidor) Salir(ctx context.Context, _ SalirRequestObject) (SalirResponseObject, error) {
	previo, _ := sesion.TokenHashDe(ctx)
	if err := h.servicio.Salir(ctx, previo); err != nil {
		return nil, err
	}
	cookie := h.cookies.Borrar().String()
	return Salir204Response{Headers: Salir204ResponseHeaders{SetCookie: &cookie}}, nil
}

// EliminarCuenta borra la cuenta de la sesión (ARQUITECTURA §9) y la cookie.
func (h *Servidor) EliminarCuenta(ctx context.Context, req EliminarCuentaRequestObject) (EliminarCuentaResponseObject, error) {
	if req.Body == nil || req.Body.ConservarPublicas == nil {
		return nil, solicitudInvalida()
	}
	id, ok := sesion.UsuarioDe(ctx)
	err := h.servicio.EliminarCuenta(ctx, phttp.IPCliente(ctx), id, ok, req.Body.Contrasena, *req.Body.ConservarPublicas)
	if err != nil {
		return nil, problemaDe(err)
	}
	cookie := h.cookies.Borrar().String()
	return EliminarCuenta204Response{Headers: EliminarCuenta204ResponseHeaders{SetCookie: &cookie}}, nil
}

// ObtenerYo devuelve el usuario de la sesión.
func (h *Servidor) ObtenerYo(ctx context.Context, _ ObtenerYoRequestObject) (ObtenerYoResponseObject, error) {
	id, ok := sesion.UsuarioDe(ctx)
	u, err := h.servicio.Yo(ctx, id, ok)
	if err != nil {
		return nil, problemaDe(err)
	}
	return ObtenerYo200JSONResponse(usuarioJSON(u)), nil
}

// ObtenerPerfil devuelve el perfil público de un nick.
func (h *Servidor) ObtenerPerfil(ctx context.Context, req ObtenerPerfilRequestObject) (ObtenerPerfilResponseObject, error) {
	p, err := h.servicio.Perfil(ctx, req.Nick)
	if err != nil {
		return nil, problemaDe(err)
	}
	return ObtenerPerfil200JSONResponse{
		Nick: string(p.Nick), EsSistema: p.EsSistema, RecetasPublicas: p.RecetasPublicas, ColeccionesPublicas: p.ColeccionesPublicas,
	}, nil
}

func usuarioJSON(u usuarios.Usuario) Usuario {
	return Usuario{Id: u.ID, Nick: string(u.Nick)}
}

func solicitudInvalida() error {
	return phttp.NuevoProblema(http.StatusBadRequest, phttp.CodigoSolicitudInvalida, "La solicitud no es válida")
}

// problemaDe traduce los errores del servicio a problem+json. Lo que no es de
// dominio sigue como error y termina en un 500 (registrado).
func problemaDe(err error) error {
	var validacion *usuarios.ErrorValidacion
	if errors.As(err, &validacion) {
		p := phttp.NuevoProblema(http.StatusUnprocessableEntity, "validacion", "Hay datos inválidos")
		for _, c := range validacion.Campos {
			p.Errores = append(p.Errores, phttp.ErrorCampo{Campo: c.Campo, Codigo: usuarios.Codigo(c.Err)})
		}
		return p
	}
	var noSePudo *usuarios.NoSePudoEliminar
	if errors.As(err, &noSePudo) {
		// Envuelve al Problema para que el log del 503 tenga la causa (EscribirError).
		p := phttp.NuevoProblema(http.StatusServiceUnavailable, phttp.CodigoTiempoAgotado, "No se pudo eliminar la cuenta. Probá de nuevo")
		return fmt.Errorf("%w: %w", p, err)
	}
	var limite *usuarios.LimiteExcedido
	if errors.As(err, &limite) {
		p := phttp.NuevoProblema(http.StatusTooManyRequests, usuarios.Codigo(err), "Demasiados intentos. Probá de nuevo en un rato")
		segundos := int(math.Ceil(limite.Espera.Seconds()))
		p.Encabezados = http.Header{"Retry-After": {strconv.Itoa(max(segundos, 1))}}
		return p
	}
	switch {
	case errors.Is(err, usuarios.ErrNickTomado):
		return phttp.NuevoProblema(http.StatusConflict, usuarios.Codigo(err), "Ese nick ya está en uso")
	case errors.Is(err, usuarios.ErrCredencialesInvalidas):
		return phttp.NuevoProblema(http.StatusUnauthorized, usuarios.Codigo(err), "Nick o contraseña incorrectos")
	case errors.Is(err, usuarios.ErrContrasenaIncorrecta):
		return phttp.NuevoProblema(http.StatusForbidden, usuarios.Codigo(err), "La contraseña no es correcta")
	case errors.Is(err, usuarios.ErrCuentaSistema):
		return phttp.NuevoProblema(http.StatusForbidden, usuarios.Codigo(err), "La cuenta oficial no se puede eliminar")
	case errors.Is(err, usuarios.ErrPerfilNoEncontrado):
		return phttp.NuevoProblema(http.StatusNotFound, phttp.CodigoNoEncontrado, "No encontrado")
	case errors.Is(err, usuarios.ErrNoAutenticado):
		return phttp.NuevoProblema(http.StatusUnauthorized, usuarios.Codigo(err), "Tenés que ingresar")
	}
	return err
}

// Montar registra las rutas del tag usuarios.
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

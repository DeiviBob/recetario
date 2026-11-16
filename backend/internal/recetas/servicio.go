package recetas

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"recetario/internal/plataforma/ids"
)

// Paginación de "mis recetas" y sugerencias de tags.
const (
	LimitePorDefecto = 20
	LimiteMax        = 50
	TagsSugeridosMax = 10
)

// ErrLimiteInvalido indica que el tamaño de página pedido está fuera de 1..LimiteMax.
var ErrLimiteInvalido = nuevoError("limite_invalido")

// IngredienteEscalado es un ingrediente con su cantidad para las porciones pedidas.
type IngredienteEscalado struct {
	Ingrediente
	CantidadEscalada *float64
	CantidadMostrada *string
}

// Detalle es lo que se devuelve al leer una receta: el agregado más datos
// calculados que no se guardan (ARQUITECTURA §13.6 y §13.11).
type Detalle struct {
	Receta
	AutorNick         string
	PorcionesElegidas int
	Escalados         []IngredienteEscalado
}

// Pagina de "mis recetas". SiguienteCursor vacío = no hay más.
type Pagina struct {
	Recetas         []Resumen
	SiguienteCursor string
}

// Servicio son los casos de uso de recetas. La autorización vive acá (CLAUDE.md regla 5):
// el usuario siempre sale de la sesión (R14).
type Servicio struct {
	repo    Repositorio
	autores Autores
	reloj   func() time.Time
}

// NuevoServicio crea el servicio. reloj es time.Now en main.
func NuevoServicio(repo Repositorio, autores Autores, reloj func() time.Time) *Servicio {
	return &Servicio{repo: repo, autores: autores, reloj: reloj}
}

func (s *Servicio) ahora() time.Time {
	return s.reloj().UTC().Truncate(time.Microsecond)
}

// Crear guarda una receta nueva del usuario de la sesión. Siempre privada (R12).
func (s *Servicio) Crear(ctx context.Context, usuario uuid.UUID, autenticado bool, c Contenido) (Detalle, error) {
	if !autenticado {
		return Detalle{}, ErrNoAutenticado
	}
	listo, err := PrepararContenido(c, ids.Nuevo)
	if err != nil {
		return Detalle{}, err
	}
	id, err := ids.Nuevo()
	if err != nil {
		return Detalle{}, err
	}
	if err := s.repo.Crear(ctx, id, usuario, listo, s.ahora()); err != nil {
		return Detalle{}, err
	}
	return s.Obtener(ctx, usuario, true, id, nil)
}

// Obtener lee una receta. Si quien mira no puede verla → ErrNoEncontrada (404, no 403:
// no se filtra que existe). porciones nil = las de la receta.
func (s *Servicio) Obtener(ctx context.Context, usuario uuid.UUID, autenticado bool, id uuid.UUID, porciones *int) (Detalle, error) {
	r, err := s.repo.PorID(ctx, id)
	if err != nil {
		return Detalle{}, err
	}
	if !r.PuedeVer(usuario, autenticado) {
		return Detalle{}, ErrNoEncontrada
	}
	elegidas := r.PorcionesBase
	if porciones != nil {
		elegidas = *porciones
	}
	return s.detalle(ctx, r, elegidas)
}

func (s *Servicio) detalle(ctx context.Context, r Receta, elegidas int) (Detalle, error) {
	escalados := make([]IngredienteEscalado, len(r.Ingredientes))
	for i, ing := range r.Ingredientes {
		texto, err := CantidadMostrada(ing.Cantidad, ing.Unidad, r.PorcionesBase, elegidas)
		if err != nil {
			return Detalle{}, &ErrorValidacion{Campos: []CampoInvalido{{Campo: "porciones", Err: err}}}
		}
		e := IngredienteEscalado{Ingrediente: ing, CantidadMostrada: texto}
		if ing.Cantidad != nil {
			v, _ := Escalar(*ing.Cantidad, r.PorcionesBase, elegidas)
			e.CantidadEscalada = &v
		}
		escalados[i] = e
	}
	if len(r.Ingredientes) == 0 {
		// Sin ingredientes igual se validan las porciones pedidas.
		if _, err := Escalar(1, r.PorcionesBase, elegidas); err != nil {
			return Detalle{}, &ErrorValidacion{Campos: []CampoInvalido{{Campo: "porciones", Err: err}}}
		}
	}
	nick, err := s.autores.NickDe(ctx, r.UsuarioID)
	if err != nil {
		return Detalle{}, fmt.Errorf("autor de la receta: %w", err)
	}
	return Detalle{Receta: r, AutorNick: nick, PorcionesElegidas: elegidas, Escalados: escalados}, nil
}

// propia lee la receta y verifica que el usuario sea el dueño (R12): si no la
// puede ver → ErrNoEncontrada; si la ve pero no es suya → ErrSinPermiso.
func (s *Servicio) propia(ctx context.Context, usuario uuid.UUID, autenticado bool, id uuid.UUID) (Receta, error) {
	if !autenticado {
		return Receta{}, ErrNoAutenticado
	}
	r, err := s.repo.PorID(ctx, id)
	if err != nil {
		return Receta{}, err
	}
	if !r.PuedeVer(usuario, true) {
		return Receta{}, ErrNoEncontrada
	}
	if r.UsuarioID != usuario {
		return Receta{}, ErrSinPermiso
	}
	return r, nil
}

// conflicto arma el 409 con la versión vigente (o 404 si la borraron mientras tanto).
func (s *Servicio) conflicto(ctx context.Context, id uuid.UUID) error {
	r, err := s.repo.PorID(ctx, id)
	if err != nil {
		return err
	}
	return &ConflictoVersion{VersionActual: r.Version}
}

// Actualizar reemplaza el contenido de una receta propia si version coincide (R13).
func (s *Servicio) Actualizar(ctx context.Context, usuario uuid.UUID, autenticado bool, id uuid.UUID, version int, c Contenido) (Detalle, error) {
	var d Detalle
	err := s.repo.EnTx(ctx, func(ctx context.Context) error {
		r, err := s.propia(ctx, usuario, autenticado, id)
		if err != nil {
			return err
		}
		listo, err := PrepararContenido(c, ids.Nuevo)
		if err != nil {
			return err
		}
		if r.Version != version {
			return &ConflictoVersion{VersionActual: r.Version}
		}
		if _, err := s.repo.Actualizar(ctx, id, version, listo, s.ahora()); errors.Is(err, ErrNoEncontrada) {
			return s.conflicto(ctx, id)
		} else if err != nil {
			return err
		}
		d, err = s.Obtener(ctx, usuario, true, id, nil)
		return err
	})
	return d, err
}

// CambiarVisibilidad pasa una receta propia a privada o pública. También usa version (R13).
func (s *Servicio) CambiarVisibilidad(ctx context.Context, usuario uuid.UUID, autenticado bool, id uuid.UUID, version int, v Visibilidad) (Detalle, error) {
	var d Detalle
	err := s.repo.EnTx(ctx, func(ctx context.Context) error {
		r, err := s.propia(ctx, usuario, autenticado, id)
		if err != nil {
			return err
		}
		if !v.Valida() {
			return &ErrorValidacion{Campos: []CampoInvalido{{Campo: "visibilidad", Err: ErrVisibilidadInvalida}}}
		}
		if r.Version != version {
			return &ConflictoVersion{VersionActual: r.Version}
		}
		if _, err := s.repo.CambiarVisibilidad(ctx, id, version, v, s.ahora()); errors.Is(err, ErrNoEncontrada) {
			return s.conflicto(ctx, id)
		} else if err != nil {
			return err
		}
		d, err = s.Obtener(ctx, usuario, true, id, nil)
		return err
	})
	return d, err
}

// Eliminar borra (soft delete) una receta propia. El aviso de "receta en uso" (R7) llega en la Fase 3.
func (s *Servicio) Eliminar(ctx context.Context, usuario uuid.UUID, autenticado bool, id uuid.UUID) error {
	return s.repo.EnTx(ctx, func(ctx context.Context) error {
		if _, err := s.propia(ctx, usuario, autenticado, id); err != nil {
			return err
		}
		return s.repo.Eliminar(ctx, id, s.ahora())
	})
}

// ListarMias devuelve una página de las recetas del usuario, de la más
// recientemente actualizada a la más vieja. cursor "" = primera página.
func (s *Servicio) ListarMias(ctx context.Context, usuario uuid.UUID, autenticado bool, cursor string, limite int) (Pagina, error) {
	if !autenticado {
		return Pagina{}, ErrNoAutenticado
	}
	if limite == 0 {
		limite = LimitePorDefecto
	}
	if limite < 1 || limite > LimiteMax {
		return Pagina{}, &ErrorValidacion{Campos: []CampoInvalido{{Campo: "limite", Err: ErrLimiteInvalido}}}
	}
	antesDe := primeraPagina
	if cursor != "" {
		c, err := DecodificarCursor(cursor)
		if err != nil {
			return Pagina{}, err
		}
		antesDe = c
	}
	// Se pide uno de más para saber si hay otra página sin un COUNT.
	filas, err := s.repo.ListarDeUsuario(ctx, usuario, antesDe, limite+1)
	if err != nil {
		return Pagina{}, err
	}
	p := Pagina{Recetas: filas}
	if len(filas) > limite {
		p.Recetas = filas[:limite]
		ultima := p.Recetas[limite-1]
		p.SiguienteCursor = CodificarCursor(Cursor{ActualizadaEn: ultima.ActualizadaEn, ID: ultima.ID})
	}
	return p, nil
}

// MisTags sugiere tags que el usuario ya usó y empiezan con prefijo (normalizado como tag).
func (s *Servicio) MisTags(ctx context.Context, usuario uuid.UUID, autenticado bool, prefijo string) ([]string, error) {
	if !autenticado {
		return nil, ErrNoAutenticado
	}
	return s.repo.TagsDeUsuario(ctx, usuario, NormalizarTag(prefijo), TagsSugeridosMax)
}

// primeraPagina es un cursor posterior a cualquier receta (keyset sin OR en la query).
var primeraPagina = Cursor{
	ActualizadaEn: time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC),
	ID:            uuid.Max,
}

// CodificarCursor arma el cursor opaco (base64url de "actualizada_en|id").
func CodificarCursor(c Cursor) string {
	crudo := c.ActualizadaEn.UTC().Format(time.RFC3339Nano) + "|" + c.ID.String()
	return base64.RawURLEncoding.EncodeToString([]byte(crudo))
}

// DecodificarCursor es la inversa de CodificarCursor. ErrCursorInvalido si no se puede leer.
func DecodificarCursor(s string) (Cursor, error) {
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return Cursor{}, ErrCursorInvalido
	}
	fecha, id, ok := strings.Cut(string(b), "|")
	if !ok {
		return Cursor{}, ErrCursorInvalido
	}
	t, err := time.Parse(time.RFC3339Nano, fecha)
	if err != nil {
		return Cursor{}, ErrCursorInvalido
	}
	u, err := uuid.Parse(id)
	if err != nil {
		return Cursor{}, ErrCursorInvalido
	}
	return Cursor{ActualizadaEn: t, ID: u}, nil
}

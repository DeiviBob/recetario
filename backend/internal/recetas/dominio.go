// Package recetas es el módulo de recetas (ARQUITECTURA §2 y §5): el agregado
// Receta, sus reglas (spec R1–R14), tags, cantidades y escalado de porciones.
// Este archivo y los dominio_*.go son puros: sin base, sin http.
package recetas

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"golang.org/x/text/unicode/norm"
)

// Visibilidad de una receta (R12: toda receta nueva es privada).
type Visibilidad string

// Valores de Visibilidad.
const (
	Privada Visibilidad = "privada"
	Publica Visibilidad = "publica"
)

// Valida dice si es uno de los valores conocidos.
func (v Visibilidad) Valida() bool { return v == Privada || v == Publica }

// Ingrediente de una receta. Cantidad nil = "c/n", "a gusto" (R2). CantidadMax
// no nil = rango (Cantidad es el mínimo, §5.1). Seccion es el título del grupo
// ("Para el relleno"): los ítems seguidos con la misma sección forman un grupo.
// Los campos nuevos son omitempty: el JSONB de las recetas sin secciones ni
// rangos queda como antes de la Fase 10.
type Ingrediente struct {
	ID          uuid.UUID `json:"id"`
	Orden       int       `json:"orden"`
	Nombre      string    `json:"nombre"`
	Cantidad    *float64  `json:"cantidad"`
	CantidadMax *float64  `json:"cantidadMax,omitempty"`
	Unidad      *string   `json:"unidad"`
	Nota        *string   `json:"nota"`
	Seccion     *string   `json:"seccion,omitempty"`
}

// Paso de una receta. Seccion es como la de Ingrediente (independiente de ella).
type Paso struct {
	ID      uuid.UUID `json:"id"`
	Orden   int       `json:"orden"`
	Texto   string    `json:"texto"`
	Seccion *string   `json:"seccion,omitempty"`
}

// Observacion es una nota que no es un paso.
type Observacion struct {
	ID    uuid.UUID `json:"id"`
	Texto string    `json:"texto"`
}

// Foto de una receta (R9). MediaID es una foto subida a media (nunca una ruta).
type Foto struct {
	ID          uuid.UUID `json:"id"`
	Orden       int       `json:"orden"`
	MediaID     uuid.UUID `json:"mediaId"`
	Descripcion *string   `json:"descripcion"`
}

// BasadaEn indica de qué receta es copia (Fase 8).
type BasadaEn struct {
	RecetaID  uuid.UUID
	UsuarioID uuid.UUID
}

// Contenido es lo que el dueño edita de una receta. Las etiquetas JSON son las
// de las columnas jsonb (ARQUITECTURA §3).
type Contenido struct {
	Nombre        string
	PorcionesBase int
	Ingredientes  []Ingrediente
	Pasos         []Paso
	Observaciones []Observacion
	Fotos         []Foto
	Tags          []string
}

// Receta es el agregado completo: se lee y se guarda entera (CLAUDE.md regla 6).
type Receta struct {
	ID          uuid.UUID
	UsuarioID   uuid.UUID
	Visibilidad Visibilidad
	BasadaEn    *BasadaEn
	Contenido
	CreadaEn      time.Time
	ActualizadaEn time.Time
	Version       int
}

// PuedeVer dice si viewer la puede ver: el dueño ve todo; los demás (y quien no tiene sesión) solo las públicas.
func (r Receta) PuedeVer(viewer uuid.UUID, conSesion bool) bool {
	return r.Visibilidad == Publica || (conSesion && r.UsuarioID == viewer)
}

// Límites que el spec no fija (ARQUITECTURA §14, Fase 2).
const (
	NombreLargoMax       = 200
	IngredientesMax      = 100
	UnidadLargoMax       = 30
	NotaLargoMax         = 1000
	PasosMax             = 100
	PasoLargoMax         = 5000
	ObservacionesMax     = 50
	ObservacionLargoMax  = 2000
	IngredienteNombreMax = 200
	// FotosMax es el máximo de fotos de una receta (R9).
	FotosMax = 10
	// FotoDescripcionMax es el largo máximo de la descripción de una foto.
	FotoDescripcionMax = 500
	// SeccionLargoMax es el largo máximo del título de una sección (Fase 10).
	SeccionLargoMax = 100
	// SeccionesMax es el máximo de títulos distintos por lista (ingredientes o pasos).
	SeccionesMax = 20
)

// errorDeDominio es un error con un código estable que viaja a la API tal cual.
type errorDeDominio struct{ codigo string }

func (e *errorDeDominio) Error() string { return e.codigo }

func nuevoError(codigo string) error { return &errorDeDominio{codigo: codigo} }

// Errores de dominio. El texto de cada uno es su código estable.
var (
	ErrNombreVacio         = nuevoError("nombre_vacio")
	ErrTextoVacio          = nuevoError("texto_vacio")
	ErrMuyLargo            = nuevoError("muy_largo")
	ErrDemasiadosElementos = nuevoError("demasiados_elementos")
	ErrPorcionesInvalidas  = nuevoError("porciones_invalidas")
	ErrCantidadInvalida    = nuevoError("cantidad_invalida")
	ErrIDRepetido          = nuevoError("id_repetido")
	ErrFotoInvalida        = nuevoError("foto_invalida")
	ErrTagMuyLargo         = nuevoError("tag_muy_largo")
	ErrDemasiadosTags      = nuevoError("demasiados_tags")
	ErrVisibilidadInvalida = nuevoError("visibilidad_invalida")
	ErrCursorInvalido      = nuevoError("cursor_invalido")
	ErrDemasiadasRecetas   = nuevoError("demasiadas_recetas")
	ErrRangoInvalido       = nuevoError("rango_invalido")
	ErrDemasiadasSecciones = nuevoError("demasiadas_secciones")

	ErrNoEncontrada     = nuevoError("no_encontrado")
	ErrSinPermiso       = nuevoError("sin_permiso")
	ErrNoAutenticado    = nuevoError("no_autenticado")
	ErrConflictoVersion = nuevoError("conflicto_version")
)

// Codigo devuelve el código estable de un error de dominio, o "" si no lo es.
func Codigo(err error) string {
	var e *errorDeDominio
	if errors.As(err, &e) {
		return e.codigo
	}
	return ""
}

// CampoInvalido es un error de validación de un campo (ruta tipo "ingredientes[2].cantidad").
type CampoInvalido struct {
	Campo string
	Err   error
	// Ref es la receta referenciada que causó el error (referencia_invalida, referencia_propia).
	Ref *uuid.UUID
}

// ErrorValidacion junta los campos inválidos de una solicitud (→ 422).
type ErrorValidacion struct {
	Campos []CampoInvalido
}

func (e *ErrorValidacion) Error() string {
	partes := make([]string, len(e.Campos))
	for i, c := range e.Campos {
		partes[i] = c.Campo + ": " + c.Err.Error()
	}
	return "validación: " + strings.Join(partes, ", ")
}

func (e *ErrorValidacion) agregar(campo string, err error) {
	e.Campos = append(e.Campos, CampoInvalido{Campo: campo, Err: err})
}

func (e *ErrorValidacion) agregarRef(campo string, err error, ref uuid.UUID) {
	e.Campos = append(e.Campos, CampoInvalido{Campo: campo, Err: err, Ref: &ref})
}

// ConflictoVersion es ErrConflictoVersion con la versión vigente (R13 → 409).
type ConflictoVersion struct {
	VersionActual int
}

func (e *ConflictoVersion) Error() string { return ErrConflictoVersion.Error() }

// Unwrap permite errors.Is(err, ErrConflictoVersion) y Codigo(err).
func (e *ConflictoVersion) Unwrap() error { return ErrConflictoVersion }

// GeneradorID crea ids para los ítems nuevos (UUIDv7 en producción).
type GeneradorID func() (uuid.UUID, error)

// PrepararContenido normaliza y valida lo que manda el dueño (pipeline de
// ARQUITECTURA §5, pasos 2 y 3): recorta textos, normaliza tags, reasigna
// `orden` 0..n-1 (R3), conserva los ids que vienen y genera los que faltan.
// Valida R1, R2, R10 y los límites; devuelve *ErrorValidacion con todos los campos inválidos.
// Las referencias [[id|texto]] las valida ValidarReferencias (y el servicio, su visibilidad).
func PrepararContenido(c Contenido, nuevoID GeneradorID) (Contenido, error) {
	var v ErrorValidacion
	out := Contenido{PorcionesBase: c.PorcionesBase}

	out.Nombre = limpiar(c.Nombre)
	validarTexto(&v, "nombre", out.Nombre, NombreLargoMax, ErrNombreVacio)
	if c.PorcionesBase < 1 || c.PorcionesBase > PorcionesMax {
		v.agregar("porcionesBase", ErrPorcionesInvalidas)
	}

	ids := map[uuid.UUID]bool{}
	asignarID := func(campo string, id uuid.UUID) (uuid.UUID, error) {
		if id == uuid.Nil {
			return nuevoID()
		}
		if ids[id] {
			v.agregar(campo, ErrIDRepetido)
		}
		ids[id] = true
		return id, nil
	}

	if len(c.Ingredientes) > IngredientesMax {
		v.agregar("ingredientes", ErrDemasiadosElementos)
	}
	out.Ingredientes = make([]Ingrediente, 0, len(c.Ingredientes))
	secciones := contadorSecciones{}
	for i, ing := range c.Ingredientes {
		campo := fmt.Sprintf("ingredientes[%d]", i)
		id, err := asignarID(campo+".id", ing.ID)
		if err != nil {
			return Contenido{}, err
		}
		nuevo := Ingrediente{ID: id, Orden: i, Nombre: limpiar(ing.Nombre), Cantidad: ing.Cantidad,
			CantidadMax: ing.CantidadMax, Unidad: opcional(ing.Unidad), Nota: opcional(ing.Nota),
			Seccion: opcional(ing.Seccion)}
		validarTexto(&v, campo+".nombre", nuevo.Nombre, IngredienteNombreMax, ErrNombreVacio)
		if nuevo.Cantidad != nil {
			if err := ValidarCantidad(*nuevo.Cantidad); err != nil {
				v.agregar(campo+".cantidad", err)
			} else if err := ValidarRango(nuevo.Cantidad, nuevo.CantidadMax); err != nil {
				v.agregar(campo+".cantidadMax", err)
			}
		} else if nuevo.CantidadMax != nil {
			v.agregar(campo+".cantidadMax", ErrRangoInvalido)
		}
		secciones.agregar(&v, campo, nuevo.Seccion)
		if nuevo.Unidad != nil && utf8.RuneCountInString(*nuevo.Unidad) > UnidadLargoMax {
			v.agregar(campo+".unidad", ErrMuyLargo)
		}
		if nuevo.Nota != nil && utf8.RuneCountInString(*nuevo.Nota) > NotaLargoMax {
			v.agregar(campo+".nota", ErrMuyLargo)
		}
		out.Ingredientes = append(out.Ingredientes, nuevo)
	}
	secciones.validar(&v, "ingredientes")

	if len(c.Pasos) > PasosMax {
		v.agregar("pasos", ErrDemasiadosElementos)
	}
	out.Pasos = make([]Paso, 0, len(c.Pasos))
	secciones = contadorSecciones{}
	for i, p := range c.Pasos {
		campo := fmt.Sprintf("pasos[%d]", i)
		id, err := asignarID(campo+".id", p.ID)
		if err != nil {
			return Contenido{}, err
		}
		nuevo := Paso{ID: id, Orden: i, Texto: limpiar(p.Texto), Seccion: opcional(p.Seccion)}
		validarTexto(&v, campo+".texto", nuevo.Texto, PasoLargoMax, ErrTextoVacio)
		secciones.agregar(&v, campo, nuevo.Seccion)
		out.Pasos = append(out.Pasos, nuevo)
	}
	secciones.validar(&v, "pasos")

	if len(c.Observaciones) > ObservacionesMax {
		v.agregar("observaciones", ErrDemasiadosElementos)
	}
	out.Observaciones = make([]Observacion, 0, len(c.Observaciones))
	for i, o := range c.Observaciones {
		campo := fmt.Sprintf("observaciones[%d]", i)
		id, err := asignarID(campo+".id", o.ID)
		if err != nil {
			return Contenido{}, err
		}
		nuevo := Observacion{ID: id, Texto: limpiar(o.Texto)}
		validarTexto(&v, campo+".texto", nuevo.Texto, ObservacionLargoMax, ErrTextoVacio)
		out.Observaciones = append(out.Observaciones, nuevo)
	}

	// R9: hasta FotosMax, en orden (la primera es la portada). Que cada mediaId sea
	// una foto del autor y libre lo verifica el servicio con el módulo media.
	if len(c.Fotos) > FotosMax {
		v.agregar("fotos", ErrDemasiadosElementos)
	}
	out.Fotos = make([]Foto, 0, len(c.Fotos))
	medias := map[uuid.UUID]bool{}
	for i, f := range c.Fotos {
		campo := fmt.Sprintf("fotos[%d]", i)
		id, err := asignarID(campo+".id", f.ID)
		if err != nil {
			return Contenido{}, err
		}
		switch {
		case f.MediaID == uuid.Nil:
			v.agregar(campo+".mediaId", ErrFotoInvalida)
		case medias[f.MediaID]:
			v.agregar(campo+".mediaId", ErrIDRepetido)
		}
		medias[f.MediaID] = true
		nueva := Foto{ID: id, Orden: i, MediaID: f.MediaID, Descripcion: opcional(f.Descripcion)}
		if nueva.Descripcion != nil && utf8.RuneCountInString(*nueva.Descripcion) > FotoDescripcionMax {
			v.agregar(campo+".descripcion", ErrMuyLargo)
		}
		out.Fotos = append(out.Fotos, nueva)
	}

	tags, err := NormalizarTags(c.Tags)
	if err != nil {
		v.agregar("tags", err)
	}
	out.Tags = tags

	if len(v.Campos) > 0 {
		return Contenido{}, &v
	}
	return out, nil
}

// contadorSecciones valida el largo de cada título y cuenta los distintos de una
// lista (mismo texto exacto después de limpiar: un título repetido en dos tramos
// cuenta una vez; "Masa" y "masa" son dos).
type contadorSecciones map[string]bool

func (cs contadorSecciones) agregar(v *ErrorValidacion, campo string, seccion *string) {
	if seccion == nil {
		return
	}
	if utf8.RuneCountInString(*seccion) > SeccionLargoMax {
		v.agregar(campo+".seccion", ErrMuyLargo)
	}
	cs[*seccion] = true
}

func (cs contadorSecciones) validar(v *ErrorValidacion, lista string) {
	if len(cs) > SeccionesMax {
		v.agregar(lista, ErrDemasiadasSecciones)
	}
}

// limpiar pasa a NFC y recorta espacios.
func limpiar(s string) string { return strings.TrimSpace(norm.NFC.String(s)) }

// opcional limpia un texto opcional; vacío → nil.
func opcional(s *string) *string {
	if s == nil {
		return nil
	}
	l := limpiar(*s)
	if l == "" {
		return nil
	}
	return &l
}

func validarTexto(v *ErrorValidacion, campo, texto string, maximo int, errVacio error) {
	switch {
	case texto == "":
		v.agregar(campo, errVacio)
	case utf8.RuneCountInString(texto) > maximo:
		v.agregar(campo, ErrMuyLargo)
	}
}

// NombresIngredientes une los nombres para la columna de búsqueda (ARQUITECTURA §3).
func NombresIngredientes(ings []Ingrediente) string {
	nombres := make([]string, len(ings))
	for i, ing := range ings {
		nombres[i] = ing.Nombre
	}
	return strings.Join(nombres, " ")
}

// MediaIDs son los mediaId de las fotos, en orden.
func MediaIDs(fotos []Foto) []uuid.UUID {
	out := make([]uuid.UUID, len(fotos))
	for i, f := range fotos {
		out[i] = f.MediaID
	}
	return out
}

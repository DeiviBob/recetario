// Package colecciones es el módulo de colecciones personales de recetas
// (ARQUITECTURA §2 y §7). Reglas puras: sin imports de infraestructura.
package colecciones

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"golang.org/x/text/unicode/norm"
)

// Visibilidad de una colección (independiente de la de sus recetas).
type Visibilidad string

// Visibilidades posibles. Una colección nueva es privada.
const (
	Privada Visibilidad = "privada"
	Publica Visibilidad = "publica"
)

// Valida dice si es una de las visibilidades conocidas.
func (v Visibilidad) Valida() bool { return v == Privada || v == Publica }

// Límites que el spec no fija (ARQUITECTURA §7 y §14, Fase 6; confirmados).
const (
	NombreLargoMax      = 100
	DescripcionLargoMax = 1000
	// RecetasMax por colección (cuentan también las no disponibles).
	RecetasMax = 500
	// ColeccionesMax por usuario.
	ColeccionesMax = 100
)

// Coleccion es una colección con sus datos (sin las recetas).
type Coleccion struct {
	ID              uuid.UUID
	UsuarioID       uuid.UUID
	Nombre          string
	Descripcion     *string
	Visibilidad     Visibilidad
	CantidadRecetas int
	CreadaEn        time.Time
	ActualizadaEn   time.Time
	Version         int
}

// PuedeVer dice si viewer la puede ver: el dueño siempre; los demás (y quien no tiene
// sesión, viewer = uuid.Nil) solo las públicas.
func (c Coleccion) PuedeVer(viewer uuid.UUID) bool {
	return c.Visibilidad == Publica || (viewer != uuid.Nil && c.UsuarioID == viewer)
}

// EsDe dice si la colección es de usuario.
func (c Coleccion) EsDe(usuario uuid.UUID) bool {
	return usuario != uuid.Nil && c.UsuarioID == usuario
}

// Datos son los campos que edita el dueño.
type Datos struct {
	Nombre      string
	Descripcion *string
}

// errorDeDominio es un error con un código estable que viaja a la API tal cual.
type errorDeDominio struct{ codigo string }

func (e *errorDeDominio) Error() string { return e.codigo }

func nuevoError(codigo string) error { return &errorDeDominio{codigo: codigo} }

// Errores de dominio. El texto de cada uno es su código estable.
var (
	ErrNombreVacio         = nuevoError("nombre_vacio")
	ErrMuyLargo            = nuevoError("muy_largo")
	ErrVisibilidadInvalida = nuevoError("visibilidad_invalida")
	ErrLimiteInvalido      = nuevoError("limite_invalido")
	ErrRecetaInvalida      = nuevoError("receta_invalida")
	ErrDemasiadosElementos = nuevoError("demasiados_elementos")
	ErrCursorInvalido      = nuevoError("cursor_invalido")
	ErrPosicionInvalida    = nuevoError("posicion_invalida")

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

// CampoInvalido es un error de validación de un campo.
type CampoInvalido struct {
	Campo string
	Err   error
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

func invalido(campo string, err error) *ErrorValidacion {
	return &ErrorValidacion{Campos: []CampoInvalido{{Campo: campo, Err: err}}}
}

// ConflictoVersion es ErrConflictoVersion con la versión vigente (R13 → 409).
type ConflictoVersion struct {
	VersionActual int
}

func (e *ConflictoVersion) Error() string { return ErrConflictoVersion.Error() }

// Unwrap permite errors.Is(err, ErrConflictoVersion) y Codigo(err).
func (e *ConflictoVersion) Unwrap() error { return ErrConflictoVersion }

func limpiar(s string) string { return strings.TrimSpace(norm.NFC.String(s)) }

// PrepararDatos recorta (NFC + espacios) y valida nombre (1–100) y descripción (≤ 1000;
// vacía → nil). Los largos se cuentan en caracteres, como char_length en Postgres.
func PrepararDatos(nombre string, descripcion *string) (Datos, error) {
	var v ErrorValidacion
	d := Datos{Nombre: limpiar(nombre)}
	switch n := utf8.RuneCountInString(d.Nombre); {
	case n == 0:
		v.Campos = append(v.Campos, CampoInvalido{Campo: "nombre", Err: ErrNombreVacio})
	case n > NombreLargoMax:
		v.Campos = append(v.Campos, CampoInvalido{Campo: "nombre", Err: ErrMuyLargo})
	}
	if descripcion != nil {
		if t := limpiar(*descripcion); t != "" {
			d.Descripcion = &t
			if utf8.RuneCountInString(t) > DescripcionLargoMax {
				v.Campos = append(v.Campos, CampoInvalido{Campo: "descripcion", Err: ErrMuyLargo})
			}
		}
	}
	if len(v.Campos) > 0 {
		return Datos{}, &v
	}
	return d, nil
}

// PosicionAcotada lleva posicion al rango 0..cantidad-1 (mover "más allá del final"
// deja la receta última). cantidad tiene que ser ≥ 1.
func PosicionAcotada(posicion, cantidad int) int {
	return max(0, min(posicion, cantidad-1))
}

// Item es una receta dentro de una colección, en su posición.
type Item struct {
	RecetaID uuid.UUID
	Orden    int
}

// Tarjeta es lo que se muestra de una receta disponible (con el nick de su autor).
type Tarjeta struct {
	ID            uuid.UUID
	Nombre        string
	AutorNick     string
	PorcionesBase int
	Tags          []string
	Portada       *uuid.UUID
}

// ItemVisto es un ítem como lo ve una persona. Si la receta no está disponible para
// ella (privada ajena o borrada), no lleva Tarjeta (R8) y RecetaID solo lo recibe el
// dueño de la colección (para poder quitarlo; a los demás no se les confirma que exista).
type ItemVisto struct {
	Disponible bool
	RecetaID   *uuid.UUID
	Tarjeta    *Tarjeta
}

// Ver arma los ítems tal como los ve quien mira: visibles son las recetas que puede
// ver (de recetas.ResumenesVisibles) y esDueno, si es el dueño de la colección.
func Ver(items []Item, visibles map[uuid.UUID]Tarjeta, esDueno bool) []ItemVisto {
	out := make([]ItemVisto, len(items))
	for i, it := range items {
		id := it.RecetaID
		if t, ok := visibles[id]; ok {
			out[i] = ItemVisto{Disponible: true, RecetaID: &id, Tarjeta: &t}
			continue
		}
		if esDueno {
			out[i] = ItemVisto{RecetaID: &id}
		}
	}
	return out
}

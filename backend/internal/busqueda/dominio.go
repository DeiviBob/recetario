// Package busqueda es el módulo de búsqueda (ARQUITECTURA §6, spec R11): recetas
// públicas y propias con el orden nombre > tags > ingredientes, #tag exacto y
// usuarios por nick. Lee las tablas de recetas con su propio repositorio de solo
// lectura. Este archivo es puro: sin base ni http.
package busqueda

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"recetario/internal/recetas"
)

// Límites de la búsqueda (ARQUITECTURA §6).
const (
	QLargoMin = 2
	QLargoMax = 100
	// PalabrasMax acota el tamaño del tsquery y de los LIKE: las demás se ignoran.
	PalabrasMax = 8
	PorPagina   = 20
	// PaginasMax: con ranking se pagina por offset con tope (200 resultados).
	PaginasMax      = 10
	NickBusquedaMax = 30
)

// errorDeDominio es un error con un código estable que viaja a la API tal cual.
type errorDeDominio struct{ codigo string }

func (e *errorDeDominio) Error() string { return e.codigo }

func nuevoError(codigo string) error { return &errorDeDominio{codigo: codigo} }

// Errores de dominio. El texto de cada uno es su código estable.
var (
	ErrBusquedaInvalida   = nuevoError("busqueda_invalida")
	ErrPaginaInvalida     = nuevoError("pagina_invalida")
	ErrDemasiadosIntentos = nuevoError("demasiados_intentos")
	ErrTiempoAgotado      = nuevoError("tiempo_agotado")
	ErrNoAutenticado      = nuevoError("no_autenticado")
)

// Codigo devuelve el código estable de un error de dominio, o "" si no lo es.
func Codigo(err error) string {
	var e *errorDeDominio
	if errors.As(err, &e) {
		return e.codigo
	}
	return ""
}

// Consulta es lo que escribió quien busca, ya separado. Las tildes se quitan en
// SQL con normalizar(), la misma función que llena las columnas *_busqueda.
type Consulta struct {
	// Tag no vacío = búsqueda de tag exacto (la consulta empezaba con #).
	Tag string
	// Palabras en minúsculas, solo letras y dígitos, hasta PalabrasMax.
	Palabras []string
	// Texto son las palabras unidas por espacio (para LIKE y word_similarity):
	// sin %, _ ni operadores de tsquery, porque no son letras.
	Texto string
}

// EsTag dice si es una búsqueda de tag exacto.
func (c Consulta) EsTag() bool { return c.Tag != "" }

// NuevaConsulta valida y separa q: 2 a 100 caracteres; si empieza con # es un
// tag exacto (normalizado como los tags de las recetas, spec §3).
func NuevaConsulta(q string) (Consulta, error) {
	q = strings.TrimSpace(q)
	if n := utf8.RuneCountInString(q); n < QLargoMin || n > QLargoMax {
		return Consulta{}, ErrBusquedaInvalida
	}
	if strings.HasPrefix(q, "#") {
		tag := recetas.NormalizarTag(q)
		if tag == "" {
			return Consulta{}, ErrBusquedaInvalida
		}
		return Consulta{Tag: tag}, nil
	}
	palabras := strings.FieldsFunc(strings.ToLower(q), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	if len(palabras) == 0 {
		return Consulta{}, ErrBusquedaInvalida
	}
	if len(palabras) > PalabrasMax {
		palabras = palabras[:PalabrasMax]
	}
	return Consulta{Palabras: palabras, Texto: strings.Join(palabras, " ")}, nil
}

// TSQuery arma el texto para to_tsquery: todas las palabras (AND) y la última
// como prefijo (se está escribiendo). Las palabras ya son solo letras y dígitos:
// el usuario no puede meter operadores.
func (c Consulta) TSQuery() string { return c.tsquery("") }

// TSNombre es TSQuery restringido al peso A de doc_busqueda (el nombre).
func (c Consulta) TSNombre() string { return c.tsquery("a") }

// TSTags es TSQuery restringido al peso B de doc_busqueda (los tags).
func (c Consulta) TSTags() string { return c.tsquery("b") }

func (c Consulta) tsquery(peso string) string {
	partes := make([]string, len(c.Palabras))
	for i, p := range c.Palabras {
		switch {
		case i == len(c.Palabras)-1:
			partes[i] = p + ":*" + peso
		case peso != "":
			partes[i] = p + ":" + peso
		default:
			partes[i] = p
		}
	}
	return strings.Join(partes, " & ")
}

// CorregirMin es el largo mínimo de una palabra para corregirla (las cortas se
// dejan: "sal" o un prefijo que se está escribiendo).
const CorregirMin = 4

// ConPalabras es la misma consulta con otras palabras (las corregidas).
func (c Consulta) ConPalabras(palabras []string) Consulta {
	return Consulta{Palabras: palabras, Texto: strings.Join(palabras, " ")}
}

// Desde es el offset de una página (1 a PaginasMax).
func Desde(pagina int) (int, error) {
	if pagina < 1 || pagina > PaginasMax {
		return 0, ErrPaginaInvalida
	}
	return (pagina - 1) * PorPagina, nil
}

// NuevaConsultaUsuarios valida la búsqueda de usuarios: con o sin @, en
// minúsculas, solo lo que puede ir en un nick ([a-z0-9_]), de 2 a 30.
func NuevaConsultaUsuarios(q string) (string, error) {
	q = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(q)), "@")
	var b strings.Builder
	for _, r := range q {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' {
			b.WriteRune(r)
		}
	}
	limpio := b.String()
	if n := len(limpio); n < QLargoMin || n > NickBusquedaMax {
		return "", ErrBusquedaInvalida
	}
	return limpio, nil
}

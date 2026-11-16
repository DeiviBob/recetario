package busqueda

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// Alcance de una búsqueda: las públicas de todos, o todas las de un usuario.
type Alcance struct {
	Publicas bool
	Usuario  uuid.UUID
}

// Fila es una receta encontrada.
type Fila struct {
	ID            uuid.UUID
	Nombre        string
	UsuarioID     uuid.UUID
	Visibilidad   string
	PorcionesBase int
	Tags          []string
	ActualizadaEn time.Time
	Portada       *uuid.UUID
}

// Repositorio es lo que el módulo necesita de la base (lo implementa busqueda/postgres).
type Repositorio interface {
	// EnLectura corre fn en una transacción corta de solo lectura con el plazo de
	// la búsqueda (statement_timeout). Si se corta → ErrTiempoAgotado.
	EnLectura(ctx context.Context, fn func(ctx context.Context) error) error
	// Nivel devuelve hasta limite recetas del nivel (3 = nombre, 2 = tags,
	// 1 = cualquier campo), ordenadas por puntaje y fecha.
	Nivel(ctx context.Context, a Alcance, nivel int, c Consulta, limite int) ([]Fila, error)
	// Tag devuelve las recetas con ese tag exacto, de la más nueva a la más vieja.
	Tag(ctx context.Context, a Alcance, tag string, desde, limite int) ([]Fila, error)
	// Usuarios busca nicks por prefijo (escapado para LIKE) o parecido.
	Usuarios(ctx context.Context, prefijo, q string, limite int) ([]string, error)
	// Corregir devuelve, para cada palabra, la más parecida del vocabulario de las
	// recetas públicas (ella misma si está; la original si no hay ninguna parecida).
	Corregir(ctx context.Context, palabras []string) ([]string, error)
	// RefrescarVocabulario recalcula el vocabulario del corrector.
	RefrescarVocabulario(ctx context.Context) error
}

// Autores da los nicks visibles (lo implementa usuarios con NicksDe).
type Autores interface {
	NicksDe(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error)
}

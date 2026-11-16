package recetas

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// Resumen es una receta en un listado (sin el contenido completo).
type Resumen struct {
	ID            uuid.UUID
	Nombre        string
	Visibilidad   Visibilidad
	PorcionesBase int
	Tags          []string
	ActualizadaEn time.Time
}

// Cursor de "mis recetas": la última fila de la página anterior (keyset).
type Cursor struct {
	ActualizadaEn time.Time
	ID            uuid.UUID
}

// Repositorio es lo que el módulo necesita de la base (lo implementa recetas/postgres).
// Todas las lecturas ignoran las recetas borradas (soft delete).
type Repositorio interface {
	// EnTx corre fn en una transacción (el pgx.Tx viaja en el contexto).
	EnTx(ctx context.Context, fn func(ctx context.Context) error) error
	// Crear guarda una receta nueva: siempre privada y con version 1 (R12).
	Crear(ctx context.Context, id, usuarioID uuid.UUID, c Contenido, ahora time.Time) error
	// PorID devuelve ErrNoEncontrada si no existe o está borrada.
	PorID(ctx context.Context, id uuid.UUID) (Receta, error)
	// Actualizar reemplaza el contenido si la versión coincide (R13) y devuelve
	// la nueva. Si no coincide (o ya no existe) devuelve ErrNoEncontrada.
	Actualizar(ctx context.Context, id uuid.UUID, version int, c Contenido, ahora time.Time) (int, error)
	// CambiarVisibilidad igual que Actualizar, solo para la visibilidad.
	CambiarVisibilidad(ctx context.Context, id uuid.UUID, version int, v Visibilidad, ahora time.Time) (int, error)
	// Eliminar hace soft delete. ErrNoEncontrada si ya no estaba.
	Eliminar(ctx context.Context, id uuid.UUID, ahora time.Time) error
	// ListarDeUsuario devuelve hasta limite recetas anteriores al cursor, de la más reciente a la más vieja.
	ListarDeUsuario(ctx context.Context, usuarioID uuid.UUID, antesDe Cursor, limite int) ([]Resumen, error)
	// TagsDeUsuario devuelve los tags que usó el usuario que empiezan con prefijo (sin tildes), los más usados primero.
	TagsDeUsuario(ctx context.Context, usuarioID uuid.UUID, prefijo string, limite int) ([]string, error)
}

// Autores da el nick visible del autor de una receta (lo implementa el módulo
// usuarios; un autor eliminado se ve como "anonimo").
type Autores interface {
	NickDe(ctx context.Context, usuarioID uuid.UUID) (string, error)
}

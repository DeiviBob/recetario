package colecciones

import (
	"context"
	"time"

	"github.com/google/uuid"

	"recetario/internal/recetas"
)

// Cursor de los listados de colecciones: la última fila de la página anterior (keyset).
type Cursor struct {
	ActualizadaEn time.Time
	ID            uuid.UUID
}

// ConReceta es una colección de "mis colecciones" con si contiene la receta pedida.
type ConReceta struct {
	Coleccion
	ContieneReceta bool
}

// Repositorio es lo que el módulo necesita de la base (lo implementa colecciones/postgres).
// Todas las lecturas ignoran las colecciones borradas (soft delete).
type Repositorio interface {
	// EnTx corre fn en una transacción (el pgx.Tx viaja en el contexto).
	EnTx(ctx context.Context, fn func(ctx context.Context) error) error
	// BloquearUsuario serializa las altas de un usuario (tope de colecciones), en la
	// transacción. false si la cuenta está eliminada (o se eliminó mientras esperaba).
	BloquearUsuario(ctx context.Context, usuarioID uuid.UUID) (bool, error)
	// EliminarDeUsuario hace soft delete de todas las colecciones del usuario (borrado de cuenta).
	EliminarDeUsuario(ctx context.Context, usuarioID uuid.UUID, ahora time.Time) error
	ContarDeUsuario(ctx context.Context, usuarioID uuid.UUID) (int, error)
	// Crear guarda una colección nueva: privada, vacía y con version 1.
	Crear(ctx context.Context, id, usuarioID uuid.UUID, d Datos, ahora time.Time) error
	// PorID devuelve ErrNoEncontrada si no existe o está borrada.
	PorID(ctx context.Context, id uuid.UUID) (Coleccion, error)
	// Bloquear es PorID con SELECT … FOR UPDATE (agregar, quitar y mover se serializan).
	Bloquear(ctx context.Context, id uuid.UUID) (Coleccion, error)
	// Actualizar cambia los datos si la versión coincide (R13) y devuelve la nueva. Si no
	// coincide (o ya no existe) devuelve ErrNoEncontrada.
	Actualizar(ctx context.Context, id uuid.UUID, version int, d Datos, v Visibilidad, ahora time.Time) (int, error)
	// Eliminar hace soft delete. ErrNoEncontrada si ya no estaba.
	Eliminar(ctx context.Context, id uuid.UUID, ahora time.Time) error
	// Tocar suma delta a cantidad_recetas y actualiza actualizada_en (no la versión).
	Tocar(ctx context.Context, id uuid.UUID, delta int, ahora time.Time) error

	// ListarDeUsuario devuelve hasta limite colecciones anteriores al cursor, de la más
	// reciente a la más vieja, con si contienen receta (uuid.Nil = no se pidió).
	ListarDeUsuario(ctx context.Context, usuarioID, receta uuid.UUID, antesDe Cursor, limite int) ([]ConReceta, error)
	// ListarPublicasDeUsuario es ListarDeUsuario solo con las públicas (perfil).
	ListarPublicasDeUsuario(ctx context.Context, usuarioID uuid.UUID, antesDe Cursor, limite int) ([]Coleccion, error)
	ContarPublicasDeUsuario(ctx context.Context, usuarioID uuid.UUID) (int, error)

	// OrdenDe es la posición de la receta en la colección; ok = false si no está.
	OrdenDe(ctx context.Context, coleccionID, recetaID uuid.UUID) (orden int, ok bool, err error)
	Insertar(ctx context.Context, coleccionID, recetaID uuid.UUID, orden int, ahora time.Time) error
	// Quitar borra el ítem y corre un lugar los de atrás. ok = false si no estaba.
	Quitar(ctx context.Context, coleccionID, recetaID uuid.UUID) (ok bool, err error)
	// Mover lleva la receta de desde a hasta corriendo las del medio.
	Mover(ctx context.Context, coleccionID, recetaID uuid.UUID, desde, hasta int) error
	// ListarItems devuelve hasta limite ítems con orden > despuesDe, en orden.
	ListarItems(ctx context.Context, coleccionID uuid.UUID, despuesDe, limite int) ([]Item, error)
}

// Recetas es lo que colecciones necesita del módulo recetas (lo implementa
// recetas.Servicio): qué recetas puede ver alguien, con su tarjeta (R8).
type Recetas interface {
	ResumenesVisibles(ctx context.Context, viewer uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]recetas.ResumenVisible, error)
}

// Usuarios es lo que colecciones necesita del módulo usuarios (lo implementa
// usuarios.Servicio).
type Usuarios interface {
	// NickDe es el nick visible del dueño ("anonimo" si está eliminado).
	NickDe(ctx context.Context, usuarioID uuid.UUID) (string, error)
	// IDPublicoDeNick resuelve el nick de un perfil; ok = false si no hay perfil.
	IDPublicoDeNick(ctx context.Context, nick string) (id uuid.UUID, ok bool, err error)
}

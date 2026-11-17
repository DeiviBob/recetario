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
	// Portada es el mediaId de la primera foto (nil si no tiene).
	Portada *uuid.UUID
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
	// Crear guarda una receta nueva: siempre privada y con version 1 (R12). basadaEn
	// nil = no es una copia.
	Crear(ctx context.Context, id, usuarioID uuid.UUID, c Contenido, basadaEn *BasadaEn, ahora time.Time) error
	// PorID devuelve ErrNoEncontrada si no existe o está borrada.
	PorID(ctx context.Context, id uuid.UUID) (Receta, error)
	// PorIDParaCopiar es PorID con FOR SHARE en la transacción del contexto: mientras se
	// copia, la receta (y sus fotos) no cambia ni se borra.
	PorIDParaCopiar(ctx context.Context, id uuid.UUID) (Receta, error)
	// Actualizar reemplaza el contenido si la versión coincide (R13) y la receta sigue
	// siendo de dueno (R12), y devuelve la nueva versión. Si no (o ya no existe) devuelve
	// ErrNoEncontrada.
	Actualizar(ctx context.Context, id, dueno uuid.UUID, version int, c Contenido, ahora time.Time) (int, error)
	// CambiarVisibilidad igual que Actualizar, solo para la visibilidad.
	CambiarVisibilidad(ctx context.Context, id, dueno uuid.UUID, version int, v Visibilidad, ahora time.Time) (int, error)
	// Eliminar hace soft delete si sigue siendo de dueno. ErrNoEncontrada si ya no estaba
	// (o ya no es suya).
	Eliminar(ctx context.Context, id, dueno uuid.UUID, ahora time.Time) error
	// ListarDeUsuario devuelve hasta limite recetas anteriores al cursor, de la más reciente a la más vieja.
	ListarDeUsuario(ctx context.Context, usuarioID uuid.UUID, antesDe Cursor, limite int) ([]Resumen, error)
	// ListarPublicasDeUsuario es ListarDeUsuario solo con las públicas (perfil, Fase 6).
	ListarPublicasDeUsuario(ctx context.Context, usuarioID uuid.UUID, antesDe Cursor, limite int) ([]Resumen, error)
	// ContarPublicasDeUsuario cuenta las recetas públicas vigentes del usuario.
	ContarPublicasDeUsuario(ctx context.Context, usuarioID uuid.UUID) (int, error)
	// ResumenesVisibles devuelve, de ids, las recetas que viewer puede ver (propias o
	// públicas, no borradas), sin orden. Sin sesión, viewer = uuid.Nil.
	ResumenesVisibles(ctx context.Context, viewer uuid.UUID, ids []uuid.UUID) ([]ResumenDe, error)
	// TagsDeUsuario devuelve los tags que usó el usuario que empiezan con prefijo (sin tildes), los más usados primero.
	TagsDeUsuario(ctx context.Context, usuarioID uuid.UUID, prefijo string, limite int) ([]string, error)

	// ReemplazarReferencias reescribe receta_referencias de la receta (derivado, CLAUDE.md regla 6).
	ReemplazarReferencias(ctx context.Context, recetaID uuid.UUID, ids []uuid.UUID) error
	// ReferenciasGuardadas son los ids que la receta usaba en su último guardado.
	ReferenciasGuardadas(ctx context.Context, recetaID uuid.UUID) ([]uuid.UUID, error)
	// VisiblesPara devuelve id → nombre de las recetas de ids que viewer puede ver
	// (propias o públicas, no borradas). Sin sesión, viewer = uuid.Nil.
	VisiblesPara(ctx context.Context, viewer uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]string, error)
	// CicloDesde devuelve el camino más corto que vuelve a la receta (R6), o nil.
	CicloDesde(ctx context.Context, recetaID uuid.UUID) ([]uuid.UUID, error)
	// UsadaEn lista las recetas que viewer puede ver que usan referenciada, con id
	// menor que antesDe, de la más nueva a la más vieja.
	UsadaEn(ctx context.Context, referenciada, viewer, antesDe uuid.UUID, limite int) ([]RecetaDe, error)
	// ContarUsadaEn cuenta las recetas no borradas que usan referenciada (sin las de
	// excluirUsuario; uuid.Nil = no excluye), separadas en visibles y ocultas para viewer.
	// Cuenta hasta tope en cada categoría (pedir uno de más para saber si hay más).
	ContarUsadaEn(ctx context.Context, referenciada, viewer, excluirUsuario uuid.UUID, tope int) (visibles, ocultas int, err error)
	// UsadaEnVisibles son las primeras de ContarUsadaEn que viewer puede ver.
	UsadaEnVisibles(ctx context.Context, referenciada, viewer, excluirUsuario uuid.UUID, limite int) ([]ResumenRef, error)
	// ContarVigentesDe cuenta las recetas vigentes del usuario, hasta tope (tope por usuario).
	ContarVigentesDe(ctx context.Context, usuarioID uuid.UUID, tope int) (int, error)
	// Borrado de cuenta (ARQUITECTURA §9), en la transacción del contexto:
	// BloquearDeCuenta bloquea en orden de id sus vigentes y las copias de sus recetas.
	BloquearDeCuenta(ctx context.Context, usuarioID uuid.UUID) error
	// AnonimizarPublicas pasa a anonimo sus públicas vigentes y devuelve sus ids.
	AnonimizarPublicas(ctx context.Context, usuarioID, anonimo uuid.UUID) ([]uuid.UUID, error)
	// ReasignarBasadaEn cambia basada_en_usuario_id de usuarioID a anonimo en todas las recetas.
	ReasignarBasadaEn(ctx context.Context, usuarioID, anonimo uuid.UUID) error
	// EliminarVigentesDe hace soft delete de las recetas vigentes que le quedan al usuario.
	EliminarVigentesDe(ctx context.Context, usuarioID uuid.UUID, ahora time.Time) error

	// Referenciables busca por nombre (patrón LIKE ya escapado) recetas que usuario
	// puede referenciar: solo las propias, o también las públicas.
	Referenciables(ctx context.Context, usuario uuid.UUID, patron string, excluir uuid.UUID, conPublicas bool, limite int) ([]RecetaDe, error)
}

// ResumenDe es un Resumen con su dueño (tarjeta con autor, en colecciones).
type ResumenDe struct {
	ID            uuid.UUID
	UsuarioID     uuid.UUID
	Nombre        string
	PorcionesBase int
	Tags          []string
	Portada       *uuid.UUID
}

// RecetaDe es una receta en una lista corta con su dueño (para mostrar el autor).
type RecetaDe struct {
	ID        uuid.UUID
	Nombre    string
	UsuarioID uuid.UUID
}

// Fotos es lo que recetas necesita del módulo media (lo implementa media.Servicio):
// dejar en la receta las fotos mediaIDs, en la transacción del guardado. Devuelve
// las que no se pueden usar (ajenas, inexistentes o de otra receta).
type Fotos interface {
	Asociar(ctx context.Context, usuario, recetaID uuid.UUID, mediaIDs []uuid.UUID) (invalidos []uuid.UUID, err error)
	// Duplicar crea para usuario fotos nuevas (sin receta) con los mismos archivos que las
	// de mediaIDs que siguen en recetaOrigen (copia, Fase 8). Devuelve original → nueva.
	Duplicar(ctx context.Context, usuario, recetaOrigen uuid.UUID, mediaIDs []uuid.UUID) (map[uuid.UUID]uuid.UUID, error)
	// TransferirA pasa a destino la media de esas recetas (borrado de cuenta, R15).
	TransferirA(ctx context.Context, recetaIDs []uuid.UUID, destino uuid.UUID) error
	// LiberarDe deja sin receta toda la media que le queda al usuario (borrado de cuenta).
	LiberarDe(ctx context.Context, usuarioID uuid.UUID) error
}

// Buscador es la búsqueda en mis recetas (lo implementa busqueda.Servicio, con la
// misma lógica que la búsqueda pública, ARQUITECTURA §6). q (texto o #tag) o tag.
type Buscador interface {
	BuscarMias(ctx context.Context, usuario uuid.UUID, q, tag string, pagina int) ([]Resumen, bool, error)
}

// Autores da el nick visible del autor de una receta (lo implementa el módulo
// usuarios; un autor eliminado se ve como "anonimo").
type Autores interface {
	NickDe(ctx context.Context, usuarioID uuid.UUID) (string, error)
	// NicksDe es NickDe para varios en una sola consulta.
	NicksDe(ctx context.Context, usuarioIDs []uuid.UUID) (map[uuid.UUID]string, error)
	// IDPublicoDeNick resuelve el nick de un perfil público (con o sin '@'). ok = false
	// si no existe, está eliminado, es "anonimo" o el formato no es válido.
	IDPublicoDeNick(ctx context.Context, nick string) (id uuid.UUID, ok bool, err error)
	// BloquearVigente bloquea la cuenta en la transacción del contexto (serializa las
	// altas del usuario y espera a un borrado de cuenta en curso). false = eliminada.
	// tope es el tope de recetas vigentes de la cuenta; nil = sin tope (cuenta de sistema).
	BloquearVigente(ctx context.Context, usuarioID uuid.UUID) (vigente bool, tope *int, err error)
}

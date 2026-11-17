package media

import (
	"context"
	"io"
	"time"

	"github.com/google/uuid"
)

// Almacen guarda los archivos de las versiones (ARQUITECTURA §8). Las claves las
// arma el servicio a partir del id; nunca llegan a la API (R9).
type Almacen interface {
	Guardar(ctx context.Context, clave string, datos []byte) error
	// Abrir devuelve ErrNoEncontrada si no existe.
	Abrir(ctx context.Context, clave string) (io.ReadCloser, int64, error)
	// Borrar no falla si ya no existe.
	Borrar(ctx context.Context, clave string) error
}

// Media es una fila de media.
type Media struct {
	ID             uuid.UUID
	UsuarioID      uuid.UUID
	RecetaID       *uuid.UUID // nil = subida pero todavía no asociada a una receta
	ClaveMiniatura string
	ClavePantalla  string
	Ancho, Alto    int
	Bytes          int
	CreadoEn       time.Time
}

// Clave de una versión.
func (m Media) Clave(t Tamano) string {
	if t == Miniatura {
		return m.ClaveMiniatura
	}
	return m.ClavePantalla
}

// Repositorio es lo que el módulo necesita de la base (lo implementa media/postgres).
type Repositorio interface {
	Crear(ctx context.Context, m Media) error
	// PorID devuelve ErrNoEncontrada si no existe.
	PorID(ctx context.Context, id uuid.UUID) (Media, error)
	// Asociar asocia a la receta las media de ids que son del usuario y están libres
	// o ya eran de esa receta; devuelve los ids que sí quedaron asociados.
	Asociar(ctx context.Context, usuario, recetaID uuid.UUID, ids []uuid.UUID, ahora time.Time) ([]uuid.UUID, error)
	// Desasociar suelta las media de la receta que no están en ids (fotos quitadas).
	Desasociar(ctx context.Context, recetaID uuid.UUID, conservar []uuid.UUID, ahora time.Time) error
	// Huerfanas son media sin receta desde antes de limite (por asociado_en o creado_en).
	Huerfanas(ctx context.Context, limite time.Time, max int) ([]Media, error)
	// Borrar borra la fila solo si sigue sin receta; dice si la borró y si otra fila
	// (una copia, Fase 8) todavía usa sus archivos.
	Borrar(ctx context.Context, id uuid.UUID) (borrada, enUso bool, err error)
	// Duplicar crea, por cada par originales[i] → nuevos[i] cuya original sigue en
	// recetaOrigen, una fila de usuario sin receta con las mismas claves de archivo.
	// Devuelve los ids nuevos que se crearon.
	Duplicar(ctx context.Context, usuario, recetaOrigen uuid.UUID, originales, nuevos []uuid.UUID, ahora time.Time) ([]uuid.UUID, error)
	// Transferir pasa a destino la media de esas recetas (borrado de cuenta, R15).
	Transferir(ctx context.Context, recetaIDs []uuid.UUID, destino uuid.UUID) error
	// LiberarDe deja sin receta toda la media del usuario (la limpieza la borra a las 24 h).
	LiberarDe(ctx context.Context, usuarioID uuid.UUID, ahora time.Time) error
}

// Recetas es lo que media necesita del módulo recetas (lo implementa recetas.Servicio):
// si quien mira puede ver la receta (propia o pública, no borrada).
type Recetas interface {
	PuedeVerReceta(ctx context.Context, viewer uuid.UUID, conSesion bool, recetaID uuid.UUID) (bool, error)
}

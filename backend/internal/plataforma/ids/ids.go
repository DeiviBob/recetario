// Package ids genera los identificadores del sistema (UUIDv7: ordenables por tiempo,
// buenos para índices B-tree).
package ids

import (
	"fmt"

	"github.com/google/uuid"
)

// Nuevo devuelve un UUIDv7. Solo falla si el generador aleatorio del sistema falla.
func Nuevo() (uuid.UUID, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.Nil, fmt.Errorf("generar uuidv7: %w", err)
	}
	return id, nil
}

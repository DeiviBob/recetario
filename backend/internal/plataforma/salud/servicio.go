package salud

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// ErrBaseNoResponde indica que la base de datos no contestó a tiempo o falló.
var ErrBaseNoResponde = errors.New("la base de datos no responde")

// plazoPing es corto a propósito: un healthcheck lento es un healthcheck caído.
const plazoPing = 2 * time.Second

// Servicio verifica las dependencias del proceso.
type Servicio struct {
	db BaseDeDatos
}

// NuevoServicio crea el servicio.
func NuevoServicio(db BaseDeDatos) *Servicio {
	return &Servicio{db: db}
}

// Verificar devuelve nil si todo responde.
func (s *Servicio) Verificar(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, plazoPing)
	defer cancel()
	if _, err := s.db.Ping(ctx); err != nil {
		return fmt.Errorf("%w: %w", ErrBaseNoResponde, err)
	}
	return nil
}

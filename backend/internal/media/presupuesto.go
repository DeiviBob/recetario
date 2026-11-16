package media

import (
	"context"

	"golang.org/x/sync/semaphore"
)

// Presupuesto limita la memoria que usan los procesamientos simultáneos de
// imágenes (config MEDIA_MEMORIA_MB). Cada uno reserva el Peso de su imagen
// (ancho × alto × BytesPorPixel, de la cabecera, antes de decodificar).
type Presupuesto struct {
	sem   *semaphore.Weighted
	total int64
}

// NuevoPresupuesto crea un presupuesto de bytes.
func NuevoPresupuesto(bytes int64) *Presupuesto {
	return &Presupuesto{sem: semaphore.NewWeighted(bytes), total: bytes}
}

// Con corre fn con peso bytes reservados. Si peso supera el presupuesto entero
// → ErrImagenMuyGrande (nunca entraría). Si no hay lugar, espera en orden de
// llegada; si el contexto vence mientras espera, devuelve su error sin correr fn.
func (p *Presupuesto) Con(ctx context.Context, peso int64, fn func() error) error {
	if peso > p.total {
		return ErrImagenMuyGrande
	}
	if err := p.sem.Acquire(ctx, peso); err != nil {
		return err
	}
	defer p.sem.Release(peso)
	return fn()
}

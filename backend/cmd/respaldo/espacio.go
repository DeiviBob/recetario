package main

import (
	"errors"
	"fmt"
	"strings"
	"syscall"
)

// margenEspacio: se pide 10 % más que lo estimado.
const margenEspacio = 1.10

func espacioLibre(dir string) (uint64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		return 0, fmt.Errorf("espacio libre en %s: %w", dir, err)
	}
	return st.Bavail * uint64(st.Bsize), nil
}

// ErrSinEspacio: no hay lugar para el respaldo o para extraer las fotos.
var ErrSinEspacio = errors.New("falta espacio")

// controlarEspacio falla si en dir no entran estimado × 1,10 bytes.
func (e entorno) controlarEspacio(dir string, estimado uint64) error {
	necesario := uint64(float64(estimado) * margenEspacio)
	libre, err := e.espacioLibre(dir)
	if err != nil {
		return err
	}
	if libre < necesario {
		return fmt.Errorf("%w en %s: se necesitan %s, hay %s (faltan %s)",
			ErrSinEspacio, dir, legible(necesario), legible(libre), legible(necesario-libre))
	}
	return nil
}

// legible muestra bytes en la unidad más grande que dé al menos 1 ("2,6 GB").
func legible(n uint64) string {
	unidades := []string{"bytes", "KB", "MB", "GB", "TB"}
	v, i := float64(n), 0
	for v >= 1024 && i < len(unidades)-1 {
		v /= 1024
		i++
	}
	if i == 0 {
		return fmt.Sprintf("%d bytes", n)
	}
	return strings.Replace(fmt.Sprintf("%.1f %s", v, unidades[i]), ".", ",", 1)
}

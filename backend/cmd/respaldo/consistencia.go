package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"sort"

	"github.com/jackc/pgx/v5"
)

// maxListados: cuántos faltantes y sobrantes se muestran (el total se informa siempre).
const maxListados = 20

// Informe es la consistencia entre la tabla media y MEDIA_DIR.
type Informe struct {
	Filas int
	// Faltantes: claves de filas de media cuyo archivo no está en disco.
	Faltantes []string
	// SinFila: archivos en disco que no son clave de ninguna fila.
	SinFila []string
}

// ErrMediaFaltante: hay filas de media sin alguno de sus dos archivos.
var ErrMediaFaltante = errors.New("hay fotos de la base sin su archivo en disco")

// consistencia compara todas las filas de media (con o sin receta) con los archivos de dir.
func consistencia(ctx context.Context, c *pgx.Conn, dir string) (Informe, error) {
	filas, err := c.Query(ctx, `SELECT id::text, clave_miniatura, clave_pantalla FROM media ORDER BY id`)
	if err != nil {
		return Informe{}, fmt.Errorf("leer media: %w", err)
	}
	type fila struct{ id, miniatura, pantalla string }
	todas, err := pgx.CollectRows(filas, func(f pgx.CollectableRow) (fila, error) {
		var r fila
		return r, f.Scan(&r.id, &r.miniatura, &r.pantalla)
	})
	if err != nil {
		return Informe{}, fmt.Errorf("leer media: %w", err)
	}

	enDisco := map[string]bool{}
	if _, err := os.Stat(dir); err == nil {
		err := fs.WalkDir(os.DirFS(dir), ".", func(rel string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				enDisco[rel] = true
			}
			return err
		})
		if err != nil {
			return Informe{}, fmt.Errorf("recorrer %s: %w", dir, err)
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return Informe{}, err
	}

	inf := Informe{Filas: len(todas)}
	claves := make(map[string]bool, 2*len(todas))
	for _, f := range todas {
		for _, clave := range []string{f.miniatura, f.pantalla} {
			claves[clave] = true
			if !enDisco[clave] {
				inf.Faltantes = append(inf.Faltantes, fmt.Sprintf("%s (media %s)", clave, f.id))
			}
		}
	}
	for archivo := range enDisco {
		if !claves[archivo] {
			inf.SinFila = append(inf.SinFila, archivo)
		}
	}
	sort.Strings(inf.SinFila)
	return inf, nil
}

// imprimir escribe el informe y devuelve ErrMediaFaltante si hay faltantes. Los
// archivos sin fila son solo aviso: la limpieza de huérfanas puede dejarlos.
func (inf Informe) imprimir(w io.Writer, dir string) error {
	fmt.Fprintf(w, "Consistencia de %s: %d filas de media, %d archivos faltantes, %d archivos sin fila.\n",
		dir, inf.Filas, len(inf.Faltantes), len(inf.SinFila))
	listar(w, "Faltantes", inf.Faltantes)
	listar(w, "Sin fila (aviso)", inf.SinFila)
	if len(inf.Faltantes) > 0 {
		return fmt.Errorf("%w: %d", ErrMediaFaltante, len(inf.Faltantes))
	}
	return nil
}

func listar(w io.Writer, titulo string, items []string) {
	if len(items) == 0 {
		return
	}
	fmt.Fprintf(w, "%s:\n", titulo)
	for i, it := range items {
		if i == maxListados {
			fmt.Fprintf(w, "  … y %d más\n", len(items)-maxListados)
			break
		}
		fmt.Fprintf(w, "  %s\n", it)
	}
}

// verificarMedia es el subcomando verificar-media.
func verificarMedia(ctx context.Context, e entorno) error {
	c, err := conectar(ctx, e.url, "")
	if err != nil {
		return err
	}
	defer func() { _ = c.Close(context.WithoutCancel(ctx)) }()
	inf, err := consistencia(ctx, c, e.mediaDir)
	if err != nil {
		return err
	}
	return inf.imprimir(e.stdout, e.mediaDir)
}

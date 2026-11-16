// Package disco implementa media.Almacen en un directorio local (MEDIA_DIR).
// Usa os.Root: ninguna clave puede leer ni escribir fuera del directorio.
// Con S3 (ARQUITECTURA §14) se agrega otra implementación de la misma interfaz.
package disco

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"

	"recetario/internal/media"
)

// Almacen guarda archivos bajo un directorio raíz.
type Almacen struct {
	raiz *os.Root
}

var _ media.Almacen = (*Almacen)(nil)

// Nuevo abre (y si hace falta crea) el directorio.
func Nuevo(dir string) (*Almacen, error) {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, fmt.Errorf("crear %s: %w", dir, err)
	}
	r, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("abrir %s: %w", dir, err)
	}
	return &Almacen{raiz: r}, nil
}

// Cerrar libera el directorio.
func (a *Almacen) Cerrar() error { return a.raiz.Close() }

var errClaveInvalida = errors.New("clave de media inválida")

// validar rechaza claves absolutas o con "..": las claves las arma el servicio,
// así que esto nunca debería pasar; os.Root igual lo impediría.
func validar(clave string) error {
	if clave == "" || strings.HasPrefix(clave, "/") || path.Clean(clave) != clave || strings.HasPrefix(clave, "..") {
		return fmt.Errorf("%w: %q", errClaveInvalida, clave)
	}
	return nil
}

// Guardar escribe de forma atómica: a un temporal en el mismo directorio y rename.
func (a *Almacen) Guardar(_ context.Context, clave string, datos []byte) error {
	if err := validar(clave); err != nil {
		return err
	}
	if dir := path.Dir(clave); dir != "." {
		if err := a.raiz.MkdirAll(dir, 0o750); err != nil {
			return fmt.Errorf("crear directorio de %s: %w", clave, err)
		}
	}
	sufijo := make([]byte, 8)
	if _, err := rand.Read(sufijo); err != nil {
		return err
	}
	tmp := clave + ".tmp-" + hex.EncodeToString(sufijo)
	f, err := a.raiz.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o640)
	if err != nil {
		return fmt.Errorf("crear %s: %w", tmp, err)
	}
	_, errEscribir := f.Write(datos)
	errSync := f.Sync()
	errCerrar := f.Close()
	if err := errors.Join(errEscribir, errSync, errCerrar); err != nil {
		_ = a.raiz.Remove(tmp)
		return fmt.Errorf("escribir %s: %w", clave, err)
	}
	if err := a.raiz.Rename(tmp, clave); err != nil {
		_ = a.raiz.Remove(tmp)
		return fmt.Errorf("renombrar %s: %w", clave, err)
	}
	return nil
}

// Abrir devuelve el archivo y su tamaño. media.ErrNoEncontrada si no existe.
func (a *Almacen) Abrir(_ context.Context, clave string) (io.ReadCloser, int64, error) {
	if err := validar(clave); err != nil {
		return nil, 0, err
	}
	f, err := a.raiz.Open(clave)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, 0, media.ErrNoEncontrada
	}
	if err != nil {
		return nil, 0, fmt.Errorf("abrir %s: %w", clave, err)
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, 0, fmt.Errorf("stat %s: %w", clave, err)
	}
	return f, info.Size(), nil
}

// Borrar elimina el archivo. Si no existe, no es error (la limpieza reintenta).
func (a *Almacen) Borrar(_ context.Context, clave string) error {
	if err := validar(clave); err != nil {
		return err
	}
	if err := a.raiz.Remove(clave); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("borrar %s: %w", clave, err)
	}
	return nil
}

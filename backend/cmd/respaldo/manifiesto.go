package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

const (
	archivoDump       = "recetario.dump"
	archivoMedia      = "media.tar"
	archivoManifiesto = "manifiesto.json"
	formatoManifiesto = 1
	sufijoIncompleto  = ".incompleto"
)

// Manifiesto describe un respaldo: con él restaurar verifica los archivos antes de
// tocar nada y compara las cantidades al final.
type Manifiesto struct {
	Formato         int                `json:"formato"`
	CreadoEn        time.Time          `json:"creadoEn"`
	Etiqueta        string             `json:"etiqueta"`
	Base            string             `json:"base"`
	VersionGoose    int64              `json:"versionGoose"`
	VersionPostgres string             `json:"versionPostgres"`
	Cantidades      Cantidades         `json:"cantidades"`
	Archivos        map[string]Archivo `json:"archivos"`
}

// Cantidades son filas totales, incluidas las de soft delete.
type Cantidades struct {
	Usuarios int64 `json:"usuarios"`
	Recetas  int64 `json:"recetas"`
	Media    int64 `json:"media"`
}

// Archivo es el tamaño y el hash de un archivo del respaldo.
type Archivo struct {
	Bytes  int64  `json:"bytes"`
	Sha256 string `json:"sha256"`
}

var etiquetaValida = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,59}$`)

// ErrEtiquetaInvalida: la etiqueta forma parte del nombre de la carpeta.
var ErrEtiquetaInvalida = errors.New("la etiqueta tiene que tener entre 1 y 60 caracteres a-z, 0-9 o '-', y empezar con letra o número")

// nombreCarpeta es <AAAA-MM-DD-HHMM>-<etiqueta>, en UTC.
func nombreCarpeta(t time.Time, etiqueta string) (string, error) {
	if !etiquetaValida.MatchString(etiqueta) {
		return "", fmt.Errorf("%w: %q", ErrEtiquetaInvalida, etiqueta)
	}
	return t.UTC().Format("2006-01-02-1504") + "-" + etiqueta, nil
}

func escribirManifiesto(dir string, m Manifiesto) error {
	datos, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, archivoManifiesto), append(datos, '\n'), 0o600)
}

// ErrManifiesto: falta el manifiesto o no es de un formato conocido.
var ErrManifiesto = errors.New("manifiesto inválido")

func leerManifiesto(dir string) (Manifiesto, error) {
	datos, err := os.ReadFile(filepath.Join(dir, archivoManifiesto))
	if err != nil {
		return Manifiesto{}, fmt.Errorf("%w: %w", ErrManifiesto, err)
	}
	var m Manifiesto
	if err := json.Unmarshal(datos, &m); err != nil {
		return Manifiesto{}, fmt.Errorf("%w: %w", ErrManifiesto, err)
	}
	if m.Formato != formatoManifiesto {
		return Manifiesto{}, fmt.Errorf("%w: formato %d (se esperaba %d)", ErrManifiesto, m.Formato, formatoManifiesto)
	}
	for _, nombre := range []string{archivoDump, archivoMedia} {
		if _, ok := m.Archivos[nombre]; !ok {
			return Manifiesto{}, fmt.Errorf("%w: no lista %s", ErrManifiesto, nombre)
		}
	}
	return m, nil
}

// ErrArchivoAlterado: un archivo del respaldo no coincide con su manifiesto.
var ErrArchivoAlterado = errors.New("el archivo no coincide con el manifiesto")

// verificarArchivos recalcula tamaño y sha256 de cada archivo listado.
func verificarArchivos(dir string, m Manifiesto) error {
	for _, nombre := range []string{archivoDump, archivoMedia} {
		esperado := m.Archivos[nombre]
		real, err := describirArchivo(filepath.Join(dir, nombre))
		if err != nil {
			return err
		}
		if real != esperado {
			return fmt.Errorf("%w: %s (manifiesto: %d bytes, sha256 %s; en disco: %d bytes, sha256 %s)",
				ErrArchivoAlterado, nombre, esperado.Bytes, esperado.Sha256, real.Bytes, real.Sha256)
		}
	}
	return nil
}

func describirArchivo(ruta string) (Archivo, error) {
	f, err := os.Open(ruta)
	if err != nil {
		return Archivo{}, err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return Archivo{}, fmt.Errorf("leer %s: %w", ruta, err)
	}
	return Archivo{Bytes: n, Sha256: hex.EncodeToString(h.Sum(nil))}, nil
}

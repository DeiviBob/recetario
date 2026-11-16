// Package casos lee los casos de prueba compartidos entre Go y TS
// (testdata/compartido/*.json). Es un helper de tests: los paquetes de dominio
// lo usan para recorrer los mismos casos que el front.
//
// Formato de cada archivo:
//
//	{ "regla": "...", "fuente": "...", "casos": [ {"nombre", "entrada", "esperado" | "error"} ], ...extras }
package casos

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// DirRelativo es la ubicación de los casos respecto de la raíz del repo.
const DirRelativo = "testdata/compartido"

// Caso es un caso de prueba. Si TieneEsperado es true, Esperado es el resultado
// (nil si en el JSON vale null, ej. "sin cantidad"). Si no, Error tiene el código esperado.
type Caso[E, S any] struct {
	Nombre        string
	Entrada       E
	Esperado      *S
	TieneEsperado bool
	Error         string
}

// UnmarshalJSON distingue "esperado": null de que no haya "esperado".
func (c *Caso[E, S]) UnmarshalJSON(b []byte) error {
	var crudo struct {
		Nombre   string          `json:"nombre"`
		Entrada  E               `json:"entrada"`
		Esperado json.RawMessage `json:"esperado"`
		Error    string          `json:"error"`
	}
	if err := decodificarEstricto(b, &crudo); err != nil {
		return err
	}
	c.Nombre, c.Entrada, c.Error = crudo.Nombre, crudo.Entrada, crudo.Error
	c.TieneEsperado = crudo.Esperado != nil
	if c.TieneEsperado && !bytes.Equal(bytes.TrimSpace(crudo.Esperado), []byte("null")) {
		var s S
		if err := json.Unmarshal(crudo.Esperado, &s); err != nil {
			return fmt.Errorf("caso %q: esperado: %w", crudo.Nombre, err)
		}
		c.Esperado = &s
	}
	return nil
}

// Archivo es un archivo de casos. Extras guarda los campos propios de cada
// regla (ej. "tolerancia" en cantidad.json, "formaBusqueda" en tags.json).
type Archivo[E, S any] struct {
	Regla  string
	Fuente string
	Casos  []Caso[E, S]
	Extras map[string]json.RawMessage
}

// ErrNoEncontrado indica que no se encontró testdata/compartido subiendo desde el directorio actual.
var ErrNoEncontrado = errors.New("no se encontró " + DirRelativo)

// Dir busca testdata/compartido subiendo desde el directorio de trabajo
// (go test corre cada paquete en su propio directorio).
func Dir() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("directorio actual: %w", err)
	}
	for {
		candidato := filepath.Join(dir, DirRelativo)
		if info, err := os.Stat(candidato); err == nil && info.IsDir() {
			return candidato, nil
		}
		padre := filepath.Dir(dir)
		if padre == dir {
			return "", ErrNoEncontrado
		}
		dir = padre
	}
}

// Leer lee y decodifica un archivo de casos (ej. "nick.json").
func Leer[E, S any](nombre string) (Archivo[E, S], error) {
	dir, err := Dir()
	if err != nil {
		return Archivo[E, S]{}, err
	}
	b, err := os.ReadFile(filepath.Join(dir, nombre)) //nolint:gosec // helper de tests: nombre lo fija el test, no un usuario
	if err != nil {
		return Archivo[E, S]{}, fmt.Errorf("leer %s: %w", nombre, err)
	}
	var todo map[string]json.RawMessage
	if err := json.Unmarshal(b, &todo); err != nil {
		return Archivo[E, S]{}, fmt.Errorf("%s: %w", nombre, err)
	}
	var a Archivo[E, S]
	for clave, dest := range map[string]any{"regla": &a.Regla, "fuente": &a.Fuente, "casos": &a.Casos} {
		v, ok := todo[clave]
		if !ok {
			return Archivo[E, S]{}, fmt.Errorf("%s: falta %q", nombre, clave)
		}
		if err := json.Unmarshal(v, dest); err != nil {
			return Archivo[E, S]{}, fmt.Errorf("%s: %s: %w", nombre, clave, err)
		}
		delete(todo, clave)
	}
	a.Extras = todo
	return a, nil
}

// Cargar es Leer para tests: falla el test si el archivo no se puede leer.
func Cargar[E, S any](t testing.TB, nombre string) Archivo[E, S] {
	t.Helper()
	a, err := Leer[E, S](nombre)
	if err != nil {
		t.Fatalf("cargar casos: %v", err)
	}
	return a
}

func decodificarEstricto(b []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("caso: %w", err)
	}
	return nil
}

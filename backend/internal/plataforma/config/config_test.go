package config

import (
	"errors"
	"log/slog"
	"testing"
)

func entorno(vars map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) {
		v, ok := vars[k]
		return v, ok
	}
}

func TestCargarConDefaults(t *testing.T) {
	c, err := Cargar(entorno(map[string]string{"DATABASE_URL": "postgres://x"}))
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if c.HTTPAddr != ":8080" || c.Entorno != EntornoDev || c.LogNivel != slog.LevelInfo {
		t.Errorf("defaults incorrectos: %+v", c)
	}
}

func TestCargarExigeDatabaseURL(t *testing.T) {
	_, err := Cargar(entorno(map[string]string{}))
	if !errors.Is(err, ErrFaltaVariable) {
		t.Fatalf("se esperaba ErrFaltaVariable, vino %v", err)
	}
}

func TestCargarRechazaValoresInvalidos(t *testing.T) {
	_, err := Cargar(entorno(map[string]string{
		"DATABASE_URL": "postgres://x",
		"ENTORNO":      "staging",
		"LOG_NIVEL":    "ruidoso",
	}))
	if !errors.Is(err, ErrValorInvalido) {
		t.Fatalf("se esperaba ErrValorInvalido, vino %v", err)
	}
}

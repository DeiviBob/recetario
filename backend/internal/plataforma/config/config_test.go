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

func TestOrigenesPermitidos(t *testing.T) {
	c, err := Cargar(entorno(map[string]string{"DATABASE_URL": "postgres://x"}))
	if err != nil {
		t.Fatal(err)
	}
	if len(c.OrigenesPermitidos) != 1 || c.OrigenesPermitidos[0] != OrigenDev {
		t.Errorf("en dev el default es Vite: %v", c.OrigenesPermitidos)
	}

	c, err = Cargar(entorno(map[string]string{
		"DATABASE_URL": "postgres://x", "ENTORNO": "prod",
		"ORIGENES_PERMITIDOS": "https://recetario.app/, https://www.recetario.app",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if got := c.OrigenesPermitidos; len(got) != 2 || got[0] != "https://recetario.app" || got[1] != "https://www.recetario.app" {
		t.Errorf("origenes = %v", got)
	}

	_, err = Cargar(entorno(map[string]string{"DATABASE_URL": "postgres://x", "ENTORNO": "prod"}))
	if !errors.Is(err, ErrFaltaVariable) {
		t.Errorf("en prod ORIGENES_PERMITIDOS es obligatoria: %v", err)
	}

	_, err = Cargar(entorno(map[string]string{"DATABASE_URL": "postgres://x", "ORIGENES_PERMITIDOS": "recetario.app/x"}))
	if !errors.Is(err, ErrValorInvalido) {
		t.Errorf("origen sin esquema debería fallar: %v", err)
	}
}

func TestLimitesDesactivadosSoloEnDev(t *testing.T) {
	c, err := Cargar(entorno(map[string]string{"DATABASE_URL": "postgres://x", "LIMITES_DESACTIVADOS": "1"}))
	if err != nil || !c.LimitesDesactivados {
		t.Fatalf("en dev se acepta: %+v %v", c, err)
	}
	_, err = Cargar(entorno(map[string]string{
		"DATABASE_URL": "postgres://x", "ENTORNO": "prod",
		"ORIGENES_PERMITIDOS": "https://recetario.app", "LIMITES_DESACTIVADOS": "1",
	}))
	if !errors.Is(err, ErrValorInvalido) {
		t.Fatalf("en prod debe fallar: %v", err)
	}
}

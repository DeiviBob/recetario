package casos

import (
	"encoding/json"
	"slices"
	"testing"
)

// La lógica del nick es de la Fase 1. Acá solo se recorre nick.json y se
// verifica que cada caso esté bien formado, para que la Fase 1 lo use tal cual.
func TestNickJSONBienFormado(t *testing.T) {
	a := Cargar[string, string](t, "nick.json")
	if len(a.Casos) == 0 {
		t.Fatal("nick.json no tiene casos")
	}
	codigos := []string{"nick_corto", "nick_largo", "nick_invalido", "nick_reservado"}
	vistos := map[string]bool{}
	for _, c := range a.Casos {
		t.Run(c.Nombre, func(t *testing.T) {
			if c.Nombre == "" {
				t.Error("caso sin nombre")
			}
			if vistos[c.Nombre] {
				t.Errorf("nombre repetido: %q", c.Nombre)
			}
			vistos[c.Nombre] = true
			if c.TieneEsperado == (c.Error != "") {
				t.Errorf("debe tener exactamente uno de esperado/error")
			}
			if c.TieneEsperado && (c.Esperado == nil || *c.Esperado == "") {
				t.Errorf("esperado vacío")
			}
			if c.Error != "" && !slices.Contains(codigos, c.Error) {
				t.Errorf("código de error desconocido: %q", c.Error)
			}
		})
	}
}

func TestTodosLosArchivosSeLeen(t *testing.T) {
	for _, nombre := range []string{"nick.json", "tags.json", "cantidad.json", "escalado.json", "referencias.json"} {
		t.Run(nombre, func(t *testing.T) {
			a := Cargar[json.RawMessage, json.RawMessage](t, nombre)
			if a.Regla == "" || a.Fuente == "" || len(a.Casos) == 0 {
				t.Errorf("archivo incompleto: regla=%q fuente=%q casos=%d", a.Regla, a.Fuente, len(a.Casos))
			}
			for _, c := range a.Casos {
				if c.TieneEsperado == (c.Error != "") {
					t.Errorf("%q: debe tener exactamente uno de esperado/error", c.Nombre)
				}
			}
		})
	}
}

func TestEsperadoNullSeDistingueDeAusente(t *testing.T) {
	a := Cargar[string, float64](t, "cantidad.json")
	var nulos int
	for _, c := range a.Casos {
		if c.TieneEsperado && c.Esperado == nil {
			nulos++
		}
	}
	if nulos == 0 {
		t.Error("cantidad.json tiene casos con esperado null y no se detectaron")
	}
	if _, ok := a.Extras["tolerancia"]; !ok {
		t.Error("no se conservó el extra 'tolerancia'")
	}
}

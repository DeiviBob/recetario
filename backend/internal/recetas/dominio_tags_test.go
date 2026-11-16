package recetas

import (
	"encoding/json"
	"slices"
	"testing"

	"recetario/internal/plataforma/casos"
)

func TestNormalizarTags_CasosCompartidos(t *testing.T) {
	archivo := casos.Cargar[[]string, []string](t, "tags.json")
	for _, c := range archivo.Casos {
		t.Run(c.Nombre, func(t *testing.T) {
			tags, err := NormalizarTags(c.Entrada)
			if c.TieneEsperado {
				if err != nil {
					t.Fatalf("NormalizarTags(%q) error = %v, se esperaba %q", c.Entrada, err, *c.Esperado)
				}
				if !slices.Equal(tags, *c.Esperado) {
					t.Fatalf("NormalizarTags(%q) = %q, se esperaba %q", c.Entrada, tags, *c.Esperado)
				}
				return
			}
			if got := Codigo(err); got != c.Error {
				t.Fatalf("NormalizarTags(%q) = %q, %v; se esperaba error %q", c.Entrada, tags, err, c.Error)
			}
		})
	}
}

func TestFormaBusquedaTag_CasosCompartidos(t *testing.T) {
	archivo := casos.Cargar[[]string, []string](t, "tags.json")
	var formas []struct {
		Entrada  string `json:"entrada"`
		Esperado string `json:"esperado"`
	}
	if err := json.Unmarshal(archivo.Extras["formaBusqueda"], &formas); err != nil {
		t.Fatalf("formaBusqueda: %v", err)
	}
	if len(formas) == 0 {
		t.Fatal("tags.json no trae casos de formaBusqueda")
	}
	for _, f := range formas {
		if got := FormaBusquedaTag(f.Entrada); got != f.Esperado {
			t.Errorf("FormaBusquedaTag(%q) = %q, se esperaba %q", f.Entrada, got, f.Esperado)
		}
	}
}

func TestNormalizarTags_NilEsVacio(t *testing.T) {
	tags, err := NormalizarTags(nil)
	if err != nil || tags == nil || len(tags) != 0 {
		t.Fatalf("NormalizarTags(nil) = %#v, %v; se esperaba [] sin error", tags, err)
	}
}

func TestNormalizarTags_TildeDescompuesta(t *testing.T) {
	// "limón" con la tilde como carácter combinante (o + U+0301) es el mismo tag.
	tags, err := NormalizarTags([]string{"limón", "limón"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(tags, []string{"limón"}) {
		t.Fatalf("tags = %q", tags)
	}
}

package recetas

import (
	"math"
	"testing"

	"recetario/internal/plataforma/casos"
)

type entradaEscalado struct {
	Cantidad          *float64 `json:"cantidad"`
	CantidadMax       *float64 `json:"cantidadMax"`
	Unidad            *string  `json:"unidad"`
	PorcionesBase     int      `json:"porcionesBase"`
	PorcionesElegidas int      `json:"porcionesElegidas"`
}

func TestCantidadMostrada_CasosCompartidos(t *testing.T) {
	archivo := casos.Cargar[entradaEscalado, string](t, "escalado.json")
	for _, c := range archivo.Casos {
		t.Run(c.Nombre, func(t *testing.T) {
			e := c.Entrada
			got, err := CantidadMostrada(e.Cantidad, e.CantidadMax, e.Unidad, e.PorcionesBase, e.PorcionesElegidas)
			if !c.TieneEsperado {
				if Codigo(err) != c.Error {
					t.Fatalf("CantidadMostrada(%+v) = %v, %v; se esperaba error %q", e, got, err, c.Error)
				}
				return
			}
			if err != nil {
				t.Fatalf("CantidadMostrada(%+v) error = %v", e, err)
			}
			switch {
			case c.Esperado == nil && got != nil:
				t.Fatalf("CantidadMostrada(%+v) = %q, se esperaba sin texto", e, *got)
			case c.Esperado != nil && got == nil:
				t.Fatalf("CantidadMostrada(%+v) = sin texto, se esperaba %q", e, *c.Esperado)
			case c.Esperado != nil && *got != *c.Esperado:
				t.Fatalf("CantidadMostrada(%+v) = %q, se esperaba %q", e, *got, *c.Esperado)
			}
		})
	}
}

func TestEscalar_SinRedondear(t *testing.T) {
	got, err := Escalar(1, 3, 1)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(got-1.0/3) > 1e-12 {
		t.Fatalf("Escalar(1, 3, 1) = %v", got)
	}
	if _, err := Escalar(1, 3, 0); Codigo(err) != "porciones_invalidas" {
		t.Fatalf("Escalar con 0 porciones: %v", err)
	}
}

func TestTipoDeUnidad(t *testing.T) {
	u := func(s string) *string { return &s }
	casosTipo := []struct {
		unidad *string
		tipo   TipoUnidad
	}{
		{nil, UnidadConteo},
		{u(""), UnidadConteo},
		{u("g"), UnidadMetrica},
		{u("ML"), UnidadMetrica},
		{u("cucharada"), UnidadCocina},
		{u("puñado"), UnidadConteo},
		{u("manojo"), UnidadOtra},
	}
	for _, c := range casosTipo {
		if got := TipoDeUnidad(c.unidad); got != c.tipo {
			t.Errorf("TipoDeUnidad(%v) = %v, se esperaba %v", c.unidad, got, c.tipo)
		}
	}
}

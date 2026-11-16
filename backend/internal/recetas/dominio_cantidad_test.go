package recetas

import (
	"encoding/json"
	"math"
	"testing"

	"recetario/internal/plataforma/casos"
)

func TestParsearCantidad_CasosCompartidos(t *testing.T) {
	archivo := casos.Cargar[string, float64](t, "cantidad.json")
	var tolerancia float64
	if err := json.Unmarshal(archivo.Extras["tolerancia"], &tolerancia); err != nil {
		t.Fatalf("tolerancia: %v", err)
	}
	for _, c := range archivo.Casos {
		t.Run(c.Nombre, func(t *testing.T) {
			got, err := ParsearCantidad(c.Entrada)
			if !c.TieneEsperado {
				if gotCodigo := Codigo(err); gotCodigo != c.Error {
					t.Fatalf("ParsearCantidad(%q) = %v, %v; se esperaba error %q", c.Entrada, got, err, c.Error)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParsearCantidad(%q) error = %v", c.Entrada, err)
			}
			switch {
			case c.Esperado == nil && got != nil:
				t.Fatalf("ParsearCantidad(%q) = %v, se esperaba sin cantidad", c.Entrada, *got)
			case c.Esperado != nil && got == nil:
				t.Fatalf("ParsearCantidad(%q) = sin cantidad, se esperaba %v", c.Entrada, *c.Esperado)
			case c.Esperado != nil && math.Abs(*got-*c.Esperado) > tolerancia:
				t.Fatalf("ParsearCantidad(%q) = %v, se esperaba %v", c.Entrada, *got, *c.Esperado)
			}
		})
	}
}

func TestParsearCantidad_Extras(t *testing.T) {
	validos := map[string]float64{
		"1.000.000": 1_000_000,
		"1000000":   1_000_000,
		"10 ½":      10.5,
		"0,125":     0.125,
	}
	for entrada, esperado := range validos {
		got, err := ParsearCantidad(entrada)
		if err != nil || got == nil || math.Abs(*got-esperado) > 1e-9 {
			t.Errorf("ParsearCantidad(%q) = %v, %v; se esperaba %v", entrada, got, err, esperado)
		}
	}
	for _, entrada := range []string{"1..5", "1.", ".5,", "1 1", "½½", "1/2/3", "NaN", "Inf", "1e3", "1 ½ 2", "/2"} {
		if _, err := ParsearCantidad(entrada); Codigo(err) != "cantidad_invalida" {
			t.Errorf("ParsearCantidad(%q) error = %v, se esperaba cantidad_invalida", entrada, err)
		}
	}
}

func TestValidarCantidad(t *testing.T) {
	for _, v := range []float64{0, -1, 1_000_000.5, math.NaN(), math.Inf(1)} {
		if err := ValidarCantidad(v); Codigo(err) != "cantidad_invalida" {
			t.Errorf("ValidarCantidad(%v) = %v, se esperaba cantidad_invalida", v, err)
		}
	}
	for _, v := range []float64{0.001, 1, 1_000_000} {
		if err := ValidarCantidad(v); err != nil {
			t.Errorf("ValidarCantidad(%v) = %v", v, err)
		}
	}
}

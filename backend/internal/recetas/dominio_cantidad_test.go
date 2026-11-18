package recetas

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"testing"

	"recetario/internal/plataforma/casos"
)

// esperadoCantidad es el "esperado" de cantidad.json: un número (cantidad sola)
// o {"cantidad", "cantidadMax"} (rango).
type esperadoCantidad struct {
	Cantidad float64
	Max      *float64
}

func (e *esperadoCantidad) UnmarshalJSON(b []byte) error {
	if err := json.Unmarshal(b, &e.Cantidad); err == nil {
		return nil
	}
	var rango struct {
		Cantidad    float64 `json:"cantidad"`
		CantidadMax float64 `json:"cantidadMax"`
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&rango); err != nil {
		return fmt.Errorf("esperado: ni número ni rango: %w", err)
	}
	e.Cantidad, e.Max = rango.Cantidad, &rango.CantidadMax
	return nil
}

func TestParsearCantidad_CasosCompartidos(t *testing.T) {
	archivo := casos.Cargar[string, esperadoCantidad](t, "cantidad.json")
	var tolerancia float64
	if err := json.Unmarshal(archivo.Extras["tolerancia"], &tolerancia); err != nil {
		t.Fatalf("tolerancia: %v", err)
	}
	cerca := func(a, b float64) bool { return math.Abs(a-b) <= tolerancia }
	for _, c := range archivo.Casos {
		t.Run(c.Nombre, func(t *testing.T) {
			got, err := ParsearCantidad(c.Entrada)
			if !c.TieneEsperado {
				if gotCodigo := Codigo(err); gotCodigo != c.Error {
					t.Fatalf("ParsearCantidad(%q) = %+v, %v; se esperaba error %q", c.Entrada, got, err, c.Error)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParsearCantidad(%q) error = %v", c.Entrada, err)
			}
			e := c.Esperado
			switch {
			case e == nil:
				if got.Cantidad != nil || got.Max != nil {
					t.Fatalf("ParsearCantidad(%q) = %+v, se esperaba sin cantidad", c.Entrada, got)
				}
			case got.Cantidad == nil || !cerca(*got.Cantidad, e.Cantidad):
				t.Fatalf("ParsearCantidad(%q).Cantidad = %v, se esperaba %v", c.Entrada, got.Cantidad, e.Cantidad)
			case e.Max == nil && got.Max != nil:
				t.Fatalf("ParsearCantidad(%q).Max = %v, se esperaba sin máximo", c.Entrada, *got.Max)
			case e.Max != nil && (got.Max == nil || !cerca(*got.Max, *e.Max)):
				t.Fatalf("ParsearCantidad(%q).Max = %v, se esperaba %v", c.Entrada, got.Max, *e.Max)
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
		if err != nil || got.Cantidad == nil || got.Max != nil || math.Abs(*got.Cantidad-esperado) > 1e-9 {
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

func TestValidarRango(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	casosRango := []struct {
		cantidad, max *float64
		codigo        string
	}{
		{nil, nil, ""},
		{f(1), nil, ""},
		{f(60), f(70), ""},
		{f(1), f(1_000_000), ""},
		{nil, f(70), "rango_invalido"},
		{f(70), f(60), "rango_invalido"},
		{f(60), f(60), "rango_invalido"},
		{f(1), f(1_000_000.5), "cantidad_invalida"},
		{f(1), f(math.Inf(1)), "cantidad_invalida"},
		{f(1), f(0), "cantidad_invalida"},
	}
	for _, c := range casosRango {
		if got := Codigo(ValidarRango(c.cantidad, c.max)); got != c.codigo {
			t.Errorf("ValidarRango(%v, %v) = %q, se esperaba %q", c.cantidad, c.max, got, c.codigo)
		}
	}
}

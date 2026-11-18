package recetas

import (
	"fmt"
	"strings"
	"testing"
)

func TestPrepararContenido_Secciones(t *testing.T) {
	entrada := contenidoValido()
	entrada.Ingredientes[0].Seccion = ptr("  Para la salsa ")
	entrada.Ingredientes[1].Seccion = ptr("   ")
	entrada.Pasos[0].Seccion = ptr("Armado")
	c, err := PrepararContenido(entrada, generadorFijo())
	if err != nil {
		t.Fatal(err)
	}
	if c.Ingredientes[0].Seccion == nil || *c.Ingredientes[0].Seccion != "Para la salsa" {
		t.Errorf("sección recortada: %v", c.Ingredientes[0].Seccion)
	}
	if c.Ingredientes[1].Seccion != nil {
		t.Errorf("sección vacía → nil: %q", *c.Ingredientes[1].Seccion)
	}
	if c.Pasos[0].Seccion == nil || *c.Pasos[0].Seccion != "Armado" || c.Pasos[1].Seccion != nil {
		t.Errorf("secciones de pasos: %+v", c.Pasos)
	}
}

func TestPrepararContenido_SeccionesLimites(t *testing.T) {
	// 20 títulos distintos en 25 tramos (algunos se repiten): vale.
	entrada := contenidoValido()
	entrada.Ingredientes = nil
	entrada.Pasos = nil
	for i := range 25 {
		titulo := fmt.Sprintf("Sección %d", i%20)
		entrada.Ingredientes = append(entrada.Ingredientes, Ingrediente{Nombre: "x", Seccion: ptr(titulo)})
		entrada.Pasos = append(entrada.Pasos, Paso{Texto: "p", Seccion: ptr(titulo)})
	}
	if _, err := PrepararContenido(entrada, generadorFijo()); err != nil {
		t.Fatalf("20 distintas: %v", err)
	}

	entrada.Ingredientes[1].Seccion = ptr(strings.Repeat("ñ", SeccionLargoMax+1))
	entrada.Ingredientes = append(entrada.Ingredientes, Ingrediente{Nombre: "x", Seccion: ptr("Otra")})
	entrada.Pasos[2].Seccion = ptr(strings.Repeat("p", SeccionLargoMax+1))
	got := codigos(t, func() error { _, err := PrepararContenido(entrada, generadorFijo()); return err }())
	esperado := map[string]string{
		"ingredientes[1].seccion": "muy_largo",
		"ingredientes":            "demasiadas_secciones",
		"pasos[2].seccion":        "muy_largo",
		"pasos":                   "demasiadas_secciones",
	}
	for campo, codigo := range esperado {
		if got[campo] != codigo {
			t.Errorf("%s = %q, se esperaba %q (campos: %v)", campo, got[campo], codigo, got)
		}
	}
	if len(got) != len(esperado) {
		t.Errorf("campos = %v", got)
	}
}

func TestPrepararContenido_SeccionEnElLimite(t *testing.T) {
	entrada := contenidoValido()
	entrada.Ingredientes[0].Seccion = ptr(strings.Repeat("ñ", SeccionLargoMax))
	if _, err := PrepararContenido(entrada, generadorFijo()); err != nil {
		t.Fatalf("100 caracteres: %v", err)
	}
}

func TestPrepararContenido_Rango(t *testing.T) {
	entrada := contenidoValido()
	entrada.Ingredientes[0].Cantidad = ptr(60.0)
	entrada.Ingredientes[0].CantidadMax = ptr(70.0)
	c, err := PrepararContenido(entrada, generadorFijo())
	if err != nil {
		t.Fatal(err)
	}
	if c.Ingredientes[0].CantidadMax == nil || *c.Ingredientes[0].CantidadMax != 70 {
		t.Fatalf("cantidadMax = %v", c.Ingredientes[0].CantidadMax)
	}

	entrada.Ingredientes = []Ingrediente{
		{Nombre: "a", CantidadMax: ptr(70.0)},
		{Nombre: "b", Cantidad: ptr(70.0), CantidadMax: ptr(60.0)},
		{Nombre: "c", Cantidad: ptr(60.0), CantidadMax: ptr(60.0)},
		{Nombre: "d", Cantidad: ptr(1.0), CantidadMax: ptr(1_000_001.0)},
		{Nombre: "e", Cantidad: ptr(0.0), CantidadMax: ptr(5.0)},
	}
	got := codigos(t, func() error { _, err := PrepararContenido(entrada, generadorFijo()); return err }())
	esperado := map[string]string{
		"ingredientes[0].cantidadMax": "rango_invalido",
		"ingredientes[1].cantidadMax": "rango_invalido",
		"ingredientes[2].cantidadMax": "rango_invalido",
		"ingredientes[3].cantidadMax": "cantidad_invalida",
		"ingredientes[4].cantidad":    "cantidad_invalida",
	}
	for campo, codigo := range esperado {
		if got[campo] != codigo {
			t.Errorf("%s = %q, se esperaba %q (campos: %v)", campo, got[campo], codigo, got)
		}
	}
	if len(got) != len(esperado) {
		t.Errorf("campos = %v", got)
	}
}

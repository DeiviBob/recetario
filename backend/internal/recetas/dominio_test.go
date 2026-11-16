package recetas

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func generadorFijo() GeneradorID {
	n := 0
	return func() (uuid.UUID, error) {
		n++
		return uuid.UUID{15: byte(n)}, nil
	}
}

func ptr[T any](v T) *T { return &v }

func contenidoValido() Contenido {
	return Contenido{
		Nombre:        "  Salsa crema ",
		PorcionesBase: 4,
		Ingredientes: []Ingrediente{
			{Orden: 7, Nombre: "Bechamel", Cantidad: ptr(500.0), Unidad: ptr("ml"), Nota: ptr("Ver [[a1b2c3|bechamel]]")},
			{Orden: 3, Nombre: "Sal y pimienta", Unidad: ptr("  "), Nota: ptr(" a gusto ")},
		},
		Pasos:         []Paso{{Orden: 5, Texto: "Calentar."}, {Texto: "Servir."}},
		Observaciones: []Observacion{{Texto: "Va bien con pastas."}},
		Tags:          []string{"#Salsa", "salsa", "Cocina Paraguaya"},
	}
}

func TestPrepararContenido_Normaliza(t *testing.T) {
	c, err := PrepararContenido(contenidoValido(), generadorFijo())
	if err != nil {
		t.Fatal(err)
	}
	if c.Nombre != "Salsa crema" {
		t.Errorf("nombre = %q", c.Nombre)
	}
	if !slices.Equal(c.Tags, []string{"salsa", "cocina-paraguaya"}) {
		t.Errorf("tags = %q", c.Tags)
	}
	for i, ing := range c.Ingredientes {
		if ing.Orden != i || ing.ID == uuid.Nil {
			t.Errorf("ingrediente %d: orden %d id %v", i, ing.Orden, ing.ID)
		}
	}
	if c.Ingredientes[1].Unidad != nil || *c.Ingredientes[1].Nota != "a gusto" {
		t.Errorf("unidad vacía → nil y nota recortada: %+v", c.Ingredientes[1])
	}
	if c.Pasos[0].Orden != 0 || c.Pasos[1].Orden != 1 {
		t.Errorf("orden de pasos: %+v", c.Pasos)
	}
	if *c.Ingredientes[0].Nota != "Ver [[a1b2c3|bechamel]]" {
		t.Errorf("las referencias quedan como texto común: %q", *c.Ingredientes[0].Nota)
	}
	if c.Fotos == nil || len(c.Fotos) != 0 {
		t.Errorf("fotos = %#v, se esperaba []", c.Fotos)
	}
}

func TestPrepararContenido_ConservaIDs(t *testing.T) {
	id := uuid.MustParse("0193f0a2-7c1e-7b3a-9d2f-1a2b3c4d5e6f")
	entrada := contenidoValido()
	entrada.Ingredientes[0].ID = id
	c, err := PrepararContenido(entrada, generadorFijo())
	if err != nil {
		t.Fatal(err)
	}
	if c.Ingredientes[0].ID != id {
		t.Fatalf("id = %v", c.Ingredientes[0].ID)
	}
}

func codigos(t *testing.T, err error) map[string]string {
	t.Helper()
	var v *ErrorValidacion
	if !errors.As(err, &v) {
		t.Fatalf("error = %v, se esperaba ErrorValidacion", err)
	}
	m := map[string]string{}
	for _, c := range v.Campos {
		m[c.Campo] = Codigo(c.Err)
	}
	return m
}

func TestPrepararContenido_Errores(t *testing.T) {
	id := uuid.MustParse("0193f0a2-7c1e-7b3a-9d2f-1a2b3c4d5e6f")
	entrada := Contenido{
		Nombre:        "   ",
		PorcionesBase: 0,
		Ingredientes: []Ingrediente{
			{ID: id, Nombre: "", Cantidad: ptr(0.0)},
			{ID: id, Nombre: "x", Cantidad: ptr(-2.0), Unidad: ptr(strings.Repeat("u", 31))},
		},
		Pasos:         []Paso{{Texto: " "}},
		Observaciones: []Observacion{{Texto: strings.Repeat("o", ObservacionLargoMax+1)}},
		Fotos:         []Foto{{MediaID: id}},
		Tags:          []string{"t0", "t1", "t2", "t3", "t4", "t5", "t6", "t7", "t8", "t9", "t10", "t11", "t12", "t13", "t14", "t15", "t16", "t17", "t18", "t19", "t20"},
	}
	_, err := PrepararContenido(entrada, generadorFijo())
	got := codigos(t, err)
	esperado := map[string]string{
		"nombre":                   "nombre_vacio",
		"porcionesBase":            "porciones_invalidas",
		"ingredientes[0].nombre":   "nombre_vacio",
		"ingredientes[0].cantidad": "cantidad_invalida",
		"ingredientes[1].id":       "id_repetido",
		"ingredientes[1].cantidad": "cantidad_invalida",
		"ingredientes[1].unidad":   "muy_largo",
		"pasos[0].texto":           "texto_vacio",
		"observaciones[0].texto":   "muy_largo",
		"fotos":                    "foto_invalida",
		"tags":                     "demasiados_tags",
	}
	for campo, codigo := range esperado {
		if got[campo] != codigo {
			t.Errorf("%s = %q, se esperaba %q", campo, got[campo], codigo)
		}
	}
	if len(got) != len(esperado) {
		t.Errorf("campos = %v", got)
	}
}

func TestPrepararContenido_Limites(t *testing.T) {
	entrada := contenidoValido()
	entrada.Nombre = strings.Repeat("ñ", NombreLargoMax)
	entrada.PorcionesBase = PorcionesMax
	if _, err := PrepararContenido(entrada, generadorFijo()); err != nil {
		t.Fatalf("en el límite: %v", err)
	}
	entrada.Nombre += "ñ"
	entrada.PorcionesBase = PorcionesMax + 1
	entrada.Pasos = make([]Paso, PasosMax+1)
	for i := range entrada.Pasos {
		entrada.Pasos[i].Texto = "p"
	}
	got := codigos(t, func() error { _, err := PrepararContenido(entrada, generadorFijo()); return err }())
	if got["nombre"] != "muy_largo" || got["porcionesBase"] != "porciones_invalidas" || got["pasos"] != "demasiados_elementos" {
		t.Fatalf("campos = %v", got)
	}
}

func TestPuedeVer(t *testing.T) {
	duenio := uuid.UUID{1: 1}
	otro := uuid.UUID{1: 2}
	privada := Receta{UsuarioID: duenio, Visibilidad: Privada}
	publica := Receta{UsuarioID: duenio, Visibilidad: Publica}
	if !privada.PuedeVer(duenio, true) || privada.PuedeVer(otro, true) || privada.PuedeVer(uuid.Nil, false) {
		t.Error("privada: solo el dueño")
	}
	if !publica.PuedeVer(otro, true) || !publica.PuedeVer(uuid.Nil, false) {
		t.Error("pública: cualquiera")
	}
}

func TestNombresIngredientes(t *testing.T) {
	got := NombresIngredientes([]Ingrediente{{Nombre: "Tomate"}, {Nombre: "Ajo"}})
	if got != "Tomate Ajo" {
		t.Fatalf("got %q", got)
	}
}

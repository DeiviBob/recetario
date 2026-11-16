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
	fotos := []Foto{{MediaID: uuid.Nil}} // sin mediaId, y una de más
	for range FotosMax {
		fotos = append(fotos, Foto{MediaID: uuid.New()})
	}
	entrada := Contenido{
		Nombre:        "   ",
		PorcionesBase: 0,
		Ingredientes: []Ingrediente{
			{ID: id, Nombre: "", Cantidad: ptr(0.0)},
			{ID: id, Nombre: "x", Cantidad: ptr(-2.0), Unidad: ptr(strings.Repeat("u", 31))},
		},
		Pasos:         []Paso{{Texto: " "}},
		Observaciones: []Observacion{{Texto: strings.Repeat("o", ObservacionLargoMax+1)}},
		Fotos:         fotos,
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
		"fotos":                    "demasiados_elementos",
		"fotos[0].mediaId":         "foto_invalida",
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

func TestPrepararContenido_Fotos(t *testing.T) {
	m1 := uuid.MustParse("0193f0a2-0000-7000-8000-0000000000f1")
	m2 := uuid.MustParse("0193f0a2-0000-7000-8000-0000000000f2")
	fotoID := uuid.MustParse("0193f0a2-0000-7000-8000-0000000000aa")
	entrada := Contenido{
		Nombre: "Con fotos", PorcionesBase: 1,
		Fotos: []Foto{
			{ID: fotoID, Orden: 7, MediaID: m2, Descripcion: ptr("  Terminada  ")},
			{MediaID: m1, Descripcion: ptr("   ")},
		},
	}
	c, err := PrepararContenido(entrada, generadorFijo())
	if err != nil {
		t.Fatal(err)
	}
	// Orden por posición (la primera es la portada), ids conservados o nuevos, descripción recortada.
	if len(c.Fotos) != 2 || c.Fotos[0].MediaID != m2 || c.Fotos[0].Orden != 0 || c.Fotos[1].Orden != 1 {
		t.Fatalf("fotos = %+v", c.Fotos)
	}
	if c.Fotos[0].ID != fotoID || c.Fotos[1].ID == uuid.Nil {
		t.Fatalf("ids = %v %v", c.Fotos[0].ID, c.Fotos[1].ID)
	}
	if c.Fotos[0].Descripcion == nil || *c.Fotos[0].Descripcion != "Terminada" || c.Fotos[1].Descripcion != nil {
		t.Fatalf("descripciones = %v %v", c.Fotos[0].Descripcion, c.Fotos[1].Descripcion)
	}
	if got := MediaIDs(c.Fotos); len(got) != 2 || got[0] != m2 || got[1] != m1 {
		t.Fatalf("MediaIDs = %v", got)
	}

	diez := make([]Foto, FotosMax)
	for i := range diez {
		diez[i] = Foto{MediaID: uuid.New()}
	}
	if _, err := PrepararContenido(Contenido{Nombre: "x", PorcionesBase: 1, Fotos: diez}, generadorFijo()); err != nil {
		t.Fatalf("%d fotos valen: %v", FotosMax, err)
	}

	_, err = PrepararContenido(Contenido{Nombre: "x", PorcionesBase: 1, Fotos: []Foto{
		{MediaID: m1}, {MediaID: m1, Descripcion: ptr(strings.Repeat("d", FotoDescripcionMax+1))},
	}}, generadorFijo())
	got := codigos(t, err)
	if got["fotos[1].mediaId"] != "id_repetido" || got["fotos[1].descripcion"] != "muy_largo" {
		t.Fatalf("errores = %v", got)
	}
}

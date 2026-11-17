package colecciones_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"recetario/internal/colecciones"
)

func ptr(s string) *string { return &s }

func TestPrepararDatos(t *testing.T) {
	casos := []struct {
		nombre        string
		nombreEntrada string
		descripcion   *string
		quiereNombre  string
		quiereDesc    *string
		errores       map[string]string // campo → código
	}{
		{nombre: "recorta", nombreEntrada: "  Para el finde  ", descripcion: ptr("  Rápidas  "), quiereNombre: "Para el finde", quiereDesc: ptr("Rápidas")},
		{nombre: "descripción vacía es nil", nombreEntrada: "Postres", descripcion: ptr("   "), quiereNombre: "Postres"},
		{nombre: "sin descripción", nombreEntrada: "Postres", quiereNombre: "Postres"},
		{nombre: "nombre vacío", nombreEntrada: "   ", errores: map[string]string{"nombre": "nombre_vacio"}},
		{nombre: "100 caracteres con tildes entran", nombreEntrada: strings.Repeat("ñ", 100), quiereNombre: strings.Repeat("ñ", 100)},
		{nombre: "101 caracteres", nombreEntrada: strings.Repeat("a", 101), errores: map[string]string{"nombre": "muy_largo"}},
		{
			nombre: "los dos campos a la vez", nombreEntrada: "", descripcion: ptr(strings.Repeat("x", 1001)),
			errores: map[string]string{"nombre": "nombre_vacio", "descripcion": "muy_largo"},
		},
		{nombre: "1000 en la descripción entran", nombreEntrada: "a", descripcion: ptr(strings.Repeat("é", 1000)), quiereNombre: "a", quiereDesc: ptr(strings.Repeat("é", 1000))},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			d, err := colecciones.PrepararDatos(c.nombreEntrada, c.descripcion)
			if c.errores != nil {
				var v *colecciones.ErrorValidacion
				if !errors.As(err, &v) {
					t.Fatalf("err = %v, se esperaba validación", err)
				}
				got := map[string]string{}
				for _, campo := range v.Campos {
					got[campo.Campo] = colecciones.Codigo(campo.Err)
				}
				if len(got) != len(c.errores) {
					t.Fatalf("errores = %v, se esperaba %v", got, c.errores)
				}
				for k, v := range c.errores {
					if got[k] != v {
						t.Errorf("%s = %q, se esperaba %q", k, got[k], v)
					}
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if d.Nombre != c.quiereNombre {
				t.Errorf("nombre = %q", d.Nombre)
			}
			if (d.Descripcion == nil) != (c.quiereDesc == nil) || (d.Descripcion != nil && *d.Descripcion != *c.quiereDesc) {
				t.Errorf("descripcion = %v, se esperaba %v", d.Descripcion, c.quiereDesc)
			}
		})
	}
}

func TestPosicionAcotada(t *testing.T) {
	for _, c := range []struct{ pos, n, quiere int }{
		{0, 5, 0}, {4, 5, 4}, {7, 5, 4}, {-3, 5, 0}, {0, 1, 0},
	} {
		if got := colecciones.PosicionAcotada(c.pos, c.n); got != c.quiere {
			t.Errorf("PosicionAcotada(%d, %d) = %d, se esperaba %d", c.pos, c.n, got, c.quiere)
		}
	}
}

func TestPuedeVer(t *testing.T) {
	dueno, otro := uuid.New(), uuid.New()
	privada := colecciones.Coleccion{UsuarioID: dueno, Visibilidad: colecciones.Privada}
	publica := colecciones.Coleccion{UsuarioID: dueno, Visibilidad: colecciones.Publica}
	casos := []struct {
		nombre string
		c      colecciones.Coleccion
		viewer uuid.UUID
		quiere bool
	}{
		{"dueño ve su privada", privada, dueno, true},
		{"otro no ve la privada", privada, otro, false},
		{"sin sesión no ve la privada", privada, uuid.Nil, false},
		{"otro ve la pública", publica, otro, true},
		{"sin sesión ve la pública", publica, uuid.Nil, true},
	}
	for _, c := range casos {
		if got := c.c.PuedeVer(c.viewer); got != c.quiere {
			t.Errorf("%s: PuedeVer = %v", c.nombre, got)
		}
	}
	if (colecciones.Coleccion{UsuarioID: uuid.Nil}).EsDe(uuid.Nil) {
		t.Error("uuid.Nil no es dueño de nada")
	}
}

func TestVerNoDisponible(t *testing.T) {
	visible, oculta := uuid.New(), uuid.New()
	items := []colecciones.Item{{RecetaID: visible, Orden: 0}, {RecetaID: oculta, Orden: 1}}
	tarjetas := map[uuid.UUID]colecciones.Tarjeta{visible: {ID: visible, Nombre: "Chipa", AutorNick: "ana"}}

	t.Run("dueño: la no disponible trae solo el id", func(t *testing.T) {
		got := colecciones.Ver(items, tarjetas, true)
		if !got[0].Disponible || got[0].Tarjeta == nil || got[0].Tarjeta.Nombre != "Chipa" {
			t.Errorf("visible = %+v", got[0])
		}
		if got[1].Disponible || got[1].Tarjeta != nil || got[1].RecetaID == nil || *got[1].RecetaID != oculta {
			t.Errorf("no disponible = %+v", got[1])
		}
	})
	t.Run("otra persona: la no disponible no trae nada", func(t *testing.T) {
		got := colecciones.Ver(items, tarjetas, false)
		if !got[0].Disponible || got[0].RecetaID == nil || *got[0].RecetaID != visible {
			t.Errorf("visible = %+v", got[0])
		}
		if got[1] != (colecciones.ItemVisto{}) {
			t.Errorf("no disponible = %+v, se esperaba vacío", got[1])
		}
	})
}

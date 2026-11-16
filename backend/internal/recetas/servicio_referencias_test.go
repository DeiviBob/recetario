package recetas_test

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"recetario/internal/recetas"
)

func refA(id uuid.UUID, texto string) string { return "[[" + id.String() + "|" + texto + "]]" }

// crear guarda una receta con un paso por texto.
func (e *entorno) crear(t *testing.T, usuario uuid.UUID, nombre string, pasos ...string) recetas.Detalle {
	t.Helper()
	c := recetas.Contenido{Nombre: nombre, PorcionesBase: 2}
	for _, p := range pasos {
		c.Pasos = append(c.Pasos, recetas.Paso{Texto: p})
	}
	d, err := e.svc.Crear(t.Context(), usuario, true, c)
	if err != nil {
		t.Fatalf("crear %q: %v", nombre, err)
	}
	return d
}

func (e *entorno) publicar(t *testing.T, usuario uuid.UUID, d recetas.Detalle) recetas.Detalle {
	t.Helper()
	p, err := e.svc.CambiarVisibilidad(t.Context(), usuario, true, d.ID, d.Version, recetas.Publica, false)
	if err != nil {
		t.Fatalf("publicar %q: %v", d.Nombre, err)
	}
	return p
}

// editarPasos reemplaza los pasos de una receta propia.
func (e *entorno) editarPasos(t *testing.T, usuario uuid.UUID, d recetas.Detalle, pasos ...string) (recetas.Detalle, error) {
	t.Helper()
	c := d.Contenido
	c.Pasos = nil
	for _, p := range pasos {
		c.Pasos = append(c.Pasos, recetas.Paso{Texto: p})
	}
	return e.svc.Actualizar(t.Context(), usuario, true, d.ID, d.Version, c)
}

func errorDeCampo(t *testing.T, err error) recetas.CampoInvalido {
	t.Helper()
	var v *recetas.ErrorValidacion
	if !errors.As(err, &v) || len(v.Campos) != 1 {
		t.Fatalf("error = %v, se esperaba un ErrorValidacion con un campo", err)
	}
	return v.Campos[0]
}

func nombresUsadaEn(t *testing.T, e *entorno, viewer uuid.UUID, conSesion bool, id uuid.UUID) []string {
	t.Helper()
	p, err := e.svc.UsadaEn(t.Context(), viewer, conSesion, id, "", 0)
	if err != nil {
		t.Fatalf("usada en: %v", err)
	}
	var out []string
	for _, r := range p.Recetas {
		out = append(out, r.Nombre)
	}
	return out
}

// Aceptación: salsa crema → bechamel; la bechamel muestra "Usada en: Salsa crema".
func TestReferencias_UsadaEn(t *testing.T) {
	e := nuevoEntorno(t)
	yo := e.usuario(t)
	bech := e.crear(t, yo, "Bechamel", "Hacer un roux.")
	salsa := e.crear(t, yo, "Salsa crema", "Calentar la "+refA(bech.ID, "bechamel")+" a fuego bajo.")

	if !slices.Equal(salsa.Referencias, []uuid.UUID{bech.ID}) {
		t.Fatalf("referencias = %v", salsa.Referencias)
	}
	if got := salsa.ReferenciasResueltas[bech.ID]; !got.Disponible || got.Nombre != "Bechamel" {
		t.Fatalf("resuelta = %+v", got)
	}
	if len(salsa.Avisos) != 0 {
		t.Fatalf("avisos = %+v", salsa.Avisos)
	}
	p, err := e.svc.UsadaEn(t.Context(), yo, true, bech.ID, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Recetas) != 1 || p.Recetas[0].Nombre != "Salsa crema" || p.Recetas[0].AutorNick == "" {
		t.Fatalf("usada en = %+v", p.Recetas)
	}
	// Quitar la referencia la saca de "Usada en" (se recalcula en cada guardado).
	if _, err := e.editarPasos(t, yo, salsa, "Sin bechamel."); err != nil {
		t.Fatal(err)
	}
	if got := nombresUsadaEn(t, e, yo, true, bech.ID); len(got) != 0 {
		t.Fatalf("usada en después de editar = %v", got)
	}
}

func TestReferencias_NotasYObservacionesEnOrden(t *testing.T) {
	e := nuevoEntorno(t)
	yo := e.usuario(t)
	a := e.crear(t, yo, "A")
	b := e.crear(t, yo, "B")
	nota := "Ver " + refA(b.ID, "b")
	d, err := e.svc.Crear(t.Context(), yo, true, recetas.Contenido{
		Nombre: "C", PorcionesBase: 1,
		Ingredientes:  []recetas.Ingrediente{{Nombre: "x", Nota: &nota}},
		Observaciones: []recetas.Observacion{{Texto: refA(a.ID, "a") + " y " + refA(b.ID, "b")}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(d.Referencias, []uuid.UUID{b.ID, a.ID}) {
		t.Fatalf("referencias = %v", d.Referencias)
	}
}

// Aceptación: referenciarse a sí misma → 422 (R5).
func TestReferencias_Propia(t *testing.T) {
	e := nuevoEntorno(t)
	yo := e.usuario(t)
	d := e.crear(t, yo, "Caldo")
	_, err := e.editarPasos(t, yo, d, "Hervir.", "Usar "+refA(d.ID, "este caldo"))
	c := errorDeCampo(t, err)
	if c.Campo != "pasos[1].texto" || !errors.Is(c.Err, recetas.ErrReferenciaPropia) || c.Ref == nil || *c.Ref != d.ID {
		t.Fatalf("campo = %+v", c)
	}
}

func TestReferencias_Invalidas(t *testing.T) {
	e := nuevoEntorno(t)
	yo, otro := e.usuario(t), e.usuario(t)
	privadaAjena := e.crear(t, otro, "Secreta")
	publicaAjena := e.publicar(t, otro, e.crear(t, otro, "Pública"))
	borrada := e.crear(t, yo, "Borrada")
	if err := e.svc.Eliminar(t.Context(), yo, true, borrada.ID, false); err != nil {
		t.Fatal(err)
	}

	for nombre, id := range map[string]uuid.UUID{
		"inexistente": uuid.Must(uuid.NewV7()), "privada ajena": privadaAjena.ID, "borrada": borrada.ID,
	} {
		t.Run(nombre, func(t *testing.T) {
			_, err := e.svc.Crear(t.Context(), yo, true, recetas.Contenido{
				Nombre: "X", PorcionesBase: 1, Pasos: []recetas.Paso{{Texto: refA(id, "r")}},
			})
			c := errorDeCampo(t, err)
			if c.Campo != "pasos[0].texto" || !errors.Is(c.Err, recetas.ErrReferenciaInvalida) || *c.Ref != id {
				t.Fatalf("campo = %+v", c)
			}
		})
	}
	// R4: se puede usar una pública de otra persona.
	d := e.crear(t, yo, "Usa pública", refA(publicaAjena.ID, "la pública"))
	if !d.ReferenciasResueltas[publicaAjena.ID].Disponible {
		t.Fatal("la pública ajena debería estar disponible")
	}
}

// Aceptación: A↔B se guarda con aviso (R6).
func TestReferencias_CicloConAviso(t *testing.T) {
	e := nuevoEntorno(t)
	yo := e.usuario(t)
	a := e.crear(t, yo, "A")
	b := e.crear(t, yo, "B", refA(a.ID, "a"))
	a2, err := e.editarPasos(t, yo, a, refA(b.ID, "b"))
	if err != nil {
		t.Fatal(err)
	}
	if len(a2.Avisos) != 1 {
		t.Fatalf("avisos = %+v", a2.Avisos)
	}
	av := a2.Avisos[0]
	want := []recetas.ResumenRef{{ID: a.ID, Nombre: "A"}, {ID: b.ID, Nombre: "B"}, {ID: a.ID, Nombre: "A"}}
	if av.Codigo != recetas.AvisoCicloReferencias || av.Ocultas != 0 || !slices.Equal(av.Recetas, want) {
		t.Fatalf("aviso = %+v", av)
	}
	// Se guardó igual y la lectura no trae avisos.
	leida, err := e.svc.Obtener(t.Context(), yo, true, a.ID, nil)
	if err != nil || len(leida.Avisos) != 0 || !slices.Equal(leida.Referencias, []uuid.UUID{b.ID}) {
		t.Fatalf("leída = %+v, %v", leida.Referencias, err)
	}
}

func TestReferencias_CicloLargoYOcultas(t *testing.T) {
	e := nuevoEntorno(t)
	yo, otro := e.usuario(t), e.usuario(t)
	a := e.crear(t, yo, "A")
	// C es privada de otro, pero se creó cuando A era pública: A → B → C → A.
	a = e.publicar(t, yo, a)
	c := e.crear(t, otro, "C", refA(a.ID, "a"))
	b := e.publicar(t, otro, e.crear(t, otro, "B", refA(c.ID, "c")))
	a2, err := e.editarPasos(t, yo, a, refA(b.ID, "b"))
	if err != nil {
		t.Fatal(err)
	}
	if len(a2.Avisos) != 1 || a2.Avisos[0].Ocultas != 1 || len(a2.Avisos[0].Recetas) != 3 {
		t.Fatalf("aviso = %+v (C no se nombra: es privada de otro)", a2.Avisos)
	}
	for _, r := range a2.Avisos[0].Recetas {
		if r.ID == c.ID {
			t.Fatal("el aviso no puede nombrar una receta privada ajena")
		}
	}
}

func TestReferencias_CicloRotoPorBorradaYPorProfundidad(t *testing.T) {
	e := nuevoEntorno(t)
	yo := e.usuario(t)

	// A → B → A, pero B está borrada: no hay ciclo.
	a := e.crear(t, yo, "A")
	b := e.crear(t, yo, "B", refA(a.ID, "a"))
	a2, err := e.editarPasos(t, yo, a, refA(b.ID, "b"))
	if err != nil {
		t.Fatal(err)
	}
	if err := e.svc.Eliminar(t.Context(), yo, true, b.ID, true); err != nil {
		t.Fatal(err)
	}
	a3, err := e.editarPasos(t, yo, a2, refA(b.ID, "b"), "otro paso")
	if err != nil {
		t.Fatalf("una referencia vieja a una borrada se puede seguir guardando: %v", err)
	}
	if len(a3.Avisos) != 0 {
		t.Fatalf("una borrada no cierra el ciclo: %+v", a3.Avisos)
	}

	// Cadena de 11 saltos X0 → X1 → … → X10 → X0: más allá de la profundidad máxima (10).
	cadena := []recetas.Detalle{e.crear(t, yo, "X0")}
	for i := 1; i <= 10; i++ {
		cadena = append(cadena, e.crear(t, yo, "X", refA(cadena[0].ID, "x0")))
	}
	// X10 → X0 ya está. Se arma Xi → Xi+1 de atrás para adelante.
	for i := 9; i >= 1; i-- {
		var err error
		if cadena[i], err = e.editarPasos(t, yo, cadena[i], refA(cadena[i+1].ID, "sig")); err != nil {
			t.Fatal(err)
		}
	}
	x0, err := e.editarPasos(t, yo, cadena[0], refA(cadena[1].ID, "x1"))
	if err != nil {
		t.Fatal(err)
	}
	if len(x0.Avisos) != 0 {
		t.Fatalf("ciclo de 11 saltos no se informa (profundidad máx. 10): %+v", x0.Avisos)
	}
	// Con 10 saltos sí: X9 → X0 cierra X9 → X0 → X1 → … → X9.
	x9, err := e.editarPasos(t, yo, cadena[9], refA(cadena[0].ID, "x0"))
	if err != nil {
		t.Fatal(err)
	}
	if len(x9.Avisos) != 1 || len(x9.Avisos[0].Recetas) != 11 {
		t.Fatalf("ciclo de 10 saltos: avisos = %+v", x9.Avisos)
	}
}

// Aceptación: la bechamel (de otro usuario) pasa a privada → en la salsa crema
// aparece "receta no disponible" y la salsa se sigue pudiendo guardar.
func TestReferencias_DejaDeSerVisible(t *testing.T) {
	e := nuevoEntorno(t)
	yo, otro := e.usuario(t), e.usuario(t)
	bech := e.publicar(t, otro, e.crear(t, otro, "Bechamel"))
	salsa := e.crear(t, yo, "Salsa crema", "Calentar la "+refA(bech.ID, "bechamel")+".")
	if _, err := e.svc.CambiarVisibilidad(t.Context(), otro, true, bech.ID, bech.Version, recetas.Privada, true); err != nil {
		t.Fatal(err)
	}
	leida, err := e.svc.Obtener(t.Context(), yo, true, salsa.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := leida.ReferenciasResueltas[bech.ID]; got.Disponible || got.Nombre != "" {
		t.Fatalf("R8: resuelta = %+v, se esperaba no disponible sin nombre", got)
	}
	// Referencias viejas que dejaron de ser visibles se aceptan (ARQUITECTURA §13.14)…
	salsa2, err := e.editarPasos(t, yo, leida, "Calentar la "+refA(bech.ID, "bechamel")+".", "Servir.")
	if err != nil {
		t.Fatalf("editar con una referencia vieja no visible: %v", err)
	}
	// …pero una nueva no visible no.
	otraPrivada := e.crear(t, otro, "Otra")
	_, err = e.editarPasos(t, yo, salsa2, refA(bech.ID, "b"), refA(otraPrivada.ID, "o"))
	if c := errorDeCampo(t, err); c.Campo != "pasos[1].texto" || *c.Ref != otraPrivada.ID {
		t.Fatalf("campo = %+v", c)
	}
}

// mirar devuelve la receta si viewer la puede leer, o nil si da 404.
func (e *entorno) mirar(t *testing.T, viewer, id uuid.UUID) *recetas.Detalle {
	t.Helper()
	d, err := e.svc.Obtener(t.Context(), viewer, true, id, nil)
	if errors.Is(err, recetas.ErrNoEncontrada) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return &d
}

// R7: borrar una receta usada pide confirmación; con confirmación las referencias quedan no disponibles.
func TestEliminar_EnUso(t *testing.T) {
	e := nuevoEntorno(t)
	yo, otro := e.usuario(t), e.usuario(t)
	bech := e.publicar(t, yo, e.crear(t, yo, "Bechamel"))
	mia := e.crear(t, yo, "Salsa mía", refA(bech.ID, "b"))
	e.publicar(t, otro, e.crear(t, otro, "Lasaña pública", refA(bech.ID, "b")))
	e.crear(t, otro, "Canelones privados", refA(bech.ID, "b"))
	borrada := e.crear(t, otro, "Borrada", refA(bech.ID, "b"))
	if err := e.svc.Eliminar(t.Context(), otro, true, borrada.ID, false); err != nil {
		t.Fatal(err)
	}

	err := e.svc.Eliminar(t.Context(), yo, true, bech.ID, false)
	var enUso *recetas.RecetaEnUso
	if !errors.As(err, &enUso) || !errors.Is(err, recetas.ErrRecetaEnUso) {
		t.Fatalf("err = %v, se esperaba RecetaEnUso", err)
	}
	if enUso.Visibles != 2 || enUso.Ocultas != 1 || len(enUso.UsadaEn) != 2 {
		t.Fatalf("en uso = %+v (la borrada no cuenta)", enUso)
	}
	if enUso.UsadaEn[0].Nombre != "Lasaña pública" || enUso.UsadaEn[1].Nombre != "Salsa mía" {
		t.Fatalf("usadaEn = %+v (más nuevas primero)", enUso.UsadaEn)
	}
	if e.mirar(t, yo, bech.ID) == nil {
		t.Fatal("sin confirmar no se borra")
	}

	if err := e.svc.Eliminar(t.Context(), yo, true, bech.ID, true); err != nil {
		t.Fatal(err)
	}
	salsa := e.mirar(t, yo, mia.ID)
	if salsa == nil || salsa.ReferenciasResueltas[bech.ID].Disponible {
		t.Fatalf("la referencia a la borrada tiene que quedar no disponible: %+v", salsa)
	}

	// Una receta que nadie usa se borra sin confirmar.
	suelta := e.crear(t, yo, "Suelta")
	if err := e.svc.Eliminar(t.Context(), yo, true, suelta.ID, false); err != nil {
		t.Fatal(err)
	}
}

// Agregado de la Fase 3 (ARQUITECTURA §13.16): pasar a privada una receta que usan
// recetas de otras personas pide confirmación; las propias no cuentan.
func TestCambiarVisibilidad_EnUso(t *testing.T) {
	e := nuevoEntorno(t)
	ctx := t.Context()
	yo, otro := e.usuario(t), e.usuario(t)
	bech := e.publicar(t, yo, e.crear(t, yo, "Bechamel"))
	e.crear(t, yo, "Salsa mía", refA(bech.ID, "b"))

	// Solo la usan recetas propias → no pide confirmación.
	priv, err := e.svc.CambiarVisibilidad(ctx, yo, true, bech.ID, bech.Version, recetas.Privada, false)
	if err != nil {
		t.Fatalf("solo propias: %v", err)
	}
	bech = e.publicar(t, yo, priv)
	e.crear(t, otro, "Lasaña privada de otro", refA(bech.ID, "b"))

	_, err = e.svc.CambiarVisibilidad(ctx, yo, true, bech.ID, bech.Version, recetas.Privada, false)
	var enUso *recetas.RecetaEnUso
	if !errors.As(err, &enUso) || enUso.Visibles != 0 || enUso.Ocultas != 1 || len(enUso.UsadaEn) != 0 {
		t.Fatalf("err = %v (%+v), se esperaba RecetaEnUso con 1 oculta", err, enUso)
	}
	if d := e.mirar(t, yo, bech.ID); d.Visibilidad != recetas.Publica || d.Version != bech.Version {
		t.Fatalf("sin confirmar no cambia: %+v", d.Visibilidad)
	}
	// La versión se verifica antes que el uso.
	if _, err := e.svc.CambiarVisibilidad(ctx, yo, true, bech.ID, 99, recetas.Privada, false); !errors.Is(err, recetas.ErrConflictoVersion) {
		t.Fatalf("versión vieja: err = %v", err)
	}
	if _, err := e.svc.CambiarVisibilidad(ctx, yo, true, bech.ID, bech.Version, recetas.Privada, true); err != nil {
		t.Fatalf("con confirmación: %v", err)
	}
	// Privada → pública nunca pide confirmación.
	d := e.mirar(t, yo, bech.ID)
	if _, err := e.svc.CambiarVisibilidad(ctx, yo, true, bech.ID, d.Version, recetas.Publica, false); err != nil {
		t.Fatal(err)
	}
}

func TestUsadaEn_VisibilidadYCursor(t *testing.T) {
	e := nuevoEntorno(t)
	ctx := t.Context()
	yo, otro := e.usuario(t), e.usuario(t)
	caldo := e.publicar(t, yo, e.crear(t, yo, "Caldo"))
	var publicas []string
	for _, n := range []string{"R1", "R2", "R3"} {
		e.publicar(t, otro, e.crear(t, otro, n, refA(caldo.ID, "caldo")))
		publicas = append([]string{n}, publicas...)
	}
	e.crear(t, otro, "Privada de otro", refA(caldo.ID, "caldo"))

	// Quien mira (yo o sin sesión) no ve la privada del otro.
	if got := nombresUsadaEn(t, e, yo, true, caldo.ID); !slices.Equal(got, publicas) {
		t.Fatalf("yo veo %v, se esperaba %v", got, publicas)
	}
	if got := nombresUsadaEn(t, e, uuid.Nil, false, caldo.ID); !slices.Equal(got, publicas) {
		t.Fatalf("sin sesión %v", got)
	}
	if got := nombresUsadaEn(t, e, otro, true, caldo.ID); len(got) != 4 || got[0] != "Privada de otro" {
		t.Fatalf("el otro ve sus privadas: %v", got)
	}

	p1, err := e.svc.UsadaEn(ctx, yo, true, caldo.ID, "", 2)
	if err != nil || len(p1.Recetas) != 2 || p1.SiguienteCursor == "" {
		t.Fatalf("página 1 = %+v, %v", p1, err)
	}
	p2, err := e.svc.UsadaEn(ctx, yo, true, caldo.ID, p1.SiguienteCursor, 2)
	if err != nil || len(p2.Recetas) != 1 || p2.SiguienteCursor != "" || p2.Recetas[0].Nombre != "R1" {
		t.Fatalf("página 2 = %+v, %v", p2, err)
	}
	if _, err := e.svc.UsadaEn(ctx, yo, true, caldo.ID, "no-es-cursor", 0); !errors.Is(err, recetas.ErrCursorInvalido) {
		t.Fatalf("cursor inválido: %v", err)
	}
	if _, err := e.svc.UsadaEn(ctx, yo, true, caldo.ID, "", 51); err == nil {
		t.Fatal("límite 51 debería fallar")
	}
	// Una receta que no puedo ver → 404.
	privada := e.crear(t, otro, "Base privada")
	if _, err := e.svc.UsadaEn(ctx, yo, true, privada.ID, "", 0); !errors.Is(err, recetas.ErrNoEncontrada) {
		t.Fatalf("privada ajena: %v", err)
	}
}

// token devuelve un texto al azar para que la búsqueda en públicas no encuentre
// recetas de otros tests (la base de test es compartida por el paquete).
func token(t *testing.T) string {
	t.Helper()
	b := make([]byte, 4)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return "tk" + hex.EncodeToString(b)
}

func TestReferenciables(t *testing.T) {
	e := nuevoEntorno(t)
	ctx := t.Context()
	yo, otro := e.usuario(t), e.usuario(t)
	tk := token(t)
	e.crear(t, yo, "Salsa "+tk+" bechamel")
	editando := e.crear(t, yo, "Salsa "+tk+" blanca")
	publica := e.publicar(t, otro, e.crear(t, otro, "Salsa "+tk+" de tomate"))
	e.crear(t, otro, "Salsa "+tk+" secreta")
	porcentaje := e.crear(t, yo, "Al 100% salsa "+tk)

	nombres := func(q string, excluir uuid.UUID) []string {
		t.Helper()
		lista, err := e.svc.Referenciables(ctx, yo, true, q, excluir)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, r := range lista {
			out = append(out, r.Nombre)
			if r.EsMia != (r.ID != publica.ID) {
				t.Errorf("%q: esMia = %v", r.Nombre, r.EsMia)
			}
		}
		return out
	}
	// q corto: solo las propias, sin la que se edita (R5).
	if got := nombres("sa", editando.ID); !slices.Equal(got, []string{"Al 100% salsa " + tk, "Salsa " + tk + " bechamel"}) {
		t.Fatalf("q corto = %v", got)
	}
	// q de 3+: propias primero, luego públicas; nunca privadas ajenas. Ignora tildes y mayúsculas.
	got := nombres("SÁLSA "+strings.ToUpper(tk), uuid.Nil)
	if len(got) != 4 || slices.Contains(got, "Salsa "+tk+" secreta") || got[3] != "Salsa "+tk+" de tomate" {
		t.Fatalf("q largo = %v", got)
	}
	// % y _ se buscan literal.
	if got := nombres("100% salsa "+tk, uuid.Nil); !slices.Equal(got, []string{porcentaje.Nombre}) {
		t.Fatalf("q con %% = %v", got)
	}
	if got := nombres("s_lsa "+tk, uuid.Nil); len(got) != 0 {
		t.Fatalf("q con _ = %v", got)
	}
	if _, err := e.svc.Referenciables(ctx, uuid.Nil, false, "sal", uuid.Nil); !errors.Is(err, recetas.ErrNoAutenticado) {
		t.Fatalf("sin sesión: %v", err)
	}
}

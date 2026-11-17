package recetas_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"

	"recetario/internal/recetas"
)

// Copiar una receta (Fase 8, ARQUITECTURA §5 "Copia"). El borrado de cuenta, la media
// real, el tope y la concurrencia se prueban con todos los módulos en cmd/server.

func (e *entorno) copiar(t *testing.T, usuario, id uuid.UUID) recetas.Detalle {
	t.Helper()
	d, err := e.svc.Copiar(t.Context(), usuario, true, id)
	if err != nil {
		t.Fatalf("copiar %v: %v", id, err)
	}
	return d
}

func TestCopiar_PublicaAjena(t *testing.T) {
	e := nuevoEntorno(t)
	ctx := t.Context()
	autora, yo, otro := e.usuario(t), e.usuario(t), e.usuario(t)
	original := e.publicar(t, autora, e.crearContenido(t, autora, ejemploSpec()))

	copia := e.copiar(t, yo, original.ID)
	if copia.ID == original.ID || copia.UsuarioID != yo || copia.Visibilidad != recetas.Privada || copia.Version != 1 {
		t.Fatalf("copia: id %v usuario %v visibilidad %q version %d", copia.ID, copia.UsuarioID, copia.Visibilidad, copia.Version)
	}
	if copia.BasadaEn == nil || *copia.BasadaEn != (recetas.BasadaEn{RecetaID: original.ID, UsuarioID: autora}) {
		t.Fatalf("basadaEn = %+v", copia.BasadaEn)
	}
	nickAutora, _ := e.autores.NickDe(ctx, autora)
	if r := copia.BasadaEnResuelta; r == nil || !r.Disponible || r.Nombre != "Salsa crema" || r.AutorNick != nickAutora {
		t.Fatalf("basadaEnResuelta = %+v", copia.BasadaEnResuelta)
	}
	if copia.Nombre != original.Nombre || copia.PorcionesBase != original.PorcionesBase ||
		!slices.Equal(copia.Tags, original.Tags) || len(copia.Ingredientes) != 3 ||
		*copia.Ingredientes[0].Cantidad != 500 || *copia.Ingredientes[0].Unidad != "ml" ||
		*copia.Ingredientes[0].Nota != *original.Ingredientes[0].Nota ||
		copia.Pasos[1].Texto != original.Pasos[1].Texto || copia.Observaciones[0].Texto != original.Observaciones[0].Texto {
		t.Fatalf("contenido: %+v", copia.Contenido)
	}
	// Una receta nueva: no comparte creación ni aparece en las de la autora.
	if !copia.CreadaEn.After(original.CreadaEn) {
		t.Errorf("creadaEn de la copia %v, original %v", copia.CreadaEn, original.CreadaEn)
	}
	// La original no cambió.
	if o := e.mirar(t, autora, original.ID); o == nil || o.Version != original.Version || o.BasadaEn != nil {
		t.Fatalf("original después de copiar: %+v", o)
	}
	// La copia es privada: otra persona no la ve.
	if e.mirar(t, otro, copia.ID) != nil {
		t.Fatal("otra persona ve la copia privada")
	}
	// Está en "mis recetas" de quien copió.
	p, err := e.svc.ListarMias(ctx, yo, true, "", 0)
	if err != nil || len(p.Recetas) != 1 || p.Recetas[0].ID != copia.ID {
		t.Fatalf("mis recetas: %+v %v", p.Recetas, err)
	}
}

func TestCopiar_Errores(t *testing.T) {
	e := nuevoEntorno(t)
	ctx := t.Context()
	autora, yo := e.usuario(t), e.usuario(t)
	privada := e.crear(t, autora, "Privada de la autora")
	borrada := e.publicar(t, autora, e.crear(t, autora, "Borrada"))
	if err := e.svc.Eliminar(ctx, autora, true, borrada.ID, true); err != nil {
		t.Fatal(err)
	}
	for nombre, id := range map[string]uuid.UUID{"privada ajena": privada.ID, "borrada": borrada.ID, "inexistente": uuid.New()} {
		if _, err := e.svc.Copiar(ctx, yo, true, id); !errors.Is(err, recetas.ErrNoEncontrada) {
			t.Errorf("%s: %v", nombre, err)
		}
	}
	pub := e.publicar(t, autora, e.crear(t, autora, "Pública"))
	if _, err := e.svc.Copiar(ctx, uuid.Nil, false, pub.ID); !errors.Is(err, recetas.ErrNoAutenticado) {
		t.Errorf("sin sesión: %v", err)
	}
	p, _ := e.svc.ListarMias(ctx, yo, true, "", 0)
	if len(p.Recetas) != 0 {
		t.Fatalf("un error dejó una copia: %+v", p.Recetas)
	}
}

// Decisiones de la Fase 8: se puede copiar una propia (también privada), y basadaEn
// apunta a la receta copiada (la inmediata), no a la primera de la cadena.
func TestCopiar_PropiaYCopiaDeCopia(t *testing.T) {
	e := nuevoEntorno(t)
	autora, yo, tercero := e.usuario(t), e.usuario(t), e.usuario(t)
	propia := e.crear(t, autora, "Mi privada")
	dup := e.copiar(t, autora, propia.ID)
	if dup.BasadaEn == nil || dup.BasadaEn.RecetaID != propia.ID || dup.BasadaEn.UsuarioID != autora || dup.Visibilidad != recetas.Privada {
		t.Fatalf("copia propia: %+v", dup.BasadaEn)
	}

	original := e.publicar(t, autora, e.crear(t, autora, "Original"))
	copia := e.publicar(t, yo, e.copiar(t, yo, original.ID))
	deLaCopia := e.copiar(t, tercero, copia.ID)
	if *deLaCopia.BasadaEn != (recetas.BasadaEn{RecetaID: copia.ID, UsuarioID: yo}) {
		t.Fatalf("copia de copia: basadaEn = %+v", deLaCopia.BasadaEn)
	}
}

// Las referencias que quien copia no puede ver se vuelven texto; las visibles quedan
// como enlace. La copia no deja filas hacia la privada (R7 de la autora no la cuenta).
func TestCopiar_ReferenciasNoVisibles(t *testing.T) {
	e := nuevoEntorno(t)
	ctx := t.Context()
	autora, tercero, yo := e.usuario(t), e.usuario(t), e.usuario(t)
	secreto := e.crear(t, autora, "Secreto")
	base := e.publicar(t, tercero, e.crear(t, tercero, "Base"))
	ref := func(d recetas.Detalle, texto string) string { return "[[" + d.ID.String() + "|" + texto + "]]" }
	c := recetas.Contenido{
		Nombre: "Caldo", PorcionesBase: 2,
		Ingredientes:  []recetas.Ingrediente{{Nombre: "Agua", Nota: ptr("ver " + ref(secreto, "mi secreto"))}},
		Pasos:         []recetas.Paso{{Texto: "Usar " + ref(secreto, "mi secreto") + " y " + ref(base, "la base")}},
		Observaciones: []recetas.Observacion{{Texto: "Mejor con " + ref(base, "base casera")}},
	}
	original := e.publicar(t, autora, e.crearContenido(t, autora, c))

	copia := e.copiar(t, yo, original.ID)
	if *copia.Ingredientes[0].Nota != "ver mi secreto" ||
		copia.Pasos[0].Texto != "Usar mi secreto y "+ref(base, "la base") ||
		copia.Observaciones[0].Texto != "Mejor con "+ref(base, "base casera") {
		t.Fatalf("textos: nota %q, paso %q, observación %q", *copia.Ingredientes[0].Nota, copia.Pasos[0].Texto, copia.Observaciones[0].Texto)
	}
	if !slices.Equal(copia.Referencias, []uuid.UUID{base.ID}) || !copia.ReferenciasResueltas[base.ID].Disponible {
		t.Fatalf("referencias = %v %+v", copia.Referencias, copia.ReferenciasResueltas)
	}
	var guardadas []uuid.UUID
	if err := e.pool.QueryRow(ctx, `SELECT coalesce(array_agg(referenciada_id), '{}') FROM receta_referencias WHERE receta_id = $1`,
		copia.ID).Scan(&guardadas); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(guardadas, []uuid.UUID{base.ID}) {
		t.Fatalf("receta_referencias de la copia = %v", guardadas)
	}
	// R7 de la autora: el secreto lo usa solo su caldo (nada oculto que delate la copia).
	err := e.svc.Eliminar(ctx, autora, true, secreto.ID, false)
	var enUso *recetas.RecetaEnUso
	if !errors.As(err, &enUso) || enUso.Visibles != 1 || enUso.Ocultas != 0 {
		t.Fatalf("en uso: %+v %v", enUso, err)
	}
	// La original sigue igual (con su referencia privada).
	if o := e.mirar(t, autora, original.ID); !slices.Contains(o.Referencias, secreto.ID) {
		t.Fatalf("original: %v", o.Referencias)
	}
	// La base del tercero ahora la usa también la copia ("Usada en", visible para mí).
	p, err := e.svc.UsadaEn(ctx, yo, true, base.ID, "", 0)
	if err != nil || len(p.Recetas) != 2 {
		t.Fatalf("usada en: %+v %v", p.Recetas, err)
	}
}

func TestCopiar_Fotos(t *testing.T) {
	e := nuevoEntorno(t)
	autora, yo := e.usuario(t), e.usuario(t)
	a, b := e.fotos.permitir(autora), e.fotos.permitir(autora)
	c := conFotos("Con fotos", a, b)
	c.Fotos[1].Descripcion = ptr("Terminada")
	original := e.publicar(t, autora, e.crearContenido(t, autora, c))

	copia := e.copiar(t, yo, original.ID)
	if len(copia.Fotos) != 2 {
		t.Fatalf("fotos = %+v", copia.Fotos)
	}
	for i, f := range copia.Fotos {
		if f.MediaID == original.Fotos[i].MediaID || e.fotos.duenos[f.MediaID] != yo || e.fotos.receta[f.MediaID] != copia.ID || f.Orden != i {
			t.Fatalf("foto %d = %+v", i, f)
		}
	}
	if copia.Fotos[1].Descripcion == nil || *copia.Fotos[1].Descripcion != "Terminada" {
		t.Fatalf("descripción = %v", copia.Fotos[1].Descripcion)
	}
	// La original conserva las suyas.
	if o := e.mirar(t, autora, original.ID); o.Fotos[0].MediaID != a || e.fotos.receta[a] != original.ID {
		t.Fatalf("original: %+v", o.Fotos)
	}
}

// "Basada en" cuando la original deja de verse: sin ids ni datos (R8, §13.4).
func TestCopiar_BasadaEnNoDisponible(t *testing.T) {
	e := nuevoEntorno(t)
	ctx := t.Context()
	autora, yo := e.usuario(t), e.usuario(t)
	original := e.publicar(t, autora, e.crear(t, autora, "Original"))
	otra := e.publicar(t, autora, e.crear(t, autora, "Otra"))
	copia := e.copiar(t, yo, original.ID)
	copiaDeOtra := e.copiar(t, yo, otra.ID)

	o := e.mirar(t, autora, original.ID)
	if _, err := e.svc.CambiarVisibilidad(ctx, autora, true, original.ID, o.Version, recetas.Privada, true); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.Eliminar(ctx, autora, true, otra.ID, true); err != nil {
		t.Fatal(err)
	}
	for nombre, id := range map[string]uuid.UUID{"privada": copia.ID, "borrada": copiaDeOtra.ID} {
		d := e.mirar(t, yo, id)
		if d.BasadaEn != nil {
			t.Errorf("%s: basadaEn = %+v (no se ve: sin ids)", nombre, d.BasadaEn)
		}
		if r := d.BasadaEnResuelta; r == nil || r.Disponible || r.Nombre != "" || r.AutorNick != "" {
			t.Errorf("%s: basadaEnResuelta = %+v", nombre, r)
		}
	}
	// Una receta que no es copia: sin basadaEn ni basadaEnResuelta.
	if d := e.mirar(t, autora, original.ID); d.BasadaEn != nil || d.BasadaEnResuelta != nil {
		t.Errorf("no es copia: %+v %+v", d.BasadaEn, d.BasadaEnResuelta)
	}
	// La autora vuelve a publicarla: la copia la muestra otra vez.
	o = e.mirar(t, autora, original.ID)
	if _, err := e.svc.CambiarVisibilidad(ctx, autora, true, original.ID, o.Version, recetas.Publica, false); err != nil {
		t.Fatal(err)
	}
	if d := e.mirar(t, yo, copia.ID); d.BasadaEn == nil || d.BasadaEnResuelta == nil || !d.BasadaEnResuelta.Disponible {
		t.Errorf("pública otra vez: %+v %+v", d.BasadaEn, d.BasadaEnResuelta)
	}
}

func (e *entorno) crearContenido(t *testing.T, usuario uuid.UUID, c recetas.Contenido) recetas.Detalle {
	t.Helper()
	d, err := e.svc.Crear(t.Context(), usuario, true, c)
	if err != nil {
		t.Fatalf("crear %q: %v", c.Nombre, err)
	}
	return d
}

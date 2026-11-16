package recetas_test

import (
	"testing"

	"github.com/google/uuid"

	"recetario/internal/recetas"
)

func conFotos(nombre string, mediaIDs ...uuid.UUID) recetas.Contenido {
	c := recetas.Contenido{Nombre: nombre, PorcionesBase: 1}
	for _, id := range mediaIDs {
		c.Fotos = append(c.Fotos, recetas.Foto{MediaID: id})
	}
	return c
}

func TestFotos_AsociaEnOrdenYPortada(t *testing.T) {
	e := nuevoEntorno(t)
	ctx := t.Context()
	yo := e.usuario(t)
	a, b := e.fotos.permitir(yo), e.fotos.permitir(yo)
	d, err := e.svc.Crear(ctx, yo, true, conFotos("Con fotos", b, a))
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Fotos) != 2 || d.Fotos[0].MediaID != b || d.Fotos[0].Orden != 0 || d.Fotos[1].MediaID != a {
		t.Fatalf("fotos = %+v", d.Fotos)
	}
	e.crear(t, yo, "Sin fotos")

	p, err := e.svc.ListarMias(ctx, yo, true, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	portadas := map[string]*uuid.UUID{}
	for _, r := range p.Recetas {
		portadas[r.Nombre] = r.Portada
	}
	if portadas["Con fotos"] == nil || *portadas["Con fotos"] != b || portadas["Sin fotos"] != nil {
		t.Fatalf("portadas = %v", portadas)
	}

	// Reordenar al editar cambia la portada.
	c := d.Contenido
	c.Fotos = []recetas.Foto{d.Fotos[1], d.Fotos[0]}
	d2, err := e.svc.Actualizar(ctx, yo, true, d.ID, d.Version, c)
	if err != nil || d2.Fotos[0].MediaID != a || d2.Fotos[0].ID != d.Fotos[1].ID {
		t.Fatalf("reordenar: %+v, %v", d2.Fotos, err)
	}
}

func TestFotos_Invalidas(t *testing.T) {
	e := nuevoEntorno(t)
	ctx := t.Context()
	yo, otro := e.usuario(t), e.usuario(t)
	mia, ajena := e.fotos.permitir(yo), e.fotos.permitir(otro)

	_, err := e.svc.Crear(ctx, yo, true, conFotos("X", mia, ajena))
	if got := codigosValidacion(t, err); len(got) != 1 || got["fotos[1].mediaId"] != "foto_invalida" {
		t.Fatalf("ajena: %v", got)
	}
	// La transacción se deshizo: no quedó la receta y la foto propia sigue libre.
	p, _ := e.svc.ListarMias(ctx, yo, true, "", 0)
	if len(p.Recetas) != 0 {
		t.Fatalf("quedó una receta a medias: %+v", p.Recetas)
	}
	r1, err := e.svc.Crear(ctx, yo, true, conFotos("R1", mia))
	if err != nil {
		t.Fatalf("la propia quedó libre: %v", err)
	}
	// Una foto es de una sola receta.
	_, err = e.svc.Crear(ctx, yo, true, conFotos("R2", mia))
	if codigosValidacion(t, err)["fotos[0].mediaId"] != "foto_invalida" {
		t.Fatalf("de otra receta: %v", err)
	}
	// Una edición con una foto inválida no cambia nada (ni la versión).
	c := r1.Contenido
	c.Fotos = append(c.Fotos, recetas.Foto{MediaID: ajena})
	if _, err := e.svc.Actualizar(ctx, yo, true, r1.ID, r1.Version, c); err == nil {
		t.Fatal("editar con foto ajena tendría que fallar")
	}
	leida, err := e.svc.Obtener(ctx, yo, true, r1.ID, nil)
	if err != nil || leida.Version != r1.Version || len(leida.Fotos) != 1 {
		t.Fatalf("después del 422: versión %d, fotos %d, %v", leida.Version, len(leida.Fotos), err)
	}
}

func TestPuedeVerReceta(t *testing.T) {
	e := nuevoEntorno(t)
	ctx := t.Context()
	yo, otro := e.usuario(t), e.usuario(t)
	d := e.crear(t, yo, "Privada")
	for _, c := range []struct {
		viewer    uuid.UUID
		conSesion bool
		ve        bool
	}{{yo, true, true}, {otro, true, false}, {uuid.Nil, false, false}} {
		if got, err := e.svc.PuedeVerReceta(ctx, c.viewer, c.conSesion, d.ID); err != nil || got != c.ve {
			t.Fatalf("privada, viewer %v: %v %v", c.viewer, got, err)
		}
	}
	pub := e.publicar(t, yo, d)
	if got, _ := e.svc.PuedeVerReceta(ctx, uuid.Nil, false, pub.ID); !got {
		t.Fatal("pública sin sesión")
	}
	if err := e.svc.Eliminar(ctx, yo, true, pub.ID, true); err != nil {
		t.Fatal(err)
	}
	if got, err := e.svc.PuedeVerReceta(ctx, yo, true, pub.ID); err != nil || got {
		t.Fatalf("borrada: %v %v", got, err)
	}
	if got, err := e.svc.PuedeVerReceta(ctx, yo, true, uuid.New()); err != nil || got {
		t.Fatalf("inexistente: %v %v", got, err)
	}
}

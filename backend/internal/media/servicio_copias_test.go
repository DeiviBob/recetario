package media_test

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"recetario/internal/media"
	"recetario/internal/media/postgres"
	"recetario/internal/plataforma/limite"
)

// Copias de recetas (Fase 8, ARQUITECTURA §8): la media de la copia es una fila nueva
// con las mismas claves de archivo; la limpieza no borra un archivo que otra fila usa.
// La base es compartida: la limpieza también borra huérfanas de otros tests, así que
// se verifica por fila y archivo, no por la cantidad exacta.

func TestDuplicar_FilasNuevasConLasMismasClaves(t *testing.T) {
	e := nuevoEntorno(t, limite.SinLimite{})
	ctx := t.Context()
	autora, copia := e.usuario(t), e.usuario(t)
	original := e.receta(t, autora, true)
	a, b, suelta := e.subir(t, autora), e.subir(t, autora), e.subir(t, autora)
	if inv, err := e.svc.Asociar(ctx, autora, original, []uuid.UUID{a.ID, b.ID}); err != nil || len(inv) != 0 {
		t.Fatal(inv, err)
	}

	// "suelta" no está en la receta de origen: no se duplica (ni una id inexistente).
	nuevas, err := e.svc.Duplicar(ctx, copia, original, []uuid.UUID{a.ID, b.ID, suelta.ID, uuid.Must(uuid.NewV7())})
	if err != nil {
		t.Fatal(err)
	}
	if len(nuevas) != 2 || nuevas[a.ID] == uuid.Nil || nuevas[b.ID] == uuid.Nil || nuevas[a.ID] == a.ID {
		t.Fatalf("nuevas = %v", nuevas)
	}
	m, err := postgres.NuevoRepositorio(e.pool).PorID(ctx, nuevas[a.ID])
	if err != nil {
		t.Fatal(err)
	}
	if m.UsuarioID != copia || m.RecetaID != nil || m.ClavePantalla != a.ClavePantalla ||
		m.ClaveMiniatura != a.ClaveMiniatura || m.Ancho != a.Ancho || m.Alto != a.Alto {
		t.Fatalf("duplicada = %+v, original = %+v", m, a)
	}
	// Es de quien copia y está libre: la asocia su receta (no la autora).
	destino := e.receta(t, copia, false)
	if inv, err := e.svc.Asociar(ctx, autora, destino, []uuid.UUID{nuevas[a.ID]}); err != nil || len(inv) != 1 {
		t.Fatalf("la autora no puede usar la duplicada: %v %v", inv, err)
	}
	if inv, err := e.svc.Asociar(ctx, copia, destino, []uuid.UUID{nuevas[a.ID], nuevas[b.ID]}); err != nil || len(inv) != 0 {
		t.Fatalf("asociar en la copia: %v %v", inv, err)
	}
	// R9: cada fila con la visibilidad de su receta (la copia es privada).
	if !e.ve(t, autora, true, a.ID) || e.ve(t, autora, true, nuevas[a.ID]) || !e.ve(t, copia, true, nuevas[a.ID]) {
		t.Fatal("visibilidad de la original y de la copia")
	}
}

func TestLimpiarHuerfanas_NoBorraArchivosCompartidos(t *testing.T) {
	e := nuevoEntorno(t, limite.SinLimite{})
	ctx := t.Context()
	autora, copia := e.usuario(t), e.usuario(t)
	original, destino := e.receta(t, autora, true), e.receta(t, copia, false)
	a := e.subir(t, autora)
	if _, err := e.svc.Asociar(ctx, autora, original, []uuid.UUID{a.ID}); err != nil {
		t.Fatal(err)
	}
	nuevas, err := e.svc.Duplicar(ctx, copia, original, []uuid.UUID{a.ID})
	if err != nil {
		t.Fatal(err)
	}
	dup := nuevas[a.ID]
	if _, err := e.svc.Asociar(ctx, copia, destino, []uuid.UUID{dup}); err != nil {
		t.Fatal(err)
	}
	fila := func(id uuid.UUID) bool {
		var n int
		if err := e.pool.QueryRow(ctx, "SELECT count(*) FROM media WHERE id = $1", id).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n == 1
	}
	archivos := func() bool {
		_, _, errP := e.almacen.Abrir(ctx, a.ClavePantalla)
		_, _, errM := e.almacen.Abrir(ctx, a.ClaveMiniatura)
		if (errP == nil) != (errM == nil) {
			t.Fatalf("pantalla %v, miniatura %v", errP, errM)
		}
		return errP == nil
	}

	// La autora borra la cuenta: su media queda libre y a las 24 h se borra la fila,
	// pero los archivos quedan porque la copia los usa (y se siguen sirviendo).
	if err := e.svc.LiberarDe(ctx, autora); err != nil {
		t.Fatal(err)
	}
	e.reloj.avanzar(media.HuerfanaDespues + time.Hour)
	if n, err := e.svc.LimpiarHuerfanas(ctx); err != nil || n < 1 {
		t.Fatalf("limpieza 1: %d %v", n, err)
	}
	if fila(a.ID) || !fila(dup) || !archivos() {
		t.Fatalf("después de limpiar la original: fila original %v, copia %v, archivos %v", fila(a.ID), fila(dup), archivos())
	}
	if !e.ve(t, copia, true, dup) {
		t.Fatal("la copia ya no sirve su foto")
	}

	// Quien copió también la suelta: la última fila se lleva los archivos.
	if err := e.svc.LiberarDe(ctx, copia); err != nil {
		t.Fatal(err)
	}
	e.reloj.avanzar(media.HuerfanaDespues + time.Hour)
	if n, err := e.svc.LimpiarHuerfanas(ctx); err != nil || n < 1 {
		t.Fatalf("limpieza 2: %d %v", n, err)
	}
	if fila(dup) || archivos() {
		t.Fatalf("después de limpiar la copia: fila %v, archivos %v", fila(dup), archivos())
	}
}

// Las dos huérfanas en la misma pasada: la primera deja los archivos (la otra todavía
// existe) y la segunda los borra.
func TestLimpiarHuerfanas_DosCopiasEnLaMismaPasada(t *testing.T) {
	e := nuevoEntorno(t, limite.SinLimite{})
	ctx := t.Context()
	autora, copia := e.usuario(t), e.usuario(t)
	original := e.receta(t, autora, true)
	a := e.subir(t, autora)
	if _, err := e.svc.Asociar(ctx, autora, original, []uuid.UUID{a.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Duplicar(ctx, copia, original, []uuid.UUID{a.ID}); err != nil { // queda libre
		t.Fatal(err)
	}
	if err := e.svc.LiberarDe(ctx, autora); err != nil {
		t.Fatal(err)
	}
	e.reloj.avanzar(media.HuerfanaDespues + time.Hour)
	if n, err := e.svc.LimpiarHuerfanas(ctx); err != nil || n < 2 {
		t.Fatalf("limpieza: %d %v", n, err)
	}
	if _, _, err := e.almacen.Abrir(ctx, a.ClavePantalla); err == nil {
		t.Fatal("los archivos sin ninguna fila tendrían que haberse borrado")
	}
}

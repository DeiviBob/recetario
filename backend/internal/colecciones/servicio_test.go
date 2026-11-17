package colecciones_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"recetario/internal/colecciones"
	coleccionespg "recetario/internal/colecciones/postgres"
	"recetario/internal/plataforma/db/testdb"
	"recetario/internal/plataforma/ids"
	"recetario/internal/recetas"
)

// usuariosFalsos reemplaza al módulo usuarios (tiene sus propios tests de nicks y perfil).
// Implementa recetas.Autores y colecciones.Usuarios.
type usuariosFalsos struct{ nicks sync.Map }

func (u *usuariosFalsos) NickDe(_ context.Context, id uuid.UUID) (string, error) {
	if n, ok := u.nicks.Load(id); ok {
		return n.(string), nil
	}
	return "", errors.New("usuario desconocido")
}

func (u *usuariosFalsos) NicksDe(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	out := map[uuid.UUID]string{}
	for _, id := range ids {
		n, err := u.NickDe(ctx, id)
		if err != nil {
			return nil, err
		}
		out[id] = n
	}
	return out, nil
}

func (u *usuariosFalsos) IDPublicoDeNick(_ context.Context, nick string) (uuid.UUID, bool, error) {
	nick = strings.ToLower(strings.TrimPrefix(nick, "@"))
	var id uuid.UUID
	u.nicks.Range(func(k, v any) bool {
		if v.(string) == nick {
			id = k.(uuid.UUID)
			return false
		}
		return true
	})
	return id, id != uuid.Nil, nil
}

// recetasFalsas reemplaza al módulo recetas (colecciones lo usa solo por su puerto).
// Aplica la misma regla de visibilidad: propia o pública, y no borrada; los tests de
// recetas cubren la implementación real (TestResumenesVisibles) y cmd/server la pila entera.
type recetasFalsas struct {
	mu sync.Mutex
	m  map[uuid.UUID]*recetaFalsa
	u  *usuariosFalsos
}

type recetaFalsa struct {
	dueno            uuid.UUID
	nombre           string
	publica, borrada bool
}

func (r *recetasFalsas) ResumenesVisibles(ctx context.Context, viewer uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]recetas.ResumenVisible, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := map[uuid.UUID]recetas.ResumenVisible{}
	for _, id := range ids {
		f, ok := r.m[id]
		if !ok || f.borrada || (!f.publica && (viewer == uuid.Nil || f.dueno != viewer)) {
			continue
		}
		nick, err := r.u.NickDe(ctx, f.dueno)
		if err != nil {
			return nil, err
		}
		out[id] = recetas.ResumenVisible{ID: id, Nombre: f.nombre, AutorNick: nick, PorcionesBase: 2, Tags: []string{}}
	}
	return out, nil
}

func (r *recetasFalsas) cambiar(id uuid.UUID, fn func(*recetaFalsa)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	fn(r.m[id])
}

type entorno struct {
	pool     *pgxpool.Pool
	svc      *colecciones.Servicio
	recetas  *recetasFalsas
	usuarios *usuariosFalsos
}

func nuevoEntorno(t *testing.T) *entorno {
	t.Helper()
	pool := testdb.Pool(t)
	u := &usuariosFalsos{}
	rec := &recetasFalsas{m: map[uuid.UUID]*recetaFalsa{}, u: u}
	svc := colecciones.NuevoServicio(coleccionespg.NuevoRepositorio(pool), rec, u, time.Now)
	return &entorno{pool: pool, svc: svc, recetas: rec, usuarios: u}
}

// receta es lo que los tests necesitan de una receta.
type receta struct{ ID uuid.UUID }

func (e *entorno) usuario(t *testing.T) uuid.UUID {
	t.Helper()
	id, err := ids.Nuevo()
	if err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	nick := "col_" + hex.EncodeToString(b)
	if _, err := e.pool.Exec(t.Context(), "INSERT INTO usuarios (id, nick) VALUES ($1, $2)", id, nick); err != nil {
		t.Fatal(err)
	}
	e.usuarios.nicks.Store(id, nick)
	return id
}

func (e *entorno) nick(id uuid.UUID) string {
	n, _ := e.usuarios.nicks.Load(id)
	return n.(string)
}

// receta crea una receta privada del usuario (como toda receta nueva).
func (e *entorno) receta(t *testing.T, usuario uuid.UUID, nombre string) receta {
	t.Helper()
	id := uuid.New()
	e.recetas.mu.Lock()
	e.recetas.m[id] = &recetaFalsa{dueno: usuario, nombre: nombre}
	e.recetas.mu.Unlock()
	return receta{ID: id}
}

func (e *entorno) publica(t *testing.T, usuario uuid.UUID, nombre string) receta {
	t.Helper()
	r := e.receta(t, usuario, nombre)
	e.visibilidadReceta(r, true)
	return r
}

func (e *entorno) visibilidadReceta(r receta, publica bool) {
	e.recetas.cambiar(r.ID, func(f *recetaFalsa) { f.publica = publica })
}

func (e *entorno) borrarReceta(r receta) {
	e.recetas.cambiar(r.ID, func(f *recetaFalsa) { f.borrada = true })
}

func (e *entorno) coleccion(t *testing.T, usuario uuid.UUID, nombre string) colecciones.Vista {
	t.Helper()
	c, err := e.svc.Crear(t.Context(), usuario, true, nombre, nil)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func (e *entorno) hacerPublica(t *testing.T, usuario uuid.UUID, c colecciones.Vista) colecciones.Vista {
	t.Helper()
	c, err := e.svc.Actualizar(t.Context(), usuario, true, c.ID, c.Version, c.Nombre, c.Descripcion, colecciones.Publica)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func (e *entorno) agregar(t *testing.T, usuario, coleccion, receta uuid.UUID) {
	t.Helper()
	if _, err := e.svc.Agregar(t.Context(), usuario, true, coleccion, receta); err != nil {
		t.Fatal(err)
	}
}

// items lee todos los ítems como los ve viewer (uuid.Nil = sin sesión).
func (e *entorno) items(t *testing.T, viewer, coleccion uuid.UUID) []colecciones.ItemVisto {
	t.Helper()
	var out []colecciones.ItemVisto
	cursor := ""
	for {
		p, err := e.svc.Items(t.Context(), viewer, viewer != uuid.Nil, coleccion, cursor, colecciones.ItemsLimiteMax)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, p.Items...)
		if p.SiguienteCursor == "" {
			return out
		}
		cursor = p.SiguienteCursor
	}
}

func esCodigo(t *testing.T, err, quiere error) {
	t.Helper()
	if !errors.Is(err, quiere) {
		t.Fatalf("err = %v, se esperaba %v", err, quiere)
	}
}

func esValidacion(t *testing.T, err error, campo, codigo string) {
	t.Helper()
	var v *colecciones.ErrorValidacion
	if !errors.As(err, &v) || len(v.Campos) != 1 || v.Campos[0].Campo != campo || colecciones.Codigo(v.Campos[0].Err) != codigo {
		t.Fatalf("err = %v, se esperaba %s en %s", err, codigo, campo)
	}
}

// --- Visibilidad de la colección -------------------------------------------------

func TestColeccionPrivadaAjenaNoSeEncuentra(t *testing.T) {
	e := nuevoEntorno(t)
	ctx := t.Context()
	dueno, otro := e.usuario(t), e.usuario(t)
	c := e.coleccion(t, dueno, "Secreta")
	r := e.publica(t, otro, "Chipa")

	if c.Visibilidad != colecciones.Privada {
		t.Fatalf("una colección nueva tiene que ser privada, es %q", c.Visibilidad)
	}
	_, err := e.svc.Obtener(ctx, otro, true, c.ID)
	esCodigo(t, err, colecciones.ErrNoEncontrada)
	_, err = e.svc.Obtener(ctx, uuid.Nil, false, c.ID)
	esCodigo(t, err, colecciones.ErrNoEncontrada)
	_, err = e.svc.Items(ctx, otro, true, c.ID, "", 0)
	esCodigo(t, err, colecciones.ErrNoEncontrada)
	_, err = e.svc.Actualizar(ctx, otro, true, c.ID, c.Version, "Mía", nil, colecciones.Publica)
	esCodigo(t, err, colecciones.ErrNoEncontrada)
	esCodigo(t, e.svc.Eliminar(ctx, otro, true, c.ID), colecciones.ErrNoEncontrada)
	_, err = e.svc.Agregar(ctx, otro, true, c.ID, r.ID)
	esCodigo(t, err, colecciones.ErrNoEncontrada)
	esCodigo(t, e.svc.Quitar(ctx, otro, true, c.ID, r.ID), colecciones.ErrNoEncontrada)
	esCodigo(t, e.svc.Mover(ctx, otro, true, c.ID, r.ID, 0), colecciones.ErrNoEncontrada)

	// Una inexistente responde exactamente igual.
	_, err = e.svc.Obtener(ctx, otro, true, uuid.New())
	esCodigo(t, err, colecciones.ErrNoEncontrada)

	// El dueño la ve.
	if _, err := e.svc.Obtener(ctx, dueno, true, c.ID); err != nil {
		t.Fatal(err)
	}
}

func TestColeccionPublicaAjenaSeLeePeroNoSeEscribe(t *testing.T) {
	e := nuevoEntorno(t)
	ctx := t.Context()
	dueno, otro := e.usuario(t), e.usuario(t)
	c := e.hacerPublica(t, dueno, e.coleccion(t, dueno, "Para compartir"))
	r := e.publica(t, otro, "Sopa paraguaya")

	got, err := e.svc.Obtener(ctx, uuid.Nil, false, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.AutorNick != e.nick(dueno) {
		t.Errorf("autor = %q", got.AutorNick)
	}
	_, err = e.svc.Actualizar(ctx, otro, true, c.ID, c.Version, "Mía", nil, colecciones.Privada)
	esCodigo(t, err, colecciones.ErrSinPermiso)
	esCodigo(t, e.svc.Eliminar(ctx, otro, true, c.ID), colecciones.ErrSinPermiso)
	_, err = e.svc.Agregar(ctx, otro, true, c.ID, r.ID)
	esCodigo(t, err, colecciones.ErrSinPermiso)
	esCodigo(t, e.svc.Quitar(ctx, otro, true, c.ID, r.ID), colecciones.ErrSinPermiso)
	esCodigo(t, e.svc.Mover(ctx, otro, true, c.ID, r.ID, 0), colecciones.ErrSinPermiso)

	// Sin sesión, escribir pide ingresar.
	_, err = e.svc.Agregar(ctx, uuid.Nil, false, c.ID, r.ID)
	esCodigo(t, err, colecciones.ErrNoAutenticado)
}

func TestColeccionBorradaNoSeEncuentra(t *testing.T) {
	e := nuevoEntorno(t)
	ctx := t.Context()
	dueno := e.usuario(t)
	c := e.hacerPublica(t, dueno, e.coleccion(t, dueno, "Vieja"))
	if err := e.svc.Eliminar(ctx, dueno, true, c.ID); err != nil {
		t.Fatal(err)
	}
	_, err := e.svc.Obtener(ctx, dueno, true, c.ID)
	esCodigo(t, err, colecciones.ErrNoEncontrada)
	esCodigo(t, e.svc.Eliminar(ctx, dueno, true, c.ID), colecciones.ErrNoEncontrada)
}

// --- Qué recetas se pueden agregar ---------------------------------------------

func TestSoloSeAgreganRecetasPropiasOPublicas(t *testing.T) {
	e := nuevoEntorno(t)
	ctx := t.Context()
	yo, otro := e.usuario(t), e.usuario(t)
	c := e.coleccion(t, yo, "Mezcla")

	propiaPrivada := e.receta(t, yo, "Mi bechamel")
	publicaAjena := e.publica(t, otro, "Chipa guasu")
	privadaAjena := e.receta(t, otro, "Secreto de la abuela")
	borrada := e.publica(t, otro, "Borrada")
	e.borrarReceta(borrada)

	for _, ok := range []uuid.UUID{propiaPrivada.ID, publicaAjena.ID} {
		agregada, err := e.svc.Agregar(ctx, yo, true, c.ID, ok)
		if err != nil || !agregada {
			t.Fatalf("agregar %s: agregada=%v err=%v", ok, agregada, err)
		}
	}
	for nombre, id := range map[string]uuid.UUID{"privada ajena": privadaAjena.ID, "borrada": borrada.ID, "inexistente": uuid.New()} {
		_, err := e.svc.Agregar(ctx, yo, true, c.ID, id)
		t.Run(nombre, func(t *testing.T) { esValidacion(t, err, "recetaId", "receta_invalida") })
	}

	// Agregar otra vez es idempotente: no duplica ni cambia la cantidad.
	agregada, err := e.svc.Agregar(ctx, yo, true, c.ID, publicaAjena.ID)
	if err != nil || agregada {
		t.Fatalf("segunda vez: agregada=%v err=%v", agregada, err)
	}
	got, err := e.svc.Obtener(ctx, yo, true, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.CantidadRecetas != 2 {
		t.Errorf("cantidad = %d, se esperaba 2", got.CantidadRecetas)
	}
}

// --- "Receta no disponible" ------------------------------------------------------

func TestRecetaQueDejaDeSerVisibleQuedaNoDisponible(t *testing.T) {
	e := nuevoEntorno(t)
	ctx := t.Context()
	yo, autora, visitante := e.usuario(t), e.usuario(t), e.usuario(t)
	c := e.hacerPublica(t, yo, e.coleccion(t, yo, "Favoritas"))

	queda := e.publica(t, autora, "Mbeju")
	privatizada := e.publica(t, autora, "Kiveve")
	borrada := e.publica(t, autora, "Sopa")
	miPrivada := e.receta(t, yo, "Mi salsa")
	for _, id := range []uuid.UUID{queda.ID, privatizada.ID, borrada.ID, miPrivada.ID} {
		e.agregar(t, yo, c.ID, id)
	}
	e.visibilidadReceta(privatizada, false)
	e.borrarReceta(borrada)

	t.Run("dueño: ve las suyas, las demás no disponibles con id para quitarlas", func(t *testing.T) {
		got := e.items(t, yo, c.ID)
		if len(got) != 4 {
			t.Fatalf("%d ítems", len(got))
		}
		if !got[0].Disponible || got[0].Tarjeta.Nombre != "Mbeju" || got[0].Tarjeta.AutorNick != e.nick(autora) {
			t.Errorf("0 = %+v", got[0])
		}
		for i, id := range []uuid.UUID{privatizada.ID, borrada.ID} {
			it := got[i+1]
			if it.Disponible || it.Tarjeta != nil || it.RecetaID == nil || *it.RecetaID != id {
				t.Errorf("%d = %+v, se esperaba no disponible con id", i+1, it)
			}
		}
		if !got[3].Disponible || got[3].Tarjeta.Nombre != "Mi salsa" {
			t.Errorf("mi privada = %+v (el dueño la ve)", got[3])
		}
	})

	for nombre, viewer := range map[string]uuid.UUID{"otra persona": visitante, "sin sesión": uuid.Nil} {
		t.Run(nombre+": solo la pública, el resto sin datos ni id", func(t *testing.T) {
			got := e.items(t, viewer, c.ID)
			if len(got) != 4 {
				t.Fatalf("%d ítems", len(got))
			}
			if !got[0].Disponible || got[0].Tarjeta.Nombre != "Mbeju" {
				t.Errorf("0 = %+v", got[0])
			}
			for i := 1; i < 4; i++ {
				if got[i] != (colecciones.ItemVisto{}) {
					t.Errorf("%d = %+v, se esperaba no disponible sin datos", i, got[i])
				}
			}
		})
	}

	t.Run("el dueño puede quitar una no disponible", func(t *testing.T) {
		if err := e.svc.Quitar(ctx, yo, true, c.ID, privatizada.ID); err != nil {
			t.Fatal(err)
		}
		got := e.items(t, yo, c.ID)
		if len(got) != 3 || got[1].RecetaID == nil || *got[1].RecetaID != borrada.ID {
			t.Errorf("ítems = %+v", got)
		}
	})

	t.Run("vuelve a ser pública: vuelve a estar disponible", func(t *testing.T) {
		e.visibilidadReceta(privatizada, true)
		e.agregar(t, yo, c.ID, privatizada.ID) // vuelve a ser visible para el dueño: se puede agregar
		got := e.items(t, visitante, c.ID)
		if last := got[len(got)-1]; !last.Disponible || last.Tarjeta.Nombre != "Kiveve" {
			t.Errorf("última = %+v", last)
		}
	})
}

// --- Orden ------------------------------------------------------------------------

func ordenDe(t *testing.T, e *entorno, usuario, coleccion uuid.UUID) []uuid.UUID {
	t.Helper()
	var out []uuid.UUID
	for _, it := range e.items(t, usuario, coleccion) {
		out = append(out, *it.RecetaID)
	}
	return out
}

func TestOrdenAgregarQuitarMover(t *testing.T) {
	e := nuevoEntorno(t)
	ctx := t.Context()
	yo := e.usuario(t)
	c := e.coleccion(t, yo, "Orden")
	var r []uuid.UUID
	for _, n := range []string{"a", "b", "c", "d", "e"} {
		d := e.receta(t, yo, n)
		e.agregar(t, yo, c.ID, d.ID)
		r = append(r, d.ID)
	}
	quiere := func(nombre string, ids ...uuid.UUID) {
		t.Helper()
		if got := ordenDe(t, e, yo, c.ID); !slices.Equal(got, ids) {
			t.Errorf("%s: orden = %v, se esperaba %v", nombre, got, ids)
		}
		var ordenes []int
		if err := e.pool.QueryRow(ctx, `SELECT array_agg(orden ORDER BY orden) FROM coleccion_recetas WHERE coleccion_id = $1`, c.ID).Scan(&ordenes); err != nil {
			t.Fatal(err)
		}
		for i, o := range ordenes {
			if o != i {
				t.Fatalf("%s: orden no contiguo: %v", nombre, ordenes)
			}
		}
	}
	quiere("al agregar, al final", r[0], r[1], r[2], r[3], r[4])

	if err := e.svc.Mover(ctx, yo, true, c.ID, r[3], 1); err != nil {
		t.Fatal(err)
	}
	quiere("subir d a 1", r[0], r[3], r[1], r[2], r[4])
	if err := e.svc.Mover(ctx, yo, true, c.ID, r[0], 3); err != nil {
		t.Fatal(err)
	}
	quiere("bajar a a 3", r[3], r[1], r[2], r[0], r[4])
	if err := e.svc.Mover(ctx, yo, true, c.ID, r[3], 99); err != nil {
		t.Fatal(err)
	}
	quiere("más allá del final queda última", r[1], r[2], r[0], r[4], r[3])
	if err := e.svc.Quitar(ctx, yo, true, c.ID, r[2]); err != nil {
		t.Fatal(err)
	}
	quiere("quitar compacta", r[1], r[0], r[4], r[3])
	if err := e.svc.Quitar(ctx, yo, true, c.ID, r[2]); err != nil {
		t.Fatalf("quitar dos veces es idempotente: %v", err)
	}
	esValidacion(t, e.svc.Mover(ctx, yo, true, c.ID, r[2], 0), "recetaId", "receta_invalida")
	esValidacion(t, e.svc.Mover(ctx, yo, true, c.ID, r[1], -1), "posicion", "posicion_invalida")

	got, err := e.svc.Obtener(ctx, yo, true, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.CantidadRecetas != 4 || got.Version != c.Version {
		t.Errorf("cantidad = %d, version = %d (agregar/quitar/mover no suben la versión)", got.CantidadRecetas, got.Version)
	}
}

func TestItemsPaginados(t *testing.T) {
	e := nuevoEntorno(t)
	yo := e.usuario(t)
	c := e.coleccion(t, yo, "Larga")
	var ids []uuid.UUID
	for i := range 7 {
		d := e.receta(t, yo, "r"+string(rune('a'+i)))
		e.agregar(t, yo, c.ID, d.ID)
		ids = append(ids, d.ID)
	}
	var got []uuid.UUID
	cursor, paginas := "", 0
	for {
		p, err := e.svc.Items(t.Context(), yo, true, c.ID, cursor, 3)
		if err != nil {
			t.Fatal(err)
		}
		paginas++
		for _, it := range p.Items {
			got = append(got, *it.RecetaID)
		}
		if p.SiguienteCursor == "" {
			break
		}
		cursor = p.SiguienteCursor
	}
	if paginas != 3 || !slices.Equal(got, ids) {
		t.Errorf("páginas = %d, ids = %v", paginas, got)
	}
	_, err := e.svc.Items(t.Context(), yo, true, c.ID, "no-es-un-cursor", 3)
	esCodigo(t, err, colecciones.ErrCursorInvalido)
	_, err = e.svc.Items(t.Context(), yo, true, c.ID, "", colecciones.ItemsLimiteMax+1)
	esValidacion(t, err, "limite", "limite_invalido")
}

// --- Concurrencia (agregar, quitar y mover bloquean la colección) -----------------

func TestAgregadosEnParaleloMantienenOrdenYCantidad(t *testing.T) {
	e := nuevoEntorno(t)
	ctx := t.Context()
	yo := e.usuario(t)
	c := e.coleccion(t, yo, "Paralelo")
	var r []uuid.UUID
	for i := range 20 {
		r = append(r, e.receta(t, yo, "p"+string(rune('a'+i))).ID)
	}

	var wg sync.WaitGroup
	errs := make(chan error, len(r))
	for _, id := range r {
		wg.Go(func() {
			if _, err := e.svc.Agregar(ctx, yo, true, c.ID, id); err != nil {
				errs <- err
			}
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}

	var ordenes []int
	if err := e.pool.QueryRow(ctx, `SELECT array_agg(orden ORDER BY orden) FROM coleccion_recetas WHERE coleccion_id = $1`, c.ID).Scan(&ordenes); err != nil {
		t.Fatal(err)
	}
	for i := range 20 {
		if i >= len(ordenes) || ordenes[i] != i {
			t.Fatalf("orden = %v, se esperaba 0..19 sin repetidos", ordenes)
		}
	}
	got, err := e.svc.Obtener(ctx, yo, true, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.CantidadRecetas != 20 {
		t.Errorf("cantidad_recetas = %d, se esperaba 20", got.CantidadRecetas)
	}
}

func TestTopeDeRecetasConAgregadosEnParalelo(t *testing.T) {
	e := nuevoEntorno(t)
	ctx := t.Context()
	yo := e.usuario(t)
	c := e.coleccion(t, yo, "Casi llena")
	// 499 ítems cargados directo (las recetas no hace falta que existan: quedarían
	// "no disponibles", y también ocupan lugar).
	if _, err := e.pool.Exec(ctx, `
		INSERT INTO coleccion_recetas (coleccion_id, receta_id, orden, agregada_en)
		SELECT $1, gen_random_uuid(), g, now() FROM generate_series(0, 498) g`, c.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `UPDATE colecciones SET cantidad_recetas = 499 WHERE id = $1`, c.ID); err != nil {
		t.Fatal(err)
	}
	a, b := e.receta(t, yo, "Una"), e.receta(t, yo, "Otra")

	var wg sync.WaitGroup
	resultados := make([]error, 2)
	for i, id := range []uuid.UUID{a.ID, b.ID} {
		wg.Go(func() { _, resultados[i] = e.svc.Agregar(ctx, yo, true, c.ID, id) })
	}
	wg.Wait()

	ok, llenas := 0, 0
	for _, err := range resultados {
		var v *colecciones.ErrorValidacion
		switch {
		case err == nil:
			ok++
		case errors.As(err, &v) && v.Campos[0].Campo == "recetas" && errors.Is(v.Campos[0].Err, colecciones.ErrDemasiadosElementos):
			llenas++
		default:
			t.Fatalf("error inesperado: %v", err)
		}
	}
	if ok != 1 || llenas != 1 {
		t.Fatalf("ok = %d, demasiados_elementos = %d; se esperaba 1 y 1", ok, llenas)
	}
	got, err := e.svc.Obtener(ctx, yo, true, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	var filas int
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM coleccion_recetas WHERE coleccion_id = $1`, c.ID).Scan(&filas); err != nil {
		t.Fatal(err)
	}
	if got.CantidadRecetas != 500 || filas != 500 {
		t.Errorf("cantidad = %d, filas = %d; se esperaba 500", got.CantidadRecetas, filas)
	}
}

// --- Datos, versión y listados -----------------------------------------------------

func TestCrearYEditar(t *testing.T) {
	e := nuevoEntorno(t)
	ctx := t.Context()
	yo := e.usuario(t)

	_, err := e.svc.Crear(ctx, uuid.Nil, false, "x", nil)
	esCodigo(t, err, colecciones.ErrNoAutenticado)
	_, err = e.svc.Crear(ctx, yo, true, "  ", nil)
	esValidacion(t, err, "nombre", "nombre_vacio")

	desc := "  Las del domingo "
	c, err := e.svc.Crear(ctx, yo, true, " Domingo ", &desc)
	if err != nil {
		t.Fatal(err)
	}
	if c.Nombre != "Domingo" || c.Descripcion == nil || *c.Descripcion != "Las del domingo" || c.Version != 1 || c.AutorNick != e.nick(yo) {
		t.Errorf("creada = %+v", c)
	}

	editada, err := e.svc.Actualizar(ctx, yo, true, c.ID, c.Version, "Domingos", nil, colecciones.Publica)
	if err != nil {
		t.Fatal(err)
	}
	if editada.Nombre != "Domingos" || editada.Descripcion != nil || editada.Visibilidad != colecciones.Publica || editada.Version != 2 {
		t.Errorf("editada = %+v", editada)
	}

	_, err = e.svc.Actualizar(ctx, yo, true, c.ID, c.Version, "Otra", nil, colecciones.Privada)
	var conflicto *colecciones.ConflictoVersion
	if !errors.As(err, &conflicto) || conflicto.VersionActual != 2 {
		t.Fatalf("err = %v, se esperaba conflicto con versión 2", err)
	}
	_, err = e.svc.Actualizar(ctx, yo, true, c.ID, 2, "Otra", nil, "secreta")
	esValidacion(t, err, "visibilidad", "visibilidad_invalida")
}

func TestTopeDeColeccionesPorUsuario(t *testing.T) {
	e := nuevoEntorno(t)
	ctx := t.Context()
	yo := e.usuario(t)
	if _, err := e.pool.Exec(ctx, `
		INSERT INTO colecciones (id, usuario_id, nombre, creada_en, actualizada_en)
		SELECT gen_random_uuid(), $1, 'c' || g, now(), now() FROM generate_series(1, 99) g`, yo); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Crear(ctx, yo, true, "La 100", nil); err != nil {
		t.Fatal(err)
	}
	_, err := e.svc.Crear(ctx, yo, true, "La 101", nil)
	esValidacion(t, err, "colecciones", "demasiados_elementos")
}

func TestMisColeccionesConContieneReceta(t *testing.T) {
	e := nuevoEntorno(t)
	ctx := t.Context()
	yo, otro := e.usuario(t), e.usuario(t)
	vieja := e.coleccion(t, yo, "Vieja")
	nueva := e.coleccion(t, yo, "Nueva")
	e.coleccion(t, otro, "Ajena")
	r := e.publica(t, otro, "Chipa")
	e.agregar(t, yo, vieja.ID, r.ID) // agregar la sube: ahora es la más reciente

	p, err := e.svc.ListarMias(ctx, yo, true, r.ID, "", colecciones.ListadoLimiteMax)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Colecciones) != 2 || p.Colecciones[0].ID != vieja.ID || p.Colecciones[1].ID != nueva.ID {
		t.Fatalf("colecciones = %+v", p.Colecciones)
	}
	if c := p.Colecciones[0]; c.ContieneReceta == nil || !*c.ContieneReceta {
		t.Errorf("vieja.contieneReceta = %v", c.ContieneReceta)
	}
	if c := p.Colecciones[1]; c.ContieneReceta == nil || *c.ContieneReceta {
		t.Errorf("nueva.contieneReceta = %v", c.ContieneReceta)
	}

	sin, err := e.svc.ListarMias(ctx, yo, true, uuid.Nil, "", 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(sin.Colecciones) != 1 || sin.Colecciones[0].ContieneReceta != nil || sin.SiguienteCursor == "" {
		t.Fatalf("página 1 = %+v", sin)
	}
	sig, err := e.svc.ListarMias(ctx, yo, true, uuid.Nil, sin.SiguienteCursor, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(sig.Colecciones) != 1 || sig.Colecciones[0].ID != nueva.ID || sig.SiguienteCursor != "" {
		t.Fatalf("página 2 = %+v", sig)
	}
	_, err = e.svc.ListarMias(ctx, uuid.Nil, false, uuid.Nil, "", 0)
	esCodigo(t, err, colecciones.ErrNoAutenticado)
}

func TestPerfilSoloColeccionesPublicas(t *testing.T) {
	e := nuevoEntorno(t)
	ctx := t.Context()
	ana, otro := e.usuario(t), e.usuario(t)
	e.coleccion(t, ana, "Privada")
	pub := e.hacerPublica(t, ana, e.coleccion(t, ana, "Pública"))
	borrada := e.hacerPublica(t, ana, e.coleccion(t, ana, "Borrada"))
	if err := e.svc.Eliminar(ctx, ana, true, borrada.ID); err != nil {
		t.Fatal(err)
	}

	p, err := e.svc.ListarPublicasDe(ctx, "@"+strings.ToUpper(e.nick(ana)), "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Colecciones) != 1 || p.Colecciones[0].ID != pub.ID {
		t.Fatalf("perfil = %+v", p.Colecciones)
	}
	n, err := e.svc.ContarPublicasDe(ctx, ana)
	if err != nil || n != 1 {
		t.Errorf("ContarPublicasDe = %d, %v", n, err)
	}
	_, err = e.svc.ListarPublicasDe(ctx, "no_existe_nadie", "", 0)
	esCodigo(t, err, colecciones.ErrNoEncontrada)
	_ = otro
}

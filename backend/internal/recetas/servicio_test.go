package recetas_test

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

	"recetario/internal/plataforma/db/testdb"
	"recetario/internal/plataforma/ids"
	"recetario/internal/recetas"
	"recetario/internal/recetas/postgres"
)

type reloj struct {
	mu sync.Mutex
	t  time.Time
}

func (r *reloj) ahora() time.Time {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.t = r.t.Add(time.Millisecond) // cada guardado con su propia marca: orden estable
	return r.t
}

// autores falsos: el módulo usuarios tiene sus propios tests de NickDe.
type autores struct{ nicks sync.Map }

func (a *autores) NickDe(_ context.Context, id uuid.UUID) (string, error) {
	if n, ok := a.nicks.Load(id); ok {
		return n.(string), nil
	}
	return "", errors.New("autor desconocido")
}

func (a *autores) NicksDe(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	out := map[uuid.UUID]string{}
	for _, id := range ids {
		n, err := a.NickDe(ctx, id)
		if err != nil {
			return nil, err
		}
		out[id] = n
	}
	return out, nil
}

// IDPublicoDeNick busca el nick entre los registrados (con o sin '@').
func (a *autores) IDPublicoDeNick(_ context.Context, nick string) (uuid.UUID, bool, error) {
	nick = strings.ToLower(strings.TrimPrefix(nick, "@"))
	var id uuid.UUID
	a.nicks.Range(func(k, v any) bool {
		if v.(string) == nick {
			id = k.(uuid.UUID)
			return false
		}
		return true
	})
	return id, id != uuid.Nil, nil
}

// fotosFalsas reemplaza al módulo media (que tiene sus propios tests): acepta las
// fotos registradas para cada usuario y que no estén en otra receta.
type fotosFalsas struct {
	mu     sync.Mutex
	duenos map[uuid.UUID]uuid.UUID // mediaId → usuario
	receta map[uuid.UUID]uuid.UUID // mediaId → receta
}

func (f *fotosFalsas) permitir(usuario uuid.UUID) uuid.UUID {
	f.mu.Lock()
	defer f.mu.Unlock()
	id := uuid.New()
	f.duenos[id] = usuario
	return id
}

func (f *fotosFalsas) Asociar(_ context.Context, usuario, recetaID uuid.UUID, ids []uuid.UUID) ([]uuid.UUID, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var invalidos []uuid.UUID
	for _, id := range ids {
		r, usada := f.receta[id]
		if f.duenos[id] != usuario || (usada && r != recetaID) {
			invalidos = append(invalidos, id)
		}
	}
	if len(invalidos) > 0 {
		return invalidos, nil
	}
	for id, r := range f.receta {
		if r == recetaID {
			delete(f.receta, id)
		}
	}
	for _, id := range ids {
		f.receta[id] = recetaID
	}
	return nil, nil
}

type entorno struct {
	pool    *pgxpool.Pool
	svc     *recetas.Servicio
	autores *autores
	fotos   *fotosFalsas
}

func nuevoEntorno(t *testing.T) *entorno {
	t.Helper()
	pool := testdb.Pool(t)
	a := &autores{}
	r := &reloj{t: time.Now().UTC().Truncate(time.Second)}
	f := &fotosFalsas{duenos: map[uuid.UUID]uuid.UUID{}, receta: map[uuid.UUID]uuid.UUID{}}
	return &entorno{pool: pool, svc: recetas.NuevoServicio(postgres.NuevoRepositorio(pool), a, f, nil, r.ahora), autores: a, fotos: f}
}

// usuario crea una fila en usuarios (los tests de recetas no pasan por el registro).
func (e *entorno) usuario(t *testing.T) uuid.UUID {
	t.Helper()
	id, err := ids.Nuevo()
	if err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	nick := "rec_" + hex.EncodeToString(b)
	if _, err := e.pool.Exec(t.Context(), "INSERT INTO usuarios (id, nick) VALUES ($1, $2)", id, nick); err != nil {
		t.Fatal(err)
	}
	e.autores.nicks.Store(id, nick)
	return id
}

func ptr[T any](v T) *T { return &v }

// ejemploSpec es la receta de docs/spec-receta.md §6 (sin fotos: Fase 4).
func ejemploSpec() recetas.Contenido {
	return recetas.Contenido{
		Nombre:        "Salsa crema",
		PorcionesBase: 4,
		Ingredientes: []recetas.Ingrediente{
			{Nombre: "Bechamel", Cantidad: ptr(500.0), Unidad: ptr("ml"), Nota: ptr("Ver [[a1b2c3|bechamel]]")},
			{Nombre: "Crema de leche", Cantidad: ptr(200.0), Unidad: ptr("ml")},
			{Nombre: "Sal y pimienta", Nota: ptr("a gusto")},
		},
		Pasos: []recetas.Paso{
			{Texto: "Calentar la [[a1b2c3|bechamel]] a fuego bajo."},
			{Texto: "Agregar la crema y mezclar 2 minutos."},
		},
		Observaciones: []recetas.Observacion{{Texto: "Va muy bien con pastas rellenas."}},
		Tags:          []string{"salsa", "crema", "pastas"},
	}
}

func codigosValidacion(t *testing.T, err error) map[string]string {
	t.Helper()
	var v *recetas.ErrorValidacion
	if !errors.As(err, &v) {
		t.Fatalf("error = %v, se esperaba ErrorValidacion", err)
	}
	m := map[string]string{}
	for _, c := range v.Campos {
		m[c.Campo] = recetas.Codigo(c.Err)
	}
	return m
}

func TestEjemploDelSpec_CreaLeeYEscala(t *testing.T) {
	e := nuevoEntorno(t)
	yo := e.usuario(t)
	ctx := t.Context()

	creada, err := e.svc.Crear(ctx, yo, true, ejemploSpec())
	if err != nil {
		t.Fatal(err)
	}
	if creada.Visibilidad != recetas.Privada || creada.Version != 1 || creada.UsuarioID != yo {
		t.Fatalf("nueva: visibilidad %q version %d usuario %v", creada.Visibilidad, creada.Version, creada.UsuarioID)
	}
	if creada.AutorNick == "" || creada.PorcionesElegidas != 4 {
		t.Fatalf("autor %q porcionesElegidas %d", creada.AutorNick, creada.PorcionesElegidas)
	}

	leida, err := e.svc.Obtener(ctx, yo, true, creada.ID, ptr(2))
	if err != nil {
		t.Fatal(err)
	}
	if leida.Nombre != "Salsa crema" || !slices.Equal(leida.Tags, []string{"salsa", "crema", "pastas"}) {
		t.Fatalf("leída: %q %q", leida.Nombre, leida.Tags)
	}
	if leida.PorcionesElegidas != 2 {
		t.Fatalf("porcionesElegidas = %d", leida.PorcionesElegidas)
	}
	mostradas := make([]*string, len(leida.Escalados))
	for i, ing := range leida.Escalados {
		if ing.Orden != i {
			t.Errorf("ingrediente %d con orden %d", i, ing.Orden)
		}
		mostradas[i] = ing.CantidadMostrada
	}
	if *mostradas[0] != "250 ml" || *mostradas[1] != "100 ml" || mostradas[2] != nil {
		t.Fatalf("escalado a 2: %v %v %v", *mostradas[0], *mostradas[1], mostradas[2])
	}
	// La cantidad guardada no cambia; la escalada va aparte.
	if *leida.Escalados[0].Cantidad != 500 || *leida.Escalados[0].CantidadEscalada != 250 {
		t.Fatalf("cantidad %v escalada %v", *leida.Escalados[0].Cantidad, *leida.Escalados[0].CantidadEscalada)
	}
	if leida.Pasos[0].Texto != "Calentar la [[a1b2c3|bechamel]] a fuego bajo." {
		t.Fatalf("las referencias se guardan como texto común: %q", leida.Pasos[0].Texto)
	}

	if _, err := e.svc.Obtener(ctx, yo, true, creada.ID, ptr(0)); codigosValidacion(t, err)["porciones"] != "porciones_invalidas" {
		t.Fatalf("0 porciones: %v", err)
	}
}

func TestCrear_SinSesion(t *testing.T) {
	e := nuevoEntorno(t)
	if _, err := e.svc.Crear(t.Context(), uuid.Nil, false, ejemploSpec()); !errors.Is(err, recetas.ErrNoAutenticado) {
		t.Fatalf("error = %v", err)
	}
}

func TestTags_NormalizadosYLimite(t *testing.T) {
	e := nuevoEntorno(t)
	yo := e.usuario(t)
	c := ejemploSpec()
	c.Tags = []string{"Cocina Paraguaya", "#Salsa", "salsa"}
	r, err := e.svc.Crear(t.Context(), yo, true, c)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(r.Tags, []string{"cocina-paraguaya", "salsa"}) {
		t.Fatalf("tags = %q", r.Tags)
	}

	c.Tags = make([]string, 21)
	for i := range c.Tags {
		c.Tags[i] = "t" + string(rune('a'+i))
	}
	_, err = e.svc.Crear(t.Context(), yo, true, c)
	if got := codigosValidacion(t, err)["tags"]; got != "demasiados_tags" {
		t.Fatalf("21 tags: %q", got)
	}
}

func TestActualizar_ConflictoDeVersion(t *testing.T) {
	e := nuevoEntorno(t)
	yo := e.usuario(t)
	ctx := t.Context()
	r, err := e.svc.Crear(ctx, yo, true, ejemploSpec())
	if err != nil {
		t.Fatal(err)
	}

	primera := ejemploSpec()
	primera.Nombre = "Salsa crema (dispositivo 1)"
	// Conserva los ids de los ingredientes que ya existían.
	primera.Ingredientes[0].ID = r.Ingredientes[0].ID
	act, err := e.svc.Actualizar(ctx, yo, true, r.ID, 1, primera)
	if err != nil {
		t.Fatal(err)
	}
	if act.Version != 2 || act.Nombre != "Salsa crema (dispositivo 1)" || act.Ingredientes[0].ID != r.Ingredientes[0].ID {
		t.Fatalf("actualizada: version %d nombre %q", act.Version, act.Nombre)
	}

	segunda := ejemploSpec()
	segunda.Nombre = "Salsa crema (dispositivo 2)"
	_, err = e.svc.Actualizar(ctx, yo, true, r.ID, 1, segunda)
	var conflicto *recetas.ConflictoVersion
	if !errors.As(err, &conflicto) || conflicto.VersionActual != 2 {
		t.Fatalf("segunda edición con version 1: %v", err)
	}
	if !errors.Is(err, recetas.ErrConflictoVersion) {
		t.Fatal("ConflictoVersion debe ser ErrConflictoVersion")
	}
	leida, _ := e.svc.Obtener(ctx, yo, true, r.ID, nil)
	if leida.Nombre != "Salsa crema (dispositivo 1)" {
		t.Fatalf("la segunda no pisó: %q", leida.Nombre)
	}
}

func TestActualizar_ConcurrenteSoloUnaGana(t *testing.T) {
	e := nuevoEntorno(t)
	yo := e.usuario(t)
	ctx := t.Context()
	r, err := e.svc.Crear(ctx, yo, true, ejemploSpec())
	if err != nil {
		t.Fatal(err)
	}
	const n = 8
	var wg sync.WaitGroup
	errs := make([]error, n)
	for i := range n {
		wg.Go(func() {
			_, errs[i] = e.svc.Actualizar(ctx, yo, true, r.ID, 1, ejemploSpec())
		})
	}
	wg.Wait()
	ok := 0
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case !errors.Is(err, recetas.ErrConflictoVersion):
			t.Fatalf("error inesperado: %v", err)
		}
	}
	if ok != 1 {
		t.Fatalf("ganaron %d ediciones con la misma versión, se esperaba 1", ok)
	}
}

func TestOtroUsuario_PrivadaAjena(t *testing.T) {
	e := nuevoEntorno(t)
	duenio, otro := e.usuario(t), e.usuario(t)
	ctx := t.Context()
	r, err := e.svc.Crear(ctx, duenio, true, ejemploSpec())
	if err != nil {
		t.Fatal(err)
	}

	if _, err := e.svc.Obtener(ctx, otro, true, r.ID, nil); !errors.Is(err, recetas.ErrNoEncontrada) {
		t.Errorf("leer privada ajena: %v", err)
	}
	if _, err := e.svc.Obtener(ctx, uuid.Nil, false, r.ID, nil); !errors.Is(err, recetas.ErrNoEncontrada) {
		t.Errorf("leer privada sin sesión: %v", err)
	}
	if _, err := e.svc.Actualizar(ctx, otro, true, r.ID, 1, ejemploSpec()); !errors.Is(err, recetas.ErrNoEncontrada) {
		t.Errorf("editar privada ajena: %v", err)
	}
	if _, err := e.svc.CambiarVisibilidad(ctx, otro, true, r.ID, 1, recetas.Publica, false); !errors.Is(err, recetas.ErrNoEncontrada) {
		t.Errorf("visibilidad de privada ajena: %v", err)
	}
	if err := e.svc.Eliminar(ctx, otro, true, r.ID, false); !errors.Is(err, recetas.ErrNoEncontrada) {
		t.Errorf("borrar privada ajena: %v", err)
	}
	// Sigue intacta.
	if leida, err := e.svc.Obtener(ctx, duenio, true, r.ID, nil); err != nil || leida.Version != 1 {
		t.Fatalf("la del dueño: %v version %d", err, leida.Version)
	}
}

func TestOtroUsuario_PublicaAjena(t *testing.T) {
	e := nuevoEntorno(t)
	duenio, otro := e.usuario(t), e.usuario(t)
	ctx := t.Context()
	r, err := e.svc.Crear(ctx, duenio, true, ejemploSpec())
	if err != nil {
		t.Fatal(err)
	}
	pub, err := e.svc.CambiarVisibilidad(ctx, duenio, true, r.ID, 1, recetas.Publica, false)
	if err != nil {
		t.Fatal(err)
	}
	if pub.Visibilidad != recetas.Publica || pub.Version != 2 {
		t.Fatalf("pública: %q version %d", pub.Visibilidad, pub.Version)
	}

	if _, err := e.svc.Obtener(ctx, otro, true, r.ID, nil); err != nil {
		t.Errorf("leer pública ajena: %v", err)
	}
	if _, err := e.svc.Obtener(ctx, uuid.Nil, false, r.ID, ptr(8)); err != nil {
		t.Errorf("leer pública sin sesión: %v", err)
	}
	if _, err := e.svc.Actualizar(ctx, otro, true, r.ID, 2, ejemploSpec()); !errors.Is(err, recetas.ErrSinPermiso) {
		t.Errorf("editar pública ajena: %v", err)
	}
	if _, err := e.svc.CambiarVisibilidad(ctx, otro, true, r.ID, 2, recetas.Privada, false); !errors.Is(err, recetas.ErrSinPermiso) {
		t.Errorf("visibilidad de pública ajena: %v", err)
	}
	if err := e.svc.Eliminar(ctx, otro, true, r.ID, false); !errors.Is(err, recetas.ErrSinPermiso) {
		t.Errorf("borrar pública ajena: %v", err)
	}
}

func TestCambiarVisibilidad_ValidaYVersion(t *testing.T) {
	e := nuevoEntorno(t)
	yo := e.usuario(t)
	ctx := t.Context()
	r, err := e.svc.Crear(ctx, yo, true, ejemploSpec())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.CambiarVisibilidad(ctx, yo, true, r.ID, 1, "secreta", false); codigosValidacion(t, err)["visibilidad"] != "visibilidad_invalida" {
		t.Errorf("visibilidad inválida: %v", err)
	}
	if _, err := e.svc.CambiarVisibilidad(ctx, yo, true, r.ID, 7, recetas.Publica, false); !errors.Is(err, recetas.ErrConflictoVersion) {
		t.Errorf("versión vieja: %v", err)
	}
}

func TestEliminar(t *testing.T) {
	e := nuevoEntorno(t)
	yo := e.usuario(t)
	ctx := t.Context()
	r, err := e.svc.Crear(ctx, yo, true, ejemploSpec())
	if err != nil {
		t.Fatal(err)
	}
	if err := e.svc.Eliminar(ctx, yo, true, r.ID, false); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Obtener(ctx, yo, true, r.ID, nil); !errors.Is(err, recetas.ErrNoEncontrada) {
		t.Errorf("leer borrada: %v", err)
	}
	if err := e.svc.Eliminar(ctx, yo, true, r.ID, false); !errors.Is(err, recetas.ErrNoEncontrada) {
		t.Errorf("borrar dos veces: %v", err)
	}
	var eliminado *time.Time
	if err := e.pool.QueryRow(ctx, "SELECT eliminado_en FROM recetas WHERE id = $1", r.ID).Scan(&eliminado); err != nil || eliminado == nil {
		t.Fatalf("soft delete: %v %v", err, eliminado)
	}
	pagina, err := e.svc.ListarMias(ctx, yo, true, "", 0)
	if err != nil || len(pagina.Recetas) != 0 {
		t.Fatalf("la borrada no se lista: %v %d", err, len(pagina.Recetas))
	}
}

func TestListarMias_Cursor(t *testing.T) {
	e := nuevoEntorno(t)
	yo, otro := e.usuario(t), e.usuario(t)
	ctx := t.Context()
	var creadas []uuid.UUID
	for i := range 5 {
		c := ejemploSpec()
		c.Nombre = "Receta " + string(rune('A'+i))
		r, err := e.svc.Crear(ctx, yo, true, c)
		if err != nil {
			t.Fatal(err)
		}
		creadas = append(creadas, r.ID)
	}
	if _, err := e.svc.Crear(ctx, otro, true, ejemploSpec()); err != nil {
		t.Fatal(err)
	}

	var vistas []uuid.UUID
	cursor := ""
	for pagina := 0; ; pagina++ {
		p, err := e.svc.ListarMias(ctx, yo, true, cursor, 2)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range p.Recetas {
			vistas = append(vistas, r.ID)
		}
		if p.SiguienteCursor == "" {
			break
		}
		cursor = p.SiguienteCursor
		if pagina > 5 {
			t.Fatal("el cursor no termina")
		}
	}
	slices.Reverse(creadas) // la más reciente primero
	if !slices.Equal(vistas, creadas) {
		t.Fatalf("orden por páginas = %v, se esperaba %v", vistas, creadas)
	}

	if _, err := e.svc.ListarMias(ctx, yo, true, "no-es-un-cursor", 2); !errors.Is(err, recetas.ErrCursorInvalido) {
		t.Errorf("cursor inválido: %v", err)
	}
	if _, err := e.svc.ListarMias(ctx, yo, true, "", recetas.LimiteMax+1); codigosValidacion(t, err)["limite"] != "limite_invalido" {
		t.Errorf("límite: %v", err)
	}
	if _, err := e.svc.ListarMias(ctx, uuid.Nil, false, "", 0); !errors.Is(err, recetas.ErrNoAutenticado) {
		t.Errorf("sin sesión: %v", err)
	}
}

func TestMisTags(t *testing.T) {
	e := nuevoEntorno(t)
	yo, otro := e.usuario(t), e.usuario(t)
	ctx := t.Context()
	crear := func(u uuid.UUID, tags ...string) uuid.UUID {
		c := ejemploSpec()
		c.Tags = tags
		r, err := e.svc.Crear(ctx, u, true, c)
		if err != nil {
			t.Fatal(err)
		}
		return r.ID
	}
	crear(yo, "salsa", "limón")
	crear(yo, "salsa", "sopa")
	borrada := crear(yo, "sabayón")
	crear(otro, "sandía")
	if err := e.svc.Eliminar(ctx, yo, true, borrada, false); err != nil {
		t.Fatal(err)
	}

	tags, err := e.svc.MisTags(ctx, yo, true, "#Sa")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(tags, []string{"salsa"}) {
		t.Errorf("prefijo #Sa = %q", tags)
	}
	if tags, _ := e.svc.MisTags(ctx, yo, true, "LIMO"); !slices.Equal(tags, []string{"limón"}) {
		t.Errorf("sin tildes ni mayúsculas = %q", tags)
	}
	if tags, _ := e.svc.MisTags(ctx, yo, true, ""); !slices.Equal(tags, []string{"salsa", "limón", "sopa"}) {
		t.Errorf("sin prefijo, por uso = %q", tags)
	}
	if tags, _ := e.svc.MisTags(ctx, yo, true, "%"); len(tags) != 3 {
		t.Errorf("%% no es comodín de LIKE (se normaliza a vacío) = %q", tags)
	}
}

func TestColumnasDeBusqueda(t *testing.T) {
	e := nuevoEntorno(t)
	yo := e.usuario(t)
	ctx := t.Context()
	c := ejemploSpec()
	c.Nombre = "Sopa de Limón"
	c.Tags = []string{"Limón", "Ñandutí"}
	c.Ingredientes[0].Nombre = "Azúcar"
	r, err := e.svc.Crear(ctx, yo, true, c)
	if err != nil {
		t.Fatal(err)
	}
	var nombre, ingredientes string
	var tags []string
	err = e.pool.QueryRow(ctx,
		"SELECT nombre_busqueda, tags_busqueda, ingredientes_busqueda FROM recetas WHERE id = $1", r.ID,
	).Scan(&nombre, &tags, &ingredientes)
	if err != nil {
		t.Fatal(err)
	}
	if nombre != "sopa de limon" || !slices.Equal(tags, []string{"limon", "nanduti"}) || ingredientes != "azucar crema de leche sal y pimienta" {
		t.Fatalf("derivados: %q %q %q", nombre, tags, ingredientes)
	}

	c.Nombre = "Sopa de Tomate"
	if _, err := e.svc.Actualizar(ctx, yo, true, r.ID, 1, c); err != nil {
		t.Fatal(err)
	}
	_ = e.pool.QueryRow(ctx, "SELECT nombre_busqueda FROM recetas WHERE id = $1", r.ID).Scan(&nombre)
	if nombre != "sopa de tomate" {
		t.Fatalf("se recalcula al guardar: %q", nombre)
	}
}

// BloquearVigente: los usuarios de estos tests nunca se eliminan (el borrado de cuenta
// se prueba con los módulos reales en cmd/server) y tienen el tope por defecto.
func (a *autores) BloquearVigente(context.Context, uuid.UUID) (bool, *int, error) {
	tope := recetas.RecetasPorUsuarioMax
	return true, &tope, nil
}

// TransferirA y LiberarDe son del borrado de cuenta (se prueban con media real en cmd/server).
func (f *fotosFalsas) TransferirA(context.Context, []uuid.UUID, uuid.UUID) error { return nil }

func (f *fotosFalsas) LiberarDe(context.Context, uuid.UUID) error { return nil }

// Duplicar copia las fotos que siguen en recetaOrigen como fotos nuevas de usuario.
func (f *fotosFalsas) Duplicar(_ context.Context, usuario, recetaOrigen uuid.UUID, mediaIDs []uuid.UUID) (map[uuid.UUID]uuid.UUID, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := map[uuid.UUID]uuid.UUID{}
	for _, id := range mediaIDs {
		if f.receta[id] == recetaOrigen {
			nuevo := uuid.New()
			f.duenos[nuevo] = usuario
			out[id] = nuevo
		}
	}
	return out, nil
}

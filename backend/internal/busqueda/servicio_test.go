package busqueda_test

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

	"recetario/internal/busqueda"
	"recetario/internal/busqueda/postgres"
	"recetario/internal/plataforma/db/testdb"
	"recetario/internal/plataforma/ids"
	"recetario/internal/plataforma/limite"
)

// Los tests de este paquete comparten la base (un contenedor por paquete) y
// corren uno por vez: cada uno vacía las recetas al empezar para que la
// búsqueda pública vea solo sus datos.

type autores struct{ m sync.Map }

func (a *autores) NicksDe(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	out := map[uuid.UUID]string{}
	for _, id := range ids {
		n, ok := a.m.Load(id)
		if !ok {
			return nil, errors.New("autor desconocido")
		}
		out[id] = n.(string)
	}
	return out, nil
}

type entorno struct {
	t       *testing.T
	pool    *pgxpool.Pool
	svc     *busqueda.Servicio
	autores *autores
	momento time.Time
}

func nuevoEntorno(t *testing.T) *entorno {
	t.Helper()
	pool := testdb.Pool(t)
	ctx := t.Context()
	for _, q := range []string{"DELETE FROM receta_referencias", "DELETE FROM media", "DELETE FROM recetas"} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	a := &autores{}
	svc := busqueda.NuevoServicio(postgres.NuevoRepositorio(pool, 2*time.Second), a, limite.SinLimite{})
	return &entorno{t: t, pool: pool, svc: svc, autores: a, momento: time.Now().UTC().Add(-time.Hour)}
}

func (e *entorno) usuario(nick string) uuid.UUID {
	e.t.Helper()
	id, _ := ids.Nuevo()
	b := make([]byte, 3)
	_, _ = rand.Read(b)
	if nick == "" {
		nick = "bus_" + hex.EncodeToString(b)
	}
	if _, err := e.pool.Exec(e.t.Context(), "INSERT INTO usuarios (id, nick) VALUES ($1, $2)", id, nick); err != nil {
		e.t.Fatal(err)
	}
	e.autores.m.Store(id, nick)
	return id
}

type receta struct {
	nombre       string
	tags         []string
	ingredientes []string
	publica      bool
	borrada      bool
}

// crear inserta una receta como lo hace recetas/postgres: las columnas *_busqueda
// con normalizar() en SQL. Cada una un poco más nueva que la anterior.
func (e *entorno) crear(usuario uuid.UUID, r receta) uuid.UUID {
	e.t.Helper()
	id, _ := ids.Nuevo()
	e.momento = e.momento.Add(time.Second)
	vis := "privada"
	if r.publica {
		vis = "publica"
	}
	var eliminado *time.Time
	if r.borrada {
		eliminado = &e.momento
	}
	if r.tags == nil {
		r.tags = []string{}
	}
	ings := "["
	for i, n := range r.ingredientes {
		if i > 0 {
			ings += ","
		}
		ings += `{"nombre":"` + n + `"}`
	}
	ings += "]"
	_, err := e.pool.Exec(e.t.Context(), `
		INSERT INTO recetas (id, usuario_id, visibilidad, nombre, porciones_base, ingredientes, pasos, observaciones, fotos,
		                     tags, tags_busqueda, nombre_busqueda, ingredientes_busqueda, creada_en, actualizada_en, eliminado_en)
		VALUES ($1, $2, $3, $4, 2, $5::jsonb, '[]', '[]', '[]', $6::text[],
		        ARRAY(SELECT normalizar(t) FROM unnest($6::text[]) AS t), normalizar($4), normalizar($7), $8, $8, $9)`,
		id, usuario, vis, r.nombre, ings, r.tags, strings.Join(r.ingredientes, " "), e.momento, eliminado)
	if err != nil {
		e.t.Fatal(err)
	}
	return id
}

// refrescar recalcula el vocabulario del corrector (en producción, cada hora).
func (e *entorno) refrescar() {
	e.t.Helper()
	if err := e.svc.RefrescarVocabulario(e.t.Context()); err != nil {
		e.t.Fatal(err)
	}
}

func (e *entorno) nombres(q string, pagina int) []string {
	e.t.Helper()
	p, err := e.svc.Recetas(e.t.Context(), "10.0.0.1", q, pagina)
	if err != nil {
		e.t.Fatalf("buscar %q: %v", q, err)
	}
	out := make([]string, len(p.Recetas))
	for i, r := range p.Recetas {
		out[i] = r.Nombre
	}
	return out
}

// Criterio de aceptación de la Fase 5: nombre > tags > ingredientes.
func TestRanking_NombreTagIngrediente(t *testing.T) {
	e := nuevoEntorno(t)
	u := e.usuario("")
	// Se crean en el orden inverso al esperado: el orden no sale de la fecha.
	e.crear(u, receta{nombre: "Guiso", ingredientes: []string{"Carne", "Tomate"}, publica: true})
	e.crear(u, receta{nombre: "Pizza", tags: []string{"tomate", "masa"}, publica: true})
	e.crear(u, receta{nombre: "Salsa de tomate", publica: true})
	e.crear(u, receta{nombre: "Ensalada", ingredientes: []string{"Lechuga"}, publica: true})

	if got, want := e.nombres("tomate", 1), []string{"Salsa de tomate", "Pizza", "Guiso"}; !slices.Equal(got, want) {
		t.Fatalf("buscar tomate = %q, se esperaba %q", got, want)
	}
}

func TestRanking_TildesYMayusculas(t *testing.T) {
	e := nuevoEntorno(t)
	u := e.usuario("")
	e.crear(u, receta{nombre: "Tarta de limón", tags: []string{"limón", "postre"}, publica: true})
	e.crear(u, receta{nombre: "Pollo al LIMON", publica: true})
	for _, q := range []string{"limon", "LIMÓN", "Limón", "limón"} {
		got := e.nombres(q, 1)
		slices.Sort(got)
		if !slices.Equal(got, []string{"Pollo al LIMON", "Tarta de limón"}) {
			t.Errorf("buscar %q = %q", q, got)
		}
	}
}

func TestRanking_TagExacto(t *testing.T) {
	e := nuevoEntorno(t)
	u := e.usuario("")
	e.crear(u, receta{nombre: "Tarta", tags: []string{"limón"}, publica: true})
	e.crear(u, receta{nombre: "Limonada", publica: true})                       // "limon" en el nombre, no en tags
	e.crear(u, receta{nombre: "Pan", tags: []string{"limones"}, publica: true}) // otro tag
	nueva := e.crear(u, receta{nombre: "Mousse", tags: []string{"Limon"}, publica: true})
	_ = nueva
	for _, q := range []string{"#limon", "#limón", "#LIMÓN"} {
		if got := e.nombres(q, 1); !slices.Equal(got, []string{"Mousse", "Tarta"}) {
			t.Errorf("buscar %q = %q (tag exacto, la más nueva primero)", q, got)
		}
	}
	if got := e.nombres("#salsa", 1); len(got) != 0 {
		t.Fatalf("#salsa sin recetas con ese tag = %q", got)
	}
}

func TestRanking_PrefijoTipeoYVariasPalabras(t *testing.T) {
	e := nuevoEntorno(t)
	u := e.usuario("")
	e.crear(u, receta{nombre: "Salsa de tomate casera", publica: true})
	e.crear(u, receta{nombre: "Salsa blanca", ingredientes: []string{"Leche"}, publica: true})
	e.crear(u, receta{nombre: "Fideos", tags: []string{"salsa"}, ingredientes: []string{"Tomate"}, publica: true})

	if got := e.nombres("toma", 1); !slices.Contains(got, "Salsa de tomate casera") || got[0] != "Salsa de tomate casera" {
		t.Errorf("prefijo toma = %q", got)
	}
	// Error de tipeo: sin resultados exactos, se corrige con el vocabulario y se avisa.
	e.refrescar()
	p, err := e.svc.Recetas(t.Context(), "10.0.0.1", "salsa tomte", 1)
	if err != nil || p.Correccion != "salsa tomate" || len(p.Recetas) == 0 || p.Recetas[0].Nombre != "Salsa de tomate casera" {
		t.Errorf("error de tipeo «salsa tomte» = %+v, %v", p, err)
	}
	// Con resultados exactos no se corrige nada.
	if p, _ := e.svc.Recetas(t.Context(), "10.0.0.1", "salsa", 1); p.Correccion != "" {
		t.Errorf("salsa no se corrige: %q", p.Correccion)
	}
	// Sin nada parecido en el vocabulario: vacío, sin corrección.
	if p, _ := e.svc.Recetas(t.Context(), "10.0.0.1", "xyzzyq", 1); len(p.Recetas) != 0 || p.Correccion != "" {
		t.Errorf("xyzzyq = %+v", p)
	}
	// Las dos palabras en el nombre (nivel 3) antes que repartidas entre tag e ingrediente (nivel 1).
	if got := e.nombres("salsa tomate", 1); !slices.Equal(got, []string{"Salsa de tomate casera", "Fideos"}) {
		t.Errorf("salsa tomate = %q", got)
	}
	// Solo stopwords: no rompe; busca por nombre con trigramas.
	if _, err := e.svc.Recetas(t.Context(), "10.0.0.1", "de la", 1); err != nil {
		t.Errorf("solo stopwords: %v", err)
	}
	// Operadores de tsquery del usuario no rompen la consulta.
	if _, err := e.svc.Recetas(t.Context(), "10.0.0.1", `salsa & !(tomate:*`, 1); err != nil {
		t.Errorf("operadores: %v", err)
	}
}

func TestRanking_SoloPublicasVigentes(t *testing.T) {
	e := nuevoEntorno(t)
	u := e.usuario("")
	e.crear(u, receta{nombre: "Pollo pública", publica: true})
	e.crear(u, receta{nombre: "Pollo privada"})
	e.crear(u, receta{nombre: "Pollo borrada", publica: true, borrada: true})
	if got := e.nombres("pollo", 1); !slices.Equal(got, []string{"Pollo pública"}) {
		t.Fatalf("pollo = %q", got)
	}
	p, _ := e.svc.Recetas(t.Context(), "10.0.0.1", "pollo", 1)
	if p.Recetas[0].AutorNick == "" {
		t.Fatal("falta el autor")
	}
}

func TestRanking_Paginacion(t *testing.T) {
	e := nuevoEntorno(t)
	u := e.usuario("")
	// 25 con "torta" en el nombre y 20 con el tag: dos niveles que cruzan páginas.
	for range 25 {
		e.crear(u, receta{nombre: "Torta", publica: true})
	}
	for range 20 {
		e.crear(u, receta{nombre: "Bizcochuelo", tags: []string{"torta"}, publica: true})
	}
	p1, _ := e.svc.Recetas(t.Context(), "10.0.0.1", "torta", 1)
	p2, _ := e.svc.Recetas(t.Context(), "10.0.0.1", "torta", 2)
	p3, _ := e.svc.Recetas(t.Context(), "10.0.0.1", "torta", 3)
	if len(p1.Recetas) != 20 || !p1.HaySiguiente || len(p2.Recetas) != 20 || !p2.HaySiguiente || len(p3.Recetas) != 5 || p3.HaySiguiente {
		t.Fatalf("páginas: %d/%v %d/%v %d/%v", len(p1.Recetas), p1.HaySiguiente, len(p2.Recetas), p2.HaySiguiente, len(p3.Recetas), p3.HaySiguiente)
	}
	// La página 2 empieza con las 5 que faltan del nivel 3 y sigue con el nivel 2.
	if p2.Recetas[4].Nombre != "Torta" || p2.Recetas[5].Nombre != "Bizcochuelo" {
		t.Fatalf("cruce de niveles: %q, %q", p2.Recetas[4].Nombre, p2.Recetas[5].Nombre)
	}
	vistos := map[uuid.UUID]bool{}
	for _, p := range []busqueda.Pagina{p1, p2, p3} {
		for _, r := range p.Recetas {
			if vistos[r.ID] {
				t.Fatalf("repetida entre páginas: %s", r.ID)
			}
			vistos[r.ID] = true
		}
	}
	if _, err := e.svc.Recetas(t.Context(), "10.0.0.1", "torta", busqueda.PaginasMax+1); !errors.Is(err, busqueda.ErrPaginaInvalida) {
		t.Fatalf("página 11: %v", err)
	}
}

func TestMisRecetas(t *testing.T) {
	e := nuevoEntorno(t)
	yo, otro := e.usuario(""), e.usuario("")
	e.crear(yo, receta{nombre: "Guiso de mamá", ingredientes: []string{"Tomate"}})
	e.crear(yo, receta{nombre: "Tomates rellenos", tags: []string{"verano"}, publica: true})
	e.crear(yo, receta{nombre: "Pizza", tags: []string{"tomate"}})
	e.crear(yo, receta{nombre: "Tomate borrado", borrada: true})
	e.crear(otro, receta{nombre: "Tomate ajeno", publica: true})

	r, hay, err := e.svc.MisRecetas(t.Context(), yo, "tomate", "", 1)
	if err != nil || hay {
		t.Fatal(err, hay)
	}
	got := make([]string, len(r))
	for i, x := range r {
		got[i] = x.Nombre
	}
	// Mismo orden de niveles, privadas incluidas, sin ajenas ni borradas.
	if !slices.Equal(got, []string{"Tomates rellenos", "Pizza", "Guiso de mamá"}) {
		t.Fatalf("mis recetas tomate = %q", got)
	}
	r, _, _ = e.svc.MisRecetas(t.Context(), yo, "", "#Verano", 1)
	if len(r) != 1 || r[0].Nombre != "Tomates rellenos" || r[0].Visibilidad != "publica" {
		t.Fatalf("tag verano = %+v", r)
	}
	if _, _, err := e.svc.MisRecetas(t.Context(), yo, "tomate", "verano", 1); !errors.Is(err, busqueda.ErrBusquedaInvalida) {
		t.Fatalf("q y tag juntos: %v", err)
	}
}

func TestUsuarios(t *testing.T) {
	e := nuevoEntorno(t)
	e.usuario("maria_gonzalez")
	e.usuario("mariano_83")
	e.usuario("ana_maria")
	borrado := e.usuario("maria_borrada")
	if _, err := e.pool.Exec(t.Context(), "UPDATE usuarios SET eliminado_en = now() WHERE id = $1", borrado); err != nil {
		t.Fatal(err)
	}
	got, err := e.svc.Usuarios(t.Context(), "10.0.0.1", "@Mari")
	if err != nil {
		t.Fatal(err)
	}
	// Prefijo primero; sin eliminados.
	if len(got) < 2 || !slices.Contains(got[:2], "maria_gonzalez") || !slices.Contains(got[:2], "mariano_83") || slices.Contains(got, "maria_borrada") {
		t.Fatalf("usuarios mari = %q", got)
	}
	if got, _ := e.svc.Usuarios(t.Context(), "10.0.0.1", "anon"); slices.Contains(got, "anonimo") {
		t.Fatalf("anonimo no aparece: %q", got)
	}
}

func TestLimitePorIP(t *testing.T) {
	pool := testdb.Pool(t)
	svc := busqueda.NuevoServicio(postgres.NuevoRepositorio(pool, 2*time.Second), &autores{}, limite.NuevoEnMemoria(time.Now))
	ctx := t.Context()
	for i := range busqueda.BusquedasPorMinuto {
		if _, err := svc.Usuarios(ctx, "10.9.9.9", "mar"); err != nil {
			t.Fatalf("búsqueda %d: %v", i+1, err)
		}
	}
	_, err := svc.Recetas(ctx, "10.9.9.9", "pollo", 1) // recetas y usuarios comparten el límite
	var lim *busqueda.LimiteExcedido
	if !errors.As(err, &lim) || lim.Espera <= 0 {
		t.Fatalf("búsqueda %d: %v", busqueda.BusquedasPorMinuto+1, err)
	}
	if _, err := svc.Recetas(ctx, "10.9.9.10", "pollo", 1); err != nil {
		t.Fatalf("otra IP: %v", err)
	}
}

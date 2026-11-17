package http_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"recetario/internal/plataforma/db/testdb"
	phttp "recetario/internal/plataforma/http"
	"recetario/internal/plataforma/ids"
	"recetario/internal/plataforma/sesion"
	"recetario/internal/recetas"
	recetashttp "recetario/internal/recetas/http"
	"recetario/internal/recetas/postgres"
)

const origen = "http://localhost:5173"

// sesiones falsas: los tests de usuarios cubren las reales; acá solo hace
// falta que el middleware deje el UsuarioID en el contexto.
type sesiones struct{ m sync.Map }

func (s *sesiones) ValidarSesion(_ context.Context, hash []byte) (sesion.Resultado, error) {
	if id, ok := s.m.Load(string(hash)); ok {
		return sesion.Resultado{UsuarioID: id.(uuid.UUID)}, nil
	}
	return sesion.Resultado{}, sesion.ErrSesionInvalida
}

type autores struct{ m sync.Map }

func (a *autores) NickDe(_ context.Context, id uuid.UUID) (string, error) {
	if n, ok := a.m.Load(id); ok {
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
	a.m.Range(func(k, v any) bool {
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

type api struct {
	t        *testing.T
	pool     *pgxpool.Pool
	router   http.Handler
	sesiones *sesiones
	autores  *autores
	fotos    *fotosFalsas
}

func nuevaAPI(t *testing.T) *api {
	t.Helper()
	pool := testdb.Pool(t)
	logger := slog.New(slog.DiscardHandler)
	s, a := &sesiones{}, &autores{}
	f := &fotosFalsas{duenos: map[uuid.UUID]uuid.UUID{}, receta: map[uuid.UUID]uuid.UUID{}}
	svc := recetas.NuevoServicio(postgres.NuevoRepositorio(pool), a, f, nil, time.Now)
	router := phttp.NuevoRouter(logger, phttp.Opciones{
		OrigenesPermitidos: []string{origen},
		Middlewares:        []func(http.Handler) http.Handler{sesion.Cargar(s, sesion.Cookies{}, time.Now, logger)},
	}, recetashttp.Montar(recetashttp.NuevoServidor(svc), logger))
	return &api{t: t, pool: pool, router: router, sesiones: s, autores: a, fotos: f}
}

type usuario struct {
	id    uuid.UUID
	nick  string
	token string
}

func (a *api) usuario() usuario {
	a.t.Helper()
	id, err := ids.Nuevo()
	if err != nil {
		a.t.Fatal(err)
	}
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	nick := "http_" + hex.EncodeToString(b)
	if _, err := a.pool.Exec(a.t.Context(), "INSERT INTO usuarios (id, nick) VALUES ($1, $2)", id, nick); err != nil {
		a.t.Fatal(err)
	}
	token, hash, err := sesion.NuevoToken()
	if err != nil {
		a.t.Fatal(err)
	}
	a.sesiones.m.Store(string(hash), id)
	a.autores.m.Store(id, nick)
	return usuario{id: id, nick: nick, token: token}
}

type respuesta struct {
	status int
	cuerpo []byte
}

func (r respuesta) json(t *testing.T, v any) {
	t.Helper()
	if err := json.Unmarshal(r.cuerpo, v); err != nil {
		t.Fatalf("json (%d %s): %v", r.status, r.cuerpo, err)
	}
}

func (r respuesta) problema(t *testing.T) problema {
	t.Helper()
	var p problema
	r.json(t, &p)
	return p
}

type problema struct {
	Codigo  string         `json:"codigo"`
	Detalle map[string]any `json:"detalle"`
	Errores []struct {
		Campo  string `json:"campo"`
		Codigo string `json:"codigo"`
	} `json:"errores"`
}

func (p problema) campo(nombre string) string {
	for _, e := range p.Errores {
		if e.Campo == nombre {
			return e.Codigo
		}
	}
	return ""
}

// hacer manda una solicitud; quien == nil es sin sesión.
func (a *api) hacer(metodo, ruta, cuerpo string, quien *usuario) respuesta {
	a.t.Helper()
	var body io.Reader
	if cuerpo != "" {
		body = strings.NewReader(cuerpo)
	}
	req := httptest.NewRequest(metodo, "/api/v1"+ruta, body)
	req.Header.Set("Origin", origen)
	if cuerpo != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if quien != nil {
		req.AddCookie(&http.Cookie{Name: sesion.NombreCookie, Value: quien.token})
	}
	rec := httptest.NewRecorder()
	a.router.ServeHTTP(rec, req)
	b, _ := io.ReadAll(rec.Result().Body)
	return respuesta{status: rec.Code, cuerpo: b}
}

type receta struct {
	ID                string                `json:"id"`
	UsuarioID         string                `json:"usuarioId"`
	Autor             struct{ Nick string } `json:"autor"`
	Visibilidad       string                `json:"visibilidad"`
	BasadaEn          *struct{}             `json:"basadaEn"`
	Nombre            string                `json:"nombre"`
	PorcionesBase     int                   `json:"porcionesBase"`
	PorcionesElegidas int                   `json:"porcionesElegidas"`
	Ingredientes      []struct {
		ID               string   `json:"id"`
		Orden            int      `json:"orden"`
		Nombre           string   `json:"nombre"`
		Cantidad         *float64 `json:"cantidad"`
		Unidad           *string  `json:"unidad"`
		Nota             *string  `json:"nota"`
		CantidadEscalada *float64 `json:"cantidadEscalada"`
		CantidadMostrada *string  `json:"cantidadMostrada"`
	} `json:"ingredientes"`
	Pasos []struct {
		ID    string `json:"id"`
		Orden int    `json:"orden"`
		Texto string `json:"texto"`
	} `json:"pasos"`
	Observaciones []struct{ Texto string } `json:"observaciones"`
	Fotos         []any                    `json:"fotos"`
	Tags          []string                 `json:"tags"`
	Version       int                      `json:"version"`
}

const ejemploSpec = `{
  "nombre": "Salsa crema",
  "porcionesBase": 4,
  "ingredientes": [
    {"nombre": "Bechamel", "cantidad": 500, "unidad": "ml", "nota": "Ver [[a1b2c3|bechamel]]"},
    {"nombre": "Crema de leche", "cantidad": 200, "unidad": "ml", "nota": null},
    {"nombre": "Sal y pimienta", "cantidad": null, "unidad": null, "nota": "a gusto"}
  ],
  "pasos": [
    {"texto": "Calentar la [[a1b2c3|bechamel]] a fuego bajo."},
    {"texto": "Agregar la crema y mezclar 2 minutos."}
  ],
  "observaciones": [{"texto": "Va muy bien con pastas rellenas."}],
  "fotos": [],
  "tags": ["salsa", "crema", "pastas"]
}`

func (a *api) crear(quien usuario, cuerpo string) receta {
	a.t.Helper()
	r := a.hacer(http.MethodPost, "/recetas", cuerpo, &quien)
	if r.status != http.StatusCreated {
		a.t.Fatalf("crear: %d %s", r.status, r.cuerpo)
	}
	var rec receta
	r.json(a.t, &rec)
	return rec
}

// edicion arma el cuerpo de un PUT a partir del ejemplo con otro nombre y version.
func edicion(t *testing.T, nombre string, version int) string {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(ejemploSpec), &m); err != nil {
		t.Fatal(err)
	}
	m["nombre"] = nombre
	m["version"] = version
	b, _ := json.Marshal(m)
	return string(b)
}

func TestEjemploDelSpec(t *testing.T) {
	a := nuevaAPI(t)
	yo := a.usuario()
	creada := a.crear(yo, ejemploSpec)

	if creada.Visibilidad != "privada" || creada.Version != 1 || creada.UsuarioID != yo.id.String() || creada.Autor.Nick != yo.nick {
		t.Fatalf("creada: %+v", creada)
	}
	if creada.BasadaEn != nil || creada.Fotos == nil || len(creada.Fotos) != 0 {
		t.Fatalf("basadaEn null y fotos []: %s", "")
	}
	if creada.Ingredientes[2].Orden != 2 || creada.Pasos[1].Orden != 1 {
		t.Fatalf("orden desde 0: %+v", creada.Ingredientes)
	}

	r := a.hacer(http.MethodGet, "/recetas/"+creada.ID+"?porciones=2", "", &yo)
	if r.status != http.StatusOK {
		t.Fatalf("leer: %d %s", r.status, r.cuerpo)
	}
	var leida receta
	r.json(t, &leida)
	ing := leida.Ingredientes
	if leida.PorcionesElegidas != 2 || *ing[0].CantidadMostrada != "250 ml" || *ing[1].CantidadMostrada != "100 ml" || ing[2].CantidadMostrada != nil {
		t.Fatalf("escalado: %s", r.cuerpo)
	}
	if *ing[0].Cantidad != 500 || *ing[0].CantidadEscalada != 250 || ing[2].Cantidad != nil || *ing[2].Nota != "a gusto" {
		t.Fatalf("cantidades: %s", r.cuerpo)
	}
	// Las claves JSON van sin tildes y en camelCase (ARQUITECTURA §13).
	for _, clave := range []string{`"version"`, `"usuarioId"`, `"porcionesBase"`, `"cantidadMostrada"`} {
		if !strings.Contains(string(r.cuerpo), clave) {
			t.Errorf("falta la clave %s", clave)
		}
	}

	if r := a.hacer(http.MethodGet, "/recetas/"+creada.ID+"?porciones=0", "", &yo); r.status != http.StatusUnprocessableEntity || r.problema(t).campo("porciones") != "porciones_invalidas" {
		t.Errorf("0 porciones: %d %s", r.status, r.cuerpo)
	}
	if r := a.hacer(http.MethodGet, "/recetas/"+creada.ID+"?porciones=dos", "", &yo); r.status != http.StatusBadRequest {
		t.Errorf("porciones no numérico: %d", r.status)
	}
}

func TestCrear_NuevaEsPrivadaYDelUsuarioDeLaSesion(t *testing.T) {
	a := nuevaAPI(t)
	yo, otro := a.usuario(), a.usuario()
	// El cliente intenta mandar visibilidad y usuarioId: se ignoran (R12, R14).
	cuerpo := strings.Replace(ejemploSpec, `"nombre": "Salsa crema",`,
		`"nombre": "Salsa crema", "visibilidad": "publica", "usuarioId": "`+otro.id.String()+`", "version": 9,`, 1)
	creada := a.crear(yo, cuerpo)
	if creada.Visibilidad != "privada" || creada.UsuarioID != yo.id.String() || creada.Version != 1 {
		t.Fatalf("creada: visibilidad %q usuario %q version %d", creada.Visibilidad, creada.UsuarioID, creada.Version)
	}
	if r := a.hacer(http.MethodPost, "/recetas", ejemploSpec, nil); r.status != http.StatusUnauthorized || r.problema(t).Codigo != "no_autenticado" {
		t.Fatalf("sin sesión: %d %s", r.status, r.cuerpo)
	}
}

func TestCrear_Tags(t *testing.T) {
	a := nuevaAPI(t)
	yo := a.usuario()
	cuerpo := strings.Replace(ejemploSpec, `["salsa", "crema", "pastas"]`, `["Cocina Paraguaya", "#Salsa", "salsa"]`, 1)
	if creada := a.crear(yo, cuerpo); strings.Join(creada.Tags, ",") != "cocina-paraguaya,salsa" {
		t.Fatalf("tags = %q", creada.Tags)
	}

	veintiuno := make([]string, 21)
	for i := range veintiuno {
		veintiuno[i] = `"t` + string(rune('a'+i)) + `"`
	}
	cuerpo = strings.Replace(ejemploSpec, `["salsa", "crema", "pastas"]`, "["+strings.Join(veintiuno, ",")+"]", 1)
	r := a.hacer(http.MethodPost, "/recetas", cuerpo, &yo)
	if r.status != http.StatusUnprocessableEntity || r.problema(t).campo("tags") != "demasiados_tags" {
		t.Fatalf("21 tags: %d %s", r.status, r.cuerpo)
	}
}

func TestCrear_Validacion(t *testing.T) {
	a := nuevaAPI(t)
	yo := a.usuario()
	cuerpo := `{"nombre": " ", "porcionesBase": 0,
	  "ingredientes": [{"nombre": "Harina", "cantidad": -1}],
	  "pasos": [], "observaciones": [], "fotos": [{"mediaId": "0193f0a2-7c1e-7b3a-9d2f-1a2b3c4d5e6f"}], "tags": []}`
	r := a.hacer(http.MethodPost, "/recetas", cuerpo, &yo)
	p := r.problema(t)
	if r.status != http.StatusUnprocessableEntity || p.Codigo != "validacion" {
		t.Fatalf("%d %s", r.status, r.cuerpo)
	}
	for campo, codigo := range map[string]string{
		"nombre": "nombre_vacio", "porcionesBase": "porciones_invalidas",
		"ingredientes[0].cantidad": "cantidad_invalida",
	} {
		if p.campo(campo) != codigo {
			t.Errorf("%s = %q, se esperaba %q", campo, p.campo(campo), codigo)
		}
	}
	if r := a.hacer(http.MethodPost, "/recetas", `{"nombre": `, &yo); r.status != http.StatusBadRequest {
		t.Errorf("JSON roto: %d", r.status)
	}
}

func TestActualizar_ConflictoDeVersion(t *testing.T) {
	a := nuevaAPI(t)
	yo := a.usuario()
	creada := a.crear(yo, ejemploSpec)

	r := a.hacer(http.MethodPut, "/recetas/"+creada.ID, edicion(t, "Dispositivo 1", 1), &yo)
	if r.status != http.StatusOK {
		t.Fatalf("primera: %d %s", r.status, r.cuerpo)
	}
	var act receta
	r.json(t, &act)
	if act.Version != 2 || act.Nombre != "Dispositivo 1" {
		t.Fatalf("actualizada: %+v", act)
	}

	r = a.hacer(http.MethodPut, "/recetas/"+creada.ID, edicion(t, "Dispositivo 2", 1), &yo)
	p := r.problema(t)
	if r.status != http.StatusConflict || p.Codigo != "conflicto_version" || p.Detalle["versionActual"] != float64(2) {
		t.Fatalf("segunda: %d %s", r.status, r.cuerpo)
	}
	// "Guardar igual": reenviar con versionActual pisa (decisión explícita del usuario).
	r = a.hacer(http.MethodPut, "/recetas/"+creada.ID, edicion(t, "Dispositivo 2", 2), &yo)
	if r.status != http.StatusOK {
		t.Fatalf("guardar igual: %d %s", r.status, r.cuerpo)
	}
}

func TestOtroUsuario(t *testing.T) {
	a := nuevaAPI(t)
	duenio, otro := a.usuario(), a.usuario()
	privada := a.crear(duenio, ejemploSpec)

	casos := []struct {
		nombre, metodo, ruta, cuerpo string
		quien                        *usuario
		status                       int
	}{
		{"leer privada ajena", http.MethodGet, "/recetas/" + privada.ID, "", &otro, http.StatusNotFound},
		{"leer privada sin sesión", http.MethodGet, "/recetas/" + privada.ID, "", nil, http.StatusNotFound},
		{"editar privada ajena", http.MethodPut, "/recetas/" + privada.ID, edicion(t, "x", 1), &otro, http.StatusNotFound},
		{"visibilidad privada ajena", http.MethodPut, "/recetas/" + privada.ID + "/visibilidad", `{"visibilidad":"publica","version":1}`, &otro, http.StatusNotFound},
		{"borrar privada ajena", http.MethodDelete, "/recetas/" + privada.ID, "", &otro, http.StatusNotFound},
		{"editar sin sesión", http.MethodPut, "/recetas/" + privada.ID, edicion(t, "x", 1), nil, http.StatusUnauthorized},
		{"inexistente", http.MethodGet, "/recetas/" + uuid.NewString(), "", &duenio, http.StatusNotFound},
	}
	for _, c := range casos {
		if r := a.hacer(c.metodo, c.ruta, c.cuerpo, c.quien); r.status != c.status {
			t.Errorf("%s: %d %s, se esperaba %d", c.nombre, r.status, r.cuerpo, c.status)
		}
	}
	// El 404 de una privada ajena no deja ver nada de la receta.
	if r := a.hacer(http.MethodGet, "/recetas/"+privada.ID, "", &otro); strings.Contains(string(r.cuerpo), "Salsa") {
		t.Errorf("el 404 filtra datos: %s", r.cuerpo)
	}

	r := a.hacer(http.MethodPut, "/recetas/"+privada.ID+"/visibilidad", `{"visibilidad":"publica","version":1}`, &duenio)
	if r.status != http.StatusOK {
		t.Fatalf("hacer pública: %d %s", r.status, r.cuerpo)
	}
	if r := a.hacer(http.MethodGet, "/recetas/"+privada.ID, "", nil); r.status != http.StatusOK {
		t.Errorf("pública sin sesión: %d", r.status)
	}
	if r := a.hacer(http.MethodPut, "/recetas/"+privada.ID, edicion(t, "x", 2), &otro); r.status != http.StatusForbidden || r.problema(t).Codigo != "sin_permiso" {
		t.Errorf("editar pública ajena: %d %s", r.status, r.cuerpo)
	}
	if r := a.hacer(http.MethodDelete, "/recetas/"+privada.ID, "", &otro); r.status != http.StatusForbidden {
		t.Errorf("borrar pública ajena: %d", r.status)
	}
}

func TestEliminar(t *testing.T) {
	a := nuevaAPI(t)
	yo := a.usuario()
	creada := a.crear(yo, ejemploSpec)
	if r := a.hacer(http.MethodDelete, "/recetas/"+creada.ID, "", &yo); r.status != http.StatusNoContent {
		t.Fatalf("borrar: %d %s", r.status, r.cuerpo)
	}
	if r := a.hacer(http.MethodGet, "/recetas/"+creada.ID, "", &yo); r.status != http.StatusNotFound {
		t.Fatalf("leer borrada: %d", r.status)
	}
}

func TestMisRecetasYTags(t *testing.T) {
	a := nuevaAPI(t)
	yo := a.usuario()
	for range 3 {
		a.crear(yo, ejemploSpec)
	}
	var p struct {
		Recetas []struct {
			ID   string   `json:"id"`
			Tags []string `json:"tags"`
		} `json:"recetas"`
		SiguienteCursor *string `json:"siguienteCursor"`
	}
	r := a.hacer(http.MethodGet, "/mis/recetas?limite=2", "", &yo)
	r.json(t, &p)
	if r.status != http.StatusOK || len(p.Recetas) != 2 || p.SiguienteCursor == nil {
		t.Fatalf("página 1: %d %s", r.status, r.cuerpo)
	}
	r = a.hacer(http.MethodGet, "/mis/recetas?limite=2&cursor="+*p.SiguienteCursor, "", &yo)
	p.SiguienteCursor = nil
	r.json(t, &p)
	if len(p.Recetas) != 1 || p.SiguienteCursor != nil {
		t.Fatalf("página 2: %s", r.cuerpo)
	}
	if !strings.Contains(string(r.cuerpo), `"siguienteCursor":null`) {
		t.Errorf("siguienteCursor tiene que venir en null: %s", r.cuerpo)
	}
	if r := a.hacer(http.MethodGet, "/mis/recetas?cursor=basura", "", &yo); r.status != http.StatusBadRequest {
		t.Errorf("cursor inválido: %d", r.status)
	}
	if r := a.hacer(http.MethodGet, "/mis/recetas?limite=0", "", &yo); r.status != http.StatusUnprocessableEntity {
		t.Errorf("límite 0: %d", r.status)
	}
	if r := a.hacer(http.MethodGet, "/mis/recetas", "", nil); r.status != http.StatusUnauthorized {
		t.Errorf("sin sesión: %d", r.status)
	}

	var tags struct{ Tags []string }
	r = a.hacer(http.MethodGet, "/mis/tags?prefijo=%23P", "", &yo)
	r.json(t, &tags)
	if r.status != http.StatusOK || strings.Join(tags.Tags, ",") != "pastas" {
		t.Fatalf("tags: %d %s", r.status, r.cuerpo)
	}
	if r := a.hacer(http.MethodGet, "/mis/tags", "", nil); r.status != http.StatusUnauthorized {
		t.Errorf("tags sin sesión: %d", r.status)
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

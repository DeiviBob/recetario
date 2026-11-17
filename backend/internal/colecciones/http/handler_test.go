package http_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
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

	"recetario/internal/colecciones"
	coleccioneshttp "recetario/internal/colecciones/http"
	coleccionespg "recetario/internal/colecciones/postgres"
	"recetario/internal/plataforma/db/testdb"
	phttp "recetario/internal/plataforma/http"
	"recetario/internal/plataforma/ids"
	"recetario/internal/plataforma/sesion"
	"recetario/internal/recetas"
)

const origen = "http://localhost:5173"

// sesiones falsas: los tests de usuarios cubren las reales.
type sesiones struct{ m sync.Map }

func (s *sesiones) ValidarSesion(_ context.Context, hash []byte) (sesion.Resultado, error) {
	if id, ok := s.m.Load(string(hash)); ok {
		return sesion.Resultado{UsuarioID: id.(uuid.UUID)}, nil
	}
	return sesion.Resultado{}, sesion.ErrSesionInvalida
}

// usuarios falsos: implementan recetas.Autores y colecciones.Usuarios.
type usuarios struct{ m sync.Map }

func (u *usuarios) NickDe(_ context.Context, id uuid.UUID) (string, error) {
	if n, ok := u.m.Load(id); ok {
		return n.(string), nil
	}
	return "", errors.New("usuario desconocido")
}

func (u *usuarios) NicksDe(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error) {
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

func (u *usuarios) IDPublicoDeNick(_ context.Context, nick string) (uuid.UUID, bool, error) {
	nick = strings.ToLower(strings.TrimPrefix(nick, "@"))
	var id uuid.UUID
	u.m.Range(func(k, v any) bool {
		if v.(string) == nick {
			id = k.(uuid.UUID)
			return false
		}
		return true
	})
	return id, id != uuid.Nil, nil
}

// recetasFalsas reemplaza al módulo recetas (colecciones lo usa solo por su puerto):
// propia o pública, y no borrada. La pila real la prueba cmd/server.
type recetasFalsas struct {
	mu sync.Mutex
	m  map[string]*recetaFalsa
	u  *usuarios
}

type recetaFalsa struct {
	dueno   uuid.UUID
	nombre  string
	publica bool
}

func (r *recetasFalsas) ResumenesVisibles(ctx context.Context, viewer uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]recetas.ResumenVisible, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := map[uuid.UUID]recetas.ResumenVisible{}
	for _, id := range ids {
		f, ok := r.m[id.String()]
		if !ok || (!f.publica && (viewer == uuid.Nil || f.dueno != viewer)) {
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

type api struct {
	t        *testing.T
	pool     *pgxpool.Pool
	router   http.Handler
	sesiones *sesiones
	usuarios *usuarios
	recetas  *recetasFalsas
}

func nuevaAPI(t *testing.T) *api {
	t.Helper()
	pool := testdb.Pool(t)
	logger := slog.New(slog.DiscardHandler)
	s, u := &sesiones{}, &usuarios{}
	rec := &recetasFalsas{m: map[string]*recetaFalsa{}, u: u}
	col := colecciones.NuevoServicio(coleccionespg.NuevoRepositorio(pool), rec, u, time.Now)
	router := phttp.NuevoRouter(logger, phttp.Opciones{
		OrigenesPermitidos: []string{origen},
		Middlewares:        []func(http.Handler) http.Handler{sesion.Cargar(s, sesion.Cookies{}, time.Now, logger)},
	}, coleccioneshttp.Montar(coleccioneshttp.NuevoServidor(col), logger))
	return &api{t: t, pool: pool, router: router, sesiones: s, usuarios: u, recetas: rec}
}

type usuario struct {
	id    uuid.UUID
	nick  string
	token string
}

func (a *api) usuario() *usuario {
	a.t.Helper()
	id, err := ids.Nuevo()
	if err != nil {
		a.t.Fatal(err)
	}
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	nick := "colh_" + hex.EncodeToString(b)
	if _, err := a.pool.Exec(a.t.Context(), "INSERT INTO usuarios (id, nick) VALUES ($1, $2)", id, nick); err != nil {
		a.t.Fatal(err)
	}
	token, hash, err := sesion.NuevoToken()
	if err != nil {
		a.t.Fatal(err)
	}
	a.sesiones.m.Store(string(hash), id)
	a.usuarios.m.Store(id, nick)
	return &usuario{id: id, nick: nick, token: token}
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

type problema struct {
	Codigo  string         `json:"codigo"`
	Detalle map[string]any `json:"detalle"`
	Errores []struct {
		Campo  string `json:"campo"`
		Codigo string `json:"codigo"`
	} `json:"errores"`
}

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

// espera comprueba el status y, si es un error, el código (y el campo, si se da).
func (a *api) espera(r respuesta, status int, codigo ...string) {
	a.t.Helper()
	if r.status != status {
		a.t.Fatalf("status = %d (%s), se esperaba %d", r.status, r.cuerpo, status)
	}
	if len(codigo) == 0 {
		return
	}
	var p problema
	r.json(a.t, &p)
	if p.Codigo != codigo[0] {
		a.t.Fatalf("codigo = %q (%s), se esperaba %q", p.Codigo, r.cuerpo, codigo[0])
	}
	if len(codigo) == 3 && (len(p.Errores) != 1 || p.Errores[0].Campo != codigo[1] || p.Errores[0].Codigo != codigo[2]) {
		a.t.Fatalf("errores = %+v, se esperaba %s en %s", p.Errores, codigo[2], codigo[1])
	}
}

type receta struct{ ID string }

func (a *api) receta(quien *usuario, nombre string, publica bool) receta {
	a.t.Helper()
	id := uuid.NewString()
	a.recetas.mu.Lock()
	a.recetas.m[id] = &recetaFalsa{dueno: quien.id, nombre: nombre, publica: publica}
	a.recetas.mu.Unlock()
	return receta{ID: id}
}

func (a *api) visibilidadReceta(rec receta, publica bool) {
	a.recetas.mu.Lock()
	a.recetas.m[rec.ID].publica = publica
	a.recetas.mu.Unlock()
}

type coleccion struct {
	ID              string                `json:"id"`
	UsuarioID       string                `json:"usuarioId"`
	Autor           struct{ Nick string } `json:"autor"`
	Nombre          string                `json:"nombre"`
	Descripcion     *string               `json:"descripcion"`
	Visibilidad     string                `json:"visibilidad"`
	CantidadRecetas int                   `json:"cantidadRecetas"`
	Version         int                   `json:"version"`
	ContieneReceta  *bool                 `json:"contieneReceta"`
}

func (a *api) coleccion(quien *usuario, nombre string, publica bool) coleccion {
	a.t.Helper()
	r := a.hacer("POST", "/colecciones", fmt.Sprintf(`{"nombre":%q}`, nombre), quien)
	a.espera(r, http.StatusCreated)
	var c coleccion
	r.json(a.t, &c)
	if publica {
		r = a.hacer("PUT", "/colecciones/"+c.ID, fmt.Sprintf(`{"nombre":%q,"descripcion":null,"visibilidad":"publica","version":%d}`, nombre, c.Version), quien)
		a.espera(r, http.StatusOK)
		r.json(a.t, &c)
	}
	return c
}

func (a *api) agregar(quien *usuario, c coleccion, rec receta) respuesta {
	a.t.Helper()
	return a.hacer("POST", "/colecciones/"+c.ID+"/recetas", fmt.Sprintf(`{"recetaId":%q}`, rec.ID), quien)
}

func TestColeccionPrivadaAjenaDa404(t *testing.T) {
	a := nuevaAPI(t)
	dueno, otro := a.usuario(), a.usuario()
	c := a.coleccion(dueno, "Secreta", false)
	if c.Visibilidad != "privada" {
		t.Fatalf("visibilidad = %q", c.Visibilidad)
	}
	r := a.receta(otro, "Chipa", true)

	for _, quien := range []*usuario{otro, nil} {
		a.espera(a.hacer("GET", "/colecciones/"+c.ID, "", quien), http.StatusNotFound, "no_encontrado")
		a.espera(a.hacer("GET", "/colecciones/"+c.ID+"/recetas", "", quien), http.StatusNotFound, "no_encontrado")
	}
	a.espera(a.hacer("PUT", "/colecciones/"+c.ID, `{"nombre":"x","descripcion":null,"visibilidad":"publica","version":1}`, otro), http.StatusNotFound, "no_encontrado")
	a.espera(a.hacer("DELETE", "/colecciones/"+c.ID, "", otro), http.StatusNotFound, "no_encontrado")
	a.espera(a.agregar(otro, c, r), http.StatusNotFound, "no_encontrado")
	a.espera(a.hacer("DELETE", "/colecciones/"+c.ID+"/recetas/"+r.ID, "", otro), http.StatusNotFound, "no_encontrado")
	a.espera(a.hacer("PUT", "/colecciones/"+c.ID+"/orden", fmt.Sprintf(`{"recetaId":%q,"posicion":0}`, r.ID), otro), http.StatusNotFound, "no_encontrado")
	// Igual que una que no existe.
	a.espera(a.hacer("GET", "/colecciones/"+uuid.NewString(), "", otro), http.StatusNotFound, "no_encontrado")

	a.espera(a.hacer("GET", "/colecciones/"+c.ID, "", dueno), http.StatusOK)
}

func TestColeccionPublicaAjena(t *testing.T) {
	a := nuevaAPI(t)
	dueno, otro := a.usuario(), a.usuario()
	c := a.coleccion(dueno, "Compartida", true)
	r := a.receta(otro, "Sopa", true)

	res := a.hacer("GET", "/colecciones/"+c.ID, "", nil)
	a.espera(res, http.StatusOK)
	var leida coleccion
	res.json(t, &leida)
	if leida.Autor.Nick != dueno.nick || leida.UsuarioID != dueno.id.String() || leida.ContieneReceta != nil {
		t.Errorf("leída = %+v", leida)
	}
	a.espera(a.hacer("PUT", "/colecciones/"+c.ID, `{"nombre":"x","descripcion":null,"visibilidad":"privada","version":2}`, otro), http.StatusForbidden, "sin_permiso")
	a.espera(a.hacer("DELETE", "/colecciones/"+c.ID, "", otro), http.StatusForbidden, "sin_permiso")
	a.espera(a.agregar(otro, c, r), http.StatusForbidden, "sin_permiso")
	a.espera(a.agregar(nil, c, r), http.StatusUnauthorized, "no_autenticado")
}

func TestSoloSeAgreganPropiasOPublicas(t *testing.T) {
	a := nuevaAPI(t)
	yo, otro := a.usuario(), a.usuario()
	c := a.coleccion(yo, "Mezcla", false)

	a.espera(a.agregar(yo, c, a.receta(yo, "Mía privada", false)), http.StatusCreated)
	publica := a.receta(otro, "Pública ajena", true)
	a.espera(a.agregar(yo, c, publica), http.StatusCreated)
	a.espera(a.agregar(yo, c, publica), http.StatusOK) // ya estaba
	a.espera(a.agregar(yo, c, a.receta(otro, "Privada ajena", false)), http.StatusUnprocessableEntity, "validacion", "recetaId", "receta_invalida")
	a.espera(a.agregar(yo, c, receta{ID: uuid.NewString()}), http.StatusUnprocessableEntity, "validacion", "recetaId", "receta_invalida")
}

func TestRecetaNoDisponibleSinDatos(t *testing.T) {
	a := nuevaAPI(t)
	yo, autora, visitante := a.usuario(), a.usuario(), a.usuario()
	c := a.coleccion(yo, "Favoritas", true)
	visible := a.receta(autora, "Mbeju", true)
	oculta := a.receta(autora, "Receta secreta de la abuela", true)
	a.espera(a.agregar(yo, c, visible), http.StatusCreated)
	a.espera(a.agregar(yo, c, oculta), http.StatusCreated)
	a.visibilidadReceta(oculta, false)

	leer := func(quien *usuario) (string, []map[string]any) {
		t.Helper()
		r := a.hacer("GET", "/colecciones/"+c.ID+"/recetas", "", quien)
		a.espera(r, http.StatusOK)
		var p struct {
			Recetas []map[string]any `json:"recetas"`
		}
		r.json(t, &p)
		return string(r.cuerpo), p.Recetas
	}

	cuerpo, items := leer(visitante)
	if strings.Contains(cuerpo, "secreta") {
		t.Fatalf("el cuerpo filtra el nombre de la receta oculta: %s", cuerpo)
	}
	if len(items) != 2 || items[0]["disponible"] != true || items[0]["receta"].(map[string]any)["nombre"] != "Mbeju" {
		t.Fatalf("items = %v", items)
	}
	if len(items[1]) != 1 || items[1]["disponible"] != false {
		t.Errorf("no disponible para otra persona = %v, se esperaba solo {disponible:false}", items[1])
	}

	cuerpo, items = leer(yo)
	if strings.Contains(cuerpo, "secreta") {
		t.Fatalf("el cuerpo filtra el nombre de la receta oculta al dueño de la colección: %s", cuerpo)
	}
	if len(items[1]) != 2 || items[1]["disponible"] != false || items[1]["recetaId"] != oculta.ID {
		t.Errorf("no disponible para el dueño = %v, se esperaba {disponible:false, recetaId}", items[1])
	}
	a.espera(a.hacer("DELETE", "/colecciones/"+c.ID+"/recetas/"+oculta.ID, "", yo), http.StatusNoContent)
	if _, items = leer(yo); len(items) != 1 {
		t.Errorf("después de quitar: %v", items)
	}
}

func TestMisColeccionesYOrden(t *testing.T) {
	a := nuevaAPI(t)
	yo := a.usuario()
	c := a.coleccion(yo, "Orden", false)
	r1, r2 := a.receta(yo, "Uno", false), a.receta(yo, "Dos", false)
	a.espera(a.agregar(yo, c, r1), http.StatusCreated)
	a.espera(a.agregar(yo, c, r2), http.StatusCreated)

	a.espera(a.hacer("PUT", "/colecciones/"+c.ID+"/orden", fmt.Sprintf(`{"recetaId":%q,"posicion":0}`, r2.ID), yo), http.StatusNoContent)
	r := a.hacer("GET", "/colecciones/"+c.ID+"/recetas?limite=1", "", yo)
	a.espera(r, http.StatusOK)
	var p struct {
		Recetas []struct {
			RecetaID string `json:"recetaId"`
		} `json:"recetas"`
		SiguienteCursor *string `json:"siguienteCursor"`
	}
	r.json(t, &p)
	if len(p.Recetas) != 1 || p.Recetas[0].RecetaID != r2.ID || p.SiguienteCursor == nil {
		t.Fatalf("página = %s", r.cuerpo)
	}
	a.espera(a.hacer("PUT", "/colecciones/"+c.ID+"/orden", fmt.Sprintf(`{"recetaId":%q,"posicion":0}`, uuid.NewString()), yo), http.StatusUnprocessableEntity, "validacion", "recetaId", "receta_invalida")
	a.espera(a.hacer("GET", "/colecciones/"+c.ID+"/recetas?cursor=basura", "", yo), http.StatusBadRequest, "solicitud_invalida")
	a.espera(a.hacer("GET", "/colecciones/"+c.ID+"/recetas?limite=0", "", yo), http.StatusUnprocessableEntity, "validacion", "limite", "limite_invalido")

	r = a.hacer("GET", "/mis/colecciones?receta="+r1.ID+"&limite=100", "", yo)
	a.espera(r, http.StatusOK)
	var mias struct {
		Colecciones []coleccion `json:"colecciones"`
	}
	r.json(t, &mias)
	if len(mias.Colecciones) != 1 || mias.Colecciones[0].ContieneReceta == nil || !*mias.Colecciones[0].ContieneReceta || mias.Colecciones[0].CantidadRecetas != 2 {
		t.Errorf("mis colecciones = %s", r.cuerpo)
	}
	a.espera(a.hacer("GET", "/mis/colecciones?limite=101", "", yo), http.StatusUnprocessableEntity, "validacion", "limite", "limite_invalido")
	a.espera(a.hacer("GET", "/mis/colecciones", "", nil), http.StatusUnauthorized, "no_autenticado")
}

func TestCrearEditarBorrar(t *testing.T) {
	a := nuevaAPI(t)
	yo := a.usuario()
	a.espera(a.hacer("POST", "/colecciones", `{"nombre":"  "}`, yo), http.StatusUnprocessableEntity, "validacion", "nombre", "nombre_vacio")
	a.espera(a.hacer("POST", "/colecciones", fmt.Sprintf(`{"nombre":%q}`, strings.Repeat("a", 101)), yo), http.StatusUnprocessableEntity, "validacion", "nombre", "muy_largo")
	c := a.coleccion(yo, "Postres", false)

	ok := a.hacer("PUT", "/colecciones/"+c.ID, `{"nombre":"Postres","descripcion":"Dulces","visibilidad":"publica","version":1}`, yo)
	a.espera(ok, http.StatusOK)
	r := a.hacer("PUT", "/colecciones/"+c.ID, `{"nombre":"Otra","descripcion":null,"visibilidad":"privada","version":1}`, yo)
	a.espera(r, http.StatusConflict, "conflicto_version")
	var p problema
	r.json(t, &p)
	if p.Detalle["versionActual"] != float64(2) {
		t.Errorf("detalle = %v", p.Detalle)
	}
	a.espera(a.hacer("PUT", "/colecciones/"+c.ID, `{"nombre":"Otra","descripcion":null,"visibilidad":"secreta","version":2}`, yo), http.StatusUnprocessableEntity, "validacion", "visibilidad", "visibilidad_invalida")

	a.espera(a.hacer("DELETE", "/colecciones/"+c.ID, "", yo), http.StatusNoContent)
	a.espera(a.hacer("GET", "/colecciones/"+c.ID, "", yo), http.StatusNotFound, "no_encontrado")
}

func TestColeccionesDelPerfil(t *testing.T) {
	a := nuevaAPI(t)
	ana := a.usuario()
	a.coleccion(ana, "Privada", false)
	pub := a.coleccion(ana, "Pública", true)

	r := a.hacer("GET", "/usuarios/@"+strings.ToUpper(ana.nick)+"/colecciones", "", nil)
	a.espera(r, http.StatusOK)
	var p struct {
		Colecciones []coleccion `json:"colecciones"`
	}
	r.json(t, &p)
	if len(p.Colecciones) != 1 || p.Colecciones[0].ID != pub.ID {
		t.Errorf("perfil = %s", r.cuerpo)
	}
	a.espera(a.hacer("GET", "/usuarios/nadie_con_este_nick/colecciones", "", nil), http.StatusNotFound, "no_encontrado")
}

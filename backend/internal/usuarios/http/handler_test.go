package http_test

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"recetario/internal/plataforma/db/testdb"
	phttp "recetario/internal/plataforma/http"
	"recetario/internal/plataforma/limite"
	"recetario/internal/plataforma/sesion"
	"recetario/internal/usuarios"
	usuarioshttp "recetario/internal/usuarios/http"
	"recetario/internal/usuarios/postgres"
)

const origen = "http://localhost:5173"

type api struct {
	t      *testing.T
	router http.Handler
}

func nuevaAPI(t *testing.T, secure bool, lim limite.Limitador) *api {
	t.Helper()
	pool := testdb.Pool(t)
	logger := slog.New(slog.DiscardHandler)
	cookies := sesion.Cookies{Secure: secure}
	svc := usuarios.NuevoServicio(postgres.NuevoRepositorio(pool),
		usuarios.NuevoArgon2(usuarios.ParamsArgon2{MemoriaKiB: 64, Iteraciones: 1, Paralelismo: 1}, 4),
		lim, time.Now)
	h := usuarioshttp.NuevoServidor(svc, cookies, time.Now)
	router := phttp.NuevoRouter(logger, phttp.Opciones{
		OrigenesPermitidos: []string{origen},
		Middlewares:        []func(http.Handler) http.Handler{sesion.Cargar(svc, cookies, time.Now, logger)},
	}, usuarioshttp.Montar(h, logger))
	return &api{t: t, router: router}
}

type respuesta struct {
	status int
	header http.Header
	cuerpo []byte
	cookie *http.Cookie
}

func (a *api) hacer(metodo, ruta, cuerpo string, cookie *http.Cookie, ip string) respuesta {
	a.t.Helper()
	var body io.Reader
	if cuerpo != "" {
		body = strings.NewReader(cuerpo)
	}
	req := httptest.NewRequest(metodo, "/api/v1"+ruta, body)
	req.RemoteAddr = ip + ":40000"
	req.Header.Set("Origin", origen)
	if cuerpo != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if cookie != nil {
		req.AddCookie(&http.Cookie{Name: cookie.Name, Value: cookie.Value})
	}
	rec := httptest.NewRecorder()
	a.router.ServeHTTP(rec, req)
	res := rec.Result()
	b, _ := io.ReadAll(res.Body)
	r := respuesta{status: res.StatusCode, header: res.Header, cuerpo: b}
	for _, c := range res.Cookies() {
		if c.Name == sesion.NombreCookie {
			r.cookie = c
		}
	}
	return r
}

func credenciales(nick, contrasena string) string {
	b, _ := json.Marshal(map[string]string{"nick": nick, "contrasena": contrasena})
	return string(b)
}

func nickUnico(prefijo string) string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return prefijo + "_" + hex.EncodeToString(b)
}

func ipUnica() string {
	b := make([]byte, 3)
	_, _ = rand.Read(b)
	return fmt.Sprintf("10.%d.%d.%d", b[0], b[1], b[2])
}

type problema struct {
	Status  int    `json:"status"`
	Codigo  string `json:"codigo"`
	Errores []struct {
		Campo  string `json:"campo"`
		Codigo string `json:"codigo"`
	} `json:"errores"`
}

func (r respuesta) problema(t *testing.T) problema {
	t.Helper()
	if ct := r.header.Get("Content-Type"); ct != phttp.TipoProblema {
		t.Fatalf("Content-Type = %q (%s)", ct, r.cuerpo)
	}
	var p problema
	if err := json.Unmarshal(r.cuerpo, &p); err != nil {
		t.Fatal(err)
	}
	return p
}

func (r respuesta) usuario(t *testing.T) map[string]string {
	t.Helper()
	var u map[string]string
	if err := json.Unmarshal(r.cuerpo, &u); err != nil {
		t.Fatalf("%v: %s", err, r.cuerpo)
	}
	return u
}

func TestRegistroIngresoYoSalida(t *testing.T) {
	a := nuevaAPI(t, false, limite.NuevoEnMemoria(time.Now))
	nick := nickUnico("Flujo")
	ip := ipUnica()

	reg := a.hacer(http.MethodPost, "/auth/registro", credenciales("@"+nick, "una contraseña"), nil, ip)
	if reg.status != http.StatusCreated {
		t.Fatalf("registro: %d %s", reg.status, reg.cuerpo)
	}
	if u := reg.usuario(t); u["nick"] != strings.ToLower(nick) || u["id"] == "" {
		t.Fatalf("usuario = %v", u)
	}
	c := reg.cookie
	if c == nil || !c.HttpOnly || c.SameSite != http.SameSiteLaxMode || c.Path != "/api" || c.Secure ||
		c.MaxAge < int(usuarios.DuracionSesion.Seconds())-5 || c.MaxAge > int(usuarios.DuracionSesion.Seconds()) {
		t.Fatalf("cookie de registro = %+v", c)
	}

	yo := a.hacer(http.MethodGet, "/auth/yo", "", c, ip)
	if yo.status != http.StatusOK || yo.usuario(t)["nick"] != strings.ToLower(nick) {
		t.Fatalf("yo: %d %s", yo.status, yo.cuerpo)
	}

	salida := a.hacer(http.MethodPost, "/auth/salida", "", c, ip)
	if salida.status != http.StatusNoContent || salida.cookie == nil || salida.cookie.MaxAge >= 0 {
		t.Fatalf("salida: %d cookie=%+v", salida.status, salida.cookie)
	}
	if yo := a.hacer(http.MethodGet, "/auth/yo", "", c, ip); yo.status != http.StatusUnauthorized ||
		yo.problema(t).Codigo != "no_autenticado" {
		t.Fatalf("yo después de salir: %d %s", yo.status, yo.cuerpo)
	}

	ing := a.hacer(http.MethodPost, "/auth/ingreso", credenciales(nick, "una contraseña"), nil, ip)
	if ing.status != http.StatusOK || ing.cookie == nil || !ing.cookie.HttpOnly {
		t.Fatalf("ingreso: %d %s", ing.status, ing.cuerpo)
	}
	if yo := a.hacer(http.MethodGet, "/auth/yo", "", ing.cookie, ip); yo.status != http.StatusOK {
		t.Fatalf("yo con la sesión nueva: %d", yo.status)
	}
}

func TestCookieSecureFueraDeDev(t *testing.T) {
	a := nuevaAPI(t, true, limite.SinLimite{})
	reg := a.hacer(http.MethodPost, "/auth/registro", credenciales(nickUnico("prod"), "una contraseña"), nil, ipUnica())
	if reg.cookie == nil || !reg.cookie.Secure {
		t.Fatalf("cookie = %+v", reg.cookie)
	}
}

func TestRegistroValidacionYConflicto(t *testing.T) {
	a := nuevaAPI(t, false, limite.SinLimite{})

	r := a.hacer(http.MethodPost, "/auth/registro", credenciales("@anonimo", "corta"), nil, ipUnica())
	if r.status != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d", r.status)
	}
	p := r.problema(t)
	got := map[string]string{}
	for _, e := range p.Errores {
		got[e.Campo] = e.Codigo
	}
	if p.Codigo != "validacion" || got["nick"] != "nick_reservado" || got["contrasena"] != "contrasena_corta" {
		t.Fatalf("problema = %+v", p)
	}
	if r.cookie != nil {
		t.Fatal("un registro fallido no da cookie")
	}

	nick := nickUnico("dup")
	a.hacer(http.MethodPost, "/auth/registro", credenciales(nick, "una contraseña"), nil, ipUnica())
	r = a.hacer(http.MethodPost, "/auth/registro", credenciales("@"+strings.ToUpper(nick), "una contraseña"), nil, ipUnica())
	if r.status != http.StatusConflict || r.problema(t).Codigo != "nick_tomado" {
		t.Fatalf("duplicado: %d %s", r.status, r.cuerpo)
	}
}

func TestIngresoFallidoNoDistingueUsuarioInexistente(t *testing.T) {
	a := nuevaAPI(t, false, limite.SinLimite{})
	nick := nickUnico("existe")
	a.hacer(http.MethodPost, "/auth/registro", credenciales(nick, "una contraseña"), nil, ipUnica())

	mal := a.hacer(http.MethodPost, "/auth/ingreso", credenciales(nick, "otra contraseña"), nil, ipUnica())
	nadie := a.hacer(http.MethodPost, "/auth/ingreso", credenciales(nickUnico("nadie"), "otra contraseña"), nil, ipUnica())
	if mal.status != http.StatusUnauthorized || mal.status != nadie.status || string(mal.cuerpo) != string(nadie.cuerpo) {
		t.Fatalf("respuestas distintas:\n%d %s\n%d %s", mal.status, mal.cuerpo, nadie.status, nadie.cuerpo)
	}
	if mal.problema(t).Codigo != "credenciales_invalidas" {
		t.Fatalf("codigo = %s", mal.cuerpo)
	}
}

func TestIngresoConSesionPreviaLaCierra(t *testing.T) {
	a := nuevaAPI(t, false, limite.SinLimite{})
	nick := nickUnico("previa")
	reg := a.hacer(http.MethodPost, "/auth/registro", credenciales(nick, "una contraseña"), nil, ipUnica())
	ing := a.hacer(http.MethodPost, "/auth/ingreso", credenciales(nick, "una contraseña"), reg.cookie, ipUnica())
	if ing.status != http.StatusOK || ing.cookie.Value == reg.cookie.Value {
		t.Fatalf("ingreso: %d", ing.status)
	}
	if yo := a.hacer(http.MethodGet, "/auth/yo", "", reg.cookie, ipUnica()); yo.status != http.StatusUnauthorized {
		t.Fatalf("la cookie anterior sigue valiendo: %d", yo.status)
	}
}

func TestLimiteDevuelve429ConRetryAfter(t *testing.T) {
	a := nuevaAPI(t, false, limite.NuevoEnMemoria(time.Now))
	ip := ipUnica()
	var r respuesta
	for range usuarios.LimiteIngresoPorIP.Max + 1 {
		r = a.hacer(http.MethodPost, "/auth/ingreso", credenciales(nickUnico("x"), "una contraseña"), nil, ip)
	}
	if r.status != http.StatusTooManyRequests || r.problema(t).Codigo != "demasiados_intentos" {
		t.Fatalf("status = %d %s", r.status, r.cuerpo)
	}
	if ra := r.header.Get("Retry-After"); ra == "" || ra == "0" {
		t.Fatalf("Retry-After = %q", ra)
	}
}

func TestSalidaSinSesionEsIdempotente(t *testing.T) {
	a := nuevaAPI(t, false, limite.SinLimite{})
	if r := a.hacer(http.MethodPost, "/auth/salida", "", nil, ipUnica()); r.status != http.StatusNoContent {
		t.Fatalf("status = %d", r.status)
	}
}

func TestJSONMalFormadoEs400(t *testing.T) {
	a := nuevaAPI(t, false, limite.SinLimite{})
	r := a.hacer(http.MethodPost, "/auth/registro", "{nick:", nil, ipUnica())
	if r.status != http.StatusBadRequest || r.problema(t).Codigo != phttp.CodigoSolicitudInvalida {
		t.Fatalf("status = %d %s", r.status, r.cuerpo)
	}
}

func TestOrigenAjenoEs403(t *testing.T) {
	a := nuevaAPI(t, false, limite.SinLimite{})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/registro",
		strings.NewReader(credenciales(nickUnico("csrf"), "una contraseña")))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "https://malo.com")
	rec := httptest.NewRecorder()
	a.router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d", rec.Code)
	}
}

// DELETE /usuarios/yo: los errores de antes de la transacción (el flujo completo, con
// recetas y colecciones reales, está en cmd/server/cuenta_test.go).
func TestEliminarCuentaErroresHTTP(t *testing.T) {
	a := nuevaAPI(t, false, limite.NuevoEnMemoria(time.Now))
	ip := ipUnica()
	reg := a.hacer(http.MethodPost, "/auth/registro", credenciales(nickUnico("borrar"), "una contraseña"), nil, ip)
	if reg.status != http.StatusCreated {
		t.Fatalf("registro: %d %s", reg.status, reg.cuerpo)
	}
	cuerpo := func(contrasena string) string {
		b, _ := json.Marshal(map[string]any{"contrasena": contrasena, "conservarPublicas": true})
		return string(b)
	}

	if r := a.hacer(http.MethodDelete, "/usuarios/yo", cuerpo("una contraseña"), nil, ip); r.status != http.StatusUnauthorized ||
		r.problema(t).Codigo != "no_autenticado" {
		t.Errorf("sin sesión: %d %s", r.status, r.cuerpo)
	}
	if r := a.hacer(http.MethodDelete, "/usuarios/yo", `{"contrasena":"una contraseña"}`, reg.cookie, ip); r.status != http.StatusBadRequest {
		t.Errorf("sin conservarPublicas: %d %s", r.status, r.cuerpo)
	}
	var r respuesta
	for i := range usuarios.LimiteEliminarPorUsuario.Max {
		r = a.hacer(http.MethodDelete, "/usuarios/yo", cuerpo("otra contraseña"), reg.cookie, ip)
		if r.status != http.StatusForbidden || r.problema(t).Codigo != "contrasena_incorrecta" || r.cookie != nil {
			t.Fatalf("intento %d: %d %s", i+1, r.status, r.cuerpo)
		}
	}
	r = a.hacer(http.MethodDelete, "/usuarios/yo", cuerpo("una contraseña"), reg.cookie, ip)
	if r.status != http.StatusTooManyRequests || r.problema(t).Codigo != "demasiados_intentos" || r.header.Get("Retry-After") == "" {
		t.Fatalf("sexto intento: %d %s", r.status, r.cuerpo)
	}
	if yo := a.hacer(http.MethodGet, "/auth/yo", "", reg.cookie, ip); yo.status != http.StatusOK {
		t.Errorf("la sesión dejó de valer: %d", yo.status)
	}
}

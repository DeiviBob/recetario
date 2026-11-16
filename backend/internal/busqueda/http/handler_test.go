package http_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/google/uuid"

	"recetario/internal/busqueda"
	busquedahttp "recetario/internal/busqueda/http"
	"recetario/internal/busqueda/postgres"
	"recetario/internal/plataforma/db/testdb"
	phttp "recetario/internal/plataforma/http"
	"recetario/internal/plataforma/ids"
	"recetario/internal/plataforma/limite"
)

type autores struct{ nicks map[uuid.UUID]string }

func (a autores) NicksDe(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	out := map[uuid.UUID]string{}
	for _, id := range ids {
		out[id] = a.nicks[id]
	}
	return out, nil
}

func router(repo busqueda.Repositorio, a busqueda.Autores, lim limite.Limitador) http.Handler {
	logger := slog.New(slog.DiscardHandler)
	svc := busqueda.NuevoServicio(repo, a, lim)
	return phttp.NuevoRouter(logger, phttp.Opciones{}, busquedahttp.Montar(busquedahttp.NuevoServidor(svc), logger))
}

type resp struct {
	status int
	header http.Header
	cuerpo []byte
}

func get(h http.Handler, ruta, ip string) resp {
	req := httptest.NewRequest(http.MethodGet, "/api/v1"+ruta, nil)
	req.RemoteAddr = ip + ":1234"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	b, _ := io.ReadAll(rec.Result().Body)
	return resp{status: rec.Code, header: rec.Result().Header, cuerpo: b}
}

func codigo(t *testing.T, r resp) string {
	t.Helper()
	var p struct {
		Codigo string `json:"codigo"`
	}
	if err := json.Unmarshal(r.cuerpo, &p); err != nil {
		t.Fatalf("no es problem+json: %d %s", r.status, r.cuerpo)
	}
	return p.Codigo
}

func TestHTTP_BuscarRecetasYUsuarios(t *testing.T) {
	pool := testdb.Pool(t)
	ctx := t.Context()
	yo, _ := ids.Nuevo()
	nick := "http_bus_" + yo.String()[30:]
	if _, err := pool.Exec(ctx, "INSERT INTO usuarios (id, nick) VALUES ($1, $2)", yo, nick); err != nil {
		t.Fatal(err)
	}
	marca := "zqx" + yo.String()[30:] // palabra única: la base del paquete es compartida
	rid, _ := ids.Nuevo()
	if _, err := pool.Exec(ctx, `
		INSERT INTO recetas (id, usuario_id, visibilidad, nombre, porciones_base, ingredientes, pasos, observaciones, fotos,
		                     tags, tags_busqueda, nombre_busqueda, ingredientes_busqueda, creada_en, actualizada_en)
		VALUES ($1, $2, 'publica', $3, 3, '[]', '[]', '[]', '[{"mediaId":"0193f0a2-0000-7000-8000-0000000000f1"}]',
		        '{salsa}', '{salsa}', normalizar($3), '', now(), now())`, rid, yo, "Salsa "+marca); err != nil {
		t.Fatal(err)
	}
	h := router(postgres.NuevoRepositorio(pool, 2*time.Second), autores{nicks: map[uuid.UUID]string{yo: nick}}, limite.SinLimite{})

	r := get(h, "/buscar/recetas?q="+marca, "10.0.0.1")
	if r.status != http.StatusOK {
		t.Fatalf("buscar: %d %s", r.status, r.cuerpo)
	}
	want := fmt.Sprintf(`{"correccion":null,"haySiguiente":false,"pagina":1,"recetas":[{"autor":{"nick":%q},"id":%q,"nombre":"Salsa %s","porcionesBase":3,"portada":"0193f0a2-0000-7000-8000-0000000000f1","tags":["salsa"]}]}`+"\n", nick, rid, marca)
	if string(r.cuerpo) != want {
		t.Fatalf("cuerpo:\n%s\nse esperaba:\n%s", r.cuerpo, want)
	}
	r = get(h, "/buscar/usuarios?q="+url.QueryEscape("@"+nick[:8]), "10.0.0.1")
	if r.status != http.StatusOK || !json.Valid(r.cuerpo) || len(r.cuerpo) < 20 {
		t.Fatalf("usuarios: %d %s", r.status, r.cuerpo)
	}

	for ruta, cod := range map[string]string{
		"/buscar/recetas?q=a":               "busqueda_invalida",
		"/buscar/recetas?q=pollo&pagina=11": "pagina_invalida",
		"/buscar/usuarios?q=%40":            "busqueda_invalida",
	} {
		if r := get(h, ruta, "10.0.0.1"); r.status != http.StatusUnprocessableEntity || codigo(t, r) != cod {
			t.Errorf("%s: %d %s", ruta, r.status, r.cuerpo)
		}
	}
	if r := get(h, "/buscar/recetas", "10.0.0.1"); r.status != http.StatusBadRequest {
		t.Errorf("sin q: %d", r.status)
	}
}

// Protección de la Fase 5: 60 búsquedas por minuto por IP (recetas y usuarios juntas).
func TestHTTP_LimitePorIP(t *testing.T) {
	pool := testdb.Pool(t)
	h := router(postgres.NuevoRepositorio(pool, 2*time.Second), autores{}, limite.NuevoEnMemoria(time.Now))
	for i := range busqueda.BusquedasPorMinuto {
		ruta := "/buscar/recetas?q=pollo"
		if i%2 == 1 {
			ruta = "/buscar/usuarios?q=mar"
		}
		if r := get(h, ruta, "10.1.1.1"); r.status != http.StatusOK {
			t.Fatalf("búsqueda %d: %d %s", i+1, r.status, r.cuerpo)
		}
	}
	r := get(h, "/buscar/recetas?q=pollo", "10.1.1.1")
	if r.status != http.StatusTooManyRequests || codigo(t, r) != "demasiados_intentos" || r.header.Get("Retry-After") == "" {
		t.Fatalf("búsqueda 61: %d %v %s", r.status, r.header, r.cuerpo)
	}
	if r := get(h, "/buscar/recetas?q=pollo", "10.1.1.2"); r.status != http.StatusOK {
		t.Fatalf("otra IP: %d", r.status)
	}
}

// repoLento simula una consulta cortada por statement_timeout.
type repoLento struct{ busqueda.Repositorio }

func (repoLento) EnLectura(context.Context, func(context.Context) error) error {
	return fmt.Errorf("%w: canceling statement due to statement timeout", busqueda.ErrTiempoAgotado)
}

func TestHTTP_TiempoAgotado(t *testing.T) {
	h := router(repoLento{}, autores{}, limite.SinLimite{})
	for _, ruta := range []string{"/buscar/recetas?q=pollo", "/buscar/usuarios?q=mar"} {
		if r := get(h, ruta, "10.0.0.1"); r.status != http.StatusServiceUnavailable || codigo(t, r) != "tiempo_agotado" {
			t.Fatalf("%s: %d %s", ruta, r.status, r.cuerpo)
		}
	}
}

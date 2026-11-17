package http

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	plog "recetario/internal/plataforma/log"
)

func leerProblema(t *testing.T, res *http.Response) Problema {
	t.Helper()
	if ct := res.Header.Get("Content-Type"); ct != TipoProblema {
		t.Fatalf("Content-Type = %q, se esperaba %q", ct, TipoProblema)
	}
	var p Problema
	if err := json.NewDecoder(res.Body).Decode(&p); err != nil {
		t.Fatalf("decodificar problema: %v", err)
	}
	if p.Status != res.StatusCode {
		t.Errorf("status del cuerpo %d != status HTTP %d", p.Status, res.StatusCode)
	}
	return p
}

func routerDePrueba(logs io.Writer) http.Handler {
	logger := plog.Nuevo(logs, slog.LevelDebug)
	return NuevoRouter(logger, Opciones{}, func(r chi.Router) {
		r.Get("/panico", func(http.ResponseWriter, *http.Request) { panic("boom") })
		r.Post("/eco", func(w http.ResponseWriter, r *http.Request) {
			if _, err := io.ReadAll(r.Body); err != nil {
				EscribirError(logger, w, r, err)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		})
		r.Post("/media", func(w http.ResponseWriter, r *http.Request) {
			if _, err := io.Copy(io.Discard, r.Body); err != nil {
				EscribirError(logger, w, r, err)
				return
			}
			w.WriteHeader(http.StatusOK)
		})
		r.Get("/ok", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok") })
	})
}

func hacer(t *testing.T, h http.Handler, req *http.Request) *http.Response {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Result()
}

func TestRutaInexistenteEsProblema404(t *testing.T) {
	res := hacer(t, routerDePrueba(io.Discard), httptest.NewRequest(http.MethodGet, "/api/v1/nada", nil))
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d", res.StatusCode)
	}
	if p := leerProblema(t, res); p.Codigo != CodigoNoEncontrado {
		t.Errorf("codigo = %q", p.Codigo)
	}
}

func TestMetodoNoPermitidoEsProblema405(t *testing.T) {
	res := hacer(t, routerDePrueba(io.Discard), httptest.NewRequest(http.MethodDelete, "/api/v1/ok", nil))
	if res.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d", res.StatusCode)
	}
	if p := leerProblema(t, res); p.Codigo != CodigoMetodoNoPermitido {
		t.Errorf("codigo = %q", p.Codigo)
	}
}

func TestPanicEsProblema500YSeRegistra(t *testing.T) {
	var logs bytes.Buffer
	res := hacer(t, routerDePrueba(&logs), httptest.NewRequest(http.MethodGet, "/api/v1/panico", nil))
	if res.StatusCode != http.StatusInternalServerError {
		t.Fatalf("status = %d", res.StatusCode)
	}
	if p := leerProblema(t, res); p.Codigo != CodigoErrorInterno {
		t.Errorf("codigo = %q", p.Codigo)
	}
	if !strings.Contains(logs.String(), `"panic":"boom"`) {
		t.Errorf("el panic no quedó en el log: %s", logs.String())
	}
}

func TestRequestIDEnRespuestaYLogDeAcceso(t *testing.T) {
	var logs bytes.Buffer
	res := hacer(t, routerDePrueba(&logs), httptest.NewRequest(http.MethodGet, "/api/v1/ok", nil))
	id := res.Header.Get(HeaderRequestID)
	if len(id) != 36 {
		t.Fatalf("request id = %q, se esperaba un uuid", id)
	}
	var linea map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(logs.Bytes()), &linea); err != nil {
		t.Fatalf("el log no es JSON: %v (%s)", err, logs.String())
	}
	if linea["request_id"] != id || linea["status"] != float64(200) || linea["ruta"] != "/api/v1/ok" {
		t.Errorf("log de acceso incompleto: %v", linea)
	}
	if hora, _ := linea["time"].(string); !strings.HasSuffix(hora, "Z") {
		t.Errorf("la hora del log no está en UTC: %q", hora)
	}
}

func TestRequestIDEntranteSeRespetaSiEsRazonable(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/v1/ok", nil)
	req.Header.Set(HeaderRequestID, "abc-123")
	if got := hacer(t, routerDePrueba(io.Discard), req).Header.Get(HeaderRequestID); got != "abc-123" {
		t.Errorf("request id = %q", got)
	}
	req.Header.Set(HeaderRequestID, "con espacios\n")
	if got := hacer(t, routerDePrueba(io.Discard), req).Header.Get(HeaderRequestID); got == "con espacios\n" {
		t.Error("se aceptó un request id con caracteres no imprimibles")
	}
}

func TestCuerpoDeMasDe1MBEsProblema413(t *testing.T) {
	grande := bytes.Repeat([]byte("a"), LimiteCuerpoBytes+1)
	for _, conLargo := range []bool{true, false} {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/eco", bytes.NewReader(grande))
		req.Header.Set("Content-Type", "application/json")
		if !conLargo {
			req.ContentLength = -1 // chunked: el límite lo aplica MaxBytesReader al leer
		}
		res := hacer(t, routerDePrueba(io.Discard), req)
		if res.StatusCode != http.StatusRequestEntityTooLarge {
			t.Fatalf("conLargo=%v: status = %d", conLargo, res.StatusCode)
		}
		if p := leerProblema(t, res); p.Codigo != CodigoCuerpoMuyGrande {
			t.Errorf("codigo = %q", p.Codigo)
		}
	}
}

func TestMediaNoTieneElLimiteDe1MB(t *testing.T) {
	grande := bytes.Repeat([]byte("a"), 2*LimiteCuerpoBytes)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/media", bytes.NewReader(grande))
	req.Header.Set("Content-Type", "multipart/form-data; boundary=x")
	res := hacer(t, routerDePrueba(io.Discard), req)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", res.StatusCode)
	}
}

func TestRouterProtegeEscrituras(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/eco", strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "https://malo.com")
	res := hacer(t, routerDePrueba(io.Discard), req)
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("status = %d", res.StatusCode)
	}
}

func TestTimeoutEsProblema503(t *testing.T) {
	h := Timeout(20 * time.Millisecond)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	res := hacer(t, h, httptest.NewRequest(http.MethodGet, "/x", nil))
	if res.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("status = %d", res.StatusCode)
	}
	if p := leerProblema(t, res); p.Codigo != CodigoTiempoAgotado {
		t.Errorf("codigo = %q", p.Codigo)
	}
}

func TestPlazoDelRouterEs10Segundos(t *testing.T) {
	var plazo time.Duration
	h := Timeout(PlazoSolicitud)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		d, _ := r.Context().Deadline()
		plazo = time.Until(d)
	}))
	hacer(t, h, httptest.NewRequest(http.MethodGet, "/x", nil))
	if plazo <= 9*time.Second || plazo > 10*time.Second {
		t.Errorf("plazo = %v, se esperaban ~10 s", plazo)
	}
}

func TestTimeout_SubidaDeMediaQuedaAfuera(t *testing.T) {
	plazos := map[string]bool{}
	router := NuevoRouter(slog.New(slog.DiscardHandler), Opciones{}, func(r chi.Router) {
		anotar := func(w http.ResponseWriter, r *http.Request) {
			_, tiene := r.Context().Deadline()
			plazos[r.Method+" "+r.URL.Path] = tiene
			w.WriteHeader(http.StatusNoContent)
		}
		r.Post("/media", anotar)
		r.Get("/media/x", anotar)
		r.Post("/recetas", anotar)
	})
	for _, req := range []*http.Request{
		httptest.NewRequest(http.MethodPost, Prefijo+"/media", nil),
		httptest.NewRequest(http.MethodGet, Prefijo+"/media/x", nil),
		httptest.NewRequest(http.MethodPost, Prefijo+"/recetas", nil),
	} {
		router.ServeHTTP(httptest.NewRecorder(), req)
	}
	want := map[string]bool{"POST /api/v1/media": false, "GET /api/v1/media/x": true, "POST /api/v1/recetas": true}
	for k, v := range want {
		if plazos[k] != v {
			t.Errorf("%s: con plazo = %v, se esperaba %v", k, plazos[k], v)
		}
	}
}

func TestEncabezadosSeguridad(t *testing.T) {
	h := routerDePrueba(io.Discard)
	casos := map[string]*http.Request{
		"respuesta normal":  httptest.NewRequest(http.MethodGet, Prefijo+"/panico", nil),
		"ruta inexistente":  httptest.NewRequest(http.MethodGet, Prefijo+"/no-existe", nil),
		"fuera del prefijo": httptest.NewRequest(http.MethodGet, "/", nil),
	}
	esperados := map[string]string{
		"Content-Security-Policy": "default-src 'none'; frame-ancestors 'none'",
		"X-Frame-Options":         "DENY",
		"Referrer-Policy":         "no-referrer",
		"X-Content-Type-Options":  "nosniff",
	}
	for nombre, req := range casos {
		t.Run(nombre, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			for k, v := range esperados {
				if got := rec.Header().Get(k); got != v {
					t.Errorf("%s = %q, se esperaba %q", k, got, v)
				}
			}
		})
	}
}

func TestSinCacheEnLaAPISalvoFotos(t *testing.T) {
	h := SinCache("/api/v1/media/")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/v1/media/") {
			w.Header().Set("Cache-Control", "private, no-cache")
		}
		w.WriteHeader(http.StatusOK)
	}))
	for _, c := range []struct{ ruta, cache, vary string }{
		{"/api/v1/recetas/x", "private, no-store", "Cookie"},
		{"/api/v1/auth/yo", "private, no-store", "Cookie"},
		{"/api/v1/media", "private, no-store", "Cookie"}, // POST /media responde JSON
		{"/api/v1/media/x/miniatura", "private, no-cache", ""},
	} {
		res := hacer(t, h, httptest.NewRequest(http.MethodGet, c.ruta, nil))
		if got := res.Header.Get("Cache-Control"); got != c.cache {
			t.Errorf("%s: Cache-Control = %q, se esperaba %q", c.ruta, got, c.cache)
		}
		if got := res.Header.Get("Vary"); got != c.vary {
			t.Errorf("%s: Vary = %q, se esperaba %q", c.ruta, got, c.vary)
		}
	}
}

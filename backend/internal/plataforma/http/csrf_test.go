package http

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestProtegerEscrituras(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	h := ProtegerEscrituras([]string{"http://localhost:5173"}, "/api/v1/media")(ok)

	casos := []struct {
		nombre string
		metodo string
		ruta   string
		origin string
		tipo   string
		cuerpo string
		status int
		codigo string
	}{
		{"GET con origen ajeno pasa", http.MethodGet, "/x", "https://malo.com", "", "", http.StatusNoContent, ""},
		{"POST con origen permitido", http.MethodPost, "/x", "http://localhost:5173", "application/json", "{}", http.StatusNoContent, ""},
		{"origen sin distinguir mayúsculas", http.MethodPost, "/x", "HTTP://LOCALHOST:5173", "application/json", "{}", http.StatusNoContent, ""},
		{"POST con origen ajeno", http.MethodPost, "/x", "https://malo.com", "application/json", "{}", http.StatusForbidden, CodigoOrigenNoPermitido},
		{"DELETE con origen ajeno", http.MethodDelete, "/x", "https://malo.com", "", "", http.StatusForbidden, CodigoOrigenNoPermitido},
		{"origen null", http.MethodPost, "/x", "null", "", "", http.StatusForbidden, CodigoOrigenNoPermitido},
		{"sin Origin pasa", http.MethodPost, "/x", "", "application/json", "{}", http.StatusNoContent, ""},
		{"POST sin cuerpo pasa", http.MethodPost, "/x", "http://localhost:5173", "", "", http.StatusNoContent, ""},
		{"JSON con charset", http.MethodPost, "/x", "", "application/json; charset=utf-8", "{}", http.StatusNoContent, ""},
		{"form urlencoded", http.MethodPost, "/x", "", "application/x-www-form-urlencoded", "a=1", http.StatusUnsupportedMediaType, CodigoTipoNoSoportado},
		{"text/plain", http.MethodPost, "/x", "", "text/plain", "{}", http.StatusUnsupportedMediaType, CodigoTipoNoSoportado},
		{"cuerpo sin Content-Type", http.MethodPut, "/x", "", "", "{}", http.StatusUnsupportedMediaType, CodigoTipoNoSoportado},
		{"multipart fuera de media", http.MethodPost, "/x", "", "multipart/form-data; boundary=x", "--x--", http.StatusUnsupportedMediaType, CodigoTipoNoSoportado},
		{"multipart en media", http.MethodPost, "/api/v1/media", "", "multipart/form-data; boundary=x", "--x--", http.StatusNoContent, ""},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			var cuerpo *strings.Reader
			if c.cuerpo != "" {
				cuerpo = strings.NewReader(c.cuerpo)
			}
			req := httptest.NewRequest(c.metodo, c.ruta, nil)
			if cuerpo != nil {
				req = httptest.NewRequest(c.metodo, c.ruta, cuerpo)
			}
			if c.origin != "" {
				req.Header.Set("Origin", c.origin)
			}
			if c.tipo != "" {
				req.Header.Set("Content-Type", c.tipo)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			res := rec.Result()
			if res.StatusCode != c.status {
				t.Fatalf("status = %d, se esperaba %d", res.StatusCode, c.status)
			}
			if c.codigo != "" {
				if p := leerProblema(t, res); p.Codigo != c.codigo {
					t.Errorf("codigo = %q, se esperaba %q", p.Codigo, c.codigo)
				}
			}
		})
	}
}

func TestIP(t *testing.T) {
	var visto string
	h := IP(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { visto = IPCliente(r.Context()) }))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "203.0.113.7:51234"
	req.Header.Set("X-Forwarded-For", "1.2.3.4")
	h.ServeHTTP(httptest.NewRecorder(), req)
	if visto != "203.0.113.7" {
		t.Fatalf("ip = %q (no se debe confiar en X-Forwarded-For)", visto)
	}
}

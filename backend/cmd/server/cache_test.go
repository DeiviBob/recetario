package main

import (
	"net/http"
	"testing"
)

// Las respuestas de la API con datos de quien mira no se pueden guardar en una caché
// compartida ni en la del navegador (ARQUITECTURA §15.1, R8). Las fotos revalidan con
// ETag (§8) y mantienen sus headers.
func TestCache_RespuestasPrivadasNoSeGuardan(t *testing.T) {
	p := nuevaPila(t)
	ana := p.registrarCuenta()
	priv := p.crearPrivada(ana.token, "Privada de Ana")
	foto := p.subirFoto(ana.token)

	for _, ruta := range []string{"/recetas/" + priv.ID, "/auth/yo", "/mis/recetas", "/mis/colecciones"} {
		r := p.hacer(http.MethodGet, ruta, "", nil, ana.token)
		if r.status != http.StatusOK {
			t.Fatalf("%s: %d", ruta, r.status)
		}
		if got := r.headers.Get("Cache-Control"); got != "private, no-store" {
			t.Errorf("%s: Cache-Control = %q", ruta, got)
		}
		if got := r.headers.Get("Vary"); got != "Cookie" {
			t.Errorf("%s: Vary = %q", ruta, got)
		}
	}
	r := p.hacer(http.MethodGet, "/media/"+foto+"/miniatura", "", nil, ana.token)
	if r.status != http.StatusOK || r.headers.Get("Cache-Control") != "private, no-cache" || r.headers.Get("ETag") == "" {
		t.Errorf("foto: %d Cache-Control %q ETag %q", r.status, r.headers.Get("Cache-Control"), r.headers.Get("ETag"))
	}
}

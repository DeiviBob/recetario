package http_test

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"recetario/internal/plataforma/db/testdb"
	phttp "recetario/internal/plataforma/http"
	"recetario/internal/plataforma/salud"
	saludhttp "recetario/internal/plataforma/salud/http"
	saludpg "recetario/internal/plataforma/salud/postgres"
)

func servir(base salud.BaseDeDatos) *http.Response {
	logger := slog.New(slog.DiscardHandler)
	s := saludhttp.NuevoServidor(salud.NuevoServicio(base), logger)
	router := phttp.NuevoRouter(logger, phttp.Opciones{}, saludhttp.Montar(s, logger))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/salud", nil))
	return rec.Result()
}

func TestSaludConPostgresReal(t *testing.T) {
	res := servir(saludpg.New(testdb.Pool(t)))
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", res.StatusCode)
	}
	var cuerpo map[string]string
	if err := json.NewDecoder(res.Body).Decode(&cuerpo); err != nil {
		t.Fatal(err)
	}
	if cuerpo["estado"] != "ok" {
		t.Errorf("cuerpo = %v", cuerpo)
	}
}

// baseCaida simula una base que no responde (no es un mock de queries: solo
// prueba la rama de error del handler sin tener que tirar un contenedor).
type baseCaida struct{}

func (baseCaida) Ping(context.Context) (int32, error) { return 0, errors.New("connection refused") }

func TestSaludSinBaseEsProblema503(t *testing.T) {
	res := servir(baseCaida{})
	if res.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("status = %d", res.StatusCode)
	}
	if ct := res.Header.Get("Content-Type"); ct != phttp.TipoProblema {
		t.Errorf("Content-Type = %q", ct)
	}
	var p phttp.Problema
	if err := json.NewDecoder(res.Body).Decode(&p); err != nil {
		t.Fatal(err)
	}
	if p.Codigo != phttp.CodigoNoDisponible || p.Status != http.StatusServiceUnavailable {
		t.Errorf("problema = %+v", p)
	}
}

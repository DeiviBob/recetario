package http

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestProblemaDe(t *testing.T) {
	propio := NuevoProblema(http.StatusConflict, "conflicto_version", "La receta cambió")
	casos := []struct {
		nombre string
		err    error
		status int
		codigo string
	}{
		{"problema envuelto se respeta", fmt.Errorf("guardar: %w", propio), http.StatusConflict, "conflicto_version"},
		{"cuerpo grande", &http.MaxBytesError{Limit: 1}, http.StatusRequestEntityTooLarge, CodigoCuerpoMuyGrande},
		{"plazo vencido", fmt.Errorf("query: %w", context.DeadlineExceeded), http.StatusServiceUnavailable, CodigoTiempoAgotado},
		{"desconocido es 500 sin detalle", errors.New("pgx: conexión rota a 10.0.0.1"), http.StatusInternalServerError, CodigoErrorInterno},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			p := ProblemaDe(c.err)
			if p.Status != c.status || p.Codigo != c.codigo {
				t.Errorf("= %d %q, se esperaba %d %q", p.Status, p.Codigo, c.status, c.codigo)
			}
			if p.Type != "about:blank" || p.Title == "" {
				t.Errorf("type/title incompletos: %+v", p)
			}
		})
	}
}

func TestEscribirConEncabezados(t *testing.T) {
	p := NuevoProblema(http.StatusTooManyRequests, "demasiados_intentos", "Demasiados intentos")
	p.Encabezados = http.Header{"Retry-After": {"42"}}
	rec := httptest.NewRecorder()
	Escribir(rec, p)
	res := rec.Result()
	if res.Header.Get("Retry-After") != "42" {
		t.Fatalf("Retry-After = %q", res.Header.Get("Retry-After"))
	}
	if leerProblema(t, res).Codigo != "demasiados_intentos" {
		t.Fatal("codigo")
	}
}

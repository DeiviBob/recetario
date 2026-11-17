package main

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"recetario/internal/plataforma/db/testdb"
)

// Cuenta de sistema (ARQUITECTURA §13.38) por la API. La cuenta se marca de sistema por
// SQL (como la crea cmd/cuenta-sistema, que tiene sus propios tests) para no depender
// del nick fijo @recetario en una base que comparten los tests del paquete.

func hacerSistema(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) {
	t.Helper()
	if _, err := pool.Exec(t.Context(), `UPDATE usuarios SET es_sistema = true, tope_recetas = NULL WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
}

func contarVigentes(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM recetas WHERE usuario_id = $1 AND eliminado_en IS NULL`, id).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestPuntaAPunta_CuentaSistemaSinTope(t *testing.T) {
	p := nuevaPila(t)
	pool := testdb.Pool(t)
	sis, ana := p.registrarCuenta(), p.registrarCuenta()
	sisID := idDeNick(t, pool, sis.nick)
	hacerSistema(t, pool, sisID)
	insertarRecetas(t, pool, sisID, 5000)
	original := p.crearPublica(ana.token, recetaBusqueda("Para la plantilla", nil, nil))

	if r := p.json(http.MethodPost, "/recetas", recetaBusqueda("La 5001", nil, nil), sis.token); r.status != http.StatusCreated {
		t.Fatalf("la 5001: %d %s", r.status, r.cuerpo)
	}
	p.copiarOK(sis.token, original)
	if n := contarVigentes(t, pool, sisID); n != 5002 {
		t.Errorf("vigentes = %d, se esperaba 5002", n)
	}

	// El perfil la muestra como oficial; una cuenta común no.
	if r := p.hacer(http.MethodGet, "/usuarios/"+sis.nick, "", nil, ""); r.status != http.StatusOK ||
		!strings.Contains(string(r.cuerpo), `"esSistema":true`) {
		t.Errorf("perfil de sistema: %d %s", r.status, r.cuerpo)
	}
	if r := p.hacer(http.MethodGet, "/usuarios/"+ana.nick, "", nil, ""); !strings.Contains(string(r.cuerpo), `"esSistema":false`) {
		t.Errorf("perfil común: %d %s", r.status, r.cuerpo)
	}
}

// El tope sale de la columna: una cuenta común con tope_recetas = 3 no pasa de 3.
func TestPuntaAPunta_TopeDeLaCuenta(t *testing.T) {
	p := nuevaPila(t)
	pool := testdb.Pool(t)
	ana := p.registrarCuenta()
	anaID := idDeNick(t, pool, ana.nick)
	var tope int
	if err := pool.QueryRow(t.Context(), `SELECT tope_recetas FROM usuarios WHERE id = $1`, anaID).Scan(&tope); err != nil || tope != 5000 {
		t.Fatalf("tope por defecto = %d, %v", tope, err)
	}
	if _, err := pool.Exec(t.Context(), `UPDATE usuarios SET tope_recetas = 3 WHERE id = $1`, anaID); err != nil {
		t.Fatal(err)
	}
	insertarRecetas(t, pool, anaID, 3)
	r := p.json(http.MethodPost, "/recetas", recetaBusqueda("La 4", nil, nil), ana.token)
	if r.status != http.StatusUnprocessableEntity || !strings.Contains(string(r.cuerpo), "demasiadas_recetas") {
		t.Errorf("la 4: %d %s", r.status, r.cuerpo)
	}
}

func TestPuntaAPunta_CuentaSistemaNoSeBorra(t *testing.T) {
	p := nuevaPila(t)
	pool := testdb.Pool(t)
	sis := p.registrarCuenta()
	sisID := idDeNick(t, pool, sis.nick)
	p.crearPublica(sis.token, recetaBusqueda("Plantilla", nil, nil))
	hacerSistema(t, pool, sisID)

	for _, conservar := range []bool{true, false} {
		r := p.eliminarCuenta(sis.token, contrasenaTest, conservar)
		if r.status != http.StatusForbidden || !strings.Contains(string(r.cuerpo), `"codigo":"cuenta_sistema"`) {
			t.Fatalf("borrar (conservar=%v): %d %s", conservar, r.status, r.cuerpo)
		}
	}
	var eliminada bool
	var sesiones int
	if err := pool.QueryRow(t.Context(), `SELECT eliminado_en IS NOT NULL, (SELECT count(*) FROM sesiones WHERE usuario_id = $1)
		FROM usuarios WHERE id = $1`, sisID).Scan(&eliminada, &sesiones); err != nil {
		t.Fatal(err)
	}
	if eliminada || sesiones == 0 || contarVigentes(t, pool, sisID) != 1 {
		t.Errorf("se tocó la cuenta: eliminada=%v sesiones=%d", eliminada, sesiones)
	}
	if r := p.hacer(http.MethodGet, "/auth/yo", "", nil, sis.token); r.status != http.StatusOK {
		t.Errorf("la sesión dejó de valer: %d", r.status)
	}
}

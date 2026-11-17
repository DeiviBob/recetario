package main

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"recetario/internal/plataforma/db/testdb"
	"recetario/internal/plataforma/sesion"
)

// Criterios de aceptación de la Fase 6 por la API, con todos los módulos reales
// (usuarios, recetas, colecciones) cableados como en main.

type cuenta struct {
	nick, token string
}

func (p *pila) registrarCuenta() cuenta {
	p.t.Helper()
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	nick := "perfil_" + hex.EncodeToString(b)
	body, _ := json.Marshal(map[string]string{"nick": nick, "contrasena": "una contraseña larga"})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/registro", bytes.NewReader(body))
	req.Header.Set("Origin", origenTest)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	p.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		p.t.Fatalf("registro: %d %s", rec.Code, rec.Body)
	}
	for _, c := range rec.Result().Cookies() {
		if c.Name == sesion.NombreCookie {
			return cuenta{nick: nick, token: c.Value}
		}
	}
	p.t.Fatal("el registro no dejó cookie de sesión")
	return cuenta{}
}

func (p *pila) crearPrivada(token, nombre string) recetaResp {
	p.t.Helper()
	r := p.json(http.MethodPost, "/recetas", recetaBusqueda(nombre, nil, nil), token)
	if r.status != http.StatusCreated {
		p.t.Fatalf("crear: %d %s", r.status, r.cuerpo)
	}
	var rec recetaResp
	r.json(p.t, &rec)
	return rec
}

type coleccionResp struct {
	ID          string `json:"id"`
	Nombre      string `json:"nombre"`
	Visibilidad string `json:"visibilidad"`
	Version     int    `json:"version"`
}

func (p *pila) crearColeccion(token, nombre string, publica bool) coleccionResp {
	p.t.Helper()
	r := p.json(http.MethodPost, "/colecciones", map[string]any{"nombre": nombre}, token)
	if r.status != http.StatusCreated {
		p.t.Fatalf("crear colección: %d %s", r.status, r.cuerpo)
	}
	var c coleccionResp
	r.json(p.t, &c)
	if publica {
		r = p.json(http.MethodPut, "/colecciones/"+c.ID, map[string]any{"nombre": nombre, "descripcion": nil, "visibilidad": "publica", "version": c.Version}, token)
		if r.status != http.StatusOK {
			p.t.Fatalf("publicar colección: %d %s", r.status, r.cuerpo)
		}
		r.json(p.t, &c)
	}
	return c
}

func (p *pila) agregarA(token, coleccion, receta string) int {
	p.t.Helper()
	return p.json(http.MethodPost, "/colecciones/"+coleccion+"/recetas", map[string]any{"recetaId": receta}, token).status
}

func TestPuntaAPunta_PerfilSoloLoPublico(t *testing.T) {
	p := nuevaPila(t)
	ana, otro := p.registrarCuenta(), p.registrarCuenta()

	publica := p.crearPublica(ana.token, recetaBusqueda("Chipa de Ana", nil, nil))
	p.crearPrivada(ana.token, "Secreto de Ana")
	colPublica := p.crearColeccion(ana.token, "Para compartir", true)
	p.crearColeccion(ana.token, "Solo mía", false)

	// Perfil, visto por otra persona y sin sesión; con o sin '@' y mayúsculas.
	for _, token := range []string{otro.token, ""} {
		r := p.hacer(http.MethodGet, "/usuarios/@"+strings.ToUpper(ana.nick), "", nil, token)
		if r.status != http.StatusOK {
			t.Fatalf("perfil: %d %s", r.status, r.cuerpo)
		}
		var perfil struct {
			Nick                string `json:"nick"`
			RecetasPublicas     int    `json:"recetasPublicas"`
			ColeccionesPublicas int    `json:"coleccionesPublicas"`
		}
		r.json(t, &perfil)
		if perfil.Nick != ana.nick || perfil.RecetasPublicas != 1 || perfil.ColeccionesPublicas != 1 {
			t.Errorf("perfil = %+v", perfil)
		}

		r = p.hacer(http.MethodGet, "/usuarios/"+ana.nick+"/recetas", "", nil, token)
		var recetas struct {
			Recetas []struct {
				ID     string `json:"id"`
				Nombre string `json:"nombre"`
			} `json:"recetas"`
		}
		r.json(t, &recetas)
		if r.status != http.StatusOK || len(recetas.Recetas) != 1 || recetas.Recetas[0].ID != publica {
			t.Errorf("recetas del perfil: %d %s", r.status, r.cuerpo)
		}

		r = p.hacer(http.MethodGet, "/usuarios/"+ana.nick+"/colecciones", "", nil, token)
		var cols struct {
			Colecciones []coleccionResp `json:"colecciones"`
		}
		r.json(t, &cols)
		if r.status != http.StatusOK || len(cols.Colecciones) != 1 || cols.Colecciones[0].ID != colPublica.ID {
			t.Errorf("colecciones del perfil: %d %s", r.status, r.cuerpo)
		}
	}

	// Su propio perfil también muestra solo lo público.
	r := p.hacer(http.MethodGet, "/usuarios/"+ana.nick+"/recetas", "", nil, ana.token)
	if strings.Contains(string(r.cuerpo), "Secreto") {
		t.Errorf("el perfil propio muestra una privada: %s", r.cuerpo)
	}
}

func TestPuntaAPunta_PerfilInexistente(t *testing.T) {
	p := nuevaPila(t)
	borrado := p.registrarCuenta()
	if _, err := testdb.Pool(t).Exec(t.Context(), `UPDATE usuarios SET eliminado_en = now() WHERE nick = $1`, borrado.nick); err != nil {
		t.Fatal(err)
	}
	for _, nick := range []string{"nadie_registrado", "anonimo", "@anonimo", borrado.nick, "nick.invalido", "ab"} {
		for _, ruta := range []string{"/usuarios/" + nick, "/usuarios/" + nick + "/recetas", "/usuarios/" + nick + "/colecciones"} {
			if r := p.hacer(http.MethodGet, ruta, "", nil, ""); r.status != http.StatusNotFound {
				t.Errorf("%s: %d %s, se esperaba 404", ruta, r.status, r.cuerpo)
			}
		}
	}
}

func TestPuntaAPunta_ColeccionesVisibilidad(t *testing.T) {
	p := nuevaPila(t)
	ana, beto := p.registrarCuenta(), p.registrarCuenta()

	// Beto guarda en su colección una receta pública de Ana; una privada de Ana no puede.
	deAna := p.crearPublica(ana.token, recetaBusqueda("Bechamel de Ana", nil, nil))
	privadaDeAna := p.crearPrivada(ana.token, "Privada de Ana")
	col := p.crearColeccion(beto.token, "Favoritas de Beto", false)
	if s := p.agregarA(beto.token, col.ID, deAna); s != http.StatusCreated {
		t.Fatalf("agregar pública ajena: %d", s)
	}
	if s := p.agregarA(beto.token, col.ID, privadaDeAna.ID); s != http.StatusUnprocessableEntity {
		t.Fatalf("agregar privada ajena: %d, se esperaba 422", s)
	}

	// La colección privada de Beto no existe para Ana.
	if r := p.hacer(http.MethodGet, "/colecciones/"+col.ID, "", nil, ana.token); r.status != http.StatusNotFound {
		t.Errorf("colección privada ajena: %d, se esperaba 404", r.status)
	}

	// Ana pasa su receta a privada: en la colección de Beto queda "no disponible".
	r := p.hacer(http.MethodGet, "/recetas/"+deAna, "", nil, ana.token)
	var rec recetaResp
	r.json(t, &rec)
	if r := p.json(http.MethodPut, "/recetas/"+deAna+"/visibilidad?confirmar=true", map[string]any{"visibilidad": "privada", "version": rec.Version}, ana.token); r.status != http.StatusOK {
		t.Fatalf("hacer privada: %d %s", r.status, r.cuerpo)
	}
	r = p.hacer(http.MethodGet, "/colecciones/"+col.ID+"/recetas", "", nil, beto.token)
	if r.status != http.StatusOK || strings.Contains(string(r.cuerpo), "Bechamel") {
		t.Fatalf("ítems: %d %s", r.status, r.cuerpo)
	}
	var items struct {
		Recetas []map[string]any `json:"recetas"`
	}
	r.json(t, &items)
	if len(items.Recetas) != 1 || items.Recetas[0]["disponible"] != false || items.Recetas[0]["receta"] != nil {
		t.Errorf("ítems = %s, se esperaba uno no disponible sin datos", r.cuerpo)
	}
}

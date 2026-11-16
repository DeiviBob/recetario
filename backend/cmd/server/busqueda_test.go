package main

import (
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"testing"
)

func recetaBusqueda(nombre string, tags, ingredientes []string) map[string]any {
	ings := []any{}
	for _, i := range ingredientes {
		ings = append(ings, map[string]any{"nombre": i})
	}
	if tags == nil {
		tags = []string{}
	}
	return map[string]any{"nombre": nombre, "porcionesBase": 2, "ingredientes": ings, "pasos": []any{},
		"observaciones": []any{}, "fotos": []any{}, "tags": tags}
}

func (p *pila) crearPublica(token string, cuerpo map[string]any) string {
	p.t.Helper()
	r := p.json(http.MethodPost, "/recetas", cuerpo, token)
	var rec recetaResp
	r.json(p.t, &rec)
	if r.status != http.StatusCreated {
		p.t.Fatalf("crear: %d %s", r.status, r.cuerpo)
	}
	if r := p.json(http.MethodPut, "/recetas/"+rec.ID+"/visibilidad", map[string]any{"visibilidad": "publica", "version": rec.Version}, token); r.status != http.StatusOK {
		p.t.Fatalf("publicar: %d %s", r.status, r.cuerpo)
	}
	return rec.ID
}

// Criterios de aceptación de la Fase 5 por la API, con todos los módulos reales.
func TestPuntaAPunta_Busqueda(t *testing.T) {
	p := nuevaPila(t)
	yo := p.registrar()
	guiso := p.crearPublica(yo, recetaBusqueda("Guiso", nil, []string{"Carne", "Tomate"}))
	pizza := p.crearPublica(yo, recetaBusqueda("Pizza", []string{"tomate"}, nil))
	salsa := p.crearPublica(yo, recetaBusqueda("Salsa de tomate", nil, nil))
	tarta := p.crearPublica(yo, recetaBusqueda("Tarta", []string{"limón"}, nil))

	ids := func(ruta string) []string {
		t.Helper()
		r := p.hacer(http.MethodGet, ruta, "", nil, "")
		if r.status != http.StatusOK {
			t.Fatalf("%s: %d %s", ruta, r.status, r.cuerpo)
		}
		var pag struct {
			Recetas []struct {
				ID string `json:"id"`
			} `json:"recetas"`
		}
		r.json(t, &pag)
		var out []string
		for _, x := range pag.Recetas {
			if slices.Contains([]string{guiso, pizza, salsa, tarta}, x.ID) {
				out = append(out, x.ID)
			}
		}
		return out
	}
	if got := ids("/buscar/recetas?q=tomate"); !slices.Equal(got, []string{salsa, pizza, guiso}) {
		t.Fatalf("tomate = %v, se esperaba salsa, pizza, guiso", got)
	}
	for _, q := range []string{"#limon", "#limón", "LIMÓN", "limon"} {
		if got := ids("/buscar/recetas?q=" + url.QueryEscape(q)); !slices.Equal(got, []string{tarta}) {
			t.Errorf("%s = %v", q, got)
		}
	}

	// Mis recetas con la misma lógica (y una privada propia que la pública no ve).
	r := p.json(http.MethodPost, "/recetas", recetaBusqueda("Tomates secos", nil, nil), yo)
	var privada recetaResp
	r.json(t, &privada)
	r = p.hacer(http.MethodGet, "/mis/recetas?q=tomate", "", nil, yo)
	var mias struct {
		Recetas []struct {
			ID          string `json:"id"`
			Visibilidad string `json:"visibilidad"`
		} `json:"recetas"`
		SiguienteCursor *string `json:"siguienteCursor"`
	}
	r.json(t, &mias)
	var orden []string
	for _, x := range mias.Recetas {
		orden = append(orden, x.ID)
	}
	if len(orden) != 4 || orden[2] != pizza || orden[3] != guiso || !slices.Contains(orden[:2], salsa) ||
		!slices.Contains(orden[:2], privada.ID) || mias.SiguienteCursor != nil {
		t.Fatalf("mis recetas tomate = %s", r.cuerpo)
	}
	r = p.hacer(http.MethodGet, "/mis/recetas?tag=Lim%C3%B3n", "", nil, yo)
	if !json.Valid(r.cuerpo) || r.status != http.StatusOK {
		t.Fatalf("tag: %d %s", r.status, r.cuerpo)
	}
	r.json(t, &mias)
	if len(mias.Recetas) != 1 || mias.Recetas[0].ID != tarta {
		t.Fatalf("mis recetas tag limón = %s", r.cuerpo)
	}
	if r := p.hacer(http.MethodGet, "/mis/recetas?q=tomate&tag=x", "", nil, yo); r.status != http.StatusUnprocessableEntity {
		t.Fatalf("q y tag: %d %s", r.status, r.cuerpo)
	}
	if r := p.hacer(http.MethodGet, "/mis/recetas?q=tomate", "", nil, ""); r.status != http.StatusUnauthorized {
		t.Fatalf("sin sesión: %d", r.status)
	}
}

func TestPuntaAPunta_MisRecetasBusquedaCursor(t *testing.T) {
	p := nuevaPila(t)
	yo := p.registrar()
	for range 25 {
		if r := p.json(http.MethodPost, "/recetas", recetaBusqueda("Torta", nil, nil), yo); r.status != http.StatusCreated {
			t.Fatal(r.status)
		}
	}
	var pag struct {
		Recetas         []struct{ ID string } `json:"recetas"`
		SiguienteCursor *string               `json:"siguienteCursor"`
	}
	r := p.hacer(http.MethodGet, "/mis/recetas?q=torta", "", nil, yo)
	r.json(t, &pag)
	if len(pag.Recetas) != 20 || pag.SiguienteCursor == nil {
		t.Fatalf("página 1: %d %v", len(pag.Recetas), pag.SiguienteCursor)
	}
	r = p.hacer(http.MethodGet, "/mis/recetas?q=torta&cursor="+*pag.SiguienteCursor, "", nil, yo)
	r.json(t, &pag)
	if len(pag.Recetas) != 5 || pag.SiguienteCursor != nil {
		t.Fatalf("página 2: %d %v", len(pag.Recetas), pag.SiguienteCursor)
	}
	// Un cursor del listado común no sirve para la búsqueda.
	r = p.hacer(http.MethodGet, "/mis/recetas?limite=1", "", nil, yo)
	r.json(t, &pag)
	if r := p.hacer(http.MethodGet, "/mis/recetas?q=torta&cursor="+*pag.SiguienteCursor, "", nil, yo); r.status != http.StatusBadRequest {
		t.Fatalf("cursor cruzado: %d %s", r.status, r.cuerpo)
	}
}

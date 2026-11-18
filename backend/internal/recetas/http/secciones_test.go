package http_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestSecciones_JSON(t *testing.T) {
	a := nuevaAPI(t)
	yo := a.usuario()

	// Receta sin secciones ni rango: las claves nuevas vienen en null.
	vieja := a.crear(yo, ejemploSpec)
	r := a.hacer(http.MethodGet, "/recetas/"+vieja.ID, "", &yo)
	var crudo struct {
		Ingredientes []map[string]json.RawMessage `json:"ingredientes"`
		Pasos        []map[string]json.RawMessage `json:"pasos"`
	}
	r.json(t, &crudo)
	for _, clave := range []string{"seccion", "cantidadMax", "cantidadMaxEscalada"} {
		if v, ok := crudo.Ingredientes[0][clave]; !ok || string(v) != "null" {
			t.Errorf("ingrediente.%s = %s (presente: %v)", clave, v, ok)
		}
	}
	if v, ok := crudo.Pasos[0]["seccion"]; !ok || string(v) != "null" {
		t.Errorf("paso.seccion = %s (presente: %v)", v, ok)
	}

	cuerpo := `{"nombre": "Tarta", "porcionesBase": 4,
	  "ingredientes": [
	    {"nombre": "Harina", "cantidad": 250, "unidad": "g", "seccion": " Para la masa "},
	    {"nombre": "Leche", "cantidad": 60, "cantidadMax": 70, "unidad": "ml", "seccion": "Para pintar"}],
	  "pasos": [{"texto": "Amasar.", "seccion": "La masa"}, {"texto": "Hornear.", "seccion": ""}],
	  "observaciones": [], "fotos": [], "tags": []}`
	creada := a.crear(yo, cuerpo)
	r = a.hacer(http.MethodGet, "/recetas/"+creada.ID+"?porciones=8", "", &yo)
	var leida struct {
		Ingredientes []struct {
			Seccion             *string  `json:"seccion"`
			CantidadMax         *float64 `json:"cantidadMax"`
			CantidadMaxEscalada *float64 `json:"cantidadMaxEscalada"`
			CantidadMostrada    *string  `json:"cantidadMostrada"`
		} `json:"ingredientes"`
		Pasos []struct {
			Seccion *string `json:"seccion"`
		} `json:"pasos"`
	}
	r.json(t, &leida)
	leche := leida.Ingredientes[1]
	if *leida.Ingredientes[0].Seccion != "Para la masa" || *leche.Seccion != "Para pintar" {
		t.Errorf("secciones: %s", r.cuerpo)
	}
	if *leche.CantidadMax != 70 || *leche.CantidadMaxEscalada != 140 || *leche.CantidadMostrada != "120–140 ml" {
		t.Errorf("rango: %s", r.cuerpo)
	}
	if *leida.Pasos[0].Seccion != "La masa" || leida.Pasos[1].Seccion != nil {
		t.Errorf("pasos: %s", r.cuerpo)
	}
}

func TestSecciones_Validacion(t *testing.T) {
	a := nuevaAPI(t)
	yo := a.usuario()
	pasos := make([]string, 21)
	for i := range pasos {
		pasos[i] = `{"texto": "p", "seccion": "S` + string(rune('a'+i)) + `"}`
	}
	cuerpo := `{"nombre": "Tarta", "porcionesBase": 4,
	  "ingredientes": [{"nombre": "Leche", "cantidad": 70, "cantidadMax": 60, "unidad": "ml",
	    "seccion": "` + strings.Repeat("s", 101) + `"}],
	  "pasos": [` + strings.Join(pasos, ",") + `], "observaciones": [], "fotos": [], "tags": []}`
	r := a.hacer(http.MethodPost, "/recetas", cuerpo, &yo)
	p := r.problema(t)
	if r.status != http.StatusUnprocessableEntity {
		t.Fatalf("%d %s", r.status, r.cuerpo)
	}
	for campo, codigo := range map[string]string{
		"ingredientes[0].cantidadMax": "rango_invalido",
		"ingredientes[0].seccion":     "muy_largo",
		"pasos":                       "demasiadas_secciones",
	} {
		if p.campo(campo) != codigo {
			t.Errorf("%s = %q, se esperaba %q (%s)", campo, p.campo(campo), codigo, r.cuerpo)
		}
	}
}

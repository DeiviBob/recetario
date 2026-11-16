package http_test

import (
	"fmt"
	"net/http"
	"testing"
)

func TestHTTP_Fotos(t *testing.T) {
	a := nuevaAPI(t)
	yo := a.usuario()
	m1, m2 := a.fotos.permitir(yo.id), a.fotos.permitir(yo.id)
	cuerpo := fmt.Sprintf(`{"nombre": "Con fotos", "porcionesBase": 1, "ingredientes": [], "pasos": [],
	  "observaciones": [], "tags": [], "fotos": [{"mediaId": %q, "descripcion": " Terminada "}, {"mediaId": %q}]}`, m2, m1)
	r := a.hacer(http.MethodPost, "/recetas", cuerpo, &yo)
	if r.status != http.StatusCreated {
		t.Fatalf("crear: %d %s", r.status, r.cuerpo)
	}
	var rec struct {
		Fotos []struct {
			ID          string  `json:"id"`
			Orden       int     `json:"orden"`
			MediaID     string  `json:"mediaId"`
			Descripcion *string `json:"descripcion"`
		} `json:"fotos"`
	}
	r.json(t, &rec)
	if len(rec.Fotos) != 2 || rec.Fotos[0].MediaID != m2.String() || rec.Fotos[0].Orden != 0 || rec.Fotos[0].ID == "" ||
		rec.Fotos[0].Descripcion == nil || *rec.Fotos[0].Descripcion != "Terminada" || rec.Fotos[1].Descripcion != nil {
		t.Fatalf("fotos: %s", r.cuerpo)
	}

	r = a.hacer(http.MethodGet, "/mis/recetas", "", &yo)
	var pag struct {
		Recetas []struct {
			Portada *string `json:"portada"`
		} `json:"recetas"`
	}
	r.json(t, &pag)
	if len(pag.Recetas) != 1 || pag.Recetas[0].Portada == nil || *pag.Recetas[0].Portada != m2.String() {
		t.Fatalf("portada: %s", r.cuerpo)
	}

	// Una foto que no es del usuario → 422 en su campo.
	otro := a.usuario()
	r = a.hacer(http.MethodPost, "/recetas", fmt.Sprintf(`{"nombre": "X", "porcionesBase": 1, "ingredientes": [],
	  "pasos": [], "observaciones": [], "tags": [], "fotos": [{"mediaId": %q}]}`, m1), &otro)
	if p := r.problema(t); r.status != http.StatusUnprocessableEntity || p.campo("fotos[0].mediaId") != "foto_invalida" {
		t.Fatalf("ajena: %d %s", r.status, r.cuerpo)
	}
}

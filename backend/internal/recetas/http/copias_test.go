package http_test

import (
	"net/http"
	"strings"
	"testing"
)

// POST /recetas/{id}/copias (Fase 8): forma de la respuesta, errores y que "basadaEn" no
// filtre ids cuando la original deja de verse (R8, ARQUITECTURA §13.4).

type copiaJSON struct {
	ID          string `json:"id"`
	UsuarioID   string `json:"usuarioId"`
	Visibilidad string `json:"visibilidad"`
	Version     int    `json:"version"`
	Nombre      string `json:"nombre"`
	BasadaEn    *struct {
		RecetaID  string `json:"recetaId"`
		UsuarioID string `json:"usuarioId"`
	} `json:"basadaEn"`
	BasadaEnResuelta *struct {
		Disponible bool    `json:"disponible"`
		Nombre     *string `json:"nombre"`
		Autor      *struct {
			Nick string `json:"nick"`
		} `json:"autor"`
	} `json:"basadaEnResuelta"`
}

func TestCopiar_HTTP(t *testing.T) {
	a := nuevaAPI(t)
	autora, yo, otro := a.usuario(), a.usuario(), a.usuario()
	original := a.crear(autora, ejemploSpec)
	privada := a.crear(autora, `{"nombre":"Privada","porcionesBase":1,"ingredientes":[],"pasos":[],"observaciones":[],"tags":[],"fotos":[]}`)
	if r := a.visibilidad(autora, original.ID, original.Version, "publica", ""); r.status != http.StatusOK {
		t.Fatalf("publicar: %d %s", r.status, r.cuerpo)
	}

	r := a.hacer(http.MethodPost, "/recetas/"+original.ID+"/copias", "", &yo)
	if r.status != http.StatusCreated {
		t.Fatalf("copiar: %d %s", r.status, r.cuerpo)
	}
	var c copiaJSON
	r.json(t, &c)
	if c.ID == original.ID || c.UsuarioID != yo.id.String() || c.Visibilidad != "privada" || c.Version != 1 || c.Nombre != "Salsa crema" {
		t.Fatalf("copia: %s", r.cuerpo)
	}
	if c.BasadaEn == nil || c.BasadaEn.RecetaID != original.ID || c.BasadaEn.UsuarioID != autora.id.String() {
		t.Fatalf("basadaEn: %s", r.cuerpo)
	}
	if b := c.BasadaEnResuelta; b == nil || !b.Disponible || b.Nombre == nil || *b.Nombre != "Salsa crema" || b.Autor == nil || b.Autor.Nick != autora.nick {
		t.Fatalf("basadaEnResuelta: %s", r.cuerpo)
	}
	// Una receta que no es copia trae las dos en null.
	if r := a.hacer(http.MethodGet, "/recetas/"+original.ID, "", nil); !strings.Contains(string(r.cuerpo), `"basadaEn":null`) ||
		!strings.Contains(string(r.cuerpo), `"basadaEnResuelta":null`) {
		t.Fatalf("no es copia: %s", r.cuerpo)
	}

	// Errores: sin sesión 401; privada ajena e inexistente 404 (como la lectura).
	if r := a.hacer(http.MethodPost, "/recetas/"+original.ID+"/copias", "", nil); r.status != http.StatusUnauthorized ||
		r.problema(t).Codigo != "no_autenticado" {
		t.Fatalf("sin sesión: %d %s", r.status, r.cuerpo)
	}
	for _, id := range []string{privada.ID, "0190a1b2-0000-7000-8000-00000000abcd"} {
		if r := a.hacer(http.MethodPost, "/recetas/"+id+"/copias", "", &otro); r.status != http.StatusNotFound {
			t.Fatalf("%s: %d %s", id, r.status, r.cuerpo)
		}
	}

	// La autora la pasa a privada: la copia ya no dice de qué receta ni de quién es.
	if r := a.visibilidad(autora, original.ID, original.Version+1, "privada", "?confirmar=true"); r.status != http.StatusOK {
		t.Fatalf("pasar a privada: %d %s", r.status, r.cuerpo)
	}
	r = a.hacer(http.MethodGet, "/recetas/"+c.ID, "", &yo)
	if r.status != http.StatusOK {
		t.Fatalf("leer la copia: %d %s", r.status, r.cuerpo)
	}
	cuerpo := string(r.cuerpo)
	if !strings.Contains(cuerpo, `"basadaEn":null`) || !strings.Contains(cuerpo, `"basadaEnResuelta":{"disponible":false}`) {
		t.Fatalf("no disponible: %s", cuerpo)
	}
	for nombre, id := range map[string]string{"la original": original.ID, "la autora": autora.id.String(), "su nick": autora.nick} {
		if strings.Contains(cuerpo, id) {
			t.Errorf("el cuerpo contiene el id de %s: %s", nombre, cuerpo)
		}
	}
}

package http_test

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"testing"
)

// cuerpoConPaso arma una receta mínima con un paso (para crear o, con version, editar).
func cuerpoConPaso(t *testing.T, nombre, paso string, version int) string {
	t.Helper()
	m := map[string]any{
		"nombre": nombre, "porcionesBase": 2, "ingredientes": []any{}, "observaciones": []any{},
		"fotos": []any{}, "tags": []any{}, "pasos": []any{map[string]any{"texto": paso}},
	}
	if version > 0 {
		m["version"] = version
	}
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func marca(id, texto string) string { return "[[" + id + "|" + texto + "]]" }

type recetaConRefs struct {
	ID                   string   `json:"id"`
	Version              int      `json:"version"`
	Referencias          []string `json:"referencias"`
	ReferenciasResueltas map[string]struct {
		Disponible bool    `json:"disponible"`
		Nombre     *string `json:"nombre"`
	} `json:"referenciasResueltas"`
	Avisos []struct {
		Codigo  string `json:"codigo"`
		Ocultas int    `json:"ocultas"`
		Recetas []struct {
			ID     string `json:"id"`
			Nombre string `json:"nombre"`
		} `json:"recetas"`
	} `json:"avisos"`
}

func (a *api) crearConPaso(quien usuario, nombre, paso string) recetaConRefs {
	a.t.Helper()
	r := a.hacer(http.MethodPost, "/recetas", cuerpoConPaso(a.t, nombre, paso, 0), &quien)
	if r.status != http.StatusCreated {
		a.t.Fatalf("crear %q: %d %s", nombre, r.status, r.cuerpo)
	}
	var rec recetaConRefs
	r.json(a.t, &rec)
	return rec
}

func (a *api) visibilidad(quien usuario, id string, version int, vis, query string) respuesta {
	a.t.Helper()
	return a.hacer(http.MethodPut, "/recetas/"+id+"/visibilidad"+query,
		fmt.Sprintf(`{"visibilidad":%q,"version":%d}`, vis, version), &quien)
}

func TestHTTP_ReferenciasEnElDetalle(t *testing.T) {
	a := nuevaAPI(t)
	yo, otro := a.usuario(), a.usuario()
	bech := a.crearConPaso(otro, "Bechamel", "Roux.")
	if r := a.visibilidad(otro, bech.ID, 1, "publica", ""); r.status != http.StatusOK {
		t.Fatalf("publicar: %d %s", r.status, r.cuerpo)
	}
	salsa := a.crearConPaso(yo, "Salsa crema", "Calentar la "+marca(bech.ID, "bechamel")+".")
	if len(salsa.Referencias) != 1 || salsa.Referencias[0] != bech.ID || len(salsa.Avisos) != 0 {
		t.Fatalf("salsa = %+v", salsa)
	}
	if got := salsa.ReferenciasResueltas[bech.ID]; !got.Disponible || got.Nombre == nil || *got.Nombre != "Bechamel" {
		t.Fatalf("resuelta = %+v", got)
	}

	// Usada en (público: sin sesión también, porque la bechamel es pública; la salsa es privada → no aparece).
	r := a.hacer(http.MethodGet, "/recetas/"+bech.ID+"/usada-en", "", nil)
	if r.status != http.StatusOK || string(r.cuerpo) != `{"recetas":[],"siguienteCursor":null}`+"\n" {
		t.Fatalf("usada-en sin sesión: %d %s", r.status, r.cuerpo)
	}
	r = a.hacer(http.MethodGet, "/recetas/"+bech.ID+"/usada-en", "", &yo)
	var pag struct {
		Recetas []struct {
			ID     string                `json:"id"`
			Nombre string                `json:"nombre"`
			Autor  struct{ Nick string } `json:"autor"`
		} `json:"recetas"`
	}
	r.json(t, &pag)
	if len(pag.Recetas) != 1 || pag.Recetas[0].Nombre != "Salsa crema" || pag.Recetas[0].Autor.Nick != yo.nick {
		t.Fatalf("usada-en: %s", r.cuerpo)
	}

	// La bechamel pasa a privada (con confirmación: la usa una receta de otra persona).
	r = a.visibilidad(otro, bech.ID, 2, "privada", "")
	if r.status != http.StatusConflict || r.problema(t).Codigo != "receta_en_uso" {
		t.Fatalf("privada sin confirmar: %d %s", r.status, r.cuerpo)
	}
	p := r.problema(t)
	if p.Detalle["visibles"] != float64(0) || p.Detalle["ocultas"] != float64(1) {
		t.Fatalf("detalle = %v (la salsa es privada: el dueño de la bechamel no la ve)", p.Detalle)
	}
	if r := a.visibilidad(otro, bech.ID, 2, "privada", "?confirmar=true"); r.status != http.StatusOK {
		t.Fatalf("privada con confirmar: %d %s", r.status, r.cuerpo)
	}

	// En la salsa crema: "no disponible" y sin nombre (R8).
	r = a.hacer(http.MethodGet, "/recetas/"+salsa.ID, "", &yo)
	var leida recetaConRefs
	r.json(t, &leida)
	if got := leida.ReferenciasResueltas[bech.ID]; got.Disponible || got.Nombre != nil {
		t.Fatalf("R8: %s", r.cuerpo)
	}
	var crudo map[string]map[string]map[string]any
	_ = json.Unmarshal(r.cuerpo, &crudo)
	if _, tiene := crudo["referenciasResueltas"][bech.ID]["nombre"]; tiene {
		t.Fatalf("no disponible no lleva la clave nombre: %s", r.cuerpo)
	}
	// Y la bechamel privada da 404 en usada-en para quien no la ve.
	if r := a.hacer(http.MethodGet, "/recetas/"+bech.ID+"/usada-en", "", &yo); r.status != http.StatusNotFound {
		t.Fatalf("usada-en de privada ajena: %d", r.status)
	}
}

func TestHTTP_ReferenciaPropiaEInvalida(t *testing.T) {
	a := nuevaAPI(t)
	yo, otro := a.usuario(), a.usuario()
	d := a.crearConPaso(yo, "Caldo", "Hervir.")
	r := a.hacer(http.MethodPut, "/recetas/"+d.ID, cuerpoConPaso(t, "Caldo", "Usar "+marca(d.ID, "caldo"), 1), &yo)
	if r.status != http.StatusUnprocessableEntity {
		t.Fatalf("autorreferencia: %d %s", r.status, r.cuerpo)
	}
	var p struct {
		Errores []struct{ Campo, Codigo, Ref string } `json:"errores"`
	}
	r.json(t, &p)
	if len(p.Errores) != 1 || p.Errores[0].Campo != "pasos[0].texto" || p.Errores[0].Codigo != "referencia_propia" || p.Errores[0].Ref != d.ID {
		t.Fatalf("errores = %+v", p.Errores)
	}

	privada := a.crearConPaso(otro, "Secreta", "x")
	r = a.hacer(http.MethodPost, "/recetas", cuerpoConPaso(t, "X", marca(privada.ID, "s"), 0), &yo)
	r.json(t, &p)
	if r.status != http.StatusUnprocessableEntity || p.Errores[0].Codigo != "referencia_invalida" || p.Errores[0].Ref != privada.ID {
		t.Fatalf("privada ajena: %d %s", r.status, r.cuerpo)
	}
}

func TestHTTP_CicloConAviso(t *testing.T) {
	a := nuevaAPI(t)
	yo := a.usuario()
	ra := a.crearConPaso(yo, "A", "nada")
	rb := a.crearConPaso(yo, "B", marca(ra.ID, "a"))
	r := a.hacer(http.MethodPut, "/recetas/"+ra.ID, cuerpoConPaso(t, "A", marca(rb.ID, "b"), 1), &yo)
	if r.status != http.StatusOK {
		t.Fatalf("A↔B: %d %s", r.status, r.cuerpo)
	}
	var d recetaConRefs
	r.json(t, &d)
	if len(d.Avisos) != 1 || d.Avisos[0].Codigo != "ciclo_referencias" || len(d.Avisos[0].Recetas) != 3 ||
		d.Avisos[0].Recetas[1].Nombre != "B" {
		t.Fatalf("avisos: %s", r.cuerpo)
	}
	r = a.hacer(http.MethodGet, "/recetas/"+ra.ID, "", &yo)
	r.json(t, &d)
	if len(d.Avisos) != 0 {
		t.Fatalf("GET no trae avisos: %s", r.cuerpo)
	}
}

func TestHTTP_EliminarEnUso(t *testing.T) {
	a := nuevaAPI(t)
	yo := a.usuario()
	bech := a.crearConPaso(yo, "Bechamel", "Roux.")
	salsa := a.crearConPaso(yo, "Salsa crema", marca(bech.ID, "bechamel"))

	r := a.hacer(http.MethodDelete, "/recetas/"+bech.ID, "", &yo)
	if r.status != http.StatusConflict {
		t.Fatalf("borrar en uso: %d %s", r.status, r.cuerpo)
	}
	var p struct {
		Codigo  string `json:"codigo"`
		Detalle struct {
			UsadaEn []struct {
				ID     string `json:"id"`
				Nombre string `json:"nombre"`
			} `json:"usadaEn"`
			Visibles int `json:"visibles"`
			Ocultas  int `json:"ocultas"`
		} `json:"detalle"`
	}
	r.json(t, &p)
	if p.Codigo != "receta_en_uso" || len(p.Detalle.UsadaEn) != 1 || p.Detalle.UsadaEn[0].ID != salsa.ID ||
		p.Detalle.Visibles != 1 || p.Detalle.Ocultas != 0 {
		t.Fatalf("409: %s", r.cuerpo)
	}
	if r := a.hacer(http.MethodDelete, "/recetas/"+bech.ID+"?confirmar=no", "", &yo); r.status != http.StatusBadRequest {
		t.Fatalf("confirmar inválido: %d", r.status)
	}
	if r := a.hacer(http.MethodDelete, "/recetas/"+bech.ID+"?confirmar=true", "", &yo); r.status != http.StatusNoContent {
		t.Fatalf("borrar confirmado: %d %s", r.status, r.cuerpo)
	}
	r = a.hacer(http.MethodGet, "/recetas/"+salsa.ID, "", &yo)
	var d recetaConRefs
	r.json(t, &d)
	if d.ReferenciasResueltas[bech.ID].Disponible {
		t.Fatalf("después de borrar: %s", r.cuerpo)
	}
}

func TestHTTP_Referenciables(t *testing.T) {
	a := nuevaAPI(t)
	yo, otro := a.usuario(), a.usuario()
	// Token: la base de test es compartida y la búsqueda incluye públicas de otros tests.
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	tk := "tk" + hex.EncodeToString(b)
	mia := a.crearConPaso(yo, "Salsa "+tk+" bechamel", "x")
	pub := a.crearConPaso(otro, "Salsa "+tk+" de tomate", "x")
	a.visibilidad(otro, pub.ID, 1, "publica", "")
	a.crearConPaso(otro, "Salsa "+tk+" secreta", "x")
	q := url.QueryEscape("salsa " + tk)

	r := a.hacer(http.MethodGet, "/recetas/referenciables?q="+q, "", &yo)
	var l struct {
		Recetas []struct {
			ID     string                `json:"id"`
			Nombre string                `json:"nombre"`
			Autor  struct{ Nick string } `json:"autor"`
			EsMia  bool                  `json:"esMia"`
		} `json:"recetas"`
	}
	r.json(t, &l)
	if r.status != http.StatusOK || len(l.Recetas) != 2 || l.Recetas[0].ID != mia.ID || !l.Recetas[0].EsMia ||
		l.Recetas[1].ID != pub.ID || l.Recetas[1].EsMia || l.Recetas[1].Autor.Nick != otro.nick {
		t.Fatalf("referenciables: %d %s", r.status, r.cuerpo)
	}
	r = a.hacer(http.MethodGet, "/recetas/referenciables?q="+q+"&excluir="+mia.ID, "", &yo)
	r.json(t, &l)
	if len(l.Recetas) != 1 || l.Recetas[0].ID != pub.ID {
		t.Fatalf("excluir: %s", r.cuerpo)
	}
	if r := a.hacer(http.MethodGet, "/recetas/referenciables?q=salsa", "", nil); r.status != http.StatusUnauthorized {
		t.Fatalf("sin sesión: %d", r.status)
	}
}

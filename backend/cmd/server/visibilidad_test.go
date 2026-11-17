package main

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// Revisión de visibilidad de la Fase 9 (ARQUITECTURA §15): ningún endpoint le devuelve a
// otra persona ni a alguien sin sesión datos de una receta o colección que no puede ver
// (R8: "no disponible", sin nombre ni datos). Recorre todos los GET de la API y las
// escrituras que reciben un id, con todos los módulos reales.

// Marcas únicas: si aparecen en un cuerpo, se filtró algo.
const (
	marcaPrivada   = "zqxsecreto"
	marcaBorrada   = "zqxborrada"
	marcaColPriv   = "zqxcolpriv"
	marcaTextoAna  = "zqxtextoautora" // texto de Ana en [[id|…]]: es de la pública, sí se ve
	contrasenaVisi = "una contraseña larga"
)

type escenarioVisibilidad struct {
	ana, beto       cuenta
	priv, borr      string // recetas de Ana: privada y borrada (era pública)
	pub, copiaPub   string // públicas de Ana: con referencias ocultas y copia de la privada
	caldo           string // pública de Beto que usa la privada de Ana
	fotoPriv        string
	colPriv, colPub string // colecciones de Ana
	colBeto         string
	secretos        []string // lo que nunca puede salir hacia Beto o sin sesión
	idsOcultos      []string // ids de cosas que Beto no ve
}

func armarVisibilidad(t *testing.T, p *pila) escenarioVisibilidad {
	t.Helper()
	e := escenarioVisibilidad{ana: p.registrarCuenta(), beto: p.registrarCuenta()}
	e.caldo = p.crearPublica(e.beto.token, recetaBusqueda("Caldo base", nil, nil))

	e.fotoPriv = p.subirFoto(e.ana.token)
	priv := recetaBusqueda("Pastel "+marcaPrivada, []string{"tag" + marcaPrivada}, []string{"ing" + marcaPrivada})
	priv["pasos"] = []any{map[string]any{"texto": "paso" + marcaPrivada + " con [[" + e.caldo + "|caldo]]"}}
	priv["observaciones"] = []any{map[string]any{"texto": "obs" + marcaPrivada}}
	priv["fotos"] = []any{map[string]any{"mediaId": e.fotoPriv, "descripcion": "desc" + marcaPrivada}}
	e.priv = p.crearConCuerpo(e.ana.token, priv).ID

	e.borr = p.crearPublica(e.ana.token, recetaBusqueda("Torta "+marcaBorrada, []string{"tag" + marcaBorrada}, nil))
	pub := recetaBusqueda("Salsa publica", nil, nil)
	pub["pasos"] = []any{
		map[string]any{"texto": "usa [[" + e.priv + "|" + marcaTextoAna + "]]"},
		map[string]any{"texto": "y [[" + e.borr + "|otra]]"},
	}
	e.pub = p.crearPublica(e.ana.token, pub)

	// Copia propia de la privada, cambiada y publicada: su basadaEn apunta a la privada.
	c := p.copiarOK(e.ana.token, e.priv)
	var actual recetaResp
	p.hacer(http.MethodGet, "/recetas/"+c.ID, "", nil, e.ana.token).json(t, &actual)
	neutra := recetaBusqueda("Copia neutra", nil, nil)
	neutra["version"] = actual.Version
	if r := p.json(http.MethodPut, "/recetas/"+c.ID, neutra, e.ana.token); r.status != http.StatusOK {
		t.Fatalf("editar copia: %d %s", r.status, r.cuerpo)
	}
	p.publicar(e.ana.token, c.ID)
	e.copiaPub = c.ID

	colPriv := p.crearColeccion(e.ana.token, "Colección "+marcaColPriv, false)
	e.colPriv = colPriv.ID
	e.colPub = p.crearColeccion(e.ana.token, "Colección abierta", true).ID
	for _, r := range []string{e.priv, e.borr, e.pub} {
		if s := p.agregarA(e.ana.token, e.colPub, r); s != http.StatusCreated {
			t.Fatalf("agregar a la pública: %d", s)
		}
	}
	if s := p.agregarA(e.ana.token, e.colPriv, e.pub); s != http.StatusCreated {
		t.Fatalf("agregar a la privada: %d", s)
	}
	e.colBeto = p.crearColeccion(e.beto.token, "De Beto", true).ID

	if r := p.hacer(http.MethodDelete, "/recetas/"+e.borr+"?confirmar=true", "", nil, e.ana.token); r.status != http.StatusNoContent {
		t.Fatalf("borrar: %d %s", r.status, r.cuerpo)
	}

	e.secretos = []string{marcaPrivada, marcaBorrada, marcaColPriv, e.fotoPriv}
	e.idsOcultos = []string{e.priv, e.borr, e.colPriv, e.fotoPriv}
	return e
}

// sinFugas falla si el cuerpo contiene algún secreto o id oculto.
func sinFugas(t *testing.T, ruta string, r resp, secretos ...string) {
	t.Helper()
	cuerpo := strings.ToLower(string(r.cuerpo))
	for _, s := range secretos {
		if strings.Contains(cuerpo, strings.ToLower(s)) {
			t.Errorf("%s (%d) filtra %q: %s", ruta, r.status, s, r.cuerpo)
		}
	}
}

func TestVisibilidad_NingunEndpointFiltraLoQueNoSeVe(t *testing.T) {
	p := nuevaPila(t)
	e := armarVisibilidad(t, p)
	todo := append(append([]string{}, e.secretos...), e.idsOcultos...)
	q := url.QueryEscape

	type pedido struct {
		metodo, ruta string
		cuerpo       any
		status       int // esperado
	}
	// Lo que vale igual para Beto y para alguien sin sesión.
	comunes := []pedido{
		{"GET", "/recetas/" + e.priv, nil, 404},
		{"GET", "/recetas/" + e.priv + "?porciones=4", nil, 404},
		{"GET", "/recetas/" + e.borr, nil, 404},
		{"GET", "/recetas/" + e.priv + "/usada-en", nil, 404},
		{"GET", "/recetas/" + e.borr + "/usada-en", nil, 404},
		{"GET", "/media/" + e.fotoPriv + "/miniatura", nil, 404},
		{"GET", "/media/" + e.fotoPriv + "/pantalla", nil, 404},
		{"GET", "/colecciones/" + e.colPriv, nil, 404},
		{"GET", "/colecciones/" + e.colPriv + "/recetas", nil, 404},
		{"GET", "/colecciones/" + e.colPub, nil, 200},
		{"GET", "/colecciones/" + e.colPub + "/recetas", nil, 200},
		{"GET", "/recetas/" + e.pub, nil, 200},
		{"GET", "/recetas/" + e.pub + "?porciones=4", nil, 200},
		{"GET", "/recetas/" + e.copiaPub, nil, 200},
		{"GET", "/recetas/" + e.caldo + "/usada-en", nil, 200},
		{"GET", "/buscar/recetas?q=" + marcaPrivada, nil, 200},
		{"GET", "/buscar/recetas?q=" + q("#tag"+marcaPrivada), nil, 200},
		{"GET", "/buscar/recetas?q=ing" + marcaPrivada, nil, 200},
		{"GET", "/buscar/recetas?q=paso" + marcaPrivada, nil, 200},
		{"GET", "/buscar/recetas?q=" + marcaBorrada, nil, 200},
		{"GET", "/buscar/recetas?q=pastel", nil, 200},
		{"GET", "/usuarios/" + e.ana.nick, nil, 200},
		{"GET", "/usuarios/" + e.ana.nick + "/recetas", nil, 200},
		{"GET", "/usuarios/" + e.ana.nick + "/colecciones", nil, 200},
	}
	// Solo con sesión (Beto).
	deBeto := []pedido{
		{"POST", "/recetas/" + e.priv + "/copias", nil, 404},
		{"POST", "/recetas/" + e.borr + "/copias", nil, 404},
		{"PUT", "/recetas/" + e.priv, recetaBusqueda("x", nil, nil), 404},
		{"PUT", "/recetas/" + e.priv + "/visibilidad", map[string]any{"visibilidad": "publica", "version": 1}, 404},
		{"DELETE", "/recetas/" + e.priv, nil, 404},
		{"GET", "/recetas/referenciables?q=" + marcaPrivada, nil, 200},
		{"GET", "/recetas/referenciables?q=pastel", nil, 200},
		{"GET", "/mis/recetas?q=" + marcaPrivada, nil, 200},
		{"GET", "/mis/recetas?tag=tag" + marcaPrivada, nil, 200},
		{"GET", "/mis/tags?prefijo=tag", nil, 200},
		{"GET", "/mis/colecciones?receta=" + e.priv, nil, 200},
		{"POST", "/colecciones/" + e.colBeto + "/recetas", map[string]any{"recetaId": e.priv}, 422},
		{"POST", "/colecciones/" + e.colBeto + "/recetas", map[string]any{"recetaId": e.borr}, 422},
		{"PUT", "/colecciones/" + e.colPriv, map[string]any{"nombre": "x", "visibilidad": "privada", "version": 1}, 404},
		{"POST", "/colecciones/" + e.colPriv + "/recetas", map[string]any{"recetaId": e.caldo}, 404},
		{"DELETE", "/colecciones/" + e.colPriv, nil, 404},
		{"DELETE", "/colecciones/" + e.colPub + "/recetas/" + e.priv, nil, 403},
		{"PUT", "/colecciones/" + e.colPub + "/orden", map[string]any{"recetaId": e.priv, "posicion": 0}, 403},
		// Beto es dueño del caldo que usa la privada de Ana: el 409 cuenta "ocultas" sin nombrarla.
		{"DELETE", "/recetas/" + e.caldo, nil, 409},
	}

	pedir := func(token string, x pedido) resp {
		if x.cuerpo != nil {
			return p.json(x.metodo, x.ruta, x.cuerpo, token)
		}
		return p.hacer(x.metodo, x.ruta, "", nil, token)
	}
	for _, quien := range []struct{ nombre, token string }{{"beto", e.beto.token}, {"sin sesión", ""}} {
		for _, x := range comunes {
			t.Run(quien.nombre+" "+x.metodo+" "+x.ruta, func(t *testing.T) {
				r := pedir(quien.token, x)
				if r.status != x.status {
					t.Fatalf("status %d, se esperaba %d: %s", r.status, x.status, r.cuerpo)
				}
				sinFugas(t, x.ruta, r, todo...)
			})
		}
	}
	for _, x := range deBeto {
		t.Run("beto "+x.metodo+" "+x.ruta, func(t *testing.T) {
			r := pedir(e.beto.token, x)
			if r.status != x.status {
				t.Fatalf("status %d, se esperaba %d: %s", r.status, x.status, r.cuerpo)
			}
			sinFugas(t, x.ruta, r, todo...)
		})
	}
	// Las escrituras sin sesión no llegan a mirar el id.
	for _, x := range deBeto {
		if x.metodo == "GET" {
			continue
		}
		t.Run("sin sesión "+x.metodo+" "+x.ruta, func(t *testing.T) {
			r := pedir("", x)
			if r.status != http.StatusUnauthorized {
				t.Fatalf("status %d, se esperaba 401: %s", r.status, r.cuerpo)
			}
			sinFugas(t, x.ruta, r, todo...)
		})
	}

	// El texto que Ana escribió en la pública sí se ve (§13.15), con la referencia como no disponible.
	if r := p.hacer(http.MethodGet, "/recetas/"+e.pub, "", nil, e.beto.token); !strings.Contains(string(r.cuerpo), marcaTextoAna) {
		t.Errorf("la pública perdió el texto de la autora: %s", r.cuerpo)
	}
	// Control: Ana sí ve todo lo suyo (si no, el test no probaría nada).
	for _, ruta := range []string{"/recetas/" + e.priv, "/colecciones/" + e.colPriv, "/media/" + e.fotoPriv + "/miniatura"} {
		if r := p.hacer(http.MethodGet, ruta, "", nil, e.ana.token); r.status != http.StatusOK {
			t.Errorf("Ana %s: %d", ruta, r.status)
		}
	}
	// La autora de la pública recibe los ids reales (los necesita para editar, §13.14);
	// Beto, ids de reemplazo con {disponible:false}, en el mismo orden.
	if r := p.hacer(http.MethodGet, "/recetas/"+e.pub, "", nil, e.ana.token); !strings.Contains(string(r.cuerpo), e.priv) || !strings.Contains(string(r.cuerpo), e.borr) {
		t.Errorf("la autora no recibe los ids reales: %s", r.cuerpo)
	}
	var vista struct {
		Referencias          []string                  `json:"referencias"`
		ReferenciasResueltas map[string]map[string]any `json:"referenciasResueltas"`
	}
	p.hacer(http.MethodGet, "/recetas/"+e.pub, "", nil, e.beto.token).json(t, &vista)
	if len(vista.Referencias) != 2 || len(vista.ReferenciasResueltas) != 2 {
		t.Fatalf("referencias para Beto = %+v", vista)
	}
	for _, id := range vista.Referencias {
		if res, ok := vista.ReferenciasResueltas[id]; !ok || res["disponible"] != false || len(res) != 1 {
			t.Errorf("referencia %s = %v, se esperaba solo {disponible:false}", id, res)
		}
	}
	if r := p.hacer(http.MethodGet, "/mis/recetas?q="+marcaPrivada, "", nil, e.ana.token); !strings.Contains(string(r.cuerpo), e.priv) {
		t.Errorf("Ana no encuentra su privada: %s", r.cuerpo)
	}
}

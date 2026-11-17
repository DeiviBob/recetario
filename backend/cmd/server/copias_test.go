package main

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"recetario/internal/plataforma/db/testdb"
)

// Criterios de aceptación de la Fase 8 (copiar receta, ARQUITECTURA §5 "Copia" y §8) por
// la API, con todos los módulos reales: fotos compartidas, limpieza, borrado de cuenta,
// tope y concurrencia.

type copiaResp struct {
	ID          string `json:"id"`
	Visibilidad string `json:"visibilidad"`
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
	Fotos []struct {
		MediaID string `json:"mediaId"`
	} `json:"fotos"`
}

func (p *pila) copiar(token, id string) resp {
	p.t.Helper()
	return p.hacer(http.MethodPost, "/recetas/"+id+"/copias", "", nil, token)
}

func (p *pila) copiarOK(token, id string) copiaResp {
	p.t.Helper()
	r := p.copiar(token, id)
	if r.status != http.StatusCreated {
		p.t.Fatalf("copiar: %d %s", r.status, r.cuerpo)
	}
	var c copiaResp
	r.json(p.t, &c)
	return c
}

func (p *pila) leerCopia(token, id string) (copiaResp, string) {
	p.t.Helper()
	r := p.hacer(http.MethodGet, "/recetas/"+id, "", nil, token)
	if r.status != http.StatusOK {
		p.t.Fatalf("leer %s: %d %s", id, r.status, r.cuerpo)
	}
	var c copiaResp
	r.json(p.t, &c)
	return c, string(r.cuerpo)
}

// envejecerMediaDe deja la media libre del usuario como si llevara más de 24 h sin receta.
func envejecerMediaDe(t *testing.T, usuario uuid.UUID) {
	t.Helper()
	if _, err := testdb.Pool(t).Exec(t.Context(),
		`UPDATE media SET asociado_en = now() - interval '25 hours' WHERE usuario_id = $1 AND receta_id IS NULL`, usuario); err != nil {
		t.Fatal(err)
	}
}

func filasConClave(t *testing.T, mediaID string) int {
	t.Helper()
	var n int
	if err := testdb.Pool(t).QueryRow(t.Context(),
		`SELECT count(*) FROM media WHERE clave_pantalla = (SELECT clave_pantalla FROM media WHERE id = $1)`, mediaID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestPuntaAPunta_CopiaDePublicaAjenaConFotos(t *testing.T) {
	p := nuevaPila(t)
	pool := testdb.Pool(t)
	ctx := t.Context()
	ana, beto := p.registrarCuenta(), p.registrarCuenta()
	anaID, betoID := idDeNick(t, pool, ana.nick), idDeNick(t, pool, beto.nick)
	foto := p.subirFoto(ana.token)
	original := p.crearConCuerpo(ana.token, recetaCon("Tarta de Ana", foto)).ID
	p.publicar(ana.token, original)

	c := p.copiarOK(beto.token, original)
	if c.Visibilidad != "privada" || c.BasadaEn == nil || c.BasadaEn.RecetaID != original || c.BasadaEn.UsuarioID != anaID.String() {
		t.Fatalf("copia: %+v", c)
	}
	if b := c.BasadaEnResuelta; b == nil || !b.Disponible || *b.Nombre != "Tarta de Ana" || b.Autor.Nick != ana.nick {
		t.Fatalf("basadaEnResuelta: %+v", c.BasadaEnResuelta)
	}
	if len(c.Fotos) != 1 || c.Fotos[0].MediaID == foto {
		t.Fatalf("fotos de la copia: %+v", c.Fotos)
	}
	nueva := c.Fotos[0].MediaID
	if filasConClave(t, nueva) != 2 {
		t.Fatalf("la foto de la copia tendría que compartir el archivo con la original")
	}
	// R9: la foto de la copia tiene la visibilidad de la copia (privada de Beto).
	for _, caso := range []struct {
		quien, media string
		status       int
	}{{beto.token, nueva, 200}, {ana.token, nueva, 404}, {"", nueva, 404}, {"", foto, 200}} {
		if s := p.verFoto(caso.quien, caso.media); s != caso.status {
			t.Errorf("ver %s: %d, se esperaba %d", caso.media, s, caso.status)
		}
	}

	// Ana borra su cuenta sin conservar: su foto queda libre y la limpieza borra la fila,
	// pero el archivo sigue (lo usa la copia) y Beto sigue viendo su foto.
	if r := p.eliminarCuenta(ana.token, contrasenaTest, false); r.status != http.StatusNoContent {
		t.Fatalf("eliminar a Ana: %d %s", r.status, r.cuerpo)
	}
	envejecerMediaDe(t, anaID)
	if _, err := p.app.media.LimpiarHuerfanas(ctx); err != nil {
		t.Fatal(err)
	}
	if n := filasConClave(t, nueva); n != 1 {
		t.Fatalf("filas con la clave después de limpiar la original: %d", n)
	}
	if s := p.verFoto(beto.token, nueva); s != http.StatusOK {
		t.Fatalf("la copia perdió su foto: %d", s)
	}

	// "Basada en" no disponible: sin ids de la original ni de Ana en la respuesta.
	leida, cuerpo := p.leerCopia(beto.token, c.ID)
	if leida.BasadaEn != nil || leida.BasadaEnResuelta == nil || leida.BasadaEnResuelta.Disponible ||
		leida.BasadaEnResuelta.Nombre != nil || leida.BasadaEnResuelta.Autor != nil {
		t.Fatalf("basada en no disponible: %s", cuerpo)
	}
	for _, id := range []string{original, anaID.String(), ana.nick, idAnonimo.String()} {
		if strings.Contains(cuerpo, id) {
			t.Errorf("el cuerpo contiene %s: %s", id, cuerpo)
		}
	}
	// En la base sigue la relación, ya anónima (R15).
	var basadaReceta, basadaUsuario uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT basada_en_receta_id, basada_en_usuario_id FROM recetas WHERE id = $1`, c.ID).
		Scan(&basadaReceta, &basadaUsuario); err != nil {
		t.Fatal(err)
	}
	if basadaReceta.String() != original || basadaUsuario != idAnonimo {
		t.Fatalf("basada en (base): %v %v", basadaReceta, basadaUsuario)
	}

	// Beto también borra su cuenta: la última fila se limpia (y con ella los archivos).
	if r := p.eliminarCuenta(beto.token, contrasenaTest, false); r.status != http.StatusNoContent {
		t.Fatalf("eliminar a Beto: %d %s", r.status, r.cuerpo)
	}
	envejecerMediaDe(t, betoID)
	if _, err := p.app.media.LimpiarHuerfanas(ctx); err != nil {
		t.Fatal(err)
	}
	var quedan int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM media WHERE id = ANY($1::uuid[])`, []string{foto, nueva}).Scan(&quedan); err != nil {
		t.Fatal(err)
	}
	if quedan != 0 {
		t.Fatalf("quedaron %d filas de media", quedan)
	}
}

// Con "Sí", la original sigue pública como @anonimo y la copia lo muestra así.
func TestPuntaAPunta_CopiaDeOriginalAnonima(t *testing.T) {
	p := nuevaPila(t)
	ana, beto := p.registrarCuenta(), p.registrarCuenta()
	original := p.crearPublica(ana.token, recetaBusqueda("Chipa de Ana", nil, nil))
	c := p.copiarOK(beto.token, original)
	if r := p.eliminarCuenta(ana.token, contrasenaTest, true); r.status != http.StatusNoContent {
		t.Fatalf("eliminar: %d %s", r.status, r.cuerpo)
	}
	leida, cuerpo := p.leerCopia(beto.token, c.ID)
	if leida.BasadaEn == nil || leida.BasadaEn.UsuarioID != idAnonimo.String() || leida.BasadaEn.RecetaID != original {
		t.Fatalf("basadaEn: %s", cuerpo)
	}
	if b := leida.BasadaEnResuelta; b == nil || !b.Disponible || *b.Nombre != "Chipa de Ana" || b.Autor.Nick != "anonimo" {
		t.Fatalf("basadaEnResuelta: %s", cuerpo)
	}
	// Y se puede copiar la anónima: basadaEn apunta al anónimo.
	if c2 := p.copiarOK(beto.token, original); c2.BasadaEn.UsuarioID != idAnonimo.String() {
		t.Fatalf("copia de la anónima: %+v", c2.BasadaEn)
	}
}

func TestPuntaAPunta_CopiaRespetaElTope(t *testing.T) {
	p := nuevaPila(t)
	pool := testdb.Pool(t)
	ana, beto := p.registrarCuenta(), p.registrarCuenta()
	original := p.crearPublica(ana.token, recetaBusqueda("Para copiar", nil, nil))
	insertarRecetas(t, pool, idDeNick(t, pool, beto.nick), 5000)
	r := p.copiar(beto.token, original)
	if r.status != http.StatusUnprocessableEntity || !strings.Contains(string(r.cuerpo), `"campo":"recetas"`) ||
		!strings.Contains(string(r.cuerpo), "demasiadas_recetas") {
		t.Fatalf("copia con 5000: %d %s", r.status, r.cuerpo)
	}
}

// Copiar (una propia y una ajena) mientras se borra la cuenta: los dos caminos bloquean
// usuario → receta, así que uno espera al otro y no hay deadlock (40P01). -race -count=5.
func TestConcurrencia_CopiarMientrasSeBorraLaCuenta(t *testing.T) {
	p := nuevaPila(t)
	pool := testdb.Pool(t)
	for range corridasConcurrencia {
		ana, beto := p.registrarCuenta(), p.registrarCuenta()
		foto := p.subirFoto(ana.token)
		propia := p.crearConCuerpo(ana.token, recetaCon("Propia de Ana", foto)).ID
		p.publicar(ana.token, propia)

		var borrado, copiaPropia, copiaAjena resp
		enParalelo(
			func() { borrado = p.eliminarCuenta(ana.token, contrasenaTest, false) },
			func() { copiaPropia = p.copiar(ana.token, propia) },
			func() { copiaAjena = p.copiar(beto.token, propia) },
		)
		if borrado.status != http.StatusNoContent {
			t.Fatalf("borrado: %d %s", borrado.status, borrado.cuerpo)
		}
		// La copia propia terminó antes (201, y el borrado se la llevó) o vio la cuenta
		// borrada (401). La de Beto terminó antes (201) o la original ya no está (404).
		if s := copiaPropia.status; s != http.StatusCreated && s != http.StatusUnauthorized {
			t.Errorf("copia propia: %d %s", s, copiaPropia.cuerpo)
		}
		if s := copiaAjena.status; s != http.StatusCreated && s != http.StatusNotFound {
			t.Errorf("copia de Beto: %d %s", s, copiaAjena.cuerpo)
		}
		var vigentes int
		if err := pool.QueryRow(context.Background(),
			`SELECT count(*) FROM recetas WHERE usuario_id = $1 AND eliminado_en IS NULL`, idDeNick(t, pool, ana.nick)).Scan(&vigentes); err != nil {
			t.Fatal(err)
		}
		if vigentes != 0 {
			t.Errorf("quedaron %d recetas vigentes de la cuenta borrada", vigentes)
		}
		if copiaAjena.status == http.StatusCreated {
			var c copiaResp
			copiaAjena.json(t, &c)
			if s := p.verFoto(beto.token, c.Fotos[0].MediaID); s != http.StatusOK {
				t.Errorf("la foto de la copia de Beto: %d", s)
			}
		}
	}
}

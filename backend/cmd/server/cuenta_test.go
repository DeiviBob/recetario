package main

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"recetario/internal/plataforma/db/testdb"
	"recetario/internal/plataforma/sesion"
)

// Criterios de aceptación de la Fase 7 (borrado de cuenta, ARQUITECTURA §9) por la API,
// con todos los módulos reales. Ana borra su cuenta; Beto la referencia y la colecciona.

const contrasenaTest = "una contraseña larga"

var idAnonimo = uuid.MustParse("00000000-0000-7000-8000-000000000000")

func (p *pila) eliminarCuenta(token, contrasena string, conservar bool) resp {
	p.t.Helper()
	return p.json(http.MethodDelete, "/usuarios/yo", map[string]any{"contrasena": contrasena, "conservarPublicas": conservar}, token)
}

// escenarioCuenta es lo que arma armarEscenario: ids de lo que Ana y Beto crearon.
type escenarioCuenta struct {
	ana, beto        cuenta
	anaID            uuid.UUID
	palabra          string // está en el nombre de todas las recetas de Ana (para buscarlas)
	r1, r2, r3       string // R1 pública con foto, R2 privada con foto, R3 pública que usa R2 y la base de Beto
	foto1, foto2     string
	colAna           string // colección pública de Ana
	base, salsa      string // de Beto: base pública (la usa R3), salsa que usa R1 y R3
	colBeto          string // colección de Beto con R1 y R3
	sesionesAnaAntes int
}

func cuerpoConPasos(nombre string, pasos ...string) map[string]any {
	c := recetaBusqueda(nombre, nil, nil)
	ps := []any{}
	for _, t := range pasos {
		ps = append(ps, map[string]any{"texto": t})
	}
	c["pasos"] = ps
	return c
}

func (p *pila) crearConCuerpo(token string, cuerpo map[string]any) recetaResp {
	p.t.Helper()
	r := p.json(http.MethodPost, "/recetas", cuerpo, token)
	if r.status != http.StatusCreated {
		p.t.Fatalf("crear: %d %s", r.status, r.cuerpo)
	}
	var rec recetaResp
	r.json(p.t, &rec)
	return rec
}

func (p *pila) publicar(token, id string) {
	p.t.Helper()
	var rec recetaResp
	p.hacer(http.MethodGet, "/recetas/"+id, "", nil, token).json(p.t, &rec)
	if r := p.json(http.MethodPut, "/recetas/"+id+"/visibilidad", map[string]any{"visibilidad": "publica", "version": rec.Version}, token); r.status != http.StatusOK {
		p.t.Fatalf("publicar: %d %s", r.status, r.cuerpo)
	}
}

func idDeNick(t *testing.T, pool *pgxpool.Pool, nick string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := pool.QueryRow(t.Context(), `SELECT id FROM usuarios WHERE nick = $1`, nick).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func armarEscenario(t *testing.T, p *pila) escenarioCuenta {
	t.Helper()
	pool := testdb.Pool(t)
	e := escenarioCuenta{ana: p.registrarCuenta(), beto: p.registrarCuenta()}
	e.anaID = idDeNick(t, pool, e.ana.nick)
	e.palabra = "zq" + strings.TrimPrefix(e.ana.nick, "perfil_")

	e.base = p.crearPublica(e.beto.token, recetaBusqueda("Base de Beto", nil, nil))

	e.foto1, e.foto2 = p.subirFoto(e.ana.token), p.subirFoto(e.ana.token)
	e.r1 = p.crearConCuerpo(e.ana.token, recetaCon("Bechamel "+e.palabra, e.foto1)).ID
	p.publicar(e.ana.token, e.r1)
	e.r2 = p.crearConCuerpo(e.ana.token, recetaCon("Secreto "+e.palabra, e.foto2)).ID
	e.r3 = p.crearConCuerpo(e.ana.token, cuerpoConPasos("Caldo "+e.palabra,
		"Usar [["+e.r2+"|mi secreto]] y [["+e.base+"|la base]]")).ID
	p.publicar(e.ana.token, e.r3)
	e.colAna = p.crearColeccion(e.ana.token, "Pública de Ana", true).ID
	if s := p.agregarA(e.ana.token, e.colAna, e.r1); s != http.StatusCreated {
		t.Fatalf("agregar a la colección de Ana: %d", s)
	}

	e.salsa = p.crearConCuerpo(e.beto.token, cuerpoConPasos("Salsa de Beto",
		"Con [["+e.r1+"|bechamel]] y [["+e.r3+"|caldo]]")).ID
	e.colBeto = p.crearColeccion(e.beto.token, "Favoritas de Beto", false).ID
	for _, r := range []string{e.r1, e.r3} {
		if s := p.agregarA(e.beto.token, e.colBeto, r); s != http.StatusCreated {
			t.Fatalf("agregar a la colección de Beto: %d", s)
		}
	}
	// La salsa de Beto es "basada en" R1 de Ana (por SQL: su contenido no es una copia; las copias
	// reales por la API están en copias_test.go).
	if _, err := pool.Exec(t.Context(), `UPDATE recetas SET basada_en_receta_id = $1, basada_en_usuario_id = $2 WHERE id = $3`,
		e.r1, e.anaID, e.salsa); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM sesiones WHERE usuario_id = $1`, e.anaID).Scan(&e.sesionesAnaAntes); err != nil {
		t.Fatal(err)
	}
	return e
}

type detalleReceta struct {
	Autor struct {
		Nick string `json:"nick"`
	} `json:"autor"`
	BasadaEn *struct {
		RecetaID  string `json:"recetaId"`
		UsuarioID string `json:"usuarioId"`
	} `json:"basadaEn"`
	ReferenciasResueltas map[string]struct {
		Disponible bool    `json:"disponible"`
		Nombre     *string `json:"nombre"`
	} `json:"referenciasResueltas"`
}

func (p *pila) detalle(token, id string) (int, detalleReceta, string) {
	p.t.Helper()
	r := p.hacer(http.MethodGet, "/recetas/"+id, "", nil, token)
	var d detalleReceta
	if r.status == http.StatusOK {
		r.json(p.t, &d)
	}
	return r.status, d, string(r.cuerpo)
}

type itemsColeccion struct {
	Recetas []struct {
		Disponible bool    `json:"disponible"`
		RecetaID   *string `json:"recetaId"`
		Receta     *struct {
			ID    string `json:"id"`
			Autor struct {
				Nick string `json:"nick"`
			} `json:"autor"`
		} `json:"receta"`
	} `json:"recetas"`
}

func (p *pila) buscarIDs(q string) map[string]string {
	p.t.Helper()
	r := p.hacer(http.MethodGet, "/buscar/recetas?q="+url.QueryEscape(q), "", nil, "")
	if r.status != http.StatusOK {
		p.t.Fatalf("buscar: %d %s", r.status, r.cuerpo)
	}
	var pag struct {
		Recetas []struct {
			ID    string `json:"id"`
			Autor struct {
				Nick string `json:"nick"`
			} `json:"autor"`
		} `json:"recetas"`
	}
	r.json(p.t, &pag)
	out := map[string]string{}
	for _, x := range pag.Recetas {
		out[x.ID] = x.Autor.Nick
	}
	return out
}

func (p *pila) usadaEnNicks(token, id string) map[string]string {
	p.t.Helper()
	r := p.hacer(http.MethodGet, "/recetas/"+id+"/usada-en", "", nil, token)
	var pag struct {
		Recetas []struct {
			ID    string `json:"id"`
			Autor struct {
				Nick string `json:"nick"`
			} `json:"autor"`
		} `json:"recetas"`
	}
	r.json(p.t, &pag)
	out := map[string]string{}
	for _, x := range pag.Recetas {
		out[x.ID] = x.Autor.Nick
	}
	return out
}

// verificarCuentaCerrada: lo que vale igual con "Sí" y con "No".
func verificarCuentaCerrada(t *testing.T, p *pila, e escenarioCuenta) {
	t.Helper()
	pool := testdb.Pool(t)
	ctx := t.Context()
	if r := p.hacer(http.MethodGet, "/auth/yo", "", nil, e.ana.token); r.status != http.StatusUnauthorized {
		t.Errorf("la sesión de Ana sigue valiendo: %d", r.status)
	}
	if r := p.json(http.MethodPost, "/auth/ingreso", map[string]string{"nick": e.ana.nick, "contrasena": contrasenaTest}, ""); r.status != http.StatusUnauthorized {
		t.Errorf("Ana pudo ingresar: %d %s", r.status, r.cuerpo)
	}
	if r := p.json(http.MethodPost, "/auth/registro", map[string]string{"nick": e.ana.nick, "contrasena": contrasenaTest}, ""); r.status != http.StatusConflict {
		t.Errorf("el nick de Ana se pudo volver a registrar: %d %s", r.status, r.cuerpo)
	}
	for _, ruta := range []string{"/usuarios/" + e.ana.nick, "/usuarios/anonimo", "/colecciones/" + e.colAna} {
		if r := p.hacer(http.MethodGet, ruta, "", nil, e.beto.token); r.status != http.StatusNotFound {
			t.Errorf("%s: %d, se esperaba 404", ruta, r.status)
		}
	}
	if s, _, _ := p.detalle(e.beto.token, e.r2); s != http.StatusNotFound {
		t.Errorf("la privada de Ana: %d, se esperaba 404", s)
	}
	if s := p.verFoto(e.beto.token, e.foto2); s != http.StatusNotFound {
		t.Errorf("foto de la privada: %d, se esperaba 404", s)
	}
	var sesiones, vigentesDeAna, coleccionesVigentes int
	var hash *string
	if err := pool.QueryRow(ctx, `SELECT
	    (SELECT count(*) FROM sesiones WHERE usuario_id = $1),
	    (SELECT count(*) FROM recetas WHERE usuario_id = $1 AND eliminado_en IS NULL),
	    (SELECT count(*) FROM colecciones WHERE usuario_id = $1 AND eliminado_en IS NULL),
	    (SELECT password_hash FROM usuarios WHERE id = $1)`, e.anaID).Scan(&sesiones, &vigentesDeAna, &coleccionesVigentes, &hash); err != nil {
		t.Fatal(err)
	}
	if sesiones != 0 || vigentesDeAna != 0 || coleccionesVigentes != 0 || hash != nil {
		t.Errorf("quedaron sesiones=%d recetas=%d colecciones=%d hash=%v", sesiones, vigentesDeAna, coleccionesVigentes, hash)
	}
	// La foto de la privada quedó liberada: la limpieza la borra a las 24 h.
	var recetaFoto2 *uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT receta_id FROM media WHERE id = $1`, e.foto2).Scan(&recetaFoto2); err != nil {
		t.Fatal(err)
	}
	if recetaFoto2 != nil {
		t.Errorf("la foto de la privada sigue asociada a %v", recetaFoto2)
	}
	// R15: la copia de Beto ya no apunta a Ana (también con "No"). En la base, siempre;
	// en la respuesta, basadaEn solo viene si Beto ve R1 (con "Sí"; con "No" es null, §13.4).
	var basadaUsuario uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT basada_en_usuario_id FROM recetas WHERE id = $1`, e.salsa).Scan(&basadaUsuario); err != nil {
		t.Fatal(err)
	}
	if basadaUsuario != idAnonimo {
		t.Errorf("basada_en_usuario_id = %v, se esperaba el anónimo", basadaUsuario)
	}
	_, salsa, cuerpoSalsa := p.detalle(e.beto.token, e.salsa)
	if salsa.BasadaEn != nil && salsa.BasadaEn.UsuarioID != idAnonimo.String() {
		t.Errorf("basadaEn = %+v, se esperaba el anónimo", salsa.BasadaEn)
	}
	if strings.Contains(cuerpoSalsa, e.anaID.String()) {
		t.Errorf("la copia todavía muestra el id de la cuenta borrada: %s", cuerpoSalsa)
	}
}

func TestPuntaAPunta_EliminarCuentaConservandoPublicas(t *testing.T) {
	p := nuevaPila(t)
	e := armarEscenario(t, p)
	pool := testdb.Pool(t)

	r := p.eliminarCuenta(e.ana.token, contrasenaTest, true)
	if r.status != http.StatusNoContent {
		t.Fatalf("eliminar: %d %s", r.status, r.cuerpo)
	}
	if c := r.cookie(sesion.NombreCookie); c == nil || c.MaxAge >= 0 {
		t.Errorf("la respuesta no borra la cookie: %+v", c)
	}
	verificarCuentaCerrada(t, p, e)

	// Sus públicas siguen, con autor @anonimo, para Beto y sin sesión.
	for _, token := range []string{e.beto.token, ""} {
		if s, d, cuerpo := p.detalle(token, e.r1); s != http.StatusOK || d.Autor.Nick != "anonimo" {
			t.Errorf("R1: %d %s", s, cuerpo)
		}
	}
	// R3 sigue; su referencia a la privada de Ana queda "no disponible" sin nombre.
	s, r3, cuerpo := p.detalle(e.beto.token, e.r3)
	if s != http.StatusOK || r3.ReferenciasResueltas[e.r2].Disponible || r3.ReferenciasResueltas[e.r2].Nombre != nil ||
		!r3.ReferenciasResueltas[e.base].Disponible || strings.Contains(cuerpo, "Secreto") {
		t.Errorf("R3: %d %s", s, cuerpo)
	}
	// La salsa de Beto sigue enlazando a R1 y R3.
	_, salsa, _ := p.detalle(e.beto.token, e.salsa)
	if !salsa.ReferenciasResueltas[e.r1].Disponible || !salsa.ReferenciasResueltas[e.r3].Disponible {
		t.Errorf("referencias de la salsa: %+v", salsa.ReferenciasResueltas)
	}
	// La colección de Beto las muestra con @anonimo.
	var items itemsColeccion
	p.hacer(http.MethodGet, "/colecciones/"+e.colBeto+"/recetas", "", nil, e.beto.token).json(t, &items)
	if len(items.Recetas) != 2 {
		t.Fatalf("ítems: %+v", items)
	}
	for _, it := range items.Recetas {
		if !it.Disponible || it.Receta == nil || it.Receta.Autor.Nick != "anonimo" {
			t.Errorf("ítem: %+v", it)
		}
	}
	// Búsqueda: R1 y R3 con @anonimo; R2 no.
	encontradas := p.buscarIDs(e.palabra)
	if encontradas[e.r1] != "anonimo" || encontradas[e.r3] != "anonimo" || len(encontradas) != 2 {
		t.Errorf("búsqueda: %v", encontradas)
	}
	// "Usada en" de la base de Beto sigue listando R3 (de @anonimo); la de R1, la salsa de Beto.
	if usan := p.usadaEnNicks("", e.base); usan[e.r3] != "anonimo" {
		t.Errorf("usada en de la base: %v", usan)
	}
	if usan := p.usadaEnNicks(e.beto.token, e.r1); usan[e.salsa] != e.beto.nick {
		t.Errorf("usada en de R1: %v", usan)
	}
	// La foto de la pública se sigue sirviendo y su media es del anónimo.
	if s := p.verFoto("", e.foto1); s != http.StatusOK {
		t.Errorf("foto de la pública: %d", s)
	}
	var duenoFoto1 uuid.UUID
	if err := pool.QueryRow(t.Context(), `SELECT usuario_id FROM media WHERE id = $1`, e.foto1).Scan(&duenoFoto1); err != nil {
		t.Fatal(err)
	}
	if duenoFoto1 != idAnonimo {
		t.Errorf("dueño de la foto conservada = %v", duenoFoto1)
	}
	// Anonimizar no las mueve en la búsqueda (más nueva primero): actualizada_en y version no cambian.
	var version int
	if err := pool.QueryRow(t.Context(), `SELECT version FROM recetas WHERE id = $1`, e.r1).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != 2 { // 1 al crear + 1 al publicar
		t.Errorf("version de R1 = %d, se esperaba 2", version)
	}
}

func TestPuntaAPunta_EliminarCuentaSinConservar(t *testing.T) {
	p := nuevaPila(t)
	e := armarEscenario(t, p)

	if r := p.eliminarCuenta(e.ana.token, contrasenaTest, false); r.status != http.StatusNoContent {
		t.Fatalf("eliminar: %d %s", r.status, r.cuerpo)
	}
	verificarCuentaCerrada(t, p, e)

	for _, id := range []string{e.r1, e.r3} {
		if s, _, _ := p.detalle("", id); s != http.StatusNotFound {
			t.Errorf("receta pública de Ana: %d, se esperaba 404", s)
		}
	}
	_, salsa, cuerpo := p.detalle(e.beto.token, e.salsa)
	if salsa.ReferenciasResueltas[e.r1].Disponible || salsa.ReferenciasResueltas[e.r3].Disponible ||
		strings.Contains(cuerpo, "Bechamel "+e.palabra) {
		t.Errorf("referencias de la salsa: %s", cuerpo)
	}
	// En la colección de Beto quedan "no disponible"; Beto (dueño) recibe el id para quitarlas.
	var items itemsColeccion
	r := p.hacer(http.MethodGet, "/colecciones/"+e.colBeto+"/recetas", "", nil, e.beto.token)
	r.json(t, &items)
	if len(items.Recetas) != 2 || strings.Contains(string(r.cuerpo), e.palabra) {
		t.Fatalf("ítems: %s", r.cuerpo)
	}
	for _, it := range items.Recetas {
		if it.Disponible || it.Receta != nil || it.RecetaID == nil {
			t.Errorf("ítem: %+v", it)
		}
	}
	if encontradas := p.buscarIDs(e.palabra); len(encontradas) != 0 {
		t.Errorf("búsqueda: %v", encontradas)
	}
	if usan := p.usadaEnNicks("", e.base); len(usan) != 0 {
		t.Errorf("usada en de la base: %v", usan)
	}
	if s := p.verFoto("", e.foto1); s != http.StatusNotFound {
		t.Errorf("foto de la pública: %d, se esperaba 404", s)
	}
	var asociadas int
	if err := testdb.Pool(t).QueryRow(t.Context(), `SELECT count(*) FROM media WHERE usuario_id = $1 AND receta_id IS NOT NULL`, e.anaID).Scan(&asociadas); err != nil {
		t.Fatal(err)
	}
	if asociadas != 0 {
		t.Errorf("quedaron %d fotos asociadas", asociadas)
	}
}

func TestPuntaAPunta_EliminarCuentaErrores(t *testing.T) {
	p := nuevaPila(t)
	ana := p.registrarCuenta()

	if r := p.eliminarCuenta("", contrasenaTest, true); r.status != http.StatusUnauthorized {
		t.Errorf("sin sesión: %d", r.status)
	}
	r := p.eliminarCuenta(ana.token, "otra contraseña", true)
	var prob struct {
		Codigo string `json:"codigo"`
	}
	r.json(t, &prob)
	if r.status != http.StatusForbidden || prob.Codigo != "contrasena_incorrecta" {
		t.Errorf("contraseña incorrecta: %d %s", r.status, r.cuerpo)
	}
	if r := p.json(http.MethodDelete, "/usuarios/yo", map[string]any{"contrasena": contrasenaTest}, ana.token); r.status != http.StatusBadRequest {
		t.Errorf("sin conservarPublicas: %d %s", r.status, r.cuerpo)
	}
	// Nada cambió: la sesión sigue valiendo.
	if r := p.hacer(http.MethodGet, "/auth/yo", "", nil, ana.token); r.status != http.StatusOK {
		t.Errorf("después de los errores la sesión no vale: %d", r.status)
	}
	if r := p.eliminarCuenta(ana.token, contrasenaTest, true); r.status != http.StatusNoContent {
		t.Fatalf("eliminar: %d %s", r.status, r.cuerpo)
	}
	// Otra vez con la misma cookie: la sesión ya no existe.
	if r := p.eliminarCuenta(ana.token, contrasenaTest, true); r.status != http.StatusUnauthorized {
		t.Errorf("segunda vez: %d", r.status)
	}
}

// Si un paso no puede terminar (acá, una receta de Ana bloqueada por otra transacción),
// rollback completo y 503 tiempo_agotado: la cuenta queda como estaba.
func TestPuntaAPunta_EliminarCuentaBloqueadaNoCambiaNada(t *testing.T) {
	p := nuevaPila(t)
	p.app.usuarios.UsarPlazoBloqueo(200 * time.Millisecond)
	e := armarEscenario(t, p)
	pool := testdb.Pool(t)
	ctx := t.Context()

	type foto struct {
		usuario uuid.UUID
		receta  *uuid.UUID
	}
	estado := func() (string, foto) {
		t.Helper()
		var s string
		if err := pool.QueryRow(ctx, `SELECT json_build_object(
		    'recetas', (SELECT json_agg(json_build_array(id, usuario_id, visibilidad, eliminado_en, version) ORDER BY id) FROM recetas WHERE usuario_id = $1),
		    'colecciones', (SELECT json_agg(json_build_array(id, eliminado_en) ORDER BY id) FROM colecciones WHERE usuario_id = $1),
		    'media', (SELECT json_agg(json_build_array(id, usuario_id, receta_id, asociado_en) ORDER BY id) FROM media WHERE usuario_id = $1),
		    'sesiones', (SELECT count(*) FROM sesiones WHERE usuario_id = $1),
		    'usuario', (SELECT json_build_array(password_hash IS NOT NULL, eliminado_en) FROM usuarios WHERE id = $1),
		    'basada', (SELECT json_agg(basada_en_usuario_id) FROM recetas WHERE id = $2))::text`, e.anaID, e.salsa).Scan(&s); err != nil {
			t.Fatal(err)
		}
		var f foto
		if err := pool.QueryRow(ctx, `SELECT usuario_id, receta_id FROM media WHERE id = $1`, e.foto1).Scan(&f.usuario, &f.receta); err != nil {
			t.Fatal(err)
		}
		return s, f
	}
	antes, fotoAntes := estado()

	bloqueo, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = bloqueo.Rollback(context.WithoutCancel(ctx)) }()
	if _, err := bloqueo.Exec(ctx, `SELECT 1 FROM recetas WHERE id = $1 FOR UPDATE`, e.r3); err != nil {
		t.Fatal(err)
	}

	r := p.eliminarCuenta(e.ana.token, contrasenaTest, true)
	var prob struct {
		Codigo string `json:"codigo"`
	}
	r.json(t, &prob)
	if r.status != http.StatusServiceUnavailable || prob.Codigo != "tiempo_agotado" {
		t.Fatalf("eliminar con una receta bloqueada: %d %s", r.status, r.cuerpo)
	}
	if err := bloqueo.Rollback(ctx); err != nil {
		t.Fatal(err)
	}

	despues, fotoDespues := estado()
	if antes != despues {
		t.Errorf("cambió el estado:\nantes   %s\ndespués %s", antes, despues)
	}
	if fotoDespues.usuario != e.anaID || fotoDespues.receta == nil || fotoAntes.receta == nil || *fotoDespues.receta != *fotoAntes.receta {
		t.Errorf("la foto cambió: %+v", fotoDespues)
	}
	if r := p.hacer(http.MethodGet, "/auth/yo", "", nil, e.ana.token); r.status != http.StatusOK {
		t.Errorf("la cookie de Ana dejó de valer: %d", r.status)
	}
	if r := p.json(http.MethodPost, "/auth/ingreso", map[string]string{"nick": e.ana.nick, "contrasena": contrasenaTest}, ""); r.status != http.StatusOK {
		t.Errorf("Ana no puede ingresar: %d %s", r.status, r.cuerpo)
	}
	// Sin el bloqueo, el mismo pedido funciona.
	if r := p.eliminarCuenta(e.ana.token, contrasenaTest, true); r.status != http.StatusNoContent {
		t.Errorf("eliminar sin bloqueo: %d %s", r.status, r.cuerpo)
	}
}

// cookie devuelve la cookie con ese nombre de la respuesta, si vino.
func (r resp) cookie(nombre string) *http.Cookie {
	for _, c := range r.cookies {
		if c.Name == nombre {
			return c
		}
	}
	return nil
}

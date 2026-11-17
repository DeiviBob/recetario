package main

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"recetario/internal/plataforma/config"
	"recetario/internal/plataforma/db/testdb"
	"recetario/internal/plataforma/sesion"
	"recetario/internal/usuarios"
)

// Prueba de punta a punta de la Fase 4 con todos los módulos reales (usuarios,
// recetas, media) cableados como en main, contra Postgres real.

const origenTest = "http://localhost:5173"

type pila struct {
	t       *testing.T
	handler http.Handler
	app     app
}

func nuevaPila(t *testing.T) *pila {
	t.Helper()
	cfg := config.Config{
		Entorno:             config.EntornoDev,
		OrigenesPermitidos:  []string{origenTest},
		LimitesDesactivados: true,
		MediaDir:            t.TempDir(),
		MediaMemoriaBytes:   64 << 20,
	}
	argonTest := usuarios.ParamsArgon2{MemoriaKiB: 64, Iteraciones: 1, Paralelismo: 1}
	a, err := armar(cfg, testdb.Pool(t), slog.New(slog.DiscardHandler), argonTest)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.cerrar() })
	return &pila{t: t, handler: a.handler, app: a}
}

type resp struct {
	status  int
	cuerpo  []byte
	cookies []*http.Cookie
	headers http.Header
}

func (r resp) json(t *testing.T, v any) {
	t.Helper()
	if err := json.Unmarshal(r.cuerpo, v); err != nil {
		t.Fatalf("json (%d): %s", r.status, r.cuerpo)
	}
}

func (p *pila) hacer(metodo, ruta, tipo string, cuerpo io.Reader, sesionToken string) resp {
	p.t.Helper()
	req := httptest.NewRequest(metodo, "/api/v1"+ruta, cuerpo)
	req.Header.Set("Origin", origenTest)
	if tipo != "" {
		req.Header.Set("Content-Type", tipo)
	}
	if sesionToken != "" {
		req.AddCookie(&http.Cookie{Name: sesion.NombreCookie, Value: sesionToken})
	}
	rec := httptest.NewRecorder()
	p.handler.ServeHTTP(rec, req)
	b, _ := io.ReadAll(rec.Result().Body)
	return resp{status: rec.Code, cuerpo: b, cookies: rec.Result().Cookies(), headers: rec.Result().Header}
}

func (p *pila) json(metodo, ruta string, cuerpo any, token string) resp {
	p.t.Helper()
	b, _ := json.Marshal(cuerpo)
	return p.hacer(metodo, ruta, "application/json", bytes.NewReader(b), token)
}

// registrar crea una cuenta por la API y devuelve el token de sesión de la cookie.
func (p *pila) registrar() string {
	p.t.Helper()
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	body, _ := json.Marshal(map[string]string{"nick": "e2e_" + hex.EncodeToString(b), "contrasena": "una contraseña larga"})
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
			return c.Value
		}
	}
	p.t.Fatal("el registro no dejó cookie de sesión")
	return ""
}

func (p *pila) subirFoto(token string) string {
	p.t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 800, 600))
	draw.Draw(img, img.Bounds(), &image.Uniform{C: color.RGBA{R: 220, G: 120, A: 255}}, image.Point{}, draw.Src)
	var jpg bytes.Buffer
	_ = jpeg.Encode(&jpg, img, nil)
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	parte, _ := w.CreateFormFile("archivo", "IMG_0001.HEIC") // el nombre no importa: se mira el contenido
	_, _ = parte.Write(jpg.Bytes())
	_ = w.Close()
	r := p.hacer(http.MethodPost, "/media", w.FormDataContentType(), &b, token)
	if r.status != http.StatusCreated {
		p.t.Fatalf("subir: %d %s", r.status, r.cuerpo)
	}
	var m struct {
		MediaID string `json:"mediaId"`
	}
	r.json(p.t, &m)
	return m.MediaID
}

type recetaResp struct {
	ID      string `json:"id"`
	Version int    `json:"version"`
	Fotos   []struct {
		MediaID string `json:"mediaId"`
		Orden   int    `json:"orden"`
	} `json:"fotos"`
}

func recetaCon(nombre string, mediaIDs ...string) map[string]any {
	fotos := []any{}
	for _, id := range mediaIDs {
		fotos = append(fotos, map[string]any{"mediaId": id, "descripcion": "Terminada"})
	}
	return map[string]any{
		"nombre": nombre, "porcionesBase": 2, "ingredientes": []any{}, "pasos": []any{},
		"observaciones": []any{}, "tags": []any{}, "fotos": fotos,
	}
}

func (p *pila) verFoto(token, mediaID string) int {
	p.t.Helper()
	return p.hacer(http.MethodGet, "/media/"+mediaID+"/miniatura", "", nil, token).status
}

func TestPuntaAPunta_FotosConLaVisibilidadDeLaReceta(t *testing.T) {
	p := nuevaPila(t)
	duena, otro := p.registrar(), p.registrar()

	foto := p.subirFoto(duena)
	r := p.json(http.MethodPost, "/recetas", recetaCon("Tarta con foto", foto), duena)
	if r.status != http.StatusCreated {
		t.Fatalf("crear: %d %s", r.status, r.cuerpo)
	}
	var rec recetaResp
	r.json(t, &rec)
	if len(rec.Fotos) != 1 || rec.Fotos[0].MediaID != foto {
		t.Fatalf("fotos = %s", r.cuerpo)
	}

	// Aceptación: una foto de una receta privada da 404 para otro usuario (y sin sesión).
	if s := p.verFoto(duena, foto); s != http.StatusOK {
		t.Fatalf("la dueña: %d", s)
	}
	if s := p.verFoto(otro, foto); s != http.StatusNotFound {
		t.Fatalf("otro usuario, receta privada: %d", s)
	}
	if s := p.verFoto("", foto); s != http.StatusNotFound {
		t.Fatalf("sin sesión, receta privada: %d", s)
	}

	// Pública → la ve cualquiera; vuelve a privada → 404 otra vez.
	r = p.json(http.MethodPut, "/recetas/"+rec.ID+"/visibilidad", map[string]any{"visibilidad": "publica", "version": rec.Version}, duena)
	r.json(t, &rec)
	if s := p.verFoto(otro, foto); s != http.StatusOK {
		t.Fatalf("pública: %d %s", s, r.cuerpo)
	}
	if s := p.verFoto("", foto); s != http.StatusOK {
		t.Fatalf("pública sin sesión: %d", s)
	}
	r = p.json(http.MethodPut, "/recetas/"+rec.ID+"/visibilidad", map[string]any{"visibilidad": "privada", "version": rec.Version}, duena)
	r.json(t, &rec)
	if s := p.verFoto(otro, foto); s != http.StatusNotFound {
		t.Fatalf("de nuevo privada: %d", s)
	}

	// Otro usuario no puede usar la foto ajena en su receta.
	r = p.json(http.MethodPost, "/recetas", recetaCon("Robada", foto), otro)
	if r.status != http.StatusUnprocessableEntity || !strings.Contains(string(r.cuerpo), `"fotos[0].mediaId"`) ||
		!strings.Contains(string(r.cuerpo), "foto_invalida") {
		t.Fatalf("foto ajena: %d %s", r.status, r.cuerpo)
	}

	// Aceptación: la portada aparece en las tarjetas (GET /mis/recetas).
	p.json(http.MethodPost, "/recetas", recetaCon("Sin foto"), duena)
	r = p.hacer(http.MethodGet, "/mis/recetas", "", nil, duena)
	var lista struct {
		Recetas []struct {
			Nombre  string  `json:"nombre"`
			Portada *string `json:"portada"`
		} `json:"recetas"`
	}
	r.json(t, &lista)
	portadas := map[string]*string{}
	for _, x := range lista.Recetas {
		portadas[x.Nombre] = x.Portada
	}
	if portadas["Tarta con foto"] == nil || *portadas["Tarta con foto"] != foto || portadas["Sin foto"] != nil {
		t.Fatalf("portadas: %s", r.cuerpo)
	}

	// Receta borrada → su foto ya no se sirve, ni a la dueña.
	if r := p.hacer(http.MethodDelete, "/recetas/"+rec.ID, "", nil, duena); r.status != http.StatusNoContent {
		t.Fatalf("borrar: %d %s", r.status, r.cuerpo)
	}
	if s := p.verFoto(duena, foto); s != http.StatusNotFound {
		t.Fatalf("receta borrada: %d", s)
	}
}

func TestPuntaAPunta_QuitarFotoLaDejaHuerfana(t *testing.T) {
	p := nuevaPila(t)
	yo := p.registrar()
	a, b := p.subirFoto(yo), p.subirFoto(yo)
	r := p.json(http.MethodPost, "/recetas", recetaCon("Dos fotos", a, b), yo)
	var rec recetaResp
	r.json(t, &rec)

	editar := recetaCon("Dos fotos", b)
	editar["version"] = rec.Version
	if r := p.json(http.MethodPut, "/recetas/"+rec.ID, editar, yo); r.status != http.StatusOK {
		t.Fatalf("editar: %d %s", r.status, r.cuerpo)
	}
	// "a" quedó libre: se puede usar en otra receta.
	if r := p.json(http.MethodPost, "/recetas", recetaCon("Otra", a), yo); r.status != http.StatusCreated {
		t.Fatalf("la quitada quedó libre: %d %s", r.status, r.cuerpo)
	}
}

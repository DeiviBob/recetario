package http_test

import (
	"bytes"
	"context"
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
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"recetario/internal/media"
	"recetario/internal/media/disco"
	mediahttp "recetario/internal/media/http"
	"recetario/internal/media/postgres"
	"recetario/internal/plataforma/db/testdb"
	phttp "recetario/internal/plataforma/http"
	"recetario/internal/plataforma/ids"
	"recetario/internal/plataforma/limite"
	"recetario/internal/plataforma/sesion"
)

const origen = "http://localhost:5173"

type sesiones struct{ m sync.Map }

func (s *sesiones) ValidarSesion(_ context.Context, hash []byte) (sesion.Resultado, error) {
	if id, ok := s.m.Load(string(hash)); ok {
		return sesion.Resultado{UsuarioID: id.(uuid.UUID)}, nil
	}
	return sesion.Resultado{}, sesion.ErrSesionInvalida
}

type api struct {
	t        *testing.T
	pool     *pgxpool.Pool
	router   http.Handler
	sesiones *sesiones
	svc      *media.Servicio
}

func nuevaAPI(t *testing.T, limitador limite.Limitador) *api {
	t.Helper()
	pool := testdb.Pool(t)
	logger := slog.New(slog.DiscardHandler)
	almacen, err := disco.Nuevo(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// Ninguna receta es visible: acá se prueban las fotos sin receta (las asociadas,
	// en los tests del servicio y en el de punta a punta de cmd/server).
	nadie := media.RecetasFunc(func(context.Context, uuid.UUID, bool, uuid.UUID) (bool, error) { return false, nil })
	svc := media.NuevoServicio(postgres.NuevoRepositorio(pool), almacen, nadie, media.NuevoPresupuesto(512<<20), limitador, time.Now)
	s := &sesiones{}
	router := phttp.NuevoRouter(logger, phttp.Opciones{
		OrigenesPermitidos: []string{origen},
		Middlewares:        []func(http.Handler) http.Handler{sesion.Cargar(s, sesion.Cookies{}, time.Now, logger)},
	}, mediahttp.Montar(mediahttp.NuevoServidor(svc), logger))
	return &api{t: t, pool: pool, router: router, sesiones: s, svc: svc}
}

type usuario struct {
	id    uuid.UUID
	token string
}

func (a *api) usuario() usuario {
	a.t.Helper()
	id, _ := ids.Nuevo()
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	if _, err := a.pool.Exec(a.t.Context(), "INSERT INTO usuarios (id, nick) VALUES ($1, $2)", id, "mh_"+hex.EncodeToString(b)); err != nil {
		a.t.Fatal(err)
	}
	token, hash, err := sesion.NuevoToken()
	if err != nil {
		a.t.Fatal(err)
	}
	a.sesiones.m.Store(string(hash), id)
	return usuario{id: id, token: token}
}

type respuesta struct {
	status int
	header http.Header
	cuerpo []byte
}

func (r respuesta) codigo(t *testing.T) string {
	t.Helper()
	var p struct {
		Codigo string `json:"codigo"`
	}
	if err := json.Unmarshal(r.cuerpo, &p); err != nil {
		t.Fatalf("no es problem+json (%d): %s", r.status, r.cuerpo)
	}
	return p.Codigo
}

func (a *api) hacer(req *http.Request, quien *usuario) respuesta {
	a.t.Helper()
	req.Header.Set("Origin", origen)
	if quien != nil {
		req.AddCookie(&http.Cookie{Name: sesion.NombreCookie, Value: quien.token})
	}
	rec := httptest.NewRecorder()
	a.router.ServeHTTP(rec, req)
	b, _ := io.ReadAll(rec.Result().Body)
	return respuesta{status: rec.Code, header: rec.Result().Header, cuerpo: b}
}

// formulario arma un multipart con un campo "archivo" (nombre y tipo mentirosos a propósito).
func formulario(t *testing.T, datos []byte) (io.Reader, string) {
	t.Helper()
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	parte, err := w.CreateFormFile("archivo", "foto.jpg")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = parte.Write(datos)
	_ = w.Close()
	return &b, w.FormDataContentType()
}

func (a *api) subir(quien *usuario, datos []byte) respuesta {
	a.t.Helper()
	cuerpo, tipo := formulario(a.t, datos)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/media", cuerpo)
	req.Header.Set("Content-Type", tipo)
	return a.hacer(req, quien)
}

func (a *api) obtener(quien *usuario, ruta, siNoCoincide string) respuesta {
	a.t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/v1"+ruta, nil)
	if siNoCoincide != "" {
		req.Header.Set("If-None-Match", siNoCoincide)
	}
	return a.hacer(req, quien)
}

func foto(t *testing.T, ancho, alto int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, ancho, alto))
	draw.Draw(img, img.Bounds(), &image.Uniform{C: color.RGBA{G: 180, A: 255}}, image.Point{}, draw.Src)
	var b bytes.Buffer
	_ = jpeg.Encode(&b, img, nil)
	return b.Bytes()
}

func TestHTTP_SubirYObtener(t *testing.T) {
	a := nuevaAPI(t, limite.SinLimite{})
	yo, otro := a.usuario(), a.usuario()

	r := a.subir(&yo, foto(t, 2000, 1000))
	if r.status != http.StatusCreated {
		t.Fatalf("subir: %d %s", r.status, r.cuerpo)
	}
	var m struct {
		MediaID string `json:"mediaId"`
		Ancho   int    `json:"ancho"`
		Alto    int    `json:"alto"`
	}
	_ = json.Unmarshal(r.cuerpo, &m)
	if m.Ancho != 2000 || m.Alto != 1000 || m.MediaID == "" {
		t.Fatalf("respuesta = %s", r.cuerpo)
	}
	if strings.Contains(string(r.cuerpo), "clave") || strings.Contains(string(r.cuerpo), ".jpg") {
		t.Fatalf("R9: la respuesta no puede exponer rutas: %s", r.cuerpo)
	}

	r = a.obtener(&yo, "/media/"+m.MediaID+"/miniatura", "")
	if r.status != http.StatusOK || r.header.Get("Content-Type") != "image/jpeg" {
		t.Fatalf("obtener: %d %v", r.status, r.header)
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(r.cuerpo))
	if err != nil || cfg.Width != 320 || cfg.Height != 160 {
		t.Fatalf("miniatura: %+v %v", cfg, err)
	}
	etag := r.header.Get("ETag")
	for h, v := range map[string]string{
		"Cache-Control": "private, no-cache", "Vary": "Cookie", "X-Content-Type-Options": "nosniff",
		"ETag": `"` + m.MediaID + `-miniatura"`,
	} {
		if r.header.Get(h) != v {
			t.Errorf("%s = %q, se esperaba %q", h, r.header.Get(h), v)
		}
	}
	r = a.obtener(&yo, "/media/"+m.MediaID+"/miniatura", etag)
	if r.status != http.StatusNotModified || len(r.cuerpo) != 0 || r.header.Get("ETag") != etag {
		t.Fatalf("If-None-Match: %d %v", r.status, r.header)
	}
	if r := a.obtener(&yo, "/media/"+m.MediaID+"/pantalla", ""); r.status != http.StatusOK {
		t.Fatalf("pantalla: %d", r.status)
	}

	// Sin receta: otro usuario o sin sesión → 404 (también con el ETag correcto).
	for _, quien := range []*usuario{&otro, nil} {
		if r := a.obtener(quien, "/media/"+m.MediaID+"/miniatura", etag); r.status != http.StatusNotFound || r.codigo(t) != "no_encontrado" {
			t.Fatalf("ajena: %d %s", r.status, r.cuerpo)
		}
	}
	// El original no se guarda: no hay ruta para pedirlo (404, como un tamaño desconocido).
	if r := a.obtener(&yo, "/media/"+m.MediaID+"/original", ""); r.status != http.StatusNotFound {
		t.Fatalf("tamaño inválido: %d", r.status)
	}
	if r := a.obtener(&yo, "/media/no-es-uuid/miniatura", ""); r.status != http.StatusBadRequest {
		t.Fatalf("id inválido: %d", r.status)
	}
	if r := a.obtener(&yo, "/media/"+uuid.NewString()+"/miniatura", ""); r.status != http.StatusNotFound {
		t.Fatalf("inexistente: %d", r.status)
	}
}

func TestHTTP_SubirErrores(t *testing.T) {
	a := nuevaAPI(t, limite.SinLimite{})
	yo := a.usuario()
	casos := []struct {
		nombre string
		datos  []byte
		status int
		codigo string
	}{
		{"texto", []byte("hola"), http.StatusUnsupportedMediaType, "formato_no_soportado"},
		{"heic", append([]byte{0, 0, 0, 0x18}, []byte("ftypheic\x00\x00\x00\x00mif1heic")...), http.StatusUnsupportedMediaType, "formato_no_soportado"},
		{"jpeg roto", foto(t, 50, 50)[:30], http.StatusUnprocessableEntity, "imagen_invalida"},
		{"más de 10 MB", make([]byte, media.BytesMax+1), http.StatusRequestEntityTooLarge, "archivo_muy_grande"},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			r := a.subir(&yo, c.datos)
			if r.status != c.status || r.codigo(t) != c.codigo {
				t.Fatalf("%d %s", r.status, r.cuerpo)
			}
		})
	}
	// Un cuerpo enorme (más que el multipart permitido) corta con 413 sin leerlo entero.
	enorme := io.MultiReader(strings.NewReader("--x\r\nContent-Disposition: form-data; name=\"archivo\"\r\n\r\n"),
		io.LimitReader(ceros{}, 50<<20))
	req := httptest.NewRequest(http.MethodPost, "/api/v1/media", enorme)
	req.Header.Set("Content-Type", "multipart/form-data; boundary=x")
	if r := a.hacer(req, &yo); r.status != http.StatusRequestEntityTooLarge {
		t.Fatalf("cuerpo enorme: %d %s", r.status, r.cuerpo)
	}
	// Sin campo "archivo" → 400.
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	_ = w.WriteField("otro", "x")
	_ = w.Close()
	req = httptest.NewRequest(http.MethodPost, "/api/v1/media", &b)
	req.Header.Set("Content-Type", w.FormDataContentType())
	if r := a.hacer(req, &yo); r.status != http.StatusBadRequest {
		t.Fatalf("sin archivo: %d %s", r.status, r.cuerpo)
	}
}

type ceros struct{}

func (ceros) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}

// cuerpoEspia registra si alguien lo leyó.
type cuerpoEspia struct {
	leido atomic.Bool
	r     io.Reader
}

func (c *cuerpoEspia) Read(p []byte) (int, error) {
	c.leido.Store(true)
	return c.r.Read(p)
}

// Ajuste de la Fase 4: la sesión y el rate limit se verifican antes de leer el cuerpo.
func TestHTTP_SesionYLimiteAntesDelCuerpo(t *testing.T) {
	a := nuevaAPI(t, limite.NuevoEnMemoria(time.Now))
	yo := a.usuario()
	subirEspiando := func(quien *usuario) (respuesta, bool) {
		cuerpo, tipo := formulario(t, foto(t, 10, 10))
		espia := &cuerpoEspia{r: cuerpo}
		req := httptest.NewRequest(http.MethodPost, "/api/v1/media", espia)
		req.Header.Set("Content-Type", tipo)
		return a.hacer(req, quien), espia.leido.Load()
	}

	r, leido := subirEspiando(nil)
	if r.status != http.StatusUnauthorized || r.codigo(t) != "no_autenticado" || leido {
		t.Fatalf("sin sesión: %d %s, leído = %v", r.status, r.cuerpo, leido)
	}

	for range media.SubidasPorHora {
		if err := a.svc.PermitirSubida(yo.id, true); err != nil {
			t.Fatal(err)
		}
	}
	r, leido = subirEspiando(&yo)
	if r.status != http.StatusTooManyRequests || r.codigo(t) != "demasiados_intentos" || leido {
		t.Fatalf("límite: %d %s, leído = %v", r.status, r.cuerpo, leido)
	}
	if r.header.Get("Retry-After") == "" {
		t.Fatal("429 sin Retry-After")
	}

	// Con sesión y dentro del límite, sí se lee.
	otro := a.usuario()
	if r, leido := subirEspiando(&otro); r.status != http.StatusCreated || !leido {
		t.Fatalf("con sesión: %d %s, leído = %v", r.status, r.cuerpo, leido)
	}
}

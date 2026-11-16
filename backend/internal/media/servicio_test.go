package media_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"recetario/internal/media"
	"recetario/internal/media/disco"
	"recetario/internal/media/postgres"
	"recetario/internal/plataforma/db/testdb"
	"recetario/internal/plataforma/ids"
	"recetario/internal/plataforma/limite"
)

// recetasFalsas responde la visibilidad de recetas sin el módulo recetas (que
// tiene sus propios tests): visibles[viewer][receta].
type recetasFalsas struct {
	mu       sync.Mutex
	publicas map[uuid.UUID]bool
	duenos   map[uuid.UUID]uuid.UUID
}

func (r *recetasFalsas) PuedeVerReceta(_ context.Context, viewer uuid.UUID, conSesion bool, receta uuid.UUID) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	dueno, ok := r.duenos[receta]
	if !ok {
		return false, nil // borrada o inexistente
	}
	return r.publicas[receta] || (conSesion && dueno == viewer), nil
}

type reloj struct {
	mu sync.Mutex
	t  time.Time
}

func (r *reloj) ahora() time.Time {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.t
}

func (r *reloj) avanzar(d time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.t = r.t.Add(d)
}

type entorno struct {
	pool    *pgxpool.Pool
	svc     *media.Servicio
	recetas *recetasFalsas
	reloj   *reloj
	almacen *disco.Almacen
}

func nuevoEntorno(t *testing.T, limitador limite.Limitador) *entorno {
	t.Helper()
	pool := testdb.Pool(t)
	a, err := disco.Nuevo(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	rec := &recetasFalsas{publicas: map[uuid.UUID]bool{}, duenos: map[uuid.UUID]uuid.UUID{}}
	rl := &reloj{t: time.Now().UTC().Truncate(time.Microsecond)}
	svc := media.NuevoServicio(postgres.NuevoRepositorio(pool), a, rec, media.NuevoPresupuesto(512<<20), limitador, rl.ahora)
	return &entorno{pool: pool, svc: svc, recetas: rec, reloj: rl, almacen: a}
}

func (e *entorno) usuario(t *testing.T) uuid.UUID {
	t.Helper()
	id, err := ids.Nuevo()
	if err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	if _, err := e.pool.Exec(t.Context(), "INSERT INTO usuarios (id, nick) VALUES ($1, $2)", id, "med_"+hex.EncodeToString(b)); err != nil {
		t.Fatal(err)
	}
	return id
}

// receta crea una fila mínima en recetas (para la FK de media.receta_id).
func (e *entorno) receta(t *testing.T, dueno uuid.UUID, publica bool) uuid.UUID {
	t.Helper()
	id, _ := ids.Nuevo()
	if _, err := e.pool.Exec(t.Context(), `
		INSERT INTO recetas (id, usuario_id, nombre, porciones_base, ingredientes, pasos, observaciones, fotos,
		                     tags, tags_busqueda, nombre_busqueda, ingredientes_busqueda, creada_en, actualizada_en)
		VALUES ($1, $2, 'R', 1, '[]', '[]', '[]', '[]', '{}', '{}', 'r', '', now(), now())`, id, dueno); err != nil {
		t.Fatal(err)
	}
	e.recetas.mu.Lock()
	e.recetas.duenos[id] = dueno
	e.recetas.publicas[id] = publica
	e.recetas.mu.Unlock()
	return id
}

func foto(t *testing.T, ancho, alto int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, ancho, alto))
	draw.Draw(img, img.Bounds(), &image.Uniform{C: color.RGBA{R: 200, G: 100, B: 50, A: 255}}, image.Point{}, draw.Src)
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func (e *entorno) subir(t *testing.T, usuario uuid.UUID) media.Media {
	t.Helper()
	m, err := e.svc.Subir(t.Context(), usuario, foto(t, 1600, 1200))
	if err != nil {
		t.Fatalf("subir: %v", err)
	}
	return m
}

func (e *entorno) ve(t *testing.T, viewer uuid.UUID, conSesion bool, id uuid.UUID) bool {
	t.Helper()
	a, err := e.svc.Abrir(t.Context(), viewer, conSesion, id, media.Pantalla, "")
	if errors.Is(err, media.ErrNoEncontrada) {
		return false
	}
	if err != nil {
		t.Fatalf("abrir: %v", err)
	}
	if len(a.Datos) == 0 {
		t.Fatal("abrir devolvió vacío")
	}
	return true
}

func TestSubir_GuardaVersionesYDimensiones(t *testing.T) {
	e := nuevoEntorno(t, limite.SinLimite{})
	yo := e.usuario(t)
	m := e.subir(t, yo)
	if m.Ancho != 1600 || m.Alto != 1200 || m.RecetaID != nil || m.UsuarioID != yo {
		t.Fatalf("media = %+v", m)
	}
	for _, tam := range []media.Tamano{media.Miniatura, media.Pantalla} {
		a, err := e.svc.Abrir(t.Context(), yo, true, m.ID, tam, "")
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := jpeg.DecodeConfig(bytes.NewReader(a.Datos))
		if err != nil {
			t.Fatal(err)
		}
		lado := map[media.Tamano]int{media.Miniatura: 320, media.Pantalla: 1280}[tam]
		if cfg.Width != lado || a.ETag != `"`+m.ID.String()+"-"+string(tam)+`"` {
			t.Fatalf("%s: ancho %d etag %s", tam, cfg.Width, a.ETag)
		}
	}
	// Las claves no tienen nada del usuario ni del nombre del archivo.
	if m.ClavePantalla != m.ID.String()[34:]+"/"+m.ID.String()+"-pantalla.jpg" {
		t.Fatalf("clave = %q", m.ClavePantalla)
	}
}

func TestSubir_Errores(t *testing.T) {
	e := nuevoEntorno(t, limite.SinLimite{})
	yo := e.usuario(t)
	ctx := t.Context()
	if _, err := e.svc.Subir(ctx, yo, []byte("no soy una imagen")); !errors.Is(err, media.ErrFormatoNoSoportado) {
		t.Fatalf("texto: %v", err)
	}
	if _, err := e.svc.Subir(ctx, yo, make([]byte, media.BytesMax+1)); !errors.Is(err, media.ErrArchivoMuyGrande) {
		t.Fatalf("grande: %v", err)
	}
	// Una imagen que entra en los topes pero no en el presupuesto de memoria → imagen_muy_grande.
	chico := media.NuevoServicio(postgres.NuevoRepositorio(e.pool), e.almacen, e.recetas,
		media.NuevoPresupuesto(100*100*media.BytesPorPixel), limite.SinLimite{}, e.reloj.ahora)
	if _, err := chico.Subir(ctx, yo, foto(t, 101, 100)); !errors.Is(err, media.ErrImagenMuyGrande) {
		t.Fatalf("más que el presupuesto: %v", err)
	}
	if _, err := chico.Subir(ctx, yo, foto(t, 100, 100)); err != nil {
		t.Fatalf("justo el presupuesto: %v", err)
	}
}

func TestPermitirSubida(t *testing.T) {
	e := nuevoEntorno(t, limite.NuevoEnMemoria(time.Now))
	yo := e.usuario(t)
	if err := e.svc.PermitirSubida(uuid.Nil, false); !errors.Is(err, media.ErrNoAutenticado) {
		t.Fatalf("sin sesión: %v", err)
	}
	for i := range media.SubidasPorHora {
		if err := e.svc.PermitirSubida(yo, true); err != nil {
			t.Fatalf("subida %d: %v", i+1, err)
		}
	}
	err := e.svc.PermitirSubida(yo, true)
	var lim *media.LimiteExcedido
	if !errors.As(err, &lim) || !errors.Is(err, media.ErrDemasiadosIntentos) || lim.Espera <= 0 {
		t.Fatalf("pasado el límite: %v", err)
	}
	// El límite es por usuario.
	if err := e.svc.PermitirSubida(e.usuario(t), true); err != nil {
		t.Fatalf("otro usuario: %v", err)
	}
}

func TestVisibilidad(t *testing.T) {
	e := nuevoEntorno(t, limite.SinLimite{})
	ctx := t.Context()
	yo, otro := e.usuario(t), e.usuario(t)

	// Sin asociar: solo quien la subió (vista previa en el editor).
	m := e.subir(t, yo)
	if !e.ve(t, yo, true, m.ID) || e.ve(t, otro, true, m.ID) || e.ve(t, uuid.Nil, false, m.ID) {
		t.Fatal("sin asociar: solo la ve quien la subió")
	}

	// En una receta privada: solo el dueño. Criterio de aceptación de la Fase 4.
	privada := e.receta(t, yo, false)
	if inv, err := e.svc.Asociar(ctx, yo, privada, []uuid.UUID{m.ID}); err != nil || len(inv) != 0 {
		t.Fatalf("asociar: %v %v", inv, err)
	}
	if !e.ve(t, yo, true, m.ID) || e.ve(t, otro, true, m.ID) || e.ve(t, uuid.Nil, false, m.ID) {
		t.Fatal("receta privada: solo la ve el dueño")
	}

	// En una pública: cualquiera, con o sin sesión.
	pub := e.receta(t, yo, true)
	m2 := e.subir(t, yo)
	if _, err := e.svc.Asociar(ctx, yo, pub, []uuid.UUID{m2.ID}); err != nil {
		t.Fatal(err)
	}
	if !e.ve(t, otro, true, m2.ID) || !e.ve(t, uuid.Nil, false, m2.ID) {
		t.Fatal("receta pública: la ve cualquiera")
	}
	// Pasa a privada → 404 enseguida (no hay caché del lado del servidor).
	e.recetas.mu.Lock()
	e.recetas.publicas[pub] = false
	e.recetas.mu.Unlock()
	if e.ve(t, otro, true, m2.ID) {
		t.Fatal("pasó a privada: el otro ya no la ve")
	}
	// Receta borrada → 404 también para el dueño.
	e.recetas.mu.Lock()
	delete(e.recetas.duenos, pub)
	e.recetas.mu.Unlock()
	if e.ve(t, yo, true, m2.ID) {
		t.Fatal("receta borrada: no se ve")
	}
	// Inexistente → mismo 404.
	if e.ve(t, yo, true, uuid.Must(uuid.NewV7())) {
		t.Fatal("inexistente")
	}
}

func TestAbrir_ETag(t *testing.T) {
	e := nuevoEntorno(t, limite.SinLimite{})
	yo, otro := e.usuario(t), e.usuario(t)
	m := e.subir(t, yo)
	etag := `"` + m.ID.String() + `-miniatura"`
	a, err := e.svc.Abrir(t.Context(), yo, true, m.ID, media.Miniatura, etag)
	if err != nil || !a.NoCambio || len(a.Datos) != 0 {
		t.Fatalf("mismo ETag: %+v, %v", a, err)
	}
	// El 304 se decide después de la visibilidad: con el ETag correcto, otro igual recibe 404.
	if _, err := e.svc.Abrir(t.Context(), otro, true, m.ID, media.Miniatura, etag); !errors.Is(err, media.ErrNoEncontrada) {
		t.Fatalf("otro con ETag: %v", err)
	}
	a, err = e.svc.Abrir(t.Context(), yo, true, m.ID, media.Miniatura, `"otro"`)
	if err != nil || a.NoCambio || len(a.Datos) == 0 {
		t.Fatalf("otro ETag: %+v, %v", a.NoCambio, err)
	}
}

func TestAsociar(t *testing.T) {
	e := nuevoEntorno(t, limite.SinLimite{})
	ctx := t.Context()
	yo, otro := e.usuario(t), e.usuario(t)
	r1, r2 := e.receta(t, yo, false), e.receta(t, yo, false)
	a, b, ajena := e.subir(t, yo), e.subir(t, yo), e.subir(t, otro)

	inv, err := e.svc.Asociar(ctx, yo, r1, []uuid.UUID{a.ID, b.ID, ajena.ID, uuid.Must(uuid.NewV7())})
	if err != nil || len(inv) != 2 || !slices.Contains(inv, ajena.ID) {
		t.Fatalf("ajena e inexistente son inválidas: %v %v", inv, err)
	}
	// Asociarla otra vez a la misma receta vale (guardar sin cambios).
	if inv, err := e.svc.Asociar(ctx, yo, r1, []uuid.UUID{a.ID, b.ID}); err != nil || len(inv) != 0 {
		t.Fatalf("misma receta: %v %v", inv, err)
	}
	// Una foto es de una sola receta.
	if inv, _ := e.svc.Asociar(ctx, yo, r2, []uuid.UUID{a.ID}); !slices.Equal(inv, []uuid.UUID{a.ID}) {
		t.Fatalf("de otra receta: %v", inv)
	}
	// Quitar b de r1 la deja huérfana (y se puede usar en otra receta).
	if inv, err := e.svc.Asociar(ctx, yo, r1, []uuid.UUID{a.ID}); err != nil || len(inv) != 0 {
		t.Fatal(inv, err)
	}
	if inv, err := e.svc.Asociar(ctx, yo, r2, []uuid.UUID{b.ID}); err != nil || len(inv) != 0 {
		t.Fatalf("b quedó libre: %v %v", inv, err)
	}
	// Sin fotos: se sueltan todas.
	if _, err := e.svc.Asociar(ctx, yo, r1, nil); err != nil {
		t.Fatal(err)
	}
	if inv, _ := e.svc.Asociar(ctx, yo, r2, []uuid.UUID{b.ID, a.ID}); len(inv) != 0 {
		t.Fatalf("a quedó libre al guardar r1 sin fotos: %v", inv)
	}
}

func TestLimpiarHuerfanas(t *testing.T) {
	e := nuevoEntorno(t, limite.SinLimite{})
	ctx := t.Context()
	yo := e.usuario(t)
	r := e.receta(t, yo, false)
	suelta := e.subir(t, yo)
	usada := e.subir(t, yo)
	quitada := e.subir(t, yo)
	if _, err := e.svc.Asociar(ctx, yo, r, []uuid.UUID{usada.ID, quitada.ID}); err != nil {
		t.Fatal(err)
	}

	// 23 h después: nada (todavía no pasaron 24 h).
	e.reloj.avanzar(23 * time.Hour)
	if _, err := e.svc.Asociar(ctx, yo, r, []uuid.UUID{usada.ID}); err != nil { // se quita "quitada" ahora
		t.Fatal(err)
	}
	if n, err := e.svc.LimpiarHuerfanas(ctx); err != nil || n != 0 {
		t.Fatalf("a las 23 h: %d %v", n, err)
	}
	// 25 h desde la subida: se borra la que nunca se usó; la quitada hace 2 h todavía no.
	e.reloj.avanzar(2 * time.Hour)
	if _, err := e.svc.LimpiarHuerfanas(ctx); err != nil {
		t.Fatal(err)
	}
	existe := func(m media.Media) bool {
		var n int
		_ = e.pool.QueryRow(ctx, "SELECT count(*) FROM media WHERE id = $1", m.ID).Scan(&n)
		_, _, errArchivo := e.almacen.Abrir(ctx, m.ClavePantalla)
		if (n == 1) != (errArchivo == nil) {
			t.Fatalf("fila y archivo desparejos para %s: fila %d, archivo %v", m.ID, n, errArchivo)
		}
		return n == 1
	}
	if existe(suelta) || !existe(usada) || !existe(quitada) {
		t.Fatalf("25 h: suelta %v usada %v quitada %v", existe(suelta), existe(usada), existe(quitada))
	}
	// 24 h desde que se quitó: se borra; la usada nunca.
	e.reloj.avanzar(23 * time.Hour)
	if _, err := e.svc.LimpiarHuerfanas(ctx); err != nil {
		t.Fatal(err)
	}
	if existe(quitada) || !existe(usada) {
		t.Fatalf("48 h: quitada %v usada %v", existe(quitada), existe(usada))
	}
}

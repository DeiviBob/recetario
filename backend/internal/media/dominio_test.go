package media

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"runtime"
	"sync/atomic"
	"testing"
	"time"
)

func TestInspeccionar_PorContenido(t *testing.T) {
	jpg := codificarJPEG(t, mitades(40, 30))
	pngDatos := codificarPNG(t, mitades(40, 30))

	casos := []struct {
		nombre  string
		datos   []byte
		formato string
		err     error
	}{
		{"jpeg", jpg, "jpeg", nil},
		{"png", pngDatos, "png", nil},
		{"webp", webpChico(t), "webp", nil},
		// La extensión y el Content-Type del cliente no se miran: un PNG "foto.jpg" es PNG.
		{"png con nombre .jpg (igual es png)", pngDatos, "png", nil},
		{"texto", []byte("hola, esto no es una imagen"), "", ErrFormatoNoSoportado},
		{"pdf", []byte("%PDF-1.7\n1 0 obj\n<<>>\nendobj\n"), "", ErrFormatoNoSoportado},
		{"heic", append([]byte{0, 0, 0, 0x18}, []byte("ftypheic\x00\x00\x00\x00mif1heic")...), "", ErrFormatoNoSoportado},
		{"gif", codificarGIF(t, mitades(10, 10)), "", ErrFormatoNoSoportado},
		{"vacío", nil, "", ErrFormatoNoSoportado},
		{"jpeg truncado", jpg[:20], "", ErrImagenInvalida},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			cab, err := Inspeccionar(c.datos)
			if c.err != nil {
				if !errors.Is(err, c.err) {
					t.Fatalf("err = %v, se esperaba %v", err, c.err)
				}
				return
			}
			if err != nil || cab.Formato != c.formato {
				t.Fatalf("cabecera = %+v, %v; se esperaba %s", cab, err, c.formato)
			}
		})
	}
}

func TestInspeccionar_TopesSinDecodificar(t *testing.T) {
	// Un PNG con un IHDR de 10000×6000 (60 MP) y nada más: DecodeConfig lo lee
	// sin decodificar los píxeles, y tiene que cortar antes.
	grande := pngSoloCabecera(t, 10000, 6000)
	if _, err := Inspeccionar(grande); !errors.Is(err, ErrImagenMuyGrande) {
		t.Fatalf("60 MP: err = %v", err)
	}
	if _, err := Inspeccionar(pngSoloCabecera(t, 13000, 100)); !errors.Is(err, ErrImagenMuyGrande) {
		t.Fatalf("lado de 13000: err = %v", err)
	}
	cab, err := Inspeccionar(pngSoloCabecera(t, 4000, 3000))
	if err != nil || cab.Ancho != 4000 || cab.Alto != 3000 {
		t.Fatalf("4000×3000: %+v, %v", cab, err)
	}
	if got, want := cab.Peso(), int64(4000*3000*BytesPorPixel); got != want {
		t.Fatalf("peso = %d, se esperaba %d", got, want)
	}
}

// pngSoloCabecera arma un PNG con la firma y el IHDR (suficiente para DecodeConfig).
func pngSoloCabecera(t *testing.T, ancho, alto int) []byte {
	t.Helper()
	img := codificarPNG(t, image.NewNRGBA(image.Rect(0, 0, 1, 1)))
	// Firma (8) + largo (4) + "IHDR" (4) + datos (13) + CRC (4): se pisan ancho y
	// alto y se recalcula el CRC (DecodeConfig lo verifica).
	out := bytes.Clone(img[:33])
	binary.BigEndian.PutUint32(out[16:], uint32(ancho))
	binary.BigEndian.PutUint32(out[20:], uint32(alto))
	binary.BigEndian.PutUint32(out[29:], crc32.ChecksumIEEE(out[12:29]))
	return out
}

func TestProcesar_Redimensiona(t *testing.T) {
	v, err := Procesar(codificarJPEG(t, mitades(4000, 3000)))
	if err != nil {
		t.Fatal(err)
	}
	if v.Ancho != 4000 || v.Alto != 3000 {
		t.Fatalf("original %d×%d", v.Ancho, v.Alto)
	}
	for _, c := range []struct {
		version     Version
		ancho, alto int
	}{{v.Pantalla, 1280, 960}, {v.Miniatura, 320, 240}} {
		img := decodificar(t, c.version.JPEG)
		if b := img.Bounds(); b.Dx() != c.ancho || b.Dy() != c.alto || c.version.Ancho != c.ancho || c.version.Alto != c.alto {
			t.Fatalf("%s: %v, se esperaba %d×%d", c.version.Tamano, b, c.ancho, c.alto)
		}
	}
	// Vertical: el lado mayor es el alto.
	v, err = Procesar(codificarJPEG(t, mitades(600, 2000)))
	if err != nil || v.Pantalla.Alto != 1280 || v.Pantalla.Ancho != 384 || v.Miniatura.Alto != 320 || v.Miniatura.Ancho != 96 {
		t.Fatalf("vertical: %+v / %+v, %v", v.Pantalla, v.Miniatura, err)
	}
}

func TestProcesar_NoAgranda(t *testing.T) {
	v, err := Procesar(codificarPNG(t, mitades(200, 100)))
	if err != nil {
		t.Fatal(err)
	}
	if v.Pantalla.Ancho != 200 || v.Pantalla.Alto != 100 || v.Miniatura.Ancho != 200 {
		t.Fatalf("no se agranda: pantalla %d×%d miniatura %d×%d", v.Pantalla.Ancho, v.Pantalla.Alto, v.Miniatura.Ancho, v.Miniatura.Alto)
	}
	if _, err := Procesar(webpChico(t)); err != nil {
		t.Fatalf("webp: %v", err)
	}
}

func TestProcesar_QuitaExifYAplicaOrientacion(t *testing.T) {
	// 200×100: izquierda roja, derecha azul. Orientation=6 (rotar 90° a la derecha
	// para mostrarla): queda 100×200 con el rojo arriba.
	entrada := conExif(t, codificarJPEG(t, mitades(200, 100)), 6)
	if !bytes.Contains(entrada, []byte(MarcaGPS)) {
		t.Fatal("el fixture tiene que traer la marca de GPS")
	}
	v, err := Procesar(entrada)
	if err != nil {
		t.Fatal(err)
	}
	if v.Ancho != 100 || v.Alto != 200 {
		t.Fatalf("dimensiones orientadas = %d×%d, se esperaba 100×200", v.Ancho, v.Alto)
	}
	for _, ver := range []Version{v.Pantalla, v.Miniatura} {
		if bytes.Contains(ver.JPEG, []byte(MarcaGPS)) || bytes.Contains(ver.JPEG, []byte("Exif")) {
			t.Fatalf("%s: quedó EXIF en la salida", ver.Tamano)
		}
		for _, m := range segmentosAPP(t, ver.JPEG) {
			if m == 0xE1 {
				t.Fatalf("%s: quedó un segmento APP1", ver.Tamano)
			}
		}
		img := decodificar(t, ver.JPEG)
		b := img.Bounds()
		if b.Dx() != 100 || b.Dy() != 200 {
			t.Fatalf("%s: %v", ver.Tamano, b)
		}
		if !esRojo(img.At(50, 50)) || !esAzul(img.At(50, 150)) {
			t.Fatalf("%s: orientación mal: arriba %v abajo %v", ver.Tamano, img.At(50, 50), img.At(50, 150))
		}
	}
}

func TestProcesar_TransparenciaSobreBlanco(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 64, 64)) // todo transparente
	v, err := Procesar(codificarPNG(t, img))
	if err != nil {
		t.Fatal(err)
	}
	r, g, b, _ := decodificar(t, v.Pantalla.JPEG).At(32, 32).RGBA()
	if r>>8 < 245 || g>>8 < 245 || b>>8 < 245 {
		t.Fatalf("transparente tiene que quedar blanco, quedó %v", color.RGBA{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), 255})
	}
}

// TestProcesar_PicoDeMemoria mide el pico real de heap al procesar una foto de
// celular (4000×3000 con Orientation=6) y verifica que el peso que usa el
// presupuesto (ancho × alto × BytesPorPixel) lo cubre. Sin t.Parallel: otros
// tests ensuciarían la medición.
func TestProcesar_PicoDeMemoria(t *testing.T) {
	if testing.Short() {
		t.Skip("mide memoria con una imagen grande")
	}
	const ancho, alto = 4000, 3000
	entrada := conExif(t, codificarJPEG(t, mitades(ancho, alto)), 6)

	runtime.GC()
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	base := ms.HeapInuse

	var pico atomic.Uint64
	listo := make(chan struct{})
	medido := make(chan struct{})
	go func() {
		defer close(medido)
		var m runtime.MemStats
		for {
			runtime.ReadMemStats(&m)
			if m.HeapInuse > pico.Load() {
				pico.Store(m.HeapInuse)
			}
			select {
			case <-listo:
				return
			case <-time.After(2 * time.Millisecond):
			}
		}
	}()
	v, err := Procesar(entrada)
	close(listo)
	<-medido
	if err != nil {
		t.Fatal(err)
	}
	runtime.KeepAlive(v)

	usado := int64(pico.Load()) - int64(base)
	presupuesto := int64(ancho * alto * BytesPorPixel)
	t.Logf("pico de heap procesando %d×%d: %.1f MB (presupuesto %.1f MB)", ancho, alto,
		float64(usado)/(1<<20), float64(presupuesto)/(1<<20))
	if usado >= presupuesto {
		t.Fatalf("el pico (%d bytes) supera ancho × alto × BytesPorPixel (%d)", usado, presupuesto)
	}
}

func TestPresupuesto_EsperaYRespetaContexto(t *testing.T) {
	p := NuevoPresupuesto(100)
	ctx := t.Context()

	// Una sola imagen más pesada que todo el presupuesto → imagen_muy_grande, sin esperar.
	if err := p.Con(ctx, 101, func() error { t.Fatal("no se tenía que procesar"); return nil }); !errors.Is(err, ErrImagenMuyGrande) {
		t.Fatalf("peso > presupuesto: %v", err)
	}

	adentro := make(chan struct{})
	soltar := make(chan struct{})
	primera := make(chan error, 1)
	go func() {
		primera <- p.Con(ctx, 60, func() error {
			close(adentro)
			<-soltar
			return nil
		})
	}()
	<-adentro

	// La segunda (60 + 60 > 100) espera a la primera.
	var empezo atomic.Bool
	segunda := make(chan error, 1)
	go func() {
		segunda <- p.Con(ctx, 60, func() error { empezo.Store(true); return nil })
	}()
	time.Sleep(50 * time.Millisecond)
	if empezo.Load() {
		t.Fatal("la segunda empezó sin esperar a la primera")
	}

	// Mientras espera, si vence su contexto vuelve sin procesar.
	ctxCorto, cancelar := context.WithTimeout(ctx, 20*time.Millisecond)
	defer cancelar()
	var tercera atomic.Bool
	if err := p.Con(ctxCorto, 60, func() error { tercera.Store(true); return nil }); !errors.Is(err, context.DeadlineExceeded) || tercera.Load() {
		t.Fatalf("contexto vencido: err = %v, procesó = %v", err, tercera.Load())
	}

	close(soltar)
	if err := <-primera; err != nil {
		t.Fatal(err)
	}
	if err := <-segunda; err != nil || !empezo.Load() {
		t.Fatalf("la segunda: %v, empezó = %v", err, empezo.Load())
	}
	// Lo que entra en el presupuesto, en paralelo, no espera.
	if err := p.Con(ctx, 40, func() error { return p.Con(ctx, 60, func() error { return nil }) }); err != nil {
		t.Fatalf("40 + 60 = 100 entra: %v", err)
	}
}

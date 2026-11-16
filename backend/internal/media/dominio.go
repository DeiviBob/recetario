// Package media es el módulo de fotos (ARQUITECTURA §8, spec R9): subida con
// validación por contenido, versiones redimensionadas sin metadatos y entrega
// con la misma visibilidad que la receta. Este archivo es puro: sin base ni http.
package media

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"

	"github.com/disintegration/imaging"
	"golang.org/x/image/webp"
)

// Tamano es una versión servible de una foto (R9).
type Tamano string

// Tamaños. El original no se guarda (ARQUITECTURA §13): trae EXIF/GPS y nunca se sirve.
const (
	Miniatura Tamano = "miniatura"
	Pantalla  Tamano = "pantalla"
)

// Valido dice si es un tamaño conocido.
func (t Tamano) Valido() bool { return t == Miniatura || t == Pantalla }

// Límites de la subida (ARQUITECTURA §8).
const (
	// BytesMax es el tamaño máximo del archivo subido.
	BytesMax = 10 << 20
	// PixelesMax y LadoMax cortan antes de decodificar (bombas de descompresión).
	PixelesMax = 50_000_000
	LadoMax    = 12_000
	// LadoMiniatura y LadoPantalla son el lado mayor de cada versión.
	LadoMiniatura = 320
	LadoPantalla  = 1280
	// CalidadJPEG de las versiones.
	CalidadJPEG = 82
	// BytesPorPixel estima la memoria de procesar una imagen: en el camino conviven
	// varias copias (el decode, la NRGBA, la rotación, las versiones), no una sola
	// de 4 bytes por píxel. Lo verifica TestProcesar_PicoDeMemoria.
	BytesPorPixel = 10
)

// errorDeDominio es un error con un código estable que viaja a la API tal cual.
type errorDeDominio struct{ codigo string }

func (e *errorDeDominio) Error() string { return e.codigo }

func nuevoError(codigo string) error { return &errorDeDominio{codigo: codigo} }

// Errores de dominio. El texto de cada uno es su código estable.
var (
	ErrFormatoNoSoportado = nuevoError("formato_no_soportado")
	ErrArchivoMuyGrande   = nuevoError("archivo_muy_grande")
	ErrImagenInvalida     = nuevoError("imagen_invalida")
	ErrImagenMuyGrande    = nuevoError("imagen_muy_grande")
	ErrNoEncontrada       = nuevoError("no_encontrado")
	ErrNoAutenticado      = nuevoError("no_autenticado")
	ErrDemasiadosIntentos = nuevoError("demasiados_intentos")
)

// Codigo devuelve el código estable de un error de dominio, o "" si no lo es.
func Codigo(err error) string {
	var e *errorDeDominio
	if errors.As(err, &e) {
		return e.codigo
	}
	return ""
}

// Cabecera es lo que se sabe de una imagen sin decodificar los píxeles.
type Cabecera struct {
	Formato     string // jpeg, png o webp
	Ancho, Alto int    // tal como vienen (antes de aplicar la orientación EXIF)
}

// Peso es la memoria que se reserva para procesarla (ver BytesPorPixel).
func (c Cabecera) Peso() int64 { return int64(c.Ancho) * int64(c.Alto) * BytesPorPixel }

// formatos aceptados, reconocidos por su firma (los primeros bytes del archivo).
// HEIC no está: no hay decodificador en Go puro sin cgo (ARQUITECTURA §13).
// Safari en iOS convierte a JPEG cuando el <input> no acepta HEIC.
var formatos = []struct {
	nombre string
	firma  func([]byte) bool
	config func([]byte) (image.Config, error)
}{
	{"jpeg", func(b []byte) bool { return bytes.HasPrefix(b, []byte{0xFF, 0xD8, 0xFF}) },
		func(b []byte) (image.Config, error) { return jpeg.DecodeConfig(bytes.NewReader(b)) }},
	{"png", func(b []byte) bool { return bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")) },
		func(b []byte) (image.Config, error) { return png.DecodeConfig(bytes.NewReader(b)) }},
	{"webp", func(b []byte) bool { return len(b) >= 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP" },
		func(b []byte) (image.Config, error) { return webp.DecodeConfig(bytes.NewReader(b)) }},
}

// Inspeccionar valida la imagen por su contenido (nunca por la extensión ni el
// Content-Type del cliente) y lee sus dimensiones sin decodificar los píxeles.
func Inspeccionar(datos []byte) (Cabecera, error) {
	if len(datos) > BytesMax {
		return Cabecera{}, ErrArchivoMuyGrande
	}
	for _, f := range formatos {
		if f.firma(datos) {
			return inspeccionarComo(f.nombre, f.config, datos)
		}
	}
	return Cabecera{}, ErrFormatoNoSoportado
}

func inspeccionarComo(formato string, config func([]byte) (image.Config, error), datos []byte) (Cabecera, error) {
	cfg, err := config(datos)
	if err != nil {
		return Cabecera{}, fmt.Errorf("%w: %w", ErrImagenInvalida, err)
	}
	c := Cabecera{Formato: formato, Ancho: cfg.Width, Alto: cfg.Height}
	if c.Ancho <= 0 || c.Alto <= 0 {
		return Cabecera{}, ErrImagenInvalida
	}
	if c.Ancho > LadoMax || c.Alto > LadoMax || int64(c.Ancho)*int64(c.Alto) > PixelesMax {
		return Cabecera{}, ErrImagenMuyGrande
	}
	return c, nil
}

// Version es una versión codificada en JPEG, sin metadatos.
type Version struct {
	Tamano      Tamano
	Ancho, Alto int
	JPEG        []byte
}

// Versiones es el resultado de procesar una foto. Ancho y Alto son los del
// original ya orientado.
type Versiones struct {
	Ancho, Alto int
	Pantalla    Version
	Miniatura   Version
}

// Procesar valida la imagen, aplica la orientación EXIF a los píxeles y genera
// pantalla (1280) y miniatura (320) en JPEG. La codificación de image/jpeg no
// escribe metadatos: EXIF, GPS y el resto quedan afuera.
func Procesar(datos []byte) (Versiones, error) {
	if _, err := Inspeccionar(datos); err != nil {
		return Versiones{}, err
	}
	// AutoOrientation lee el tag Orientation y rota o espeja antes de que se pierda el EXIF.
	img, err := imaging.Decode(bytes.NewReader(datos), imaging.AutoOrientation(true))
	if err != nil {
		return Versiones{}, fmt.Errorf("%w: %w", ErrImagenInvalida, err)
	}
	b := img.Bounds()
	v := Versiones{Ancho: b.Dx(), Alto: b.Dy()}

	// Pantalla desde el original; miniatura desde pantalla (menos trabajo y memoria).
	// Fit no agranda las que ya son más chicas.
	pantalla := sobreBlanco(imaging.Fit(img, LadoPantalla, LadoPantalla, imaging.Lanczos))
	miniatura := imaging.Fit(pantalla, LadoMiniatura, LadoMiniatura, imaging.Lanczos)

	if v.Pantalla, err = codificar(Pantalla, pantalla); err != nil {
		return Versiones{}, err
	}
	if v.Miniatura, err = codificar(Miniatura, miniatura); err != nil {
		return Versiones{}, err
	}
	return v, nil
}

// sobreBlanco aplana la transparencia (JPEG no tiene alfa: quedaría negro).
func sobreBlanco(img *image.NRGBA) *image.NRGBA {
	if img.Opaque() {
		return img
	}
	b := img.Bounds()
	fondo := imaging.New(b.Dx(), b.Dy(), color.White)
	return imaging.Overlay(fondo, img, image.Point{}, 1)
}

func codificar(t Tamano, img image.Image) (Version, error) {
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: CalidadJPEG}); err != nil {
		return Version{}, fmt.Errorf("codificar %s: %w", t, err)
	}
	b := img.Bounds()
	return Version{Tamano: t, Ancho: b.Dx(), Alto: b.Dy(), JPEG: buf.Bytes()}, nil
}

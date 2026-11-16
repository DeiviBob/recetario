package media

// Helpers de test: imágenes generadas en memoria (sin archivos binarios en el repo).

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"image/jpeg"
	"image/png"
	"testing"
)

var (
	rojo = color.NRGBA{R: 255, A: 255}
	azul = color.NRGBA{B: 255, A: 255}
)

// mitades es una imagen con la mitad izquierda roja y la derecha azul.
func mitades(ancho, alto int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, ancho, alto))
	draw.Draw(img, image.Rect(0, 0, ancho/2, alto), &image.Uniform{C: rojo}, image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(ancho/2, 0, ancho, alto), &image.Uniform{C: azul}, image.Point{}, draw.Src)
	return img
}

func codificarJPEG(t testing.TB, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func codificarPNG(t testing.TB, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func codificarGIF(t testing.TB, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := gif.Encode(&b, img, nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// webp1x1 es un WebP sin pérdida de 1×1 (la stdlib no codifica WebP).
const webp1x1 = "UklGRhoAAABXRUJQVlA4TA0AAAAvAAAAEAcQERGIiP4HAA=="

func webpChico(t testing.TB) []byte {
	t.Helper()
	b, err := base64.StdEncoding.DecodeString(webp1x1)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// MarcaGPS es un texto que va dentro del EXIF (GPSAreaInformation) para poder
// buscarlo en la salida: si aparece, el EXIF no se quitó.
const MarcaGPS = "GPS-SECRETO-RECETARIO"

// conExif inserta un segmento APP1 Exif después del SOI de un JPEG con el tag
// Orientation y un IFD de GPS (latitud y un texto marcador).
func conExif(t testing.TB, jpg []byte, orientacion uint16) []byte {
	t.Helper()
	if len(jpg) < 2 || jpg[0] != 0xFF || jpg[1] != 0xD8 {
		t.Fatal("no es un JPEG")
	}
	le := binary.LittleEndian
	var tiff bytes.Buffer
	escribir := func(v any) {
		if err := binary.Write(&tiff, le, v); err != nil {
			t.Fatal(err)
		}
	}
	// Encabezado TIFF: "II", 42, offset del IFD0 = 8.
	tiff.WriteString("II")
	escribir(uint16(42))
	escribir(uint32(8))
	// IFD0 (offset 8): 2 entradas (12 bytes c/u) + próximo IFD (4) = 2 + 24 + 4 = 30 → GPS IFD en 38.
	const ifdGPS = 8 + 2 + 2*12 + 4
	escribir(uint16(2))
	escribir([]uint16{0x0112, 3}) // Orientation, SHORT
	escribir(uint32(1))
	escribir([]uint16{orientacion, 0})
	escribir([]uint16{0x8825, 4}) // GPSInfo, LONG
	escribir(uint32(1))
	escribir(uint32(ifdGPS))
	escribir(uint32(0))
	// GPS IFD: LatitudeRef "S", AreaInformation (UNDEFINED) con la marca.
	marca := append([]byte("ASCII\x00\x00\x00"), MarcaGPS...)
	datosMarca := ifdGPS + 2 + 2*12 + 4
	escribir(uint16(2))
	escribir([]uint16{0x0001, 2}) // GPSLatitudeRef, ASCII
	escribir(uint32(2))
	tiff.Write([]byte{'S', 0, 0, 0})
	escribir([]uint16{0x001C, 7}) // GPSAreaInformation, UNDEFINED
	escribir(uint32(len(marca)))
	escribir(uint32(datosMarca))
	escribir(uint32(0))
	tiff.Write(marca)

	payload := append([]byte("Exif\x00\x00"), tiff.Bytes()...)
	var out bytes.Buffer
	out.Write(jpg[:2])
	out.Write([]byte{0xFF, 0xE1})
	if err := binary.Write(&out, binary.BigEndian, uint16(len(payload)+2)); err != nil {
		t.Fatal(err)
	}
	out.Write(payload)
	out.Write(jpg[2:])
	return out.Bytes()
}

// segmentosAPP devuelve los marcadores APPn (0xE0–0xEF) que hay antes del SOS.
func segmentosAPP(t testing.TB, jpg []byte) []byte {
	t.Helper()
	var apps []byte
	i := 2
	for i+4 <= len(jpg) {
		if jpg[i] != 0xFF {
			t.Fatalf("JPEG mal formado en %d", i)
		}
		marcador := jpg[i+1]
		if marcador == 0xDA { // SOS: empiezan los datos
			break
		}
		largo := int(binary.BigEndian.Uint16(jpg[i+2:]))
		if marcador >= 0xE0 && marcador <= 0xEF {
			apps = append(apps, marcador)
		}
		i += 2 + largo
	}
	return apps
}

// esRojo / esAzul toleran la pérdida de JPEG.
func esRojo(c color.Color) bool {
	r, g, b, _ := c.RGBA()
	return r>>8 > 200 && g>>8 < 60 && b>>8 < 60
}

func esAzul(c color.Color) bool {
	r, g, b, _ := c.RGBA()
	return b>>8 > 200 && r>>8 < 60 && g>>8 < 60
}

func decodificar(t testing.TB, jpg []byte) image.Image {
	t.Helper()
	img, err := jpeg.Decode(bytes.NewReader(jpg))
	if err != nil {
		t.Fatalf("la salida no es un JPEG válido: %v", err)
	}
	return img
}

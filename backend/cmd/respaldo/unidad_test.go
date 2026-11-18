package main

import (
	"archive/tar"
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestNombreCarpeta(t *testing.T) {
	ahora := time.Date(2026, 11, 18, 15, 30, 59, 0, time.FixedZone("ART", -3*3600))
	got, err := nombreCarpeta(ahora, "plantillas-1")
	if err != nil || got != "2026-11-18-1830-plantillas-1" {
		t.Fatalf("nombreCarpeta = %q, %v", got, err)
	}
	for _, mala := range []string{"", "-x", "Mayus", "con espacio", "a/b", "..", "ñandú", strings.Repeat("a", 61)} {
		if _, err := nombreCarpeta(ahora, mala); !errors.Is(err, ErrEtiquetaInvalida) {
			t.Errorf("etiqueta %q: err = %v, se esperaba ErrEtiquetaInvalida", mala, err)
		}
	}
}

func TestLegible(t *testing.T) {
	casos := map[uint64]string{0: "0 bytes", 1023: "1023 bytes", 1536: "1,5 KB", 3 << 30: "3,0 GB"}
	for n, want := range casos {
		if got := legible(n); got != want {
			t.Errorf("legible(%d) = %q, se esperaba %q", n, got, want)
		}
	}
}

func TestControlarEspacio(t *testing.T) {
	e := entorno{espacioLibre: func(string) (uint64, error) { return 1000, nil }}
	if err := e.controlarEspacio("/x", 909); err != nil { // 909 × 1,1 = 999,9
		t.Fatalf("909 bytes con 1000 libres: %v", err)
	}
	err := e.controlarEspacio("/x", 1000)
	if !errors.Is(err, ErrSinEspacio) || !strings.Contains(err.Error(), "faltan 100 bytes") {
		t.Fatalf("1000 bytes (+10 %%) con 1000 libres: err = %v", err)
	}
}

func TestManifiestoIdaYVuelta(t *testing.T) {
	dir := t.TempDir()
	m := Manifiesto{Formato: formatoManifiesto, CreadoEn: time.Date(2026, 11, 18, 0, 0, 0, 0, time.UTC),
		Etiqueta: "x", Base: "b", VersionGoose: 15, Cantidades: Cantidades{Usuarios: 1, Recetas: 2, Media: 3},
		Archivos: map[string]Archivo{archivoDump: {Bytes: 1, Sha256: "a"}, archivoMedia: {Bytes: 2, Sha256: "b"}}}
	if err := escribirManifiesto(dir, m); err != nil {
		t.Fatal(err)
	}
	got, err := leerManifiesto(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got.Cantidades != m.Cantidades || got.Archivos[archivoMedia] != m.Archivos[archivoMedia] || !got.CreadoEn.Equal(m.CreadoEn) {
		t.Fatalf("leído %+v, escrito %+v", got, m)
	}

	if _, err := leerManifiesto(t.TempDir()); !errors.Is(err, ErrManifiesto) {
		t.Fatalf("sin manifiesto (como el respaldo manual): err = %v", err)
	}
	m.Formato = 2
	if err := escribirManifiesto(dir, m); err != nil {
		t.Fatal(err)
	}
	if _, err := leerManifiesto(dir); !errors.Is(err, ErrManifiesto) {
		t.Fatalf("formato desconocido: err = %v", err)
	}
}

func escribir(t *testing.T, ruta, contenido string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(ruta), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ruta, []byte(contenido), 0o600); err != nil {
		t.Fatal(err)
	}
}

// contenido devuelve todos los archivos de dir (ruta relativa → contenido).
func contenido(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		datos, err := os.ReadFile(p)
		rel, _ := filepath.Rel(dir, p)
		out[filepath.ToSlash(rel)] = string(datos)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestTarIdaYVuelta(t *testing.T) {
	origen := filepath.Join(t.TempDir(), "media")
	escribir(t, filepath.Join(origen, "ab", "x-miniatura.jpg"), "mini")
	escribir(t, filepath.Join(origen, "ab", "x-pantalla.jpg"), "pantalla")
	escribir(t, filepath.Join(origen, "cd", "y-pantalla.jpg"), "")
	escribir(t, filepath.Join(origen, "ab", "x-pantalla.jpg.tmp-0011223344556677"), "a medio escribir")

	var buf bytes.Buffer
	if err := escribirTar(origen, &buf); err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(bytes.NewReader(buf.Bytes()))
	for {
		hdr, err := tr.Next()
		if err != nil {
			break
		}
		if !strings.HasPrefix(hdr.Name, "media/") {
			t.Errorf("entrada %q fuera de media/", hdr.Name)
		}
	}

	dest := filepath.Join(t.TempDir(), "nuevo")
	if err := extraerTar(bytes.NewReader(buf.Bytes()), dest); err != nil {
		t.Fatal(err)
	}
	want := contenido(t, origen)
	delete(want, "ab/x-pantalla.jpg.tmp-0011223344556677")
	got := contenido(t, dest)
	if len(got) != len(want) {
		t.Fatalf("extraído %v, se esperaba %v (sin temporales)", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, se esperaba %q", k, got[k], v)
		}
	}
}

func TestTarRechazaSymlinks(t *testing.T) {
	origen := t.TempDir()
	escribir(t, filepath.Join(origen, "ab", "x.jpg"), "x")
	if err := os.Symlink("/etc/passwd", filepath.Join(origen, "ab", "y.jpg")); err != nil {
		t.Fatal(err)
	}
	if err := escribirTar(origen, &bytes.Buffer{}); !errors.Is(err, ErrEntradaNoSoportada) {
		t.Fatalf("symlink en MEDIA_DIR: err = %v", err)
	}
}

// tarCon arma un tar con las entradas dadas (nombre → contenido; "" con / final = dir).
func tarCon(t *testing.T, entradas []tar.Header) []byte {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, h := range entradas {
		if err := tw.WriteHeader(&h); err != nil {
			t.Fatal(err)
		}
		if h.Typeflag == tar.TypeReg && h.Size > 0 {
			if _, err := tw.Write(bytes.Repeat([]byte("z"), int(h.Size))); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestExtraerTarRechazaEntradasPeligrosas(t *testing.T) {
	casos := map[string]tar.Header{
		"se sale con ..":      {Typeflag: tar.TypeReg, Name: "media/../fuera.jpg", Size: 1, Mode: 0o600},
		"ruta absoluta":       {Typeflag: tar.TypeReg, Name: "/media/x.jpg", Size: 1, Mode: 0o600},
		"fuera de media/":     {Typeflag: tar.TypeReg, Name: "otra/x.jpg", Size: 1, Mode: 0o600},
		"symlink":             {Typeflag: tar.TypeSymlink, Name: "media/ab/x.jpg", Linkname: "/etc/passwd"},
		"hard link":           {Typeflag: tar.TypeLink, Name: "media/ab/x.jpg", Linkname: "media/ab/y.jpg"},
		"media/ como archivo": {Typeflag: tar.TypeReg, Name: "media", Size: 1, Mode: 0o600},
	}
	for nombre, h := range casos {
		t.Run(nombre, func(t *testing.T) {
			base := t.TempDir()
			datos := tarCon(t, []tar.Header{{Typeflag: tar.TypeDir, Name: "media/", Mode: 0o750}, h})
			err := extraerTar(bytes.NewReader(datos), filepath.Join(base, "dest"))
			if !errors.Is(err, ErrEntradaNoSoportada) {
				t.Fatalf("err = %v, se esperaba ErrEntradaNoSoportada", err)
			}
			if _, err := os.Stat(filepath.Join(base, "fuera.jpg")); err == nil {
				t.Fatal("escribió fuera del destino")
			}
		})
	}
}

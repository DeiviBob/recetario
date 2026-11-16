package disco_test

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"recetario/internal/media"
	"recetario/internal/media/disco"
)

func TestAlmacen_IdaYVuelta(t *testing.T) {
	dir := t.TempDir()
	a, err := disco.Nuevo(dir)
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	if err := a.Guardar(ctx, "ab/foto-pantalla.jpg", []byte("datos")); err != nil {
		t.Fatal(err)
	}
	r, n, err := a.Abrir(ctx, "ab/foto-pantalla.jpg")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(r)
	_ = r.Close()
	if string(b) != "datos" || n != 5 {
		t.Fatalf("leído %q (%d)", b, n)
	}
	// No quedan temporales al lado.
	entradas, _ := os.ReadDir(filepath.Join(dir, "ab"))
	if len(entradas) != 1 {
		t.Fatalf("quedaron archivos de más: %v", entradas)
	}
	if err := a.Borrar(ctx, "ab/foto-pantalla.jpg"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := a.Abrir(ctx, "ab/foto-pantalla.jpg"); !errors.Is(err, media.ErrNoEncontrada) {
		t.Fatalf("abrir borrada: %v", err)
	}
	// Borrar algo que no existe no es error (la limpieza puede reintentar).
	if err := a.Borrar(ctx, "zz/no-existe.jpg"); err != nil {
		t.Fatalf("borrar inexistente: %v", err)
	}
}

func TestAlmacen_NoSaleDelDirectorio(t *testing.T) {
	padre := t.TempDir()
	dir := filepath.Join(padre, "media")
	if err := os.Mkdir(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(padre, "secreto.txt"), []byte("no"), 0o600); err != nil {
		t.Fatal(err)
	}
	a, err := disco.Nuevo(dir)
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	for _, clave := range []string{"../secreto.txt", "/etc/passwd", "ab/../../secreto.txt"} {
		if _, _, err := a.Abrir(ctx, clave); err == nil {
			t.Errorf("Abrir(%q) tendría que fallar", clave)
		}
		if err := a.Guardar(ctx, clave, []byte("x")); err == nil {
			t.Errorf("Guardar(%q) tendría que fallar", clave)
		}
		if err := a.Borrar(ctx, clave); err == nil {
			t.Errorf("Borrar(%q) tendría que fallar", clave)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(padre, "secreto.txt")); string(b) != "no" {
		t.Fatal("se tocó un archivo fuera del directorio")
	}
}

func TestAlmacen_CreaElDirectorio(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "no", "existe")
	if _, err := disco.Nuevo(dir); err != nil {
		t.Fatalf("tiene que crear el directorio: %v", err)
	}
}

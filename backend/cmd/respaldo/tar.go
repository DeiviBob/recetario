package main

import (
	"archive/tar"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// prefijoTar: las entradas van bajo media/, igual que el respaldo manual
// (tar -cf media.tar media).
const prefijoTar = "media"

// esTemporal: archivos a medio escribir del almacén en disco (disco.Almacen.Guardar).
func esTemporal(nombre string) bool { return strings.Contains(path.Base(nombre), ".tmp-") }

// ErrEntradaNoSoportada: en MEDIA_DIR o en media.tar hay algo que no es un archivo o
// directorio común (symlink, dispositivo…) o una ruta que se sale del directorio.
var ErrEntradaNoSoportada = errors.New("entrada no soportada")

// recorrerMedia llama a fn con cada archivo común de dir (ruta relativa con "/").
// Saltea los temporales del almacén y rechaza symlinks y otros tipos.
func recorrerMedia(dir string, fn func(rel string, info fs.FileInfo) error) error {
	return fs.WalkDir(os.DirFS(dir), ".", func(rel string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || esTemporal(rel) {
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("%w: %s en %s (%s)", ErrEntradaNoSoportada, rel, dir, d.Type())
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		return fn(rel, info)
	})
}

// tamanoMedia suma los bytes de los archivos que entrarían en el tar.
func tamanoMedia(dir string) (uint64, error) {
	var total uint64
	err := recorrerMedia(dir, func(_ string, info fs.FileInfo) error {
		total += uint64(info.Size()) //nolint:gosec // tamaño de un archivo común: no es negativo
		return nil
	})
	return total, err
}

// escribirTar arma un tar sin comprimir con los archivos de dir bajo media/.
func escribirTar(dir string, w io.Writer) error {
	tw := tar.NewWriter(w)
	if err := tw.WriteHeader(&tar.Header{Typeflag: tar.TypeDir, Name: prefijoTar + "/", Mode: 0o750}); err != nil {
		return err
	}
	dirsEscritos := map[string]bool{}
	err := recorrerMedia(dir, func(rel string, info fs.FileInfo) error {
		if padre := path.Dir(rel); padre != "." && !dirsEscritos[padre] {
			if err := tw.WriteHeader(&tar.Header{Typeflag: tar.TypeDir, Name: prefijoTar + "/" + padre + "/", Mode: 0o750, ModTime: info.ModTime()}); err != nil {
				return err
			}
			dirsEscritos[padre] = true
		}
		hdr := &tar.Header{Typeflag: tar.TypeReg, Name: prefijoTar + "/" + rel, Mode: 0o640, Size: info.Size(), ModTime: info.ModTime()}
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		f, err := os.Open(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		if _, err := io.CopyN(tw, f, info.Size()); err != nil {
			return fmt.Errorf("agregar %s al tar: %w", rel, err)
		}
		return nil
	})
	if err != nil {
		return err
	}
	return tw.Close()
}

// extraerTar extrae media.tar en dest (que no tiene que existir). Con os.Root nada puede
// escribir fuera de dest; además se rechazan rutas que no sean locales y todo lo que no
// sea archivo o directorio común.
func extraerTar(r io.Reader, dest string) error {
	if err := os.Mkdir(dest, 0o750); err != nil {
		return fmt.Errorf("crear %s: %w", dest, err)
	}
	raiz, err := os.OpenRoot(dest)
	if err != nil {
		return err
	}
	defer func() { _ = raiz.Close() }()
	tr := tar.NewReader(r)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("leer media.tar: %w", err)
		}
		rel, ok := relativaAlPrefijo(hdr.Name)
		if !ok {
			return fmt.Errorf("%w: %q en media.tar (tiene que estar bajo %s/)", ErrEntradaNoSoportada, hdr.Name, prefijoTar)
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			if rel != "." {
				if err := raiz.MkdirAll(rel, 0o750); err != nil {
					return fmt.Errorf("crear %s: %w", rel, err)
				}
			}
		case tar.TypeReg:
			if rel == "." {
				return fmt.Errorf("%w: %q en media.tar", ErrEntradaNoSoportada, hdr.Name)
			}
			if err := extraerArchivo(raiz, rel, tr, hdr.Size); err != nil {
				return err
			}
		default:
			return fmt.Errorf("%w: %q en media.tar (tipo %q)", ErrEntradaNoSoportada, hdr.Name, hdr.Typeflag)
		}
	}
}

// relativaAlPrefijo pasa "media/ab/x.jpg" a "ab/x.jpg" ("media/" → "."); falso si la
// entrada no está bajo media/ o no es una ruta local.
func relativaAlPrefijo(nombre string) (string, bool) {
	limpio := strings.TrimSuffix(nombre, "/")
	if limpio == prefijoTar {
		return ".", true
	}
	rel, ok := strings.CutPrefix(limpio, prefijoTar+"/")
	if !ok || !filepath.IsLocal(rel) || path.Clean(rel) != rel {
		return "", false
	}
	return rel, true
}

func extraerArchivo(raiz *os.Root, rel string, r io.Reader, tamano int64) error {
	if dir := path.Dir(rel); dir != "." {
		if err := raiz.MkdirAll(dir, 0o750); err != nil {
			return fmt.Errorf("crear %s: %w", dir, err)
		}
	}
	f, err := raiz.OpenFile(rel, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o640)
	if err != nil {
		return fmt.Errorf("crear %s: %w", rel, err)
	}
	_, errCopia := io.CopyN(f, r, tamano)
	if err := errors.Join(errCopia, f.Close()); err != nil {
		return fmt.Errorf("extraer %s: %w", rel, err)
	}
	return nil
}

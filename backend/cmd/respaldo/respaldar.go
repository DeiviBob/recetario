package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/jackc/pgx/v5"
)

// ErrRespaldoExiste: ya hay una carpeta con ese nombre (no se pisa).
var ErrRespaldoExiste = errors.New("ya existe la carpeta del respaldo")

// respaldar arma <destino>/<fecha>-<nombre>/ con recetario.dump, media.tar y
// manifiesto.json. Trabaja en <carpeta>.incompleto y la renombra al final: un respaldo
// a medias nunca tiene el nombre de uno terminado.
func respaldar(ctx context.Context, e entorno, nombre, destinoDir string) (string, error) {
	carpeta, err := nombreCarpeta(e.ahora(), nombre)
	if err != nil {
		return "", err
	}
	dst, err := destinoDe(e.url)
	if err != nil {
		return "", err
	}
	if info, err := os.Stat(e.mediaDir); err != nil {
		return "", fmt.Errorf("MEDIA_DIR: %w", err)
	} else if !info.IsDir() {
		return "", fmt.Errorf("MEDIA_DIR %s no es un directorio", e.mediaDir)
	}
	if err := e.controlarConexiones(ctx, dst.base); err != nil {
		return "", err
	}
	c, err := conectar(ctx, e.url, "")
	if err != nil {
		return "", err
	}
	defer func() { _ = c.Close(context.WithoutCancel(ctx)) }()

	// Espacio: la base entera es una cota superior del dump (-Fc comprime).
	var tamanoBase int64
	if err := c.QueryRow(ctx, `SELECT pg_database_size(current_database())`).Scan(&tamanoBase); err != nil {
		return "", fmt.Errorf("tamaño de la base: %w", err)
	}
	tamanoFotos, err := tamanoMedia(e.mediaDir)
	if err != nil {
		return "", fmt.Errorf("recorrer MEDIA_DIR: %w", err)
	}
	if err := os.MkdirAll(destinoDir, 0o750); err != nil {
		return "", fmt.Errorf("crear %s: %w", destinoDir, err)
	}
	if err := e.controlarEspacio(destinoDir, uint64(tamanoBase)+tamanoFotos); err != nil { //nolint:gosec // pg_database_size no es negativo
		return "", err
	}

	final := filepath.Join(destinoDir, carpeta)
	if _, err := os.Stat(final); err == nil {
		return "", fmt.Errorf("%w: %s", ErrRespaldoExiste, final)
	}
	tmp := final + sufijoIncompleto
	if err := os.Mkdir(tmp, 0o750); err != nil {
		return "", fmt.Errorf("crear %s (¿quedó de un respaldo cortado? revisalo y borralo): %w", tmp, err)
	}
	if err := armarRespaldo(ctx, e, c, dst, nombre, tmp); err != nil {
		_ = os.RemoveAll(tmp)
		return "", err
	}
	if err := os.Rename(tmp, final); err != nil {
		return "", fmt.Errorf("renombrar %s: %w", tmp, err)
	}
	return final, nil
}

func armarRespaldo(ctx context.Context, e entorno, c *pgx.Conn, dst destino, etiqueta, dir string) error {
	fmt.Fprintf(e.stdout, "Volcando la base %s…\n", dst.base)
	if err := escribirCon(filepath.Join(dir, archivoDump), func(f *os.File) error {
		// sesiones: el esquema sí, las filas no (tokens de sesión, aunque estén hasheados).
		return e.herramienta(ctx, nil, f, "pg_dump", "-Fc", "--exclude-table-data=sesiones",
			"-U", dst.usuario, "-d", dst.base)
	}); err != nil {
		return err
	}
	fmt.Fprintf(e.stdout, "Empaquetando %s…\n", e.mediaDir)
	if err := escribirCon(filepath.Join(dir, archivoMedia), func(f *os.File) error {
		return escribirTar(e.mediaDir, f)
	}); err != nil {
		return fmt.Errorf("armar media.tar: %w", err)
	}

	m := Manifiesto{Formato: formatoManifiesto, CreadoEn: e.ahora().UTC(), Etiqueta: etiqueta, Base: dst.base,
		Archivos: map[string]Archivo{}}
	var err error
	if m.Cantidades, err = leerCantidades(ctx, c); err != nil {
		return err
	}
	if err := c.QueryRow(ctx, `SELECT coalesce(max(version_id), 0) FROM goose_db_version WHERE is_applied`).
		Scan(&m.VersionGoose); err != nil {
		return fmt.Errorf("versión de goose: %w", err)
	}
	if err := c.QueryRow(ctx, `SHOW server_version`).Scan(&m.VersionPostgres); err != nil {
		return fmt.Errorf("versión de Postgres: %w", err)
	}
	for _, nombre := range []string{archivoDump, archivoMedia} {
		if m.Archivos[nombre], err = describirArchivo(filepath.Join(dir, nombre)); err != nil {
			return err
		}
	}
	if err := escribirManifiesto(dir, m); err != nil {
		return fmt.Errorf("escribir manifiesto: %w", err)
	}
	fmt.Fprintf(e.stdout, "Usuarios: %d, recetas: %d, fotos: %d. Migración %d.\n",
		m.Cantidades.Usuarios, m.Cantidades.Recetas, m.Cantidades.Media, m.VersionGoose)
	return nil
}

// escribirCon crea ruta, deja que fn la escriba y la sincroniza a disco.
func escribirCon(ruta string, fn func(*os.File) error) error {
	f, err := os.OpenFile(ruta, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	errFn := fn(f)
	errSync := f.Sync()
	return errors.Join(errFn, errSync, f.Close())
}
